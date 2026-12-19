import test from "node:test";
import assert from "node:assert/strict";
import { calendarPage, moveMonth, ranges, rangeName } from "../src/lib/dates.ts";

test("calendar ranges include both ends and cross years and leap days", () => {
  assert.equal(calendarPage("2024-02").length, 42);
  assert.equal(calendarPage("2024-02")[0], "2024-01-28");
  assert.equal(calendarPage("2026-02")[0], "2026-02-01");
  assert.equal(calendarPage("2026-02")[6], "2026-02-07");
  assert.equal(moveMonth("2026-01", -1), "2025-12");
  assert.deepEqual(ranges("2024-03-01"), [
    ["今天", "2024-03-01", "2024-03-01"],
    ["近 7 天", "2024-02-24", "2024-03-01"],
    ["近 30 天", "2024-02-01", "2024-03-01"],
    ["全部", "", ""],
  ]);
  assert.deepEqual(ranges("2026-01-01")[1], ["近 7 天", "2025-12-26", "2026-01-01"]);
  assert.equal(rangeName(), "全部日期");
});
