import { readFileSync, readdirSync } from 'node:fs';
import test from 'node:test';
import assert from 'node:assert/strict';

const dir = new URL('../src/content/docs/',import.meta.url);
const read = path => readFileSync(new URL(path,dir),'utf8').replaceAll('\r','');
const spec = JSON.parse(read('../../contracts.json'));
const fields = text => [...text.matchAll(/`([a-z_]+)`/g)].map(m => m[1]);
test('HTTP operations and named SSE events have individual descriptions', () => {
  const operations = read('developer/http.md').split(/^### /m).slice(1);
  assert.deepEqual(operations.map(row=>row.split('\n')[0]).sort(), spec.routes);
  for (const row of operations) {
    assert.match(row, /\*\*(公开|鉴权|通用|内部|兼容|桌面)\*\* · .+\n\n- 输入　.+\n- 返回　.+/);
    if (row.includes('/api/v1/desktop/')) assert.match(row, /\*\*桌面\*\*/);
  }
  const events = read('developer/events.md');
  assert.deepEqual(fields(events.split('\n').filter(s => s.startsWith('| `')).join('\n')).sort(),spec.events);
  const wire = JSON.parse(events.match(/^data: (.+)$/m)[1]);
  assert.equal(wire.type,'status');
  assert.ok(wire.timestamp && wire.data.session);
});

test('examples and error handling match CLI v1 envelopes', () => {
  const examples = [...read('developer/json.md').matchAll(/```json\n([^`]+)```/g)].map(m=>JSON.parse(m[1]));
  assert.equal(examples.length,2);
  const [ok,failed] = examples;
  assert.equal(ok.schema_version,spec.json.schema);
  assert.deepEqual(Object.keys(ok),spec.json.top);
  assert.ok(ok.ok && !failed.ok && !failed.data && failed.error.code === 'interaction_required');
  for (const k of Object.keys(ok.data)) assert.ok(spec.json.status.includes(k), k);
  for (const k of Object.keys(failed.error)) assert.ok(spec.json.error.includes(k), k);
  const errors = read('developer/errors.md');
  for (const [n, explanation] of Object.entries(spec.exits)) {
    const row = errors.split('\n').find(s=>s.startsWith('| '+n+' |'));
    assert.ok(row,n);
    for (const code of fields(explanation)) assert.ok(row.includes(code),code);
  }
});

test('manual includes every modern command family and rejects unknown commands in shell blocks', () => {
  const entries = new Set();
  let parent;
  for (const line of spec.tree.slice(1)) {
    const command = line.trim().split(' ')[0].replace(/[\[\]]/g,'');
    if (!line.startsWith('    ')) parent = command;
    entries.add(line.startsWith('    ') ? parent + ' ' + command : command);
  }
  const body = readdirSync(new URL('cli/',dir)).map(name=>read('cli/'+name)).join('\n');
  for (const name of entries) assert.ok(body.includes(name),name);
  for (const [,name] of body.matchAll(/^ipgw-meta ([a-z]+(?: [a-z]+)?)/gm)) {
    assert.ok(entries.has(name) || name.startsWith('help '),name);
  }
  assert.ok(spec.sdk.some(s=>s.startsWith('func NewClient(')));
  assert.ok(read('developer/sdk.mdx').includes('client.Status(ctx)'));
});
