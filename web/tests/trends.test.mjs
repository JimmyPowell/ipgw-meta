import assert from "node:assert/strict";
import test from "node:test";
import { campusDay, campusTime } from "../src/lib/history.ts";
import { adjacentMonths, paymentAxis } from "../src/lib/trends.ts";

test("campus midnight, invalid dates and year boundaries", () => {
  assert.equal(campusDay("2024-02-29T15:59:59Z"), "2024-02-29");
  assert.equal(campusDay("2024-03-01 00:01"), "2024-03-01");
  assert.equal(campusDay("2024-02-30T00:00:00Z"), "");
  assert.equal(campusDay("0001-01-01T00:00:00Z"), "");
  assert.equal(campusTime("2024-02-29T16:00:00Z"), "2024-03-01 00:00:00");
  assert.equal(campusDay("2023-12-31T16:00:00Z"), "2024-01-01");
});

test("signed payment axes, gaps and neighboring months", () => {
  assert.equal(adjacentMonths("2024-01", "2024-03"), false);
  assert.equal(adjacentMonths("2023-12", "2024-01"), true);
  for (const values of [[-30], [-30, 80], [0], [12]]) {
    const { bottom, top, step } = paymentAxis(values);
    assert.ok(bottom <= Math.min(0, ...values) && top >= Math.max(0, ...values) && top > bottom);
    assert.equal(Number.isInteger(step), true);
  }
});

import { annualCalendar, heatScale, paymentMonths } from "../src/lib/trends.ts";
const sample = (date, value) => ({ date, key: date, value, count: 1 });
test("each date keeps the same slot in all three modes, including leap day", () => {
  const data = [
    sample("2024-01-01", 9),
    sample("2024-01-02", 4),
    sample("2024-01-04", 7),
    sample("2024-02-01", 3),
  ];
  const [day, week, month] = ["day", "week", "cumulative"].map((m) =>
    annualCalendar(2024, data, m, "2024-12-31"),
  );
  for (const grid of [day, week, month]) {
    assert.equal(grid.filter((c) => c.inside).length, 366);
    assert.deepEqual(
      grid.map((c) => c.date),
      day.map((c) => c.date),
    );
    assert.equal(grid[0].date, "2023-12-31");
    assert.equal(grid[60].date, "2024-02-29");
  }
  assert.equal(week[1].value, 20);
  assert.equal(week[1].count, 3);
  assert.equal(month[2].value, 13);
  assert.equal(month[4].value, undefined);
  assert.equal(month[32].value, 3);
  assert.equal(day[4].value, 7);
  assert.equal(annualCalendar(2026, [], "week").filter((c) => c.inside).length, 365);
  assert.deepEqual([0, 1, 2, 3, 4].map(heatScale([1, 2, 3, 4])), [0, 1, 2, 3, 4]);
});
test("zero payments, known gaps and unqueried months remain distinguishable", () => {
  const rows = [sample("2026-02", 0), sample("2026-04", -500)];
  const months = paymentMonths(
    2026,
    rows,
    { complete: true, from: "2026-02-01", to: "2026-04-30", updated: Date.parse("2026-04-30T08:00Z") / 1000 },
    "2026-04-30",
  );
  assert.equal(months.length, 4);
  assert.equal(months[0].unknown, true);
  assert.equal(months[1].count, 1);
  assert.equal(months[2].unknown, false);
  assert.equal(months[2].value, 0);
  assert.equal(months[3].value, -500);
  assert.equal(paymentMonths(2026, rows, undefined, "2026-05-01")[2].unknown, true);
});

test("payment gaps stop at the last complete campus month checked and start at the retention boundary", () => {
  const coverage = { complete: true, from: "2026-03-01", to: "2026-03-10", updated: Date.parse("2026-03-31T16:00Z") / 1000 };
  const months = (extra = {}) => paymentMonths(2026, [], { ...coverage, ...extra }, "2026-05-05");
  assert.deepEqual(months().map((m) => m.unknown), [true, true, false, false, true]);
  assert.equal(months({ updated: coverage.updated - 1 })[3].unknown, true);
  assert.ok(months({ complete: false }).every((m) => m.unknown));
  assert.ok(months({ updated: 0 }).every((m) => m.unknown));
  assert.equal(paymentMonths(2026, [sample("2026-05", -10)], coverage, "2026-05-05")[4].value, -10);
});

test("daily totals preserve reported zeroes and mark mixed weeks and monthly progress", () => {
  const data = [
    { ...sample("2024-01-01", 0), source: "official" },
    { ...sample("2024-01-02", 7), source: "usage" },
    { ...sample("2024-01-04", 8), source: "official" },
    { ...sample("2024-02-01", 5), source: "official" },
  ];
  const [day, week, month] = ["day", "week", "cumulative"].map((mode) =>
    annualCalendar(2024, data, mode, "2024-02-01").filter((c) => c.inside),
  );
  assert.equal(day[0].value, 0);
  assert.equal(day[0].sample.source, "official");
  assert.equal(week[0].value, 15);
  assert.equal(week[0].mixed, true);
  assert.equal(month[1].value, 7);
  assert.equal(month[1].mixed, true);
  assert.equal(month[3].value, undefined);
  assert.equal(month[31].value, 5);
  assert.equal(month[31].mixed, false);
});

import { calendarMonths, weekHeight } from "../src/lib/trends.ts";
test("full seven levels and last continuous monthly reading", () => {
  assert.deepEqual(
    [0, 1, 10, 20, 70].map((n) => weekHeight(n, 70)),
    [0, 1, 1, 2, 7],
  );
  assert.equal(weekHeight(0, 0), 0);
  const m = calendarMonths(
    annualCalendar(
      2026,
      [sample("2026-01-01", 1), sample("2026-01-02", 2), sample("2026-01-04", 10), sample("2026-02-01", 0)],
      "cumulative",
      "2026-03-01",
    ),
  );
  assert.deepEqual(m.get("2026-01"), { value: 3, date: "2026-01-02", mixed: false });
  assert.equal(m.get("2026-02").value, 0);
  assert.equal(m.has("2026-03"), false);
});

test("the first and last partial weeks fill a complete column without borrowing adjacent years", () => {
  const points = [
    sample("2025-12-31", 999), sample("2026-01-01", 7),
    sample("2026-12-31", 1), sample("2027-01-01", 999),
  ];
  const weeks = annualCalendar(2026, points, "week", "2027-01-01");
  const heights = weeks.map((c, i) => i % 7 >= 7 - weekHeight(c.value ?? 0, 7));
  assert.equal(heights.slice(0, 7).filter(Boolean).length, 7);
  assert.deepEqual(heights.slice(-7), [false, false, false, false, false, false, true]);
  assert.equal(weeks[0].from, "2026-01-01");
  assert.equal(weeks.at(-1).to, "2026-12-31");
  assert.equal(weeks.at(-1).count, 1);
  assert.equal(weeks.at(-1).value, 1);
  assert.equal(annualCalendar(2026, points, "day", "2027-01-01")[0].value, undefined);
});

test("heatmap totals and detail ranges start a new week on Sunday", () => {
  const weeks = annualCalendar(
    2026,
    [sample("2026-01-31", 2), sample("2026-02-01", 4), sample("2026-02-07", 8), sample("2026-02-08", 16)],
    "week",
    "2026-02-08",
  );
  const sunday = weeks.findIndex((c) => c.date === "2026-02-01");
  assert.equal(sunday % 7, 0);
  assert.equal(weeks[sunday - 1].value, 2);
  for (const c of weeks.slice(sunday, sunday + 7)) {
    assert.deepEqual([c.from, c.to, c.value, c.count], ["2026-02-01", "2026-02-07", 12, 2]);
  }
  assert.equal(weeks[sunday + 7].value, 16);
});
