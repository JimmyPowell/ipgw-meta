import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs, { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import { discover, planProduction, productionTarget, publicRequest, required, sync } from './sync-downloads.mjs';

const local = { cli: 'v1.9.5', ui: 'ui-v0.2.0-beta', docker: '0.2.0-beta' };
const deployed = { cli: 'v1.9.7', ui: 'ui-v0.2.1-beta.2', docker: '0.2.1-beta' };
const hash = data => createHash('sha256').update(data).digest('hex');

function release(tag) {
  const names = tag.startsWith('ui-v') ? required.ui : required.cli;
  const sums = names.map(name => hash(name) + '  ' + name + '\n').join('');
  const assets = [...names, 'SHA256SUMS'].map(name => ({
    name, state: 'uploaded', size: 42, digest: 'sha256:' + hash(name === 'SHA256SUMS' ? sums : name),
  }));
  return { tag_name: tag, draft: false, prerelease: tag.includes('-beta'), published_at: '2026-01-01', assets, sums };
}

function image(name, architectures = ['arm64', 'amd64']) {
  return {
    name, tag_status: 'active',
    images: architectures.map(architecture => ({
      os: 'linux', architecture, status: 'active', digest: 'sha256:' + hash(architecture),
    })),
  };
}

// Every request is resolved locally. Reject unrecognised hosts and floating URLs.
function fixtures(github = [], docker = [], more = {}) {
  return async url => {
    const { hostname, searchParams, pathname } = new URL(url);
    const first = searchParams.get('page') === '1';
    if (hostname === 'api.github.com' && pathname === '/repos/UnbalancedCat/ipgw-meta/releases') {
      if (!github) throw new Error('offline');
      const headers = first && more.github ? { link: '<https://unused.invalid>; rel="next"' } : {};
      return Response.json(first ? github : more.github, { headers });
    }
    if (hostname === 'hub.docker.com' && pathname === '/v2/namespaces/unbalancedcat/repositories/ipgw-meta/tags') {
      if (!docker) throw new Error('offline');
      return Response.json({ results: first ? docker : more.docker, next: first && more.docker ? 'ignored' : null });
    }
    const sums = [...github, ...(more.github ?? [])].find(item =>
      url === 'https://github.com/UnbalancedCat/ipgw-meta/releases/download/' + item.tag_name + '/SHA256SUMS');
    if (!sums?.sums) throw new Error('unavailable');
    return new Response(sums.sums);
  };
}

async function select(github, docker, more) {
  return discover(deployed, fixtures(github, docker, more), () => {});
}

test('the committed manifest is usable offline and the release workflows publish all required assets', async () => {
  const committed = JSON.parse(await readFile(new URL('../src/download-versions.json', import.meta.url), 'utf8'));
  assert.deepEqual(await discover(committed, fixtures()), committed);
  for (const [line, file] of [['ui', 'release-gui'], ['cli', 'release']]) {
    const workflow = await readFile(new URL('../../.github/workflows/' + file + '.yml', import.meta.url), 'utf8');
    const files = [...workflow.matchAll(/^\s+release(?:-assets)?\/([^ ]+) \\/gm)].map(match => match[1]);
    assert.deepEqual(files.sort(), [...required[line], 'SHA256SUMS'].sort());
  }
});

test('paginate, compare numeric versions and keep all channels independent', async () => {
  const result = await select([release('v1.9.9'), release('ui-v0.3.0-beta.9')], [image('beta')], {
    github: [release('ui-v0.3.0-beta.11'), release('v1.10.0')],
    docker: [image('0.2.9-beta'), image('0.2.11-beta')],
  });
  assert.deepEqual(result, { cli: 'v1.10.0', ui: 'ui-v0.3.0-beta.11', docker: '0.2.11-beta' });
});

test('stable beats beta of the same version and beta.N beats plain beta', async () => {
  const result = await select([release('ui-v0.3.0-beta.99'), release('ui-v0.3.0')], [image('0.3.0-beta.1'), image('0.3.0-beta')]);
  assert.deepEqual(result, { ...deployed, ui: 'ui-v0.3.0', docker: '0.3.0-beta.1' });
});

test('exclude drafts, CLI prereleases, malformed or development tags and unpublished entries', async () => {
  const result = await select([
    { ...release('v3.0.0'), draft: true }, { ...release('v3.0.1'), prerelease: true },
    { ...release('ui-v0.5.0-beta'), published_at: null }, release('v3.1.0-beta'),
    release('ui-v3.1.0-dev'), release('ui-v3.00.1'), release('ui-v3.1.1-beta;true'),
  ], ['latest', '3.1', '3.1.0-dev', 'sha-1234567', '3.1.1-beta/extra'].map(name => image(name)));
  assert.deepEqual(result, deployed);
});

test('skip incomplete packages, mismatched and missing checksums without suppressing a complete release', async () => {
  const missing = release('ui-v0.5.0');
  missing.assets = missing.assets.filter(asset => !asset.name.endsWith('.deb'));
  const wrong = release('ui-v0.4.0');
  wrong.assets[0].digest = 'sha256:' + hash('wrong');
  const incomplete = release('v1.11.0');
  incomplete.assets[1].state = 'new';
  const invalid = release('v1.10.0');
  invalid.sums = invalid.sums.replace(/^[^\n]*\n/, '');
  invalid.assets.at(-1).digest = 'sha256:' + hash(invalid.sums);
  const noScript = release('v1.9.8');
  noScript.assets = noScript.assets.filter(asset => asset.name !== 'install.ps1');
  const result = await select([missing, wrong, release('ui-v0.3.0'), incomplete, invalid, noScript], []);
  assert.deepEqual(result, { ...deployed, ui: 'ui-v0.3.0' });
});

test('Docker Hub requires two active Linux architectures even when GUI packages are ready', async () => {
  const otherOS = image('0.4.0');
  otherOS.images[0].os = 'windows';
  const disabled = image('0.5.0');
  disabled.images[0].status = 'inactive';
  const result = await select([release('ui-v0.5.0')], [image('0.3.0', ['amd64']), otherOS, disabled]);
  assert.deepEqual(result, { ...deployed, ui: 'ui-v0.5.0' });
});

test('outages, missing releases and older versions retain each previously deployed version', async () => {
  assert.deepEqual(await select(null, null), deployed);
  assert.deepEqual(await select([release(local.cli), release(local.ui)], [image(local.docker)]), deployed);
  const unavailable = { ...release('v1.12.0'), sums: null };
  assert.deepEqual(await select([unavailable, release('ui-v0.3.0')], null), { ...deployed, ui: 'ui-v0.3.0' });
  assert.deepEqual(await select(null, [image('0.4.0')]), { ...deployed, docker: '0.4.0' });
});

test('fail closed on invalid deployed state and retain the bootstrap version offline', async () => {
  await assert.rejects(discover({ ...deployed, ui: 'ui-v9.0.0\n' }, fixtures()), /Invalid ui version/);
  assert.deepEqual(await discover(local, fixtures()), local);
});

const target = productionTarget(
  await readFile(new URL('../../web/src/demo/releases.ts', import.meta.url), 'utf8'),
  await readFile(new URL('../src/content/docs/changelog/ui.md', import.meta.url), 'utf8'),
);
const { cli } = JSON.parse(await readFile(new URL('../src/download-versions.json', import.meta.url), 'utf8'));
const revision = 'a'.repeat(40);
const sha = 'b'.repeat(40);
const old = { revision, cli, ui: 'ui-v0.0.0', docker: '0.0.0' };
const current = { revision, cli, ...target };
const api = 'https://api.github.com/repos/UnbalancedCat/ipgw-meta';
const hub = 'https://hub.docker.com/v2/namespaces/unbalancedcat/repositories/ipgw-meta/tags/';
const quiet = () => {};

function productionFixtures({
  ui = release(target.ui), docker = image(target.docker), candidates = [release(cli)],
  tagCommit = sha, guiRun, dockerRun,
} = {}) {
  const downloads = fixtures([ui, ...candidates]);
  return async (url, accept) => {
    if (url === api + '/releases/tags/' + target.ui) return Response.json(ui);
    if (url === hub + target.docker) return Response.json(docker);
    if (url === api + '/commits/refs/tags/' + target.ui && accept === 'application/vnd.github.sha') {
      return new Response(tagCommit);
    }
    for (const [name, overrides] of [['release-gui.yml', guiRun], ['release-web-docker.yml', dockerRun]]) {
      if (url === api + '/actions/workflows/' + name + '/runs?head_sha=' + tagCommit + '&per_page=100') {
        const run = {
          path: '.github/workflows/' + name, head_repository: { full_name: 'UnbalancedCat/ipgw-meta' },
          head_branch: target.ui, head_sha: sha, event: 'push', status: 'completed', conclusion: 'success',
        };
        return Response.json({ workflow_runs: overrides === null ? [] : [{ ...run, ...overrides }] });
      }
    }
    return downloads(url);
  };
}

test('production uses the demo UI literal and the first UI changelog heading', () => {
  const source = 'export const uiVersion = "ui-v1.2.3-beta.4";\r\n';
  const log = '### v1.2.3\r\n### ui-v1.2.3-beta.4\r\n### ui-v1.2.3-beta\r\n';
  assert.deepEqual(productionTarget(source, log), { ui: 'ui-v1.2.3-beta.4', docker: '1.2.3-beta.4' });
  assert.throws(() => productionTarget(source, '### ui-v1.2.3\n' + log), /first UI/);
  assert.throws(() => productionTarget(source, ''), /first UI/);
  assert.throws(() => productionTarget(source.replace('-beta.4', '-dev'), log), /Invalid uiVersion/);
});

test('first deployment verifies even the committed CLI version and requires every UI check', async () => {
  assert.deepEqual(await planProduction(undefined, productionFixtures()), { cli, ...target });
  for (const change of [
    { candidates: [] }, { candidates: [{ ...release(cli), sums: null }] },
    { candidates: [{ ...release(cli), prerelease: true }] },
    { ui: { ...release(target.ui), assets: [] } },
    { docker: image(target.docker, ['amd64']) }, { guiRun: null }, { dockerRun: null },
  ]) {
    assert.equal(await planProduction(undefined, productionFixtures(change), quiet), null);
  }
});

test('UI upgrades select the exact target and an independent CLI, ignoring later UI releases', async () => {
  const candidates = [release('ui-v99.0.0'), release('v99.0.0')];
  const request = productionFixtures({ candidates, dockerRun: { event: 'workflow_dispatch' } });
  assert.deepEqual(await planProduction(old, request), { cli: 'v99.0.0', ...target });
  assert.deepEqual(await planProduction(old, productionFixtures({ candidates: [] })), { cli, ...target });
});

test('missing or mismatched UI and Docker assets hold the whole site even with a new CLI', async () => {
  const ui = release(target.ui);
  for (const change of [
    { ui: { ...ui, draft: true } }, { ui: { ...ui, published_at: null } },
    { ui: release('ui-v99.0.0') }, { ui: { ...ui, sums: ui.sums + '\n' } },
    { ui: { ...ui, assets: ui.assets.slice(1) } }, { docker: image('99.0.0') },
    { docker: image(target.docker, ['arm64']) }, { docker: { ...image(target.docker), tag_status: 'inactive' } },
  ]) {
    const request = productionFixtures({ ...change, candidates: [release('v99.0.0')] });
    assert.equal(await planProduction(old, request, quiet), null);
  }
  const offline = async () => { throw new Error('offline'); };
  assert.equal(await planProduction(old, offline, quiet), null);
});

test('both release workflows must succeed for this exact tag and its resolved commit', async () => {
  for (const change of [
    { guiRun: null }, { dockerRun: null }, { guiRun: { status: 'in_progress' } },
    { dockerRun: { conclusion: 'failure' } }, { dockerRun: { event: 'pull_request' } },
    { guiRun: { head_repository: { full_name: 'example/fork' } } },
    { guiRun: { head_branch: 'main' } }, { dockerRun: { head_branch: 'ui-v99.0.0' } },
    { guiRun: { path: '.github/workflows/release-web-docker.yml' } },
    { guiRun: { head_sha: revision } }, { dockerRun: { head_sha: revision } },
    { tagCommit: revision }, { tagCommit: 'invalid' },
  ]) {
    assert.equal(await planProduction(old, productionFixtures(change), quiet), null);
  }
});

test('the deployed pair permits website and CLI updates during an outage without rollback', async () => {
  const calls = [];
  const offline = async url => { calls.push(url); throw new Error('offline'); };
  assert.deepEqual(await planProduction(current, offline, quiet), { cli, ...target });
  assert.deepEqual(calls, [api + '/releases?per_page=100&page=1']);
  assert.deepEqual(await planProduction(current, fixtures([release('v99.0.0')])), { cli: 'v99.0.0', ...target });
  assert.deepEqual(await planProduction({ ...current, cli: 'v99.0.0' }, fixtures([release(cli)])), { cli: 'v99.0.0', ...target });
  assert.equal(await planProduction({ ...current, ui: 'ui-v99.0.0' }, productionFixtures(), quiet), null);
  assert.equal(await planProduction({ ...current, docker: '99.0.0' }, productionFixtures(), quiet), null);
  assert.equal(await planProduction({ ...current, docker: old.docker }, offline, quiet), null);
  await assert.rejects(planProduction({ cli, ...target }, offline), /revision/);
  await assert.rejects(planProduction(null, offline), /Invalid cli/);
});

function setEnv(t, name, value) {
  const original = process.env[name];
  t.after(() => {
    if (original === undefined) delete process.env[name];
    else process.env[name] = original;
  });
  process.env[name] = value;
}

test('only GitHub Actions or a rate-limited repository API may use GH_TOKEN, without redirects', async t => {
  setEnv(t, 'GH_TOKEN', hash('synthetic fixture'));
  const calls = [];
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const authorized = !!options.headers.Authorization;
    calls.push([url, authorized, options.redirect]);
    return new Response('', { status: url === api + '/releases' && !authorized ? 429 : 200 });
  });
  const sums = 'https://github.com/UnbalancedCat/ipgw-meta/releases/download/' + target.ui + '/SHA256SUMS';
  const actions = api + '/actions/workflows/release-gui.yml/runs';
  for (const url of [hub + target.docker, sums, actions, api + '/releases']) await publicRequest(url);
  assert.deepEqual(calls, [
    [hub + target.docker, false, undefined], [sums, false, undefined], [actions, true, 'error'],
    [api + '/releases', false, 'error'], [api + '/releases', true, 'error'],
  ]);
});

test('production reports readiness and writes the build manifest only when ready', async t => {
  let bundled = target.docker;
  setEnv(t, 'GITHUB_OUTPUT', 'fixture-output');
  setEnv(t, 'GH_TOKEN', '');
  t.mock.method(console, 'log', quiet);
  t.mock.method(console, 'warn', quiet);
  t.mock.method(fs, 'readFile', async (file, encoding) => {
    if (file === 'missing') throw Object.assign(new Error(), { code: 'ENOENT' });
    if (file === 'previous') return JSON.stringify(old);
    if (file === 'prior-cli') return JSON.stringify({ ...old, cli: 'v0.0.1' });
    if (file === 'malformed') return '{';
    if (file.pathname?.endsWith('/internal/webui/version.go')) return `const historyIntroVersion = "${bundled}"\n`;
    return readFile(file, encoding);
  });
  const writes = [];
  t.mock.method(fs, 'writeFile', async (url, data) => writes.push([url.pathname, JSON.parse(data)]));
  t.mock.method(fs, 'appendFile', async (file, value) => writes.push([file, value]));
  let request = productionFixtures({ dockerRun: null });
  t.mock.method(globalThis, 'fetch', (url, options) => request(url, options.headers.Accept));
  await assert.rejects(sync('malformed', '--production'), /Cannot read/);
  await sync('previous', '--production');
  await sync('missing', '--production');
  request = productionFixtures({ candidates: [release('v99.0.0')] });
  await sync('previous', '--production'); // CLI released ahead of its handbook
  request = productionFixtures({ candidates: [] });
  await sync('prior-cli', '--production'); // handbook ahead of the verified CLI
  bundled = '99.0.0-beta';
  request = productionFixtures();
  await sync('previous', '--production'); // shared UI notes ahead of the demo
  assert.deepEqual(writes, Array(5).fill(['fixture-output', 'ready=false\n']));
  bundled = target.docker;
  await sync('missing', '--production');
  assert.deepEqual(writes.slice(5), [
    [new URL('../src/download-versions.json', import.meta.url).pathname, { cli, ...target }],
    ['fixture-output', 'ready=true\n'],
  ]);
});
