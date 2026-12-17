import assert from "node:assert/strict";
import test from "node:test";
import { trackProgress, watchHistory } from "../src/lib/historyProgress.ts";

test("sync completions ignore clock skew, old completions and repeated polls", () => {
  const progress = trackProgress();
  const old = { account: "a", id: "previous", state: "done", updated: 9999999999 };
  assert.deepEqual(progress.observe([old]).completed, []);
  const next = { ...old, id: "current", updated: 10 };
  assert.deepEqual(progress.observe([{ ...next, state: "running" }]).completed, []);
  assert.deepEqual(progress.observe([next]).completed, [next]);
  assert.deepEqual(progress.observe([next]).completed, []);
  progress.observe([]);
  assert.deepEqual(progress.observe([next]).completed, []);
  const instant = { ...next, id: "instant", state: "failed" };
  assert.deepEqual(progress.observe([instant]).completed, [instant]);
  const first = trackProgress();
  first.started(instant);
  assert.deepEqual(first.observe([{ ...old, account: "b" }, instant]).completed, [instant]);
});

test("hidden pages suspend polling and ignore late results, then catch up exactly once", async (t) => {
  const timers = new Map();
  globalThis.window = Object.assign(new EventTarget(), {
    setTimeout(fn, delay) { timers.set(fn, delay); return fn; },
    clearTimeout(id) { timers.delete(id); },
  });
  globalThis.document = Object.assign(new EventTarget(), { hidden: true });
  t.after(() => {
    delete globalThis.document;
    delete globalThis.window;
  });
  let reloads = 0;
  const polls = [];
  const stop = watchHistory(() => reloads++, async (current) => {
    polls.push(current);
    return 15000;
  });
  const visible = (yes) => {
    document.hidden = !yes;
    document.dispatchEvent(new Event("visibilitychange"));
  };
  const events = () => {
    window.dispatchEvent(new Event("history-progress"));
    window.dispatchEvent(new Event("history-local"));
  };
  events();
  assert.equal(reloads, 0);
  assert.equal(polls.length, 0);
  visible(true);
  assert.equal(polls[0](), true);
  visible(false);
  events();
  await Promise.resolve();
  assert.equal(polls[0](), false);
  assert.equal(timers.size, 0);
  visible(true);
  await Promise.resolve();
  assert.equal(reloads, 2);
  assert.equal(polls.length, 2);
  assert.equal(timers.size, 1);
  events();
  await Promise.resolve();
  assert.equal(reloads, 3);
  assert.equal(polls.length, 3);
  assert.equal(timers.size, 1);
  stop();
  events();
  assert.equal(polls[2](), false);
  assert.equal(timers.size, 0);
  assert.equal(reloads, 3);
});
