import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

// Entries use Shanghai calendar dates. Thursday determines the ISO week year.
function week(day) {
  const date = new Date(day + 'T00:00:00Z');
  assert.equal(date.toISOString().slice(0, 10), day);
  date.setUTCDate(date.getUTCDate() + 4 - (date.getUTCDay() || 7));
  const year = date.getUTCFullYear();
  const number = 1 + Math.floor((date.valueOf() - Date.UTC(year, 0, 1)) / 604800000);
  return String(year).slice(-2) + 'w' + String(number).padStart(2, '0');
}

test('week starts on Monday and can belong to an adjacent ISO year', () => {
  assert.equal(week('2025-12-29'), '26w01');
  assert.equal(week('2027-01-03'), '26w53');
  assert.equal(week('2027-01-04'), '27w01');
});

test('each public website edition has a date and a consecutive letter', () => {
  const source = readFileSync(new URL('../src/content/docs/changelog/site.md', import.meta.url), 'utf8');
  const entries = source.replaceAll('\r','').split(/^### /m).slice(1);
  assert.match(entries.pop(), /^早期更新\n/);
  assert.ok(entries.length);
  let last = '', index = 0;
  for (const entry of entries.reverse()) {
    const [, version, day] = entry.match(/^(\d{2}w\d{2}[a-z])\n\n(\d{4}-\d{2}-\d{2})\n\n- /) || [];
    assert.ok(day && day >= last, 'Missing or unordered website release date');
    index = last && week(last) === week(day) ? index + 1 : 0;
    assert.equal(version, week(day) + String.fromCharCode(97 + index));
    last = day;
  }
});
