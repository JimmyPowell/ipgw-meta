import { createHash } from 'node:crypto';
import fs from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const repository = 'UnbalancedCat/ipgw-meta';
const api = 'https://api.github.com/repos/' + repository;
const releases = api + '/releases';
const tags = 'https://hub.docker.com/v2/namespaces/unbalancedcat/repositories/ipgw-meta/tags';
const manifest = new URL('../src/download-versions.json', import.meta.url);

export const required = {
  cli: [
    'ipgw-meta-windows-amd64.zip', 'ipgw-meta-windows-arm64.zip',
    'ipgw-meta-linux-amd64.tar.gz', 'ipgw-meta-linux-arm64.tar.gz',
    'ipgw-meta-darwin-amd64.tar.gz', 'ipgw-meta-darwin-arm64.tar.gz',
    'install.ps1', 'install.sh',
  ],
  ui: [
    'ipgw-gui-windows-amd64.zip', 'ipgw-gui-darwin-arm64.zip',
    'ipgw-gui-linux-amd64.deb', 'ipgw-gui-linux-amd64.tar.gz',
    'ipgw-web-windows-amd64.zip', 'ipgw-web-darwin-arm64.tar.gz',
    'ipgw-web-linux-amd64.tar.gz', 'ipgw-web-linux-arm64.tar.gz',
    'install-ui.ps1', 'install-ui.sh',
  ],
};

// Accept only versions supported by the installers and the public release channels.
function version(line, tag) {
  const prefix = { cli: 'v', ui: 'ui-v', docker: '' }[line];
  if (typeof tag !== 'string' || !tag.startsWith(prefix)) return;
  const parts = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-beta(?:\.(0|[1-9]\d*))?)?$/.exec(tag.slice(prefix.length));
  if (!parts || (line === 'cli' && parts[4])) return;
  const values = [Number(parts[1]), Number(parts[2]), Number(parts[3]), parts[4] ? 0 : 1, Number(parts[5] ?? -1)];
  if (values.every(Number.isSafeInteger)) return values;
}

function compare(line, a, b) {
  const left = version(line, a);
  const right = version(line, b);
  if (!left || !right) throw new Error('Invalid ' + line + ' version in download manifest');
  for (let i = 0; i < left.length; i++) {
    if (left[i] !== right[i]) return left[i] - right[i];
  }
  return 0;
}

async function list(url, request) {
  const items = [];
  const github = url === releases;
  const query = github ? '?per_page=100&page=' : '?page_size=100&page=';
  // Follow only page numbers on the original API endpoints.
  for (let page = 1; page <= 50; page++) {
    const response = await request(url + query + page);
    const data = await response.json();
    items.push(...(github ? data : data.results));
    const more = github ? response.headers.get('link')?.includes('rel="next"') : data.next;
    if (!more) return items;
  }
  throw new Error('Too many pages');
}

async function completeRelease(line, release, request) {
  const assets = new Map(release.assets.map(asset => [asset.name, asset]));
  const expected = required[line];
  for (const name of [...expected, 'SHA256SUMS']) {
    const asset = assets.get(name);
    if (asset?.state !== 'uploaded' || !(asset.size > 0)) return false;
  }
  const url = 'https://github.com/' + repository + '/releases/download/' + release.tag_name + '/SHA256SUMS';
  const sums = await (await request(url)).text();
  if (assets.get('SHA256SUMS').digest !== 'sha256:' + createHash('sha256').update(sums).digest('hex')) return false;
  const missing = new Set(expected);
  for (const entry of sums.trimEnd().split(/\r?\n/)) {
    const match = /^([0-9a-f]{64})  (\S+)$/.exec(entry);
    if (!match || !missing.delete(match[2]) || assets.get(match[2]).digest !== 'sha256:' + match[1]) return false;
  }
  return missing.size === 0;
}

function completeImage(tag) {
  return tag.tag_status === 'active' && ['amd64', 'arm64'].every(arch =>
    tag.images?.some(image => image.os === 'linux' && image.architecture === arch && image.status === 'active'
      && /^sha256:[0-9a-f]{64}$/.test(image.digest)));
}

function validateVersions(previous) {
  for (const line of ['cli', 'ui', 'docker']) {
    if (!version(line, previous?.[line])) throw new Error('Invalid ' + line + ' version in download manifest');
  }
}

function published(release) {
  return release.draft === false && !!release.published_at;
}

async function latest(line, current, listing, request, warn, bootstrap = false) {
  try {
    const isImage = line === 'docker';
    const name = item => isImage ? item.name : item.tag_name;
    const candidates = (await listing).filter(item => {
      if (!isImage && !published(item)) return false;
      if (line === 'cli' && item.prerelease !== false) return false;
      return version(line, name(item)) && (compare(line, name(item), current) > 0 || (bootstrap && name(item) === current));
    });
    candidates.sort((a, b) => compare(line, name(b), name(a)));
    for (const item of candidates) {
      if (isImage ? completeImage(item) : await completeRelease(line, item, request)) return name(item);
      warn('Incomplete download for ' + line + ' ' + name(item));
    }
  } catch {
    warn('Could not verify ' + line + ' releases');
  }
  return bootstrap ? null : current;
}

export async function discover(previous, request, warn = console.warn) {
  validateVersions(previous);
  const github = list(releases, request);
  const [cli, ui, docker] = await Promise.all([
    latest('cli', previous.cli, github, request, warn),
    latest('ui', previous.ui, github, request, warn),
    latest('docker', previous.docker, list(tags, request), request, warn),
  ]);
  return { cli, ui, docker };
}

export function productionTarget(source, changelog) {
  const ui = /^export[ \t]+const[ \t]+uiVersion[ \t]*=[ \t]*(['"])([^'"\r\n]+)\1;?[ \t]*$/m.exec(source)?.[2];
  if (!version('ui', ui)) throw new Error('Invalid uiVersion in web/src/demo/releases.ts');
  const heading = /^###[ \t]+(ui-v[^\r\n]*)/m.exec(changelog)?.[1].trim();
  if (heading !== ui) throw new Error('The first UI changelog heading must match ' + ui);
  return { ui, docker: ui.slice('ui-v'.length) };
}

async function successfulRun(workflow, ui, sha, request) {
  const url = api + '/actions/workflows/' + workflow + '/runs?head_sha=' + sha + '&per_page=100';
  const { workflow_runs } = await (await request(url)).json();
  return workflow_runs.some(run =>
    run.path === '.github/workflows/' + workflow && run.head_repository?.full_name === repository &&
    run.head_branch === ui && run.head_sha === sha && ['push', 'workflow_dispatch'].includes(run.event) &&
    run.status === 'completed' && run.conclusion === 'success');
}

async function verifyTarget({ ui, docker }, request, warn) {
  let stage = 'GitHub release and checksums';
  const hold = () => {
    warn('Waiting for ' + ui + ' ' + stage + '. Holding the entire site.');
    return false;
  };
  try {
    const release = await (await request(releases + '/tags/' + ui)).json();
    if (release.tag_name !== ui || !published(release) || !await completeRelease('ui', release, request)) return hold();

    stage = 'Docker Hub linux/amd64 and linux/arm64';
    const image = await (await request(tags + '/' + docker)).json();
    if (image.name !== docker || !completeImage(image)) return hold();

    // target_commitish can be "main". Resolve the tag itself, including annotated tags.
    stage = 'GitHub tag commit';
    const sha = (await (await request(api + '/commits/refs/tags/' + ui, 'application/vnd.github.sha')).text()).trim();
    if (!/^[0-9a-f]{40}$/.test(sha)) return hold();
    for (const workflow of ['release-gui.yml', 'release-web-docker.yml']) {
      stage = workflow + ' for ' + sha;
      if (!await successfulRun(workflow, ui, sha, request)) return hold();
    }
    return true;
  } catch {
    return hold();
  }
}

// Read-only. A missing previous manifest is allowed only on a confirmed first deployment.
export async function planProduction(previous, request = publicRequest, warn = console.warn) {
  const target = productionTarget(
    await fs.readFile(new URL('../../web/src/demo/releases.ts', import.meta.url), 'utf8'),
    await fs.readFile(new URL('../src/content/docs/changelog/ui.md', import.meta.url), 'utf8'),
  );
  const bootstrap = previous === undefined;
  const baseline = bootstrap ? JSON.parse(await fs.readFile(manifest, 'utf8')) : previous;
  validateVersions(baseline);
  if (!bootstrap && (typeof baseline.revision !== 'string' || !/^[0-9a-f]{40}$/.test(baseline.revision))) {
    throw new Error('Invalid deployed revision');
  }
  if (!bootstrap && ['ui', 'docker'].some(line => compare(line, target[line], baseline[line]) < 0)) {
    warn('Refusing to roll back UI or Docker. Holding the entire site.');
    return null;
  }
  if (bootstrap || target.ui !== baseline.ui || target.docker !== baseline.docker) {
    if (!await verifyTarget(target, request, warn)) return null;
  }
  const cli = await latest('cli', baseline.cli, list(releases, request), request, warn, bootstrap);
  if (!cli) {
    warn('Waiting for a verified CLI release before first deployment.');
    return null;
  }
  return { cli, ...target };
}

export async function publicRequest(url, accept) {
  const github = url.startsWith(api + '/');
  const token = github && process.env.GH_TOKEN;
  const options = { signal: AbortSignal.timeout(15000), headers: {} };
  if (github) options.redirect = 'error';
  if (accept) options.headers.Accept = accept;
  if (token && url.startsWith(api + '/actions/')) options.headers.Authorization = 'Bearer ' + token;
  let response = await fetch(url, options);
  const limited = response.status === 429 || (response.status === 403 &&
    (response.headers.get('x-ratelimit-remaining') === '0' || response.headers.has('retry-after')));
  if (token && !options.headers.Authorization && limited) {
    options.headers.Authorization = 'Bearer ' + token;
    response = await fetch(url, options);
  }
  if (!response.ok) throw new Error('HTTP ' + response.status);
  return response;
}

export async function sync(previousFile, mode) {
  const production = mode === '--production';
  if ((mode && !production) || previousFile?.startsWith('--') || (production && !previousFile)) {
    throw new Error('Expected sync-downloads.mjs <previousFile> --production');
  }
  const warn = message => console.warn('::warning::' + message);
  let previous;
  try {
    previous = JSON.parse(await fs.readFile(previousFile || manifest, 'utf8'));
  } catch (error) {
    if (!production || error.code !== 'ENOENT') throw new Error('Cannot read the previous download manifest');
  }
  let next = production ? await planProduction(previous, publicRequest, warn) : await discover(previous, publicRequest, warn);
  if (production && next) {
    // The demo imports the client's bundled notes. Keep the last complete deployment
    // until the published handbook, verified downloads and those notes agree.
    const published = JSON.parse(await fs.readFile(manifest, 'utf8'));
    const source = await fs.readFile(new URL('../../internal/webui/version.go', import.meta.url), 'utf8');
    const bundled = source.match(/^const historyIntroVersion = "([^"]+)"$/m)?.[1];
    if (next.cli !== published.cli || next.ui !== published.ui || next.ui !== 'ui-v' + bundled) {
      warn('Waiting for the release handbook and bundled UI notes to match verified downloads. Holding the entire site.');
      next = null;
    }
  }
  if (next) {
    await fs.writeFile(manifest, JSON.stringify(next, null, 2) + '\n');
    console.log('Selected downloads', next);
  }
  if (production && process.env.GITHUB_OUTPUT) await fs.appendFile(process.env.GITHUB_OUTPUT, 'ready=' + Boolean(next) + '\n');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  await sync(process.argv[2], process.argv[3]);
}
