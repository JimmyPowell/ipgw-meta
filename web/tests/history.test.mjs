import assert from "node:assert/strict";
import test from "node:test";
import { profileKey, chartScale } from "../src/lib/history.ts";
import { formatBytes, formatFileSize } from "../src/lib/utils.ts";

test("profile cache is scoped by both profile and user", () => {
  assert.notEqual(profileKey("a","first"),profileKey("a","second"));
  assert.notEqual(profileKey("a","first"),profileKey("b","first"));
  assert.notEqual(profileKey("a:b","c"), profileKey("a","b:c"));
});

test("traffic and chart use decimal units while log files keep binary scaling", () => {
  assert.equal(formatBytes(18500000000),"18.50 GB");
  assert.equal(formatFileSize(1024),"1.00 KB");
  assert.equal(chartScale([{traffic_bytes:18500000000}]).label,"GB");
  assert.ok(chartScale([{traffic_bytes:0}]).top>0);
});
