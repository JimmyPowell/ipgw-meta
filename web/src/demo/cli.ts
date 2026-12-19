import type { AccountSummary, GatewayStatus, OnlineSession, ProfileItem } from "../lib/api";
import { historyRoute } from "./history";
import { cliVersion } from "./releases";
import { cliTransaction } from "./mockServer";
import { envRefs, fileRefs, validRequest, type CliOptions } from "./cliOptions";

export interface DemoCliContext {
  profiles: ProfileItem[];
  interfaces: { name: string; index: number; ip: string }[];
  status(ip: string): GatewayStatus;
  dashboard(username: string): { summary: AccountSummary; sessions: OnlineSession[] };
  connect(username: string, ip: string): void;
  removeSessions(ids: string[]): void;
  saveProfiles(next: ProfileItem[], changed?: string): void;
  occupied(ip: string): boolean;
}
type Portable = Pick<ProfileItem, "name" | "username" | "qr_provider" | "is_default">;
type Credential = ProfileItem["credential"];
const primary = "config.yaml";
// All private files live for one frame lifetime. Reset destroys the frame.
// Portable data deliberately excludes references, network and switch policy.
const configs = new Map<string, ProfileItem[]>();
const files = new Map<string, Portable[]>([["demo.json", [
  { name: "demo-1", username: "20260002", is_default: true, qr_provider: "wechat" },
]]]);
const migrated = new Set<string>();
let running: { profile: string; binding?: string; ip: string; config: string } | undefined;

function reply<C extends string, Data>(command: C, data: Data) {
  return { command, data };
}
type Fault = { code: string; message: string; retryable: boolean; details: object };
export type Question = {
  field: "yes" | "approved" | "replace" | "credentials";
  message: string;
  profile?: string;
};
class Failure {
  constructor(readonly fault: Fault) {}
}
class Confirm {
  constructor(readonly question: Question) {}
}
function fail(message: string, code = "config", details = {}): never {
  throw new Failure({ message, code, retryable: false, details });
}
function ask(field: Question["field"], message: string, profile?: string): never {
  throw new Confirm({ field, message, profile });
}
function requireProfile(p?: ProfileItem) {
  return p ?? fail("找不到演示配置。使用 profile list 查看配置或 profile add 新建。");
}
function namedProfile(p: ProfileItem) {
  return { name: p.name, default: p.is_default, profile: {
    username: p.username, credential: { provider: p.credential.provider },
    network: p.bind_ip ? { bind_ip: p.bind_ip } : {}, switch: p.switch || "refuse", qr_provider: p.qr_provider || undefined,
  } };
}
function withDefault(rows: ProfileItem[], name: string) {
  return rows.map(p => ({ ...p, is_default: p.name === name }));
}
function profile(fields: Portable, credential: Credential, old?: ProfileItem, opts: CliOptions = {}): ProfileItem {
  const provider = credential.provider;
  const sameRef = old && old.credential.provider === provider && old.credential.reference === credential.reference;
  const purpose = sameRef ? old.purpose : ["DEMO_KEY", "IPGW_KEY", "/demo/key"].includes(credential.reference ?? "") ? "key" : "password";
  const bind_ip = opts.clearBind ? "" : opts.networkIP ?? old?.bind_ip ?? "";
  const preserve = sameRef && old.username === fields.username && old.bind_ip === bind_ip && !opts.rotate;
  return {
    name: fields.name, username: fields.username, is_default: fields.is_default, bind_ip, purpose,
    binding: preserve ? old.binding : crypto.randomUUID(), credential, keyring_sync: provider === "keyring",
    switch: opts.policy || old?.switch || "refuse", qr_provider: opts.clearQR ? "" : opts.provider || fields.qr_provider || "",
  };
}
function credential(opts: CliOptions, old?: ProfileItem): Credential {
  const provider = opts.credentialProvider ?? old?.credential.provider ?? "keyring";
  if (opts.rotate && provider !== "keyring") fail("轮换只适用于 keyring。");
  const current = old?.credential.provider === provider ? old.credential : undefined;
  if (provider === "keyring") {
    if (opts.reference && opts.reference !== "demo-ref") fail("演示 keyring 可省略引用。");
    if (current && !opts.rotate && !opts.reference) return current;
    if (opts.json) fail("模拟 keyring 写入需要交互式终端。");
    if (!opts.approved) ask("approved", "是否用预设资料模拟写入钥匙串？不会调用系统钥匙串。");
    return { provider, reference: "demo-" + opts.profile };
  }
  if (provider === "prompt") {
    if (opts.reference) fail("prompt 无需引用。");
    return { provider };
  }
  if (!opts.reference && current) return current;
  if (!opts.reference || !(provider === "file" ? fileRefs : envRefs).includes(opts.reference))
    fail("请提供匹配的演示引用。env 可选 IPGW_PASSWORD、IPGW_KEY，file 可选 /demo/campus、/demo/key。");
  return { provider, reference: opts.reference };
}
function bindings(opts: CliOptions) {
  const result = new Map<string, Credential>();
  for (const entry of opts.credentials ?? []) {
    const [name, spec] = entry.split("=");
    const [provider, reference] = spec.split(":");
    if (provider === "env" || provider === "file" || provider === "prompt" || provider === "keyring")
      result.set(name, { provider, reference: provider === "keyring" ? "demo-" + name : reference });
  }
  return result;
}

function importProfiles(profiles: ProfileItem[], opts: CliOptions, save: DemoCliContext["saveProfiles"]) {
  const source = files.get(opts.file ?? "") ?? fail("没有这个虚拟文件。请先执行 profile export，或试用内置 demo.json。");
  const refs = bindings(opts);
  for (const [name, ref] of refs) {
    if (ref.provider === "keyring" || !source.some(row => row.name === name)) fail("映射必须匹配文件内配置，导入只接受 env、file 或 prompt。");
  }
  const additions: ProfileItem[] = [];
  const items = source.map(row => {
    const exists = profiles.some(p => p.name === row.name);
    const ref = refs.get(row.name);
    const action = exists ? (opts.skip ? "skip" : "conflict") : ref ? "add" : "needs_credential";
    const is_default = !exists && !profiles.length && row.is_default;
    if (!exists && ref) additions.push(profile({ ...row, is_default }, ref));
    return { name: row.name, action, provider: exists ? undefined : ref?.provider, default: is_default };
  });
  const ready = items.every(i => i.action === "add" || i.action === "skip");
  const report = { items, ready, applied: false, added: 0, skipped: items.filter(i => i.action === "skip").length };
  if (opts.yes) {
    if (!ready) fail("导入未提交。请使用 --skip-existing 跳过重名项，并为新增项指定 --credential。", "config", { import: report });
    if (additions.length) {
      if (!profiles.length && !additions.some(p => p.is_default)) additions[0].is_default = true;
      save([...profiles, ...additions]);
    }
    report.applied = true;
    report.added = additions.length;
  }
  return report;
}
function migrate(config: string, profiles: ProfileItem[], opts: CliOptions, save: DemoCliContext["saveProfiles"]) {
  const name = "demo-9";
  const result = { applied_profiles: [name] };
  if (migrated.has(config)) return { applied: false, already_applied: true, result };
  const existing = profiles.find(p => p.name === name);
  const plan = {
    source_count: 1, profiles: [{ name, source: "meta_yaml", credential_status: "pending_importable",
      username_configured: true, default: existing?.is_default ?? !profiles.length }],
    conflicts: existing ? [{ profile: name, reason: "already_exists" }] : [], warnings: [],
  };
  const refs = bindings(opts);
  const ref = refs.get(name);
  const invalid = refs.size !== (ref ? 1 : 0);
  if (invalid || (opts.json && (existing || !opts.yes || !ref || !["env", "file"].includes(ref.provider))))
    fail("请解决 demo-9 名称冲突并为迁移指定 --yes 和 env 或 file 映射。", "config", { migration: plan });
  if (existing && !opts.replace) ask("replace", "迁移预览 · 已有 demo-9，是否用旧版演示配置替换？");
  if (!ref) ask("credentials", "迁移预览 · demo-9 · 20260002\n请选择预设托管方式", name);
  if (!opts.yes) ask("yes", "迁移预览 · demo-9 · 20260002 · " + ref.provider + "\n确认迁移到虚拟配置？");
  const next = profile({ name, username: "20260002", is_default: plan.profiles[0].default }, ref);
  save([...profiles.filter(p => p.name !== name), next], existing?.name);
  migrated.add(config);
  return { applied: true, already_applied: false, result };
}

const money = (minor_units: number) => ({ currency: "CNY", minor_units });
const utc = (local: string) => new Date(local.replace(" ", "T") + "+08:00").toISOString();

// Use the same synthetic records as the charts. Never take a route or filter from a message.
function history(profiles: ProfileItem[], account: string, kind: string, page: number) {
  const path = "/account/history/";
  const query = new URLSearchParams();
  historyRoute("GET", path + "accounts", query, {}, profiles);
  const result = historyRoute("POST", path + "records", query, { account, filter: { kind, page } }, profiles);
  if (!result || typeof result !== "object" || !("records" in result) || !Array.isArray(result.records)) throw new Error();
  return result.records;
}
function authorize(opts: CliOptions, p: ProfileItem) {
  const method = opts.method ?? "password";
  if (method === "qr" || method === "sms") {
    const qr = method === "qr";
    if (opts.json) fail("JSON 模式不能执行交互式登录。", "interaction_required", { interaction: {
      challenge_kind: qr ? "qr_approval" : "sms_otp", origin_method: qr ? "terminal_qr" : "sms",
      capability_status: ["observed_anonymous", "synthetic_covered", "live_unverified"],
      session_binding: "cas_session", resume_mode: "retry_in_tty", tty_required: true, help_id: qr ? "AUTH-QR-001" : "AUTH-SMS-001",
    } });
    const channel = (opts.provider || p.qr_provider) === "wechat" ? "微信" : "智慧东大";
    const label = qr ? "模拟扫码 · " + channel + (opts.image ? " · 模拟临时图片" : "") : "模拟短信验证";
    if (!opts.approved) ask("approved", label + "\n仅用预设资料完成演示，无需扫码或输入个人资料。继续？", p.name);
  } else if (p.credential.provider === "prompt") {
    if (opts.json) fail("此配置使用 prompt，请在交互式终端中运行。");
    if (!opts.approved) ask("approved", "使用预设资料模拟交互式登录？", p.name);
  } else if (p.purpose !== method) {
    fail("预设资料与登录方式不匹配。请检查托管方式和用途。", "authentication");
  }
}
function execute(ctx: DemoCliContext, command: string, opts: CliOptions) {
  const config = opts.config ?? primary;
  const profiles = config === primary ? ctx.profiles : configs.get(config) ?? [];
  const save: DemoCliContext["saveProfiles"] = (next, changed) => {
    if (config === primary) ctx.saveProfiles(next, changed);
    else configs.set(config, next);
  };
  const p = profiles.find(item => opts.profile ? item.name === opts.profile : item.is_default);
  const { interfaces } = ctx;
  const binding = opts.bindIP || p?.bind_ip || "";
  const ip = binding || interfaces[0].ip;
  function status(ip: string) {
    const s = ctx.status(ip);
    return { ...s, username: s.username ?? null, online_ip: s.online_ip ?? null, summary: s.summary ?? null };
  }
  function disconnect(address: string) {
    const before = status(address);
    if (!before.username) return "already_offline";
    const ids = ctx.dashboard(before.username).sessions.filter(s => s.ip === address).map(s => s.id);
    ctx.removeSessions(ids);
    return "logged_out";
  }
  if (opts.profile && !p && command !== "profile add" && command !== "doctor") requireProfile(p);
  if (command === "login" && opts.json && (opts.method === "qr" || opts.method === "sms")) authorize(opts, requireProfile(p));
  if (["account", "account usage", "account bills", "account recharges", "session list", "session kick"].includes(command)) {
    if (opts.method === "key") fail("自助服务不能使用网关 Key。", "invalid_argument");
    authorize(opts, requireProfile(p));
  }
  switch (command) {
    case "status": return reply(command, status(ip));
    case "account": return reply(command, ctx.dashboard(requireProfile(p).username).summary);
    case "account usage": case "account bills": case "account recharges": {
      const page = opts.page ?? 1;
      const rows = history(config === primary ? profiles : [...ctx.profiles, ...profiles], requireProfile(p).username, command.slice(8), page);
      if (command === "account usage") return reply(command, { page, records: rows.map(r => ({
        started_at: utc(r.start!), ended_at: utc(r.at), ip: r.ip!,
        traffic_bytes: r.value, duration_seconds: r.seconds!,
      })) });
      if (command === "account bills") return reply(command, { page, records: rows.map(r => ({
        id: r.number!, date: r.date, cost: money(r.cost!), traffic_bytes: r.value, duration_seconds: r.seconds!,
      })) });
      return reply(command, { page, records: rows.map(r => ({
        id: r.number!, amount: money(r.value), paid_at: utc(r.at),
      })) });
    }
    case "network list": return reply(command, { interfaces });
    case "network scan": {
      if (opts.scope === "bound" && !opts.bindIP) fail("请显式指定网卡。", "invalid_argument");
      const results = interfaces.filter(i => opts.scope !== "bound" || opts.bindIP === i.ip)
        .map(i => ({ interface: i, status: status(i.ip) }));
      return reply(command, { results });
    }
    case "profile list": return reply(command, { profiles: profiles.map(namedProfile) });
    case "profile show": return reply(command, namedProfile(requireProfile(p)));
    case "profile default": {
      const row = requireProfile(p);
      save(withDefault(profiles, row.name));
      return reply(command, namedProfile({ ...row, is_default: true }));
    }
    case "profile add": case "profile edit": {
      if (!opts.profile) fail("请选择演示名称。");
      if (command === "profile add" && p) fail("此名称已存在，请换一个演示名称。");
      if (command === "profile edit") requireProfile(p);
      const username = opts.username ?? p?.username ?? fail("请指定演示学号。");
      const next = profile({ name: opts.profile, username, is_default: !!(opts.setDefault || p?.is_default || !profiles.length),
        qr_provider: p?.qr_provider }, credential(opts, p), p, opts);
      const rows = p ? profiles.map(row => row === p ? next : row) : [...profiles, next];
      save(next.is_default ? withDefault(rows, next.name) : rows, p && p.binding !== next.binding ? p.name : undefined);
      return reply(command, namedProfile(next));
    }
    case "profile remove": {
      const row = requireProfile(p);
      const next = profiles.filter(item => item !== row);
      save(row.is_default && next.length ? withDefault(next, next[0].name) : next, row.name);
      return reply(command, { removed: row.name });
    }
    case "profile export": {
      if (!opts.file || !!opts.profile === !!opts.all || !profiles.length) fail("请选择导出的演示配置。");
      const source = opts.all ? profiles : [requireProfile(p)];
      if (files.has(opts.file)) fail("同名虚拟文件已存在。请改用 backup.json 或 export.json。");
      files.set(opts.file, source.map(({ name, username, qr_provider, is_default }) => ({ name, username, qr_provider, is_default })));
      return reply(command, { exported: source.length });
    }
    case "profile import": return reply(command, importProfiles(profiles, opts, save));
    case "profile migrate": return reply(command, migrate(config, profiles, opts, save));
    case "doctor": {
      const probed = opts.probe === true;
      const checks = [
        { id: "version", status: "pass", summary: "IPGW-Meta " + cliVersion },
        { id: "profiles", status: opts.profile && !p ? "fail" : profiles.length ? "pass" : "warn",
          summary: opts.profile && !p ? "Profile not found" : "Profiles: " + profiles.length },
        { id: "interfaces", status: "pass", summary: "Network interfaces: " + interfaces.length },
        { id: "binding", status: "pass", summary: binding || "Default route" },
      ];
      for (const row of profiles) {
        const provider = row.credential.provider;
        checks.push({ id: "credential", status: provider === "prompt" ? "warn" : "pass",
          summary: row.name + " · " + provider + (provider === "file" ? " · private (demo)" : "") });
      }
      if (probed) checks.push({ id: "gateway", status: "pass", summary: "Network: " + status(ip).network });
      const report = { version: cliVersion, os: "linux", arch: "amd64", config_path: "/demo/" + config, probed, checks };
      if (checks.some(c => c.status === "fail")) fail("诊断发现配置错误。", "config", { doctor: report });
      return reply(command, report);
    }
    case "keepalive systemd": case "keepalive run": case "login": {
      const row = requireProfile(p);
      const interval = opts.interval ?? 60;
      if (command !== "login") {
        if (!["env", "file"].includes(row.credential.provider) || !["password", "key"].includes(opts.method ?? ""))
          fail("保活仅限 env 或 file 配置。请试用 --profile lab-nas --bind-ip 10.10.8.105 -m password。");
        if (command === "keepalive systemd") {
          const parts = ["/demo/ipgw-meta", "keepalive", "run", "--profile", row.name, "--config", "/demo/" + config,
            "--method", opts.method, "--interval", String(interval), ...(opts.bindIP ? ["--bind-ip", opts.bindIP] : [])];
          const unit = ["[Unit]", "Description=IPGW-Meta foreground keepalive", "", "[Service]", "Type=simple",
            "ExecStart=" + parts.map(v => JSON.stringify(v)).join(" "), "Restart=no", "SuccessExitStatus=130", "",
            "[Install]", "WantedBy=default.target", ""].join("\n");
          return reply(command, { unit });
        }
        if (opts.phase && (!running || running.profile !== row.name || running.binding !== row.binding ||
            running.config !== config || running.ip !== ip)) fail("原配置或目标出口已改变，保活已停止。");
        if (ctx.occupied(binding)) fail("该出口已由自动重连占用。可改用 --bind-ip 10.10.8.105。", "config", { lock_reason: "busy" });
        if (!opts.phase) running = { profile: row.name, binding: row.binding, config, ip };
      }
      const before = status(ip);
      const allowSwitch = command === "login" && (opts.switch || row.switch === "logout-current");
      if (before.session === "online" && before.username !== row.username && !allowSwitch)
        fail("此出口已登录其他账号。可先注销，或使用 login --switch。", "session_conflict");
      if (command === "keepalive run" && opts.phase === "disconnect") {
        disconnect(ip);
        return reply(command, { outcome: "offline", status: status(ip), interval_seconds: interval, ip, profile: row.name });
      }
      let outcome = "already_online";
      if (before.session !== "online" || before.username !== row.username) {
        authorize(opts, row);
        if (before.session === "online") disconnect(ip);
        ctx.connect(row.username, ip);
        outcome = "logged_in";
      }
      const after = status(ip);
      if (after.session !== "online" || after.username !== row.username) fail("无法复核演示连接。", "network");
      return command === "login" ? reply(command, { outcome, status: after })
        : reply(command, { outcome, status: after, interval_seconds: interval, ip, profile: row.name });
    }
    case "logout": return reply(command, { outcome: disconnect(ip), status: status(ip) });
    case "logout all": {
      if (!opts.all || opts.bindIP || opts.json && !opts.yes) fail("请确认全部注销。", "invalid_argument");
      if (!opts.yes) ask("yes", "确认注销本机所有演示网卡？");
      const items = interfaces.map(i => ({ interface: i, outcome: disconnect(i.ip), status: status(i.ip) }));
      return reply(command, { items, succeeded: items.length, failed: 0 });
    }
    case "session list": return reply(command, { sessions: ctx.dashboard(requireProfile(p).username).sessions });
    case "session kick": {
      const row = requireProfile(p);
      if (!!opts.all === !!opts.ids || opts.all && opts.json && !opts.yes) fail("请指定设备编号或确认批量操作。", "invalid_argument");
      if (opts.all && !opts.yes) ask("yes", "确认下线 " + row.username + " 的所有设备（含手机）？", row.name);
      const online = ctx.dashboard(row.username).sessions.map(s => s.id);
      const ids = opts.all ? online : opts.ids!;
      const selected = ids.filter(id => online.includes(id));
      const error = { code: "invalid_argument", message: "此设备不在该账号在线列表中。", retryable: false, details: {} };
      const items = ids.map(session_id => online.includes(session_id) ?
        { session_id, outcome: "kicked" } : { session_id, outcome: "failed", error });
      if (selected.length) ctx.removeSessions(selected);
      return reply(command, { items, succeeded: selected.length, failed: ids.length - selected.length });
    }
    default: throw new Error();
  }
}
type Success = ReturnType<typeof execute>;
export type CliReply = Success | { command: Success["command"]; data: object; fault: Fault }
  | { command: Success["command"]; data: object; question: Question };

export function runDemoCommand(msg: Record<string, unknown>, _selected?: string): CliReply {
  if (!validRequest(msg)) throw new Error();
  // Only whitelisted commands can reach a reply, including confirmation and
  // failure cases. Answers re-read the latest shared state before committing.
  const { command } = msg;
  try {
    const result = cliTransaction(ctx => execute(ctx, command, msg));
    if ((result.command === "profile default" || result.command === "profile add" || result.command === "profile edit")
        && (!msg.config || msg.config === primary) && result.data.default)
      window.dispatchEvent(new CustomEvent("ipgw-demo:select", { detail: result.data.name }));
    return result;
  } catch (e) {
    if (e instanceof Failure) return { command, data: {}, fault: e.fault };
    if (e instanceof Confirm) return { command, data: {}, question: e.question };
    throw e;
  }
}
