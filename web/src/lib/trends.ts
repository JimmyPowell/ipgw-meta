import { weekStart } from "./dates.ts";
import { campusDay } from "./history.ts";

export function adjacentMonths(a: string, b: string) {
  const index = (s: string) => Number(s.slice(0, 4)) * 12 + Number(s.slice(5, 7));
  return index(b) === index(a) + 1;
}

const DAY = 86400000;
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);

export function paymentAxis(values: number[]) {
  const min = values.reduce((a, b) => Math.min(a, b), 0);
  const max = values.reduce((a, b) => Math.max(a, b), 0);
  const target = Math.max(1, (max - min) / 4);
  const power = 10 ** Math.floor(Math.log10(target));
  const step = ([1, 2, 5, 10].find((x) => x * power >= target) ?? 10) * power;
  const bottom = Math.floor(min / step) * step;
  const top = Math.ceil(max / step) * step || (min === 0 ? 4 * step : 0);
  return { unit: 100, label: "元", bottom, top, step };
}

export type CalendarMode = "day" | "week" | "cumulative";
type Sample = { date: string; value: number; count: number; key: string; partial?: boolean; source?: string };
export function annualCalendar(
  year: number,
  values: Sample[],
  mode: CalendarMode,
  today = campusDay(new Date()),
) {
  const start = year + "-01-01",
    end = year + "-12-31";
  const days = new Map(
    values.filter((p) => p.date >= start && p.date <= end && p.date <= today).map((p) => [p.date, p]),
  );
  const cells = [];
  let sum = 0,
    known = 0,
    official = 0;
  for (let w = weekStart(start); w <= Date.parse(end); w += 7 * DAY) {
    const from = iso(Math.max(w, Date.parse(start))),
      to = iso(Math.min(w + 6 * DAY, Date.parse(end)));
    const dates = Array.from({ length: 7 }, (_, i) => iso(w + i * DAY));
    const available = dates.flatMap((d) => (days.has(d) ? [days.get(d)!] : []));
    const total = available.reduce((s, p) => s + p.value, 0);
    const reported = available.filter((p) => p.source === "official").length;
    for (const date of dates) {
      const inside = date >= start && date <= end;
      const sample = days.get(date);
      if (date.endsWith("-01")) {
        sum = 0;
        known = 0;
        official = 0;
      }
      if (sample) {
        if (sample.source === "official") official++;
        sum += sample.value;
        known++;
      }
      const week = mode === "week",
        cumulative = mode === "cumulative";
      const expected = week
        ? 1 + (Date.parse(to) - Date.parse(from)) / DAY
        : cumulative
          ? Number(date.slice(-2))
          : 1;
      const count = week ? available.length : cumulative ? known : sample ? 1 : 0;
      // A week occupies all seven rows, including the padding at either end
      // of a year. Only samples from the requested year contribute to it.
      const value = !inside && !week
        ? undefined
        : week
          ? count
            ? total
            : undefined
          : cumulative
            ? count === expected
              ? sum
              : undefined
            : sample?.value;
      cells.push({
        date,
        inside,
        value,
        count,
        expected,
        sample,
        from: week ? from : cumulative ? date.slice(0, 8) + "01" : date,
        to: week ? to : date,
        mixed: week ? reported > 0 && reported < count : cumulative && official > 0 && official < count,
        partial: count < expected || Boolean(week ? available.some((v) => v.partial) : sample?.partial),
      });
    }
  }
  return cells;
}
export function heatScale(values: number[]) {
  const sorted = values.filter((v) => v > 0).sort((a, b) => a - b);
  const breaks = [0.25, 0.5, 0.75].map((q) => sorted[Math.max(0, Math.ceil(sorted.length * q) - 1)]);
  return (n: number) => (n <= 0 ? 0 : 1 + breaks.filter((b) => b < n).length);
}
export function paymentMonths(
  year: number,
  values: Sample[],
  coverage?: { from: string; to: string; complete: boolean; updated: number },
  today = campusDay(new Date()),
) {
  const known = new Map(values.map((p) => [p.date, p]));
  // A full fetch covers gaps through its check time, even if the last payment was earlier.
  const checked = coverage?.complete && coverage.updated > 0
    ? campusDay(new Date(coverage.updated * 1000)).slice(0, 7)
    : "";
  const end = today.startsWith(String(year)) ? Number(today.slice(5, 7)) : 12;
  return Array.from({ length: end }, (_, i) => {
    const date = year + "-" + String(i + 1).padStart(2, "0");
    const actual = known.get(date);
    const covered =
      !!coverage?.from && coverage.from.slice(0, 7) <= date && date <= checked && date <= today.slice(0, 7);
    return actual ?? { date, key: date, value: 0, count: 0, unknown: !covered };
  });
}

export function weekHeight(value: number, peak: number) {
  return value <= 0 || peak <= 0 ? 0 : Math.min(7, Math.ceil((7 * value) / peak));
}
export function calendarMonths(cells: ReturnType<typeof annualCalendar>) {
  const months = new Map<string, { value: number; date: string; mixed: boolean }>();
  for (const c of cells)
    if (c.inside && c.value != null && c.count === c.expected)
      months.set(c.date.slice(0, 7), { value: c.value, date: c.date, mixed: c.mixed });
  return months;
}
