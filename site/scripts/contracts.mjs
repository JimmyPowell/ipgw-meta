// Only store names and shapes, never sample values or raw gateway responses.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const root = new URL('../../', import.meta.url);
const read = file => readFileSync(new URL(file, root), 'utf8').replaceAll('\r','');
const versions = JSON.parse(read('site/src/download-versions.json'));
const {cli, ui, docker} = versions;
assert.match(cli, /^v\d+\.\d+\.\d+$/);
assert.match(ui, /^ui-v\d+\.\d+\.\d+(?:-beta)?$/);
assert.equal(ui, 'ui-v' + docker);
for (const [product, tag] of Object.entries({cli,ui})) {
  assert.equal(read('site/src/content/docs/changelog/' + product + '.md').match(/^### (.+)$/m)[1], tag);
  assert.ok(read('web/src/demo/releases.ts').includes(product + 'Version = "' + tag + '"'));
}
const file = 'site/src/contracts.json';
function git(...args) {
  return execFileSync('git', args, {cwd:fileURLToPath(root), encoding:'utf8', maxBuffer: 8e6}).trimEnd();
}
const show = (tag, path) => git('show','refs/tags/' + tag + ':' + path);
const all = (text, pattern) => Array.from(text.matchAll(pattern), m => m[1]);
function extract() {
  const sources = {};
  for (const [version, paths] of [
    [cli, ['operations/offline-install','operations/config-migration','reference/cli','reference/json-cli',
      'reference/go-sdk','runbooks/tun-troubleshooting','runbooks/headless-auth','architecture/protocol-correctness',
      'compatibility/auth-capabilities','architecture/security']],
    [ui, ['architecture/security','operations/ui-install','reference/webui','dockerhub']],
    ['ui-v0.2.0-beta',['operations/ui-install']],
  ]) {
    // Identify the value as a Git blob ID, independent of the document name.
    sources[version] = Object.fromEntries(paths.map(path => [
      path, { blob: git('rev-parse','refs/tags/' + version + ':docs/' + path + '.md') }
    ]));
  }
  const manual = show(cli,'docs/reference/cli.md');
  const tree = manual.split('## CLI-TREE-001')[1].split('```text')[1].split('\n\n')[0].trim().split('\n').slice(0,-1);
  const globals = all(manual.split('现代入口接受以下全局参数')[1].split('\n##')[0], /^\| ([^|]+) \|/gm).slice(1);
  const exits = Object.fromEntries(Array.from(manual.split('## CLI-EXIT-001')[1].matchAll(/^\| (\d+) \| (.*?) \|$/gm), m=>[m[1],m[2]]));
  const sdk = git('grep','-h','-E','^func (\\(([a-z]+ )?\\*?[A-Z][A-Za-z0-9_]*\\) )?[A-Z]', 'refs/tags/'+cli,'--',':(top,glob)*.go',':!**/*_test.go',':!*_test.go')
    .split('\n').map(line=>line.split(' {')[0].trimEnd());
  const sample = name => JSON.parse(show(cli,'internal/cli/testdata/'+name+'.golden.json'));
  const status = sample('status-success');
  const json = {schema: status.schema_version, top:Object.keys(status), status:Object.keys(status.data),
    error:Object.keys(sample('cli-parse-error').error)};
  const server = show(ui,'internal/webui/server.go');
  const routes = all(server,/mux\.Handle(?:Func)?\("(\w+ \/api\/v1\/[^"]+)"/g);
  const [,methods,path] = server.match(/for _, method := range \[\]string\{(.*?)\} \{\s*mux.Handle\(method\+" (.*?)"/);
  for (const method of all(methods,/"(\w+)"/g)) routes.push(method+' '+path);
  const history = show(ui,'internal/webui/history_api.go').split('func (s *Server) handleHistory(')[1].split('\n}')[0];
  const prefix = '/api/v1/account/history/';
  for (const [,op,method] of history.matchAll(/op == "([\w-]+)" && r.Method == "(\w+)"/g)) routes.push(method+' '+prefix+op);
  for (const op of all(history.split('if r.Method != "POST"')[1].split('if decodeJSONBody')[0],/op == "(\w+)"/g)
    .concat(all(history,/^\s*case (".*"):/gm).flatMap(row=>all(row,/"(\w+)"/g)))) routes.push('POST '+prefix+op);
  const events = [...new Set([...all(show(ui,'internal/webui/events.go'), /Event\w+\s+= "(\w+)"/g),
    ...all(git('grep','-h','Publish("','refs/tags/'+ui,'--','internal/webui/*.go',':!*_test.go'),/Publish\("(\w+)"/g)])].sort();
  // Validate the names shown to readers against the tagged Go wire definitions.
  const wire = git('grep','-h','-E','"[a-z_]+','refs/tags/'+ui,'--',
    'internal/webui/*.go',':(top,glob)*.go',':!*_test.go');
  const fields = new Set(all(wire, /"([a-z_]+)(?:,omitempty)?"/g));
  for (const [, key] of read('site/src/content/docs/developer/http.md').matchAll(/`([a-z_]+)`/g)) {
    assert.ok(key === 'false' || fields.has(key), 'Unknown HTTP field: ' + key);
  }
  const implementation = git('rev-parse','refs/tags/'+ui+':internal/webui');
  return {versions,sources,tree,globals,exits,sdk,json,routes:routes.sort(),events,implementation};
}
if (process.argv.includes('--write')) {
  writeFileSync(new URL(file,root), JSON.stringify(extract(),null,2)+'\n');
}
const data = JSON.parse(read(file));
assert.deepEqual(data.versions,versions,'Refresh published references after release verification');
assert.ok(data.tree.includes('  status') && data.sdk.some(line=>line.includes(' Status(ctx context.Context)')));
assert.ok(data.json.status.includes('session') && data.routes.includes('GET /api/v1/status') && data.events.includes('status'));
assert.equal(new Set(data.routes).size,data.routes.length);
if (process.argv.includes('--verify')) {
  assert.deepEqual(data,extract(),'Review changed release definitions with npm --prefix site run contracts:update');
  for (const [tag,sources] of Object.entries(data.sources)) {
    if (tag !== cli && tag !== ui) continue;
    for (const [path,{blob}] of Object.entries(sources)) {
      const current = git('ls-tree','HEAD','--','docs/'+path+'.md').split(/\s+/)[2];
      if (current !== blob) console.warn('::notice::docs/'+path+'.md differs from '+tag+'; review at next release');
    }
  }
}
console.log(cli, ui, data.routes.length+' HTTP operations, '+data.events.length+' SSE names, '+data.sdk.length+' Go signatures');
