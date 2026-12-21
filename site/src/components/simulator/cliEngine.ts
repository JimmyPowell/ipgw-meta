import stringWidth from "string-width";
import type { Money } from "../../../../web/src/lib/api";
import type { CliReply as Reply } from "../../../../web/src/demo/cli";
import { randomStyle, styles, usage, type LogoStyle, type Parsed, type Style } from "./cliParser";
export { randomStyle, parseCommand, previewInput, shortcuts, TAB_COMPLETIONS, type Parsed } from "./cliParser";
export type { Reply };

import { cliVersion as VERSION } from "../../releases";
import banners from "./cliBanner.generated.json";
export { VERSION };
// Index by release so a version bump fails typecheck until the ANSI data is refreshed
// with go run ./site/scripts/refresh-cli-banner.go from the repository root.
const logos = banners[VERSION];
const color = (code: string, value: string) => "\x1b[" + code + "m" + value + "\x1b[0m";
const green = (s: string) => color("32", s);
const dim = (s: string) => color("90", s);
const red = (s: string) => color("31", s);
export const prompt = green("❯") + " ";

function pad(value: string, width: number) {
  return value + " ".repeat(Math.max(0, width - stringWidth(value)));
}
function renderKV(rows: string[][]) {
  const width = Math.max(...rows.map(([key]) => stringWidth(key) + 1));
  return rows.map(([key, value]) => dim(pad(key + ":", width)) + "  " + value).join("\n");
}
function table(headers: string[], rows: string[][]) {
  if (!rows.length) return headers[0] === "SID" ? "No online sessions found." : "No records found.";
  const widths = headers.map((h, i) => Math.max(stringWidth(h), ...rows.map(row => stringWidth(row[i]))));
  const line = (row: string[]) => row.map((s, i) => i === row.length - 1 ? s : pad(s, widths[i])).join("  ");
  return [dim(line(headers)), ...rows.map(line)].join("\n");
}

// Resolve the style once, but choose its generated CLI layout at display time.
// A banner is one logical entry even when its artwork spans multiple rows.
type Banner = (typeof logos)[Style];
export type DisplayLine = string | Banner;
export function logoRows(banner: Banner, cols: number) {
  return banner.layouts.reduce((best, next) => cols >= next.minCols ? next : best).rows;
}
function renderLogo(style: LogoStyle): DisplayLine[] {
  return style === "all" ? styles.flatMap(key => [logos[key].heading, logos[key], ""]) : [logos[style], ""];
}

function bytes(n: number) {
  for (const [unit, size] of [["GB", 1e9], ["MB", 1e6], ["KB", 1e3]] as const) {
    if (n >= size) return (n / size).toFixed(2) + " " + unit + " (" + n + " B)";
  }
  return n + " B";
}
function money(m?: Money | null) {
  return m ? (m.minor_units / 100).toFixed(2) + " " + m.currency : "-";
}
function human(reply: Exclude<Reply, { question: unknown } | { fault: unknown }>) {
  switch (reply.command) {
    case "login": case "logout": case "status": {
      const status = reply.command === "status" ? reply.data : reply.data.status;
      const rows = reply.command === "status" ? [] : [[reply.command === "login" ? "Login" : "Logout",
        (reply.command === "login" ? green : dim)(reply.data.outcome)]];
      rows.push(["Network", status.network], ["Session", (status.session === "online" ? green : dim)(status.session)]);
      if (status.username) rows.push(["Username", status.username]);
      if (status.online_ip) rows.push(["Online IP", status.online_ip]);
      return renderKV(rows);
    }
    case "logout all":
      return table(["INTERFACE", "IP", "OUTCOME"], reply.data.items.map(r => [r.interface.name, r.interface.ip, r.outcome]));
    case "network list":
      return table(["INDEX", "INTERFACE", "IP"], reply.data.interfaces.map(i => [String(i.index), i.name, i.ip]));
    case "network scan":
      return table(["INTERFACE", "IP", "NETWORK", "SESSION", "USERNAME"], reply.data.results.map(r =>
        [r.interface.name, r.interface.ip, r.status?.network ?? "-", r.status?.session ?? "-", r.status?.username ?? "-"]));
    case "profile list":
      return table(["DEFAULT", "NAME", "USERNAME", "PROVIDER", "BIND IP", "SWITCH"], reply.data.profiles.map(p =>
        [p.default ? green("*") : "", p.name, p.profile.username, p.profile.credential.provider, p.profile.network.bind_ip || "-", p.profile.switch]));
    case "profile show": case "profile default": case "profile add": case "profile edit": {
      const p = reply.data.profile;
      const action = reply.command === "profile add" ? "Saved profile " + reply.data.name + "\n" :
        reply.command === "profile edit" ? "Updated profile " + reply.data.name + "\n" : "";
      return action + renderKV([[reply.command === "profile default" ? "Default Profile" : "Profile", reply.data.name],
        ["Default", reply.data.default ? green("yes") : "no"], ["Username", p.username], ["Provider", p.credential.provider],
        ["Bind IP", p.network.bind_ip || "-"], ["Switch", p.switch], ["QR Provider", p.qr_provider || "-"]]);
    }
    case "profile remove": return "Removed profile " + reply.data.removed;
    case "profile export": return "Exported " + reply.data.exported + " profile(s) · 仅保存到演示窗口内存。";
    case "profile import": {
      const { applied, ready, added, skipped, items } = reply.data;
      return (applied ? green("Applied") : "Preview") + " · ready=" + ready + " · added=" + added + " · skipped=" + skipped + "\n" +
        table(["NAME", "ACTION", "PROVIDER", "DEFAULT"], items.map(i => [i.name, i.action, i.provider ?? "-", i.default ? "*" : ""])) +
        (applied ? "" : ready ? "\n加 --yes 提交。" : "\n为新增项指定 --credential NAME=prompt，重名项可用 --skip-existing。");
    }
    case "profile migrate":
      return reply.data.applied ? "Migrated " + reply.data.result.applied_profiles.join(", ") : "Migration was already applied.";
    case "doctor":
      return "离线演示 · " + reply.data.config_path + "\n" +
        table(["CHECK", "STATUS", "SUMMARY"], reply.data.checks.map(r => [r.id, r.status === "pass" ? green(r.status) : r.status, r.summary]));
    case "keepalive systemd": return reply.data.unit;
    case "keepalive run": {
      const { outcome, ip, interval_seconds } = reply.data;
      const text = outcome === "offline" ? "模拟断线，等待下轮检查。" :
        outcome === "already_online" ? "目标账号在线。" : "已重新登录并验证目标账号。";
      return dim(ip + " · " + interval_seconds + "s · ") + text;
    }
    case "account usage":
      return "Usage · Page " + reply.data.page + "\n" + table(["STARTED (UTC)", "ENDED", "IP", "TRAFFIC", "SECONDS"],
        reply.data.records.map(r => [r.started_at.slice(0, 19).replace("T", " "), r.ended_at.slice(11, 19), r.ip, bytes(r.traffic_bytes), String(r.duration_seconds)]));
    case "account bills":
      return "Bills · Page " + reply.data.page + "\n" + table(["ID", "DATE", "COST", "TRAFFIC", "SECONDS"],
        reply.data.records.map(r => [r.id, r.date, money(r.cost), bytes(r.traffic_bytes), String(r.duration_seconds)]));
    case "account recharges":
      return "Recharges · Page " + reply.data.page + "\n" + table(["ID", "AMOUNT", "PAID AT (UTC)"],
        reply.data.records.map(r => [r.id, money(r.amount), r.paid_at.slice(0, 19).replace("T", " ")]));
    case "session list":
      return table(["SID", "IP", "STARTED (UTC)", "LOCATION"], reply.data.sessions.map(s =>
        [s.id, s.ip, new Date(s.started_at).toISOString().replace(/\.\d{3}Z$/, "Z"), s.location]));
    case "session kick":
      return table(["SID", "OUTCOME"], reply.data.items.map(i => [i.session_id, (i.outcome === "kicked" ? green : red)(i.outcome)]));
    case "account": {
      const { identity, package: pkg, online_session_count } = reply.data;
      const s = pkg.used_duration_seconds;
      const two = (n: number) => String(n).padStart(2, "0");
      return renderKV([["Username", identity.username], ["Name", identity.name],
        ["Used Traffic", bytes(pkg.used_traffic_bytes)], ["Used Duration", [Math.floor(s / 3600), two(Math.floor(s / 60) % 60), two(s % 60)].join(":")],
        ["Package Cost", money(pkg.package_cost)], ["Balance", money(pkg.balance)],
        ["Status", pkg.overdue ? red("overdue") : green("normal")], ["Online Sessions", String(online_session_count)]]);
    }
  }
}

const help = {
  "连接": "status  ·  login [-m password|key|qr|sms]  ·  logout [-a --yes]",
  "设备": "session list  ·  session kick <ID>... | -a --yes",
  "账单": "account [summary|usage|bills|recharges] [--page N]",
  "网络": "network list|scan  ·  doctor [--probe]  ·  keepalive run|systemd",
  "配置": "profile list|show|add|edit|default|remove|migrate|export|import",
  "维护": "--version  ·  update [--check]  ·  logo [--style pixel|shade|ascii|all]",
  "分发器": "ipgw help mode  ·  ipgw mode [show]  ·  ipgw mode set <meta|legacy>（仅演示帮助）",
  "全局": "--profile NAME  ·  --bind-ip IPv4  ·  --config demo.yaml",
  "输出": "--json  ·  --output human|json  ·  clear",
  "帮助": "help <命令>  ·  Tab 补全  ·  ↑ ↓ 历史记录  ·  Ctrl+C 停止",
};
const update = { current_version: VERSION, latest_version: VERSION, platform: "linux/amd64", update_available: false };
export function renderCommand(parsed: Parsed, reply?: Reply, error?: string): string | DisplayLine[] {
  const { command, json } = parsed;
  const topic = command === "unknown" ? parsed.topic ?? "cli" : command;
  const name = topic === "account" ? "account.summary" : topic.replace(" ", ".");
  let data: unknown;
  let output = "";
  let fault = reply && "fault" in reply ? reply.fault : undefined;
  if (reply && reply.command === command && !("fault" in reply) && !("question" in reply)) {
    data = reply.data;
    output = human(reply);
    if (reply.command === "session kick" && reply.data.failed) {
      const first = reply.data.items.find(item => item.error)?.error;
      if (first) fault = { ...first, details: { kick: reply.data } };
    }
    if (reply.command === "profile export") output += " " + parsed.request?.file;
  } else if (command === "logo" && parsed.style) {
    data = { available_styles: styles, style: parsed.style };
    if (!json) return renderLogo(parsed.style);
  } else if (command === "version") {
    data = { version: VERSION };
    output = "IPGW-Meta " + VERSION;
  } else if (command === "mode.help") {
    data = { command: "mode" };
    output = "Usage:\n  ipgw mode [show] [--json]\n  ipgw mode set <meta|legacy> [--json]\n\n" +
      "查看或持久化切换 ipgw 分发器默认启动的目标模式（meta 或 legacy）。\n" +
      "模式优先级: --mode > IPGW_MODE > launcher.yaml > 安装默认值。";
  } else if (command === "help") {
    data = { mode: "meta", topic: parsed.topic };
    output = parsed.topic ? "ipgw-meta " + usage[parsed.topic] :
      "离线演示，仅使用预设资料。虚拟文件在刷新或重置时清空。\n" + renderKV(Object.entries(help));
  } else if (command === "update") {
    data = update;
    output = "离线版本预览，不下载或安装。\n" +
      renderKV([["Status", green("up_to_date")], ["Current", VERSION], ["Latest", VERSION], ["Platform", update.platform]]);
  } else if (command === "clear") {
    return "";
  } else {
    fault ??= { code: parsed.code ?? (command === "unknown" ? "invalid_argument" : "internal"),
      message: parsed.error ?? error ?? "演示窗口尚未就绪。", retryable: false, details: {} };
  }
  if (json) return JSON.stringify({ schema_version: 1, command: name, ok: !fault, ...(fault ? { error: fault } : { data }) }, null, 2);
  if (fault) return (output ? output + "\n" : "") + red(fault.message);
  const banner = command === "doctor" || command === "update" || (command === "help" && !parsed.topic);
  return banner ? [...renderLogo(randomStyle()), output] : output;
}
