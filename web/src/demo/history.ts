import type { ProfileItem } from "../lib/api";
import { campusDay, campusTime } from "../lib/history";
import type { Account, Filter, HistoryRow, Job, Point, Policy, Stats } from "../lib/vault";
import { InvalidInput } from "./errors";

// A lazily mounted preview and the CLI must agree on today's partial session.
// Use the same clock for sibling frames, without storing any history in the browser.
function sampleTime() {
  try {
    if (window.parent.location.origin === location.origin) return Math.floor(window.parent.performance.timeOrigin);
  } catch { /* An unrelated embedder cannot provide a same-origin clock. */ }
  return Date.now();
}
const now = sampleTime();
const day = 86_400_000;
const today = campusDay(new Date(now));
const [year, month] = today.split("-").map(Number);
const firstMonth = (months: number) => Date.UTC(year, month - months, 1) - 8 * 3_600_000;
const stamp = (ms: number) => campusTime(new Date(ms));
const ips = ["10.10.24.108", "10.10.32.56", "10.10.8.105"];

// Repeatable variation by campus date, independent of the selected year or frame.
function sessionFor(date: string, n: number) {
  const sample = (salt: number) => {
    const x = Math.sin(n * 12.9898 + salt * 78.233) * 43758.5453;
    return x - Math.floor(x);
  };
  const md = date.slice(5);
  const vacation = (md >= "01-15" && md <= "02-24") || (md >= "07-13" && md <= "08-27");
  if (vacation) {
    // A few short visits, separated by long stretches away from campus.
    return { seconds: sample(1) < 0.09 ? Math.round(240 + 2100 * sample(2)) : 0, rate: 48_000 };
  }
  const weekday = new Date(date).getUTCDay();
  const weekend = weekday === 0 || weekday >= 5;
  const download = weekend && sample(3) < 0.08;
  const hours = weekend ? 3 + 8 * sample(1) : 1 + 6 * sample(1);
  const rate = download ? 1_200_000 + 800_000 * sample(2)
    : (weekend ? 42_000 : 18_000) + 155_000 * sample(2) ** 2;
  return { seconds: Math.round(hours * 3600), rate };
}

function snapshot(observed: number, value: number, source: string): HistoryRow {
  return {
    kind: "snapshots", key: source + observed, source, observed, value,
    date: campusDay(new Date(observed)), at: stamp(observed),
    ...(source === "package" ? { balance: 12000, cost: 2000, devices: 3 } : {}),
  };
}

// Derive monthly totals, daily points and readings from the same synthetic sessions.
function sampleHistory() {
  const rows: HistoryRow[] = [];
  let traffic_bytes = 0, duration_seconds = 0;
  for (let t = firstMonth(24); t <= now; t += day) {
    const date = campusDay(new Date(t));
    const base = { date, observed: now };
    const n = Math.ceil(t / day);
    if (date.endsWith("-01")) traffic_bytes = duration_seconds = 0;
    // Some months have two payments. The monthly chart must aggregate both.
    const split = Number(date.slice(5, 7)) % 3 === 0;
    if (date.endsWith("-01") || (split && date.endsWith("-16"))) {
      const value = split ? 1000 : [2000, 3000, 1000, 2000, 4000, 1000][Number(date.slice(5, 7)) % 6];
      rows.push({ ...base, kind: "recharges", key: date, at: stamp(Math.min(now, t + day / 2)),
        value, number: "PAY-" + date });
    }
    const end = Math.min(now, t + (17 + n % 6) * 3_600_000 + n % 3600 * 1000);
    const session = sessionFor(date, n);
    const seconds = Math.min(Math.floor((end - t) / 1000), session.seconds);
    const start = end - seconds * 1000;
    const value = Math.round(seconds * session.rate);
    if (seconds) rows.push({ ...base, kind: "usage", key: date, at: stamp(end), start: stamp(start), value, seconds, ip: ips[n % 3] });
    // A reported zero keeps the monthly running total intact, without inventing
    // an online session. Today's nonzero reading comes from the session subtotal.
    if (date !== today || !seconds) rows.push({ ...base, kind: "daily", key: date, at: date, value });
    if (t >= firstMonth(3)) {
      for (const source of ["package", "gateway"]) {
        if (start < end) rows.push(snapshot(start, traffic_bytes, source));
        rows.push(snapshot(end, traffic_bytes + value, source));
      }
    }
    traffic_bytes += value;
    duration_seconds += seconds;
    if (campusDay(new Date(t + day)).endsWith("-01") && t + day <= now) {
      rows.push({ ...base, kind: "bills", key: date, at: date, value: traffic_bytes,
        seconds: duration_seconds, cost: 2000, number: "BILL-" + date.slice(0, 7) });
    }
  }
  return { rows, usage: { traffic_bytes, duration_seconds } };
}
const { rows: samples, usage: demoUsage } = sampleHistory();
export { demoUsage };

const histories = new Map<string, { rows: HistoryRow[]; policy: Policy }>();
const jobs: Record<string, Job> = {};

// Removing a profile does not erase the account's shared history. Only signal
// a stopped sync when this profile was the authorized source.
export function archiveHistory(user: string, profiles: ProfileItem[], removed?: string) {
  const history = histories.get(user);
  if (!history || history.policy.archived || profiles.some(p => p.username === user)) return {};
  delete jobs[user];
  const { policy } = history;
  if (!Object.keys(policy.months).length) {
    history.rows = [];
    return {};
  }
  history.policy = { ...policy, revision: crypto.randomUUID(), archived: true, auto: false, profile: undefined };
  return policy.auto && policy.profile === removed ? { history_account: user, history_sync: "archived" } : {};
}

function accounts(profiles: ProfileItem[]) {
  const accounts: Record<string, Account> = {};
  let bytes = 0;
  for (const { username: user } of profiles) {
    if (!histories.has(user)) {
      const months = { usage: 24, daily: 24, bills: 24, recharges: 24, snapshots: 3 };
      histories.set(user, { rows: [...samples], policy: { revision: "1", months, archived: false, auto: false, hours: 6 } });
    }
  }
  for (const [user, history] of histories) {
    const names = profiles.filter(p => p.username === user).map(p => p.name);
    if (!names.length) archiveHistory(user, profiles);
    const { rows, policy } = history;
    if (!names.length && !policy.archived) continue;
    const recent = rows.filter((r) => r.source === "package").at(-1);
    accounts[user] = { user, id: user, profiles: names, policy, recent, count: rows.length, reduced: 0 };
    bytes += rows.length * 160;
  }
  return { storage: "ready", accounts, bytes, warning: "" };
}

function statistics(rows: HistoryRow[], f: Filter, coverage: Stats["coverage"]): Stats {
  const sources: Point[] = [];
  const groups = new Map<string, Point>();
  const readings = new Map<string, HistoryRow>();
  for (const r of rows) {
    if (f.kind === "usage" && r.kind === "daily") {
      sources.push({ date: r.date, key: r.date, source: "official", value: r.value, count: 1 });
    } else if (f.kind === "usage" && r.kind === "snapshots" && r.source) {
      const prev = readings.get(r.source);
      readings.set(r.source, r);
      if (prev?.date === r.date && r.value >= prev.value) {
        sources.push({ date: r.date, key: r.date, source: r.source, value: r.value - prev.value, count: 1, partial: true });
      }
    } else if (f.kind === r.kind) {
      const date = r.kind === "recharges" ? r.date.slice(0, 7) : r.date;
      const key = r.kind === "bills" ? r.key : date;
      const p = groups.get(key) ?? { date, key, source: r.kind, value: 0, count: 0 };
      p.value += r.value;
      p.count++;
      groups.set(key, p);
    }
  }
  if (f.kind === "usage") {
    sources.push(...groups.values());
    groups.clear();
    const priority = !f.source || f.source === "combined" ? ["official", "usage", "package", "gateway"]
      : f.source === "estimates" ? ["package", "gateway"] : [f.source];
    for (const source of priority) {
      for (const p of sources) if (p.source === source && !groups.has(p.date)) groups.set(p.date, p);
    }
  }
  const points = [...groups.values()].sort((a, b) => a.date.localeCompare(b.date));
  return { points, sources, skipped: 0, coverage };
}

function exportCSV(rows: HistoryRow[], redact: boolean) {
  const header = "类型,日期,开始时间,记录时间,编号,IP,字节,缴费(分),时长(秒),费用(分),余额(分),设备数,来源";
  const csv = rows.map((r) => [
    r.kind, r.date, r.start, r.at, redact ? "" : r.number, redact ? "" : r.ip,
    r.kind === "recharges" ? "" : r.value, r.kind === "recharges" ? r.value : "",
    r.seconds ?? 0, r.cost, r.balance, r.devices ?? 0, r.source,
  ].join(","));
  return new Blob(["\uFEFF", [header, ...csv].join("\r\n")], { type: "text/csv;charset=utf-8" });
}

export function historyRoute(method: string, path: string, _query: URLSearchParams,
  body: Record<string, unknown>, profiles: ProfileItem[]) {
  const op = method + " " + path.slice("/account/history/".length);
  if (op === "GET accounts") return accounts(profiles);
  if (op === "GET sync") return jobs;
  if (op === "POST release") return true;
  if (op === "POST import" || body.action === "archive") throw new InvalidInput("演示不支持 ZIP 导入导出，可导出示例 CSV。");
  const user = String(body.account);
  const history = histories.get(user);
  const linked = profiles.some(p => p.username === user);
  if (!history || (!linked && !history.policy.archived)) throw new InvalidInput("请选择演示账号。");
  const f = (body.filter ?? {}) as Filter;
  const { rows, policy } = history;
  if (op === "POST delete" || op === "POST link") {
    if (!policy.archived || body.revision !== policy.revision || f.kind)
      throw new InvalidInput("归档状态已变化，请重新确认。");
    if (op === "POST link" && !linked) throw new InvalidInput("请先添加同账号的演示配置。");
    if (op === "POST delete") history.rows = [];
    // Keep an empty entry so re-adding a profile cannot resurrect discarded rows.
    history.policy = { ...policy, revision: crypto.randomUUID(), archived: false,
      months: op === "POST delete" ? {} : policy.months };
    return true;
  }
  if (policy.archived && !["POST records", "POST statistics", "POST snapshots", "POST export"].includes(op))
    throw new InvalidInput("此演示账号已归档，请先在设置中重新关联。");
  if (op === "POST sync") {
    const selected = (r: HistoryRow) => r.kind !== "snapshots" &&
      (!f.kind || f.kind === r.kind || (f.kind === "usage" && r.kind === "daily"));
    // A refresh only sees existing samples. Only a full pull can restore cleared rows.
    const pulled = samples.filter(selected);
    if (body.full) history.rows = rows.filter(r => !selected(r)).concat(pulled);
    const count = body.full ? pulled.length : ["usage", "bills", "recharges", "daily"].reduce(
      (n, k) => n + pulled.filter(r => r.kind === k).slice(k === "daily" ? 0 : -20).length, 0);
    return jobs[user] = { account: user, id: crypto.randomUUID(), state: "done", kind: f.kind || "usage",
      page: 1, count, full: !!body.full, automatic: false,
      message: "已刷新演示数据", updated: Math.floor(Date.now() / 1000) };
  }
  if (op === "POST clear") {
    history.rows = rows.filter(r => f.kind && r.kind !== f.kind);
    delete jobs[user];
    return true;
  }
  if (op === "POST capture") {
    const reading = snapshot(Date.now(), demoUsage.traffic_bytes, body.source === "gateway" ? "gateway" : "package");
    rows.push(reading);
    return { reading, saved: false };
  }
  if (op === "POST settings" || op === "POST preview") {
    throw new InvalidInput("演示只在当前窗口展示样本。请安装客户端后配置持久保存和自动同步。");
  }

  const first = rows.find(r => r.kind === f.kind);
  const coverage = first && { complete: true, from: first.date, to: today, updated: Math.floor(now / 1000) };
  const range = rows.filter(r => (!f.from || r.date >= f.from) && (!f.to || r.date <= f.to));
  if (op === "POST statistics") return statistics(range, f, coverage);
  const matches = range.filter(r => r.kind === f.kind && (!f.source || f.source === r.source) &&
    (!f.search || (r.ip ?? r.number ?? "").includes(f.search)));
  if (op === "POST export") return exportCSV(matches, body.action === "redacted");
  matches.sort((a, b) => (f.asc ? 1 : -1) * (f.sort === "value" ? a.value - b.value : a.at.localeCompare(b.at)));
  if (op === "POST records") {
    const size = f.size ?? 10;
    const start = ((f.page ?? 1) - 1) * size;
    return { records: matches.slice(start, start + size), total: matches.length, coverage };
  }
  if (op === "POST snapshots") {
    if (body.action === "recent") {
      const [latest, previous] = matches;
      return previous && latest.date.slice(0, 7) === previous.date.slice(0, 7) ? [previous, latest] : matches.slice(0, 1);
    }
    const a = matches.find(r => r.key === body.first);
    const b = matches.find(r => r.key === body.second);
    if (!a || !b || a.date.slice(0, 7) !== b.date.slice(0, 7) || b.value < a.value)
      throw new InvalidInput("请选择同月的两条可比读数。");
    return { increase_bytes: b.value - a.value };
  }
  throw new InvalidInput("此操作仅在安装客户端后可用。");
}
