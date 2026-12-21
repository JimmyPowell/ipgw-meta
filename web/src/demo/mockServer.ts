/// <reference types="vite/client" />
import type {
  AccountSummary, ActivityEntry, GatewayStatus, KeepAliveRuleStatus,
  KeepAliveSnapshot, LogEntry, LogLevel, OnlineSession, Preferences, ProfileItem, QRProvider,
} from "../lib/api";
import { uiVersion as version, bundledCoreVersion as core_version, storeKey } from "./releases";
import { ruleNeedsGrant } from "../lib/keepalive";
import { projectWebsite } from "../lib/website";
import { archiveHistory, demoUsage, historyRoute } from "./history";
import type { DemoCliContext } from "./cli";
import { InvalidInput } from "./errors";

const isDesktop = () => location.pathname === "/tray" ||
  new URLSearchParams(location.search).get("view") === "tray" || !matchMedia("(max-width: 639px)").matches;
const interfaces = [
  { name: "以太网", index: 1, ip: "10.10.24.108" },
  { name: "WLAN", index: 2, ip: "10.10.32.56" },
  { name: "WLAN 2", index: 3, ip: "10.10.8.105" },
];
const presetRules = interfaces.slice(0, 2).map(i => ({
  id: "rule-" + i.index, name: i.name, enabled: true, profile: i.index === 1 ? "campus" : "lab-nas", bind_ip: i.ip,
}));
export const protectedRuleIds: ReadonlySet<string> = new Set(presetRules.map(preset => preset.id));
const locations = ["本机有线", "本机无线", "本机备用网卡"];
const now = () => new Date().toISOString();
const balance = { currency: "CNY", minor_units: 12000 };
const summary = { ...demoUsage, balance };
const logDir = "/demo/logs";
type Fields = Record<string, unknown>;
type Target = { username: string; ip: string };
type EventName = "status" | "keepalive" | "qr_prompt" | "qr_status" |
  "preferences" | "autostart" | "dashboard_data" | "activity" | "log";
type DemoEvent = [EventName, unknown];

function fields(value: unknown): Fields {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new InvalidInput("无效的模拟请求");
  return value as Fields;
}
function demoUser(value: unknown) {
  if (value !== "20260001" && value !== "20260002") throw new InvalidInput("请使用演示学号 20260001 或 20260002");
  return value;
}
function demoIP(value: unknown) {
  if (!value) return "";
  const iface = interfaces.find(i => i.ip === value);
  if (!iface) throw new InvalidInput("请选择演示网卡 IP");
  return iface.ip;
}
function label(value: unknown) {
  if (typeof value !== "string" || !/^(?:campus|lab-nas|demo|演示)(?:-?\d{1,3})?$/.test(value))
    throw new InvalidInput("请使用演示名称，例如 demo-1 或 campus-2");
  return value;
}
function qrProvider(value: unknown): QRProvider { return value === "wechat" ? "wechat" : "neu"; }
function level(value: unknown): LogLevel {
  return value === "warn" || value === "error" || value === "debug" ? value : "info";
}
function preferences(b: Fields): Preferences {
  return { silent_start: b.silent_start === true, close_to_tray: b.close_to_tray !== false,
    default_qr_provider: qrProvider(b.default_qr_provider), auto_check_update: b.auto_check_update !== false,
    confirm_before_logout: b.confirm_before_logout !== false, window_mode: "full",
    mini_always_on_top: b.mini_always_on_top === true,
    log_level: level(b.log_level) };
}
function profile(b: Fields): ProfileItem {
  const provider = b.provider === "file" || b.provider === "env" || b.provider === "prompt" ? b.provider : "keyring";
  const name = label(b.name);
  const reference = provider === "prompt" ? undefined : "demo-" + name;
  const purpose = b.purpose === "key" || b.purpose === "password" ? b.purpose : "unknown";
  return { name, username: demoUser(b.username), is_default: false,
    binding: crypto.randomUUID(), purpose, keyring_sync: provider === "keyring",
    bind_ip: demoIP(b.bind_ip), qr_provider: b.qr_provider ? qrProvider(b.qr_provider) : "",
    switch: b.switch === "logout-current" ? "logout-current" : "refuse",
    credential: { provider, reference } };
}
function rule(b: Fields): KeepAliveRuleStatus {
  const bind_ip = demoIP(b.bind_ip);
  const enabled = b.enabled === true;
  const name = interfaces.find(i => i.ip === bind_ip)?.name || "默认网卡";
  const original = interfaces.find(i => i.name === b.name)?.name;
  return { rule: { id: b.id ? String(b.id) : crypto.randomUUID(), enabled,
    name: !b.name || b.name === "默认网卡" || b.name === "网卡 " + bind_ip ? name : original || label(b.name),
    profile: b.profile ? label(b.profile) : "", bind_ip, auto_switch: b.auto_switch === true,
    interval_seconds: Math.max(1, Number(b.interval_seconds) || 60),
    max_backoff_seconds: Math.max(1, Number(b.max_backoff_seconds) || 300) },
    state: enabled ? "online" : "stopped", last_check_at: now(), consecutive_failures: 0 };
}
interface State {
  scope: string;
  revision: number;
  status: GatewayStatus;
  profiles: ProfileItem[];
  selectedProfile?: string;
  sessions: (OnlineSession & { username: string })[];
  rules: KeepAliveRuleStatus[];
  prefs: Preferences;
  autostart: boolean;
  recording: boolean;
  logs: LogEntry[];
  activities: ActivityEntry[];
  qr?: { target: Target; due: number; dashboard: boolean; provider: QRProvider };
}
function online({ username, ip }: Target): GatewayStatus {
  return { network: "reachable", session: "online", username, online_ip: ip, summary, observed_at: now() };
}
function offline(): GatewayStatus { return { network: "reachable", session: "offline", observed_at: now() }; }
function qrPrompt(qr: NonNullable<State["qr"]>) {
  return { provider: qr.provider, payload: "IPGW-META-DEMO",
    expires_at: new Date(qr.due + 57800).toISOString(), poll_interval_ms: 500 };
}
function initial(): State {
  const username = "20260001";
  const rules = presetRules.map(rule);
  const campus = profile({ name: "campus", username, provider: "keyring", purpose: "password" });
  campus.is_default = true;
  const state: State = { scope: crypto.randomUUID(), revision: 1, status: online({ username, ip: interfaces[0].ip }),
    profiles: [campus, profile({ name: "lab-nas", username: "20260002", provider: "file",
      purpose: "password", bind_ip: interfaces[1].ip })],
    // The phone belongs to the account, but "本机全部注销" must leave it online.
    sessions: [interfaces[0].ip, interfaces[1].ip, "10.10.8.106"].map((ip, n) => ({
      id: String([9001, 9002, 9004][n]), username: n === 1 ? "20260002" : username, ip,
      started_at: new Date(Date.now() - (83 + n * 14) * 60000).toISOString(),
      location: n === 2 ? "手机" : locations[n] })),
    rules, prefs: preferences({}), autostart: false, recording: false,
    activities: [
      { id: 1, timestamp: new Date(Date.now() - 4980000).toISOString(), action: "校园网登录", outcome: "logged_in", message: "登录成功" },
      { id: 2, timestamp: new Date(Date.now() - 360000).toISOString(), action: "网卡扫描", outcome: "succeeded", message: "扫描完成" },
      { id: 3, timestamp: now(), action: "自动重连", outcome: "online", message: "以太网在线" },
    ],
    logs: ["演示窗口已就绪", "已核对演示账号在线状态", "已检查两条自动重连规则"].map(
      (message, i) => ({ id: i + 1, timestamp: now(), level: "info", source: ["desktop", "core", "reconnect"][i], message })) };
  observeRules(state, []);
  return state;
}
function keepAlive(s: State): KeepAliveSnapshot {
  const enabled = s.rules.filter(r => r.rule.enabled);
  const count = enabled.filter(r => r.state === "online").length;
  const paused = enabled.filter(r => r.state.startsWith("paused_"));
  return { rules: s.rules, enabled_count: enabled.length, online_count: count, alert_count: paused.length,
    state: !enabled.length ? "stopped" : paused[0]?.state ?? (count === enabled.length ? "online" : "reconnecting"),
    config: { ...(s.rules.at(0)?.rule ?? { interval_seconds: 60, max_backoff_seconds: 300, auto_switch: false }),
      enabled: enabled.length > 0 } };
}
function dashboard(s: State, username: string) {
  const sessions = s.sessions.filter(d => d.username === username).map(({ username: _owner, ...d }) => d);
  const account: AccountSummary = { identity: { username, name: "演示用户" },
    package: { used_traffic_bytes: summary.traffic_bytes, used_duration_seconds: summary.duration_seconds,
      package_cost: { currency: "CNY", minor_units: 2000 }, balance, overdue: false },
    online_session_count: sessions.length, observed_at: now() };
  return { summary: account, sessions };
}
function logSnapshot(s: State) {
  return { recording: s.recording, level: s.prefs.log_level, log_dir: logDir, log_file: logDir + "/demo.log",
    file_size_bytes: 0, entries: s.logs };
}
function sourceFor(s: State, name?: string) {
  return s.profiles.find(p => name ? p.name === name : p.is_default);
}
function selectedUser(s: State) {
  return sourceFor(s, s.selectedProfile)?.username || s.status.username || "20260001";
}
function statusAt(s: State, ip = interfaces[0].ip) {
  const device = s.sessions.find(d => d.ip === ip);
  return device ? online(device) : offline();
}

function observeRules(s: State, events: DemoEvent[]) {
  const occupied = new Map<string, string>();
  for (const item of s.rules) {
    const ip = item.rule.bind_ip || interfaces[0].ip;
    const device = s.sessions.find(d => d.ip === ip);
    const source = sourceFor(s, item.rule.profile);
    item.username = device?.username;
    item.online_ip = device?.ip;
    item.last_check_at = now();
    delete item.lock_reason;
    delete item.conflict_rule_id;
    delete item.last_message;
    delete item.last_error_code;
    if (!item.rule.enabled) {
      item.state = "stopped";
      continue;
    }
    if (source?.purpose !== "password" || source.credential.provider === "prompt" || item.pause_reason) {
      item.pause_reason = "reauthorize";
      item.state = "paused_auth_error";
      item.last_message = "请重新授权";
    } else if (occupied.has(ip)) {
      item.state = "paused_conflict";
      item.lock_reason = "duplicate_rule";
      item.conflict_rule_id = occupied.get(ip);
    } else {
      occupied.set(ip, item.rule.id);
      item.state = !device ? "reconnecting" : device.username === source.username ? "online" : "paused_conflict";
      if (item.state === "paused_conflict") {
        item.last_error_code = "session_conflict";
        item.last_message = "当前出口已登录其他演示账号";
      }
    }
  }
  const snap = keepAlive(s);
  events.push(["keepalive", snap]);
  return snap;
}

function audit(s: State, events: DemoEvent[], action: string) {
  const timestamp = now();
  const entry: LogEntry = { id: (s.logs.at(-1)?.id ?? 0) + 1, timestamp, level: "info", source: "webui", message: action };
  s.logs = [...s.logs.slice(-499), entry];
  events.push(["log", entry]);
  const activity = { id: (s.activities.at(-1)?.id ?? 0) + 1, timestamp, action, outcome: "succeeded", message: "已完成" };
  s.activities = [...s.activities.slice(-49), activity];
  events.push(["activity", activity]);
}

function updateGateway(s: State, events: DemoEvent[]) {
  s.status = statusAt(s, sourceFor(s, s.selectedProfile)?.bind_ip || interfaces[0].ip);
  events.push(["status", s.status], ["dashboard_data", dashboard(s, selectedUser(s))]);
  observeRules(s, events);
}

function connect(s: State, target: Target, events: DemoEvent[]) {
  const i = interfaces.findIndex(iface => iface.ip === target.ip);
  if (i < 0) throw new InvalidInput("请选择演示网卡");
  s.sessions = s.sessions.filter(d => d.ip !== target.ip);
  s.sessions.push({ id: String(9001 + i), ...target, started_at: now(), location: locations[i] });
  updateGateway(s, events);
}

function mutations(s: State, events: DemoEvent[]) {
  const priorDefault = sourceFor(s)?.name;
  const setDefault = (name: string) => {
    if (s.profiles.length && !sourceFor(s, name)) throw new InvalidInput("请选择接替的演示账号");
    s.profiles.forEach(p => { p.is_default = p.name === name; });
  };
  const profilesChanged = (changed?: string) => {
    if (!sourceFor(s, s.selectedProfile)) delete s.selectedProfile;
    let reconnect_paused = false;
    for (const item of s.rules) {
      const previous = item.rule.profile || priorDefault;
      if (previous !== sourceFor(s, item.rule.profile)?.name || (changed && previous === changed)) {
        item.pause_reason = "reauthorize";
        reconnect_paused ||= item.rule.enabled;
      }
    }
    updateGateway(s, events);
    audit(s, events, "已更新演示配置");
    return { reconnect_paused };
  };
  const removeSessions = (ids: string[]) => {
    const count = s.sessions.length;
    s.sessions = s.sessions.filter(d => !ids.includes(d.id));
    updateGateway(s, events);
    return count - s.sessions.length;
  };
  return { setDefault, profilesChanged, removeSessions };
}

export let cliTransaction: <T>(action: (ctx: DemoCliContext) => T) => T;

function route(s: State, method: string, path: string, query: URLSearchParams, b: Fields, events: DemoEvent[]): unknown {
  if (path.startsWith("/account/history/")) return historyRoute(method, path, query, b, s.profiles);
  const requested = b.profile || query.get("profile");
  const selected = sourceFor(s, requested ? label(requested) : undefined);
  const username = selected?.username || selectedUser(s);
  const target = (): Target => ({
    username: b.expected_username ? demoUser(b.expected_username) : username,
    ip: demoIP(b.bind_ip || selected?.bind_ip) || interfaces[0].ip,
  });
  const { setDefault, profilesChanged, removeSessions } = mutations(s, events);
  switch (method + " " + path) {
    case "GET /auth/status": return {
      auth_required: false, authenticated: true, secure_credential_transport: true, desktop_mode: isDesktop(),
      keyring_sync: isDesktop(), version, core_version,
    };
    case "GET /status": return requested ? statusAt(s, selected?.bind_ip || interfaces[0].ip) : s.status;
    case "POST /login":
    case "POST /dashboard/qr/start": {
      if (requested && !selected) throw new InvalidInput("请选择预设的演示账号");
      const t = target();
      if (b.method !== "qr" && path === "/login") {
        if (!selected || selected.credential.provider === "prompt" || selected.purpose !== (b.method || "password"))
          throw new InvalidInput("请使用预设的托管演示账号登录");
        const before = statusAt(s, t.ip);
        if (before.username === t.username) return { outcome: "already_online", status: before };
        if (before.session === "online" && selected.switch !== "logout-current" && !b.switch)
          throw new InvalidInput("演示出口已登录其他账号，请先注销");
        connect(s, t, events);
        audit(s, events, "演示账号已登录");
        return { outcome: "logged_in", status: statusAt(s, t.ip) };
      }
      const provider = qrProvider(b.qr_provider);
      s.qr = { target: t, due: Date.now() + 2200, dashboard: path !== "/login", provider };
      const prompt = qrPrompt(s.qr);
      const status = { state: "waiting_scan", provider, expires_at: prompt.expires_at, message: "演示将在两秒后自动完成，无需扫码" };
      events.push(["qr_prompt", prompt], ["qr_status", status]);
      return status;
    }
    case "DELETE /login/qr":
      delete s.qr;
      events.push(["qr_status", { state: "canceled" }]);
      return { state: "canceled" };
    case "POST /logout": {
      const ip = target().ip;
      const count = removeSessions(s.sessions.filter(d => d.ip === ip).map(d => d.id));
      audit(s, events, "已检查并注销所选演示出口");
      return { outcome: count ? "logged_out" : "already_offline", status: statusAt(s, ip) };
    }
    case "POST /logout/all": {
      const results = interfaces.map(i => ({
        interface_name: i.name, bind_ip: i.ip,
        outcome: s.sessions.some(d => d.ip === i.ip) ? "logged_out" : "already_offline",
      }));
      removeSessions(s.sessions.filter(d => interfaces.some(i => i.ip === d.ip)).map(d => d.id));
      audit(s, events, "已注销本机全部演示出口");
      return { results, total: results.length, succeeded: results.length, failed: 0, status: s.status };
    }
    case "GET /profiles": return { profiles: s.profiles, default_profile: sourceFor(s)?.name || "" };
    case "POST /profiles": {
      const p = profile(b);
      const index = s.profiles.findIndex(old => old.name === p.name);
      const old = s.profiles[index];
      if (old && b.create_only) throw new InvalidInput("已存在同名演示账号");
      if (old && old.binding !== b.binding) throw new InvalidInput("请重新选择演示账号");
      const changed = old && (old.username !== p.username || old.credential.provider !== p.credential.provider ||
        old.bind_ip !== p.bind_ip || old.purpose !== p.purpose);
      if (old) {
        p.is_default = old.is_default;
        if (!changed) p.binding = old.binding;
        s.profiles[index] = p;
      } else s.profiles.push(p);
      if (b.set_default || s.profiles.length === 1) setDefault(p.name);
      return { name: p.name, ...profilesChanged(changed ? p.name : undefined) };
    }
    case "POST /profiles/purpose": {
      const p = sourceFor(s, label(b.name));
      if (!p || p.binding !== b.binding) throw new InvalidInput("请重新选择演示账号");
      p.purpose = b.purpose === "password" || b.purpose === "key" ? b.purpose : "unknown";
      p.binding = crypto.randomUUID();
      return { name: p.name, ...profilesChanged(p.name) };
    }
    case "GET /sessions": case "POST /sessions": return { sessions: dashboard(s, username).sessions };
    case "POST /sessions/kick": {
      if (b.all && !b.confirm) throw new InvalidInput("请确认全部下线");
      const devices = dashboard(s, username).sessions;
      const ids = devices.filter(d => b.all || (Array.isArray(b.ids) && b.ids.includes(d.id))).map(d => d.id);
      audit(s, events, "已处理演示设备下线请求");
      return { succeeded: removeSessions(ids), failed: Array.isArray(b.ids) ? b.ids.length - ids.length : 0 };
    }
    case "GET /account/summary": case "POST /account/summary": return dashboard(s, username).summary;
    case "GET /preferences": return s.prefs;
    case "PUT /preferences":
      s.prefs = preferences(b);
      events.push(["preferences", s.prefs]);
      return s.prefs;
    case "GET /keepalive": return keepAlive(s);
    case "POST /keepalive/toggle-all":
      for (const item of s.rules) item.rule.enabled = b.enabled === true;
      audit(s, events, b.enabled ? "已开启自动重连" : "已关闭自动重连");
      return observeRules(s, events);
    case "POST /keepalive/rules": {
      const item = rule(b);
      const index = s.rules.findIndex(r => r.rule.id === item.rule.id);
      if (b.id && index < 0) throw new InvalidInput("请重新选择演示规则");
      if (b.authorize === true) {
        if (!selected || selected.binding !== b.binding || selected.purpose !== "password" ||
            selected.credential.provider === "prompt") throw new InvalidInput("请使用预设演示账号授权");
      } else {
        if (index < 0) throw new InvalidInput("请授权后再添加演示规则");
        // Another preview may have changed the rule while this editor was open.
        if (ruleNeedsGrant(s.rules[index].rule, item.rule)) throw new InvalidInput("规则已变化，请重新编辑并授权");
        item.pause_reason = s.rules[index].pause_reason;
      }
      if (index < 0) s.rules.push(item);
      else s.rules[index] = item;
      audit(s, events, "已更新自动重连规则");
      return observeRules(s, events);
    }
    case "POST /keepalive/trigger":
      for (const item of s.rules) {
        if (!item.rule.enabled || item.pause_reason || item.lock_reason || (b.rule_id && item.rule.id !== b.rule_id)) continue;
        const ip = item.rule.bind_ip || interfaces[0].ip;
        const p = sourceFor(s, item.rule.profile);
        const current = statusAt(s, ip);
        if (p && (current.session === "offline" || (current.username !== p.username && item.rule.auto_switch)))
          connect(s, { username: p.username, ip }, events);
      }
      audit(s, events, "已检查演示出口");
      return observeRules(s, events);
    case "GET /activities": return { activities: s.activities };
    case "PUT /desktop/autostart":
      s.autostart = b.enabled === true;
      events.push(["autostart", { available: true, enabled: s.autostart }]);
      return { available: true, enabled: s.autostart };
    case "GET /desktop/autostart": return { available: isDesktop(), enabled: s.autostart };
    case "GET /desktop/tray-mode": return { available: false };
    case "POST /desktop/open-dashboard":
      window.parent.postMessage({ type: "ipgw-demo:open-dashboard" }, location.origin);
      return { handled: true };
    case "POST /desktop/window":
      if (b.action === "tray_expand") {
        window.parent.postMessage({ type: "ipgw-demo:open-dashboard" }, location.origin);
      }
      return { ok: true };
    case "POST /desktop/open-path": case "POST /desktop/open-help":
      throw new InvalidInput("演示不会打开本机目录或访问校园网");
    case "GET /network/interfaces": return { interfaces };
    case "POST /network/scan":
      return { results: interfaces.filter(i => b.scope !== "bound" || i.ip === (b.bind_ip || interfaces[0].ip))
        .map(i => ({ interface: i, status: statusAt(s, i.ip) })) };
    case "GET /update/check": {
      const channel = (v: string) => ({ current_version: v, latest_version: v, update_available: false, platform: "windows/amd64" });
      return { ui: channel(version), core: channel(core_version) };
    }
    case "GET /update/changelog": return {
      current_version: version, last_seen_version: version, should_show_whats_new: false,
      releases: [
        { tag_name: "ui-v0.2.2-beta", body: "「IPGW-Meta 官网」和「复制网址」改用新域名，旧版客户端和旧书签会自动跳转到新站。" },
        { tag_name: "ui-v0.2.1-beta", body: "新增官网入口，统一手机版本标识，修复小窗口日期选择器遮挡和日志达到 500 条后停止跟随的问题。" },
        { tag_name: "ui-v0.2.0-beta", body: "新增全年流量热力图、结算趋势和月度缴费统计，可按账号管理账单历史。" },
        { tag_name: "ui-v0.1.16-beta", body: "移动端支持左右滑动切换同组页面。" },
      ],
    };
    case "POST /update/changelog/seen": return { last_seen_version: version };
    case "GET /update/status": return { state: "idle", progress_percent: 0 };
    case "GET /system/info":
      return { runtime_mode: isDesktop() ? "desktop" : "local_web", version, core_version, os: "windows", arch: "amd64",
        listen_addr: "demo", config_dir: "/demo", config_file: "/demo/config.yaml", state_file: "/demo/state.json",
        log_dir: logDir, data_directory_state: "ready", data_writable: true, auth_required: false,
        secure_credential_transport: true, can_open_paths: false, can_self_update: false,
        self_update_disabled_reason: "在线演示不安装更新" };
    case "GET /system/web-config": return {
      config_path: "/demo/ipgw-web.yaml", writable: false,
      config: { trust_proxy: false, trusted_proxies: [], allowed_origins: [], clickjacking_protection: true },
      locks: { trust_proxy: true, trusted_proxies: true, allowed_origins: true, clickjacking_protection: true },
    };
    case "GET /system/backup": return { schema_version: 1, exported_at: now(), app_version: version,
      default_profile: sourceFor(s)?.name, profiles: s.profiles, preferences: s.prefs,
      keepalive_rules: s.rules.map(r => r.rule) };
    case "GET /system/diagnostics": return { text: "IPGW-Meta Demo " + version + "\nSDK " + core_version };
    case "GET /logs": return logSnapshot(s);
    case "POST /logs/recording": s.recording = b.enabled === true; return logSnapshot(s);
    case "PUT /logs/level": s.prefs.log_level = level(b.level); return logSnapshot(s);
    case "DELETE /logs": s.logs = []; return logSnapshot(s);
  }
  const dynamic = path.match(/^\/(profiles|keepalive\/rules)\/([^/]+)(\/default)?$/);
  if (dynamic) {
    const name = decodeURIComponent(dynamic[2]);
    if (method === "DELETE" && dynamic[1] === "keepalive/rules" && !dynamic[3]) {
      if (protectedRuleIds.has(name)) throw new InvalidInput("演示中的预置规则不能删除");
      s.rules = s.rules.filter(r => r.rule.id !== name);
      return observeRules(s, events);
    }
    if (dynamic[1] === "profiles" && s.profiles.some(p => p.name === name)) {
      if (method === "POST" && dynamic[3]) {
        setDefault(name);
        return { default_profile: name, ...profilesChanged() };
      }
      if (method === "DELETE" && !dynamic[3]) {
        const user = s.profiles.find(p => p.name === name)!.username;
        s.profiles = s.profiles.filter(p => p.name !== name);
        if (!sourceFor(s)) setDefault(query.get("successor") || s.profiles[0]?.name || "");
        return { deleted: name, ...profilesChanged(), ...archiveHistory(user, s.profiles, name) };
      }
    }
  }
  throw new InvalidInput("此操作不在演示范围内");
}

export function installMockBackend() {
  const streams = new Set<MockEventSource>();
  const channel = new BroadcastChannel("ipgw-demo-sync");
  let timer: number;
  let suspended = false;
  let pausedScan: { due: number; remaining: number } | undefined;

  function read(): State {
    const stored = sessionStorage.getItem(storeKey);
    if (stored) return JSON.parse(stored);
    const seed = initial();
    sessionStorage.setItem(storeKey, JSON.stringify(seed));
    return seed;
  }
  // Sibling frames share sessionStorage. Read immediately before each synchronous
  // transaction so interleaved fetches never commit an older in-memory copy.
  let state = read();
  function parentState() {
    const online = state.status.session === "online";
    window.parent.postMessage({ type: "ipgw-demo:state", snapshot: { online } }, location.origin);
  }
  function apply(next: State, events: DemoEvent[], settings: boolean) {
    state = next;
    for (const [name, data] of events) {
      for (const stream of streams) stream.emit(name, data);
    }
    if (settings) notifySettings();
    parentState();
    scheduleScan(next);
  }
  function scheduleScan(next: State) {
    window.clearTimeout(timer);
    if (!next.qr) return;
    const due = next.qr.due;
    const remaining = Math.max(0, due - Date.now());
    if (!suspended) timer = window.setTimeout(finishQR, remaining);
    else if (!pausedScan) pausedScan = { due, remaining };
  }
  window.addEventListener("message", event => {
    if (event.origin !== location.origin || event.source !== window.parent) return;
    const message = event.data;
    if (message?.type !== "ipgw-demo:pause" || typeof message.paused !== "boolean" || message.paused === suspended) return;
    suspended = message.paused;
    const next = read();
    // Only the first frame to resume moves the shared deadline.
    if (!suspended && pausedScan && next.qr?.due === pausedScan.due) {
      next.qr.due = Date.now() + pausedScan.remaining;
      commit(next, []);
    } else scheduleScan(next);
    if (!suspended) pausedScan = undefined;
  });
  function notifySettings() {
    window.dispatchEvent(new CustomEvent("ipgw-demo:settings", { detail: {
      profiles: state.profiles, selected: state.selectedProfile || state.profiles.find(p => p.is_default)?.name || "",
      preferences: state.prefs, logs: logSnapshot(state), autostart: { available: isDesktop(), enabled: state.autostart },
    } }));
  }
  function commit(next: State, events: DemoEvent[], settings = false) {
    next.revision++;
    sessionStorage.setItem(storeKey, JSON.stringify(next));
    channel.postMessage({ scope: next.scope, events, settings });
    apply(next, events, settings);
  }
  // The CLI operates on the same sample data as the rendered clients. Commit once,
  // only after a synchronous command has validated all of its changes.
  cliTransaction = action => {
    const next = read();
    const events: DemoEvent[] = [];
    const { removeSessions, profilesChanged } = mutations(next, events);
    let settings = false;
    const result = action({
      profiles: next.profiles, interfaces,
      status: ip => statusAt(next, demoIP(ip) || interfaces[0].ip),
      dashboard: username => dashboard(next, demoUser(username)),
      occupied: ip => next.rules.some(({ rule }) =>
        rule.enabled && (!rule.bind_ip || !ip || rule.bind_ip === ip)),
      connect(username, ip) {
        connect(next, { username: demoUser(username), ip: demoIP(ip) || interfaces[0].ip }, events);
        audit(next, events, "命令行已连接演示网卡");
      },
      removeSessions(ids) {
        removeSessions(ids);
        audit(next, events, "命令行已断开演示连接");
      },
      saveProfiles(profiles, changed) {
        const previous = next.profiles;
        for (const p of profiles) {
          label(p.name);
          demoUser(p.username);
          demoIP(p.bind_ip);
        }
        next.profiles = profiles;
        profilesChanged(changed);
        for (const { username } of previous) {
          if (!profiles.some(p => p.username === username)) archiveHistory(username, profiles);
        }
        settings = true;
      },
    });
    if (events.length || settings) commit(next, events, settings);
    return result;
  };
  function finishQR() {
    const next = read();
    const qr = next.qr;
    if (!qr || suspended) return;
    if (qr.due > Date.now()) return scheduleScan(next);
    delete next.qr;
    const events: DemoEvent[] = [["qr_status", { state: "succeeded", provider: qr.provider }]];
    if (qr.dashboard) events.push(["dashboard_data", dashboard(next, qr.target.username)]);
    else connect(next, qr.target, events);
    audit(next, events, qr.dashboard ? "模拟扫码查询完成" : "模拟扫码登录完成");
    commit(next, events);
  }
  channel.onmessage = ({ data }) => {
    if (data?.scope !== state.scope) return;
    // A local read/write can overtake an in-flight broadcast. Replay its events,
    // deriving current state from storage so an old status cannot undo a logout.
    const next = read();
    const events: DemoEvent[] = data.events;
    for (const event of events) {
      if (event[0] === "status") event[1] = next.status;
      if (event[0] === "keepalive") event[1] = keepAlive(next);
      if (event[0] === "preferences") event[1] = next.prefs;
      if (event[0] === "autostart") event[1] = { available: isDesktop(), enabled: next.autostart };
      if (event[0] === "dashboard_data") {
        const owner = (event[1] as ReturnType<typeof dashboard>).summary.identity.username;
        event[1] = dashboard(next, owner);
      }
    }
    apply(next, events, data.settings);
  };
  window.addEventListener("ipgw-demo:select", event => {
    const next = read();
    const name = (event as CustomEvent<string>).detail;
    if (!next.profiles.some(p => p.name === name)) return;
    next.selectedProfile = name;
    const events: DemoEvent[] = [];
    updateGateway(next, events);
    audit(next, events, "选择目标配置");
    commit(next, events, true);
  });

  class MockEventSource extends EventTarget {
    readyState: number = EventSource.OPEN;
    constructor() {
      super();
      streams.add(this);
      queueMicrotask(() => {
        if (!streams.has(this)) return;
        this.dispatchEvent(new Event("open"));
        const latest = read();
        this.emit("status", latest.status);
        this.emit("keepalive", keepAlive(latest));
        if (latest.qr) {
          this.emit("qr_prompt", qrPrompt(latest.qr));
          this.emit("qr_status", { state: "waiting_scan", provider: latest.qr.provider });
        }
        this.emit("dashboard_data", dashboard(latest, selectedUser(latest)));
        notifySettings();
      });
    }
    emit(name: EventName, data: unknown) {
      this.dispatchEvent(new MessageEvent(name, { data: JSON.stringify({ data }) }));
    }
    close() {
      streams.delete(this);
      this.readyState = EventSource.CLOSED;
    }
  }
  window.EventSource = new Proxy(window.EventSource, {
    construct(_native, args) {
      const url = new URL(args[0], location.href);
      if (url.origin === location.origin && url.pathname === "/api/v1/events") return new MockEventSource();
      throw new InvalidInput("演示不连接外部服务");
    },
  });
  window.fetch = async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, location.href);
    try {
      if (url.origin !== location.origin || !url.pathname.startsWith("/api/v1/"))
        throw new InvalidInput("演示不连接外部服务");
      const path = url.pathname.slice("/api/v1".length);
      if (path === "/system/restore" || path === "/account/history/import" || init?.body instanceof Blob)
        throw new InvalidInput("演示不读取本机文件");
      if (path.startsWith("/login/sms") || path === "/auth/session")
        throw new InvalidInput("演示不接收个人资料，请使用预设账号或模拟扫码");
      const request = new Request(input, init);
      const body = await request.text();
      const data = body ? fields(JSON.parse(body)) : {};
      if (data.password || data.secret || data.token || data.phone || data.code || data.captcha_code)
        throw new InvalidInput("演示不接收个人资料，请使用预设账号或模拟扫码");
      const next = read();
      const events: DemoEvent[] = [];
      const result = route(next, request.method, path, url.searchParams, data, events);
      const settings = request.method !== "GET" && /^\/(profiles|preferences|logs|desktop\/autostart)(\/|$)/.test(path);
      // Read-only requests (including POST history filters) must not cause a render loop.
      if (settings || events.length) commit(next, events, settings);
      if (result instanceof Blob) return new Response(result);
      return Response.json({ ok: true, data: result });
    } catch (error) {
      const message = error instanceof InvalidInput ? error.message : "无法读取演示请求";
      return Response.json({ ok: false, error: { code: "demo_request_error", message } }, { status: 400 });
    }
  };
  // Block file selection before the real client can read File.text() or build an upload.
  function blockImport(event: Event) {
    const input = event.target;
    if (!(input instanceof HTMLInputElement) || input.type !== "file") return;
    event.preventDefault();
    event.stopImmediatePropagation();
    input.value = "";
    window.dispatchEvent(new CustomEvent("ipgw-demo:notice", { detail: "演示不读取本机文件，请在客户端中导入。" }));
  }
  for (const type of ["click", "input", "change"]) window.addEventListener(type, blockImport, true);
  // Logs are downloaded by an anchor rather than fetch. Keep the entire path local.
  function download(event: MouseEvent) {
    const link = event.target instanceof Element && event.target.closest("a");
    if (!link) return;
    const url = new URL(link.href, location.href);
    if (url.protocol === "blob:" || url.hostname === "github.com") return;
    event.preventDefault();
    event.stopImmediatePropagation();
    if (url.href === projectWebsite) {
      window.dispatchEvent(new CustomEvent("ipgw-demo:notice", { detail: "已在官网" }));
    } else if (url.pathname === "/api/v1/logs/download") {
      const logs = read().logs.map(l => [l.timestamp, l.level, l.source, l.message].join(" "));
      const a = document.createElement("a");
      a.href = URL.createObjectURL(new Blob([logs.join("\n")], { type: "text/plain" }));
      a.download = "ipgw-meta-demo.log";
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 30000);
    } else {
      window.dispatchEvent(new CustomEvent("ipgw-demo:notice", { detail: "演示不会打开校园网服务。" }));
    }
  }
  window.addEventListener("click", download, true);
  window.addEventListener("auxclick", download, true);
  // Older tabs may have deleted a preset. Keep edits and give active replacements priority.
  const previousCount = state.rules.length;
  for (const [index, preset] of presetRules.entries()) {
    if (state.rules.some(item => item.rule.id === preset.id)) continue;
    const inUse = state.rules.some(({ rule }) => rule.enabled && (rule.bind_ip || interfaces[0].ip) === preset.bind_ip);
    state.rules.splice(index, 0, rule({ ...preset, enabled: !inUse }));
  }
  if (state.rules.length !== previousCount) {
    const events: DemoEvent[] = [];
    observeRules(state, events);
    commit(state, events);
  } else {
    apply(state, [], false);
  }
}
