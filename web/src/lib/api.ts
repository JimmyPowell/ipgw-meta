export interface Money {
  currency: string;
  minor_units: number;
}

export interface OnlineSummary {
  traffic_bytes: number;
  duration_seconds: number;
  balance?: Money | null;
}

export interface GatewayStatus {
  network: "reachable" | "unreachable";
  local_network?: "available" | "none";
  session: "online" | "offline" | "unknown";
  username?: string;
  online_ip?: string;
  observed_at: string;
  summary?: OnlineSummary | null;
}

export interface LogoutAllItem {
  interface_name: string;
  bind_ip?: string;
  outcome?: string;
  error?: {
    code: string;
    message: string;
    retryable?: boolean;
  };
}

export interface LogoutAllResult {
  total: number;
  succeeded: number;
  failed: number;
  results: LogoutAllItem[];
  status?: GatewayStatus;
}

export interface AuthStatus {
  auth_required: boolean;
  authenticated: boolean;
  secure_credential_transport: boolean;
  desktop_mode?: boolean;
  keyring_sync?: boolean;
  version: string;
  dev_version?: string;
  history_intro?: boolean;
  core_version?: string;
  source_build?: boolean;
  build_revision?: string;
}

export type LogLevel = "debug" | "info" | "warn" | "error";

export type TrayMode = "auto" | "main_window" | "popover";
export type TrayModeStatus =
  | { available: false }
  | { available: true; mode: TrayMode; effective: Exclude<TrayMode, "auto"> };

export interface Preferences {
  silent_start: boolean;
  close_to_tray: boolean;
  default_qr_provider: QRProvider;
  log_level?: LogLevel;
  auto_check_update?: boolean;
  dev_history_preview?: boolean;
  confirm_before_logout?: boolean;
  window_mode?: "full" | "mini";
  mini_always_on_top?: boolean;
}

export interface SelfUpdateStatus {
  state: "idle" | "downloading" | "verifying" | "applying" | "restarting" | "done" | "error";
  target_version?: string;
  progress_percent: number;
  message?: string;
  error?: string;
}

export interface ReleaseNoteItem {
  tag_name: string;
  name?: string;
  published_at?: string;
  body?: string;
  html_url?: string;
  prerelease?: boolean;
}

export interface ChangelogResponse {
  mode?: "upgrade" | "existing" | "fresh";
  claim?: string;
  claimed_elsewhere?: boolean;
  deferred?: boolean;
  billing_intro?: boolean;
  current_version: string;
  last_seen_version?: string;
  should_show_whats_new: boolean;
  releases: ReleaseNoteItem[];
  error?: string;
}

export interface SystemInfo {
  runtime_mode: "desktop" | "docker" | "local_web";
  version: string;
  core_version: string;
  os: string;
  arch: string;
  listen_addr: string;
  config_dir: string;
  config_file: string;
  state_file: string;
  log_dir: string;
  data_directory_state?: "ready" | "invalid" | "uninitialized" | "unavailable";
  data_writable: boolean;
  auth_required: boolean;
  secure_credential_transport: boolean;
  can_open_paths: boolean;
  can_self_update?: boolean;
  update_method?: "in_place" | "deb" | "rpm" | "docker" | "manual" | "unsupported";
  self_update_disabled_reason?: string;
  install_dir?: string;
}

export interface LogEntry {
  id: number;
  timestamp: string;
  level: LogLevel;
  source: string;
  message: string;
}

export interface LogSnapshot {
  recording: boolean;
  level: LogLevel;
  log_dir: string;
  log_file: string;
  file_size_bytes: number;
  entries: LogEntry[];
}

export interface ConfigBackup {
  schema_version: number;
  exported_at: string;
  app_version: string;
  default_profile?: string;
  profiles: ProfileItem[];
  preferences: Preferences;
  keepalive_rules?: KeepAliveRule[];
}

export type CredentialPurpose = "password" | "key" | "unknown";

export interface ProfileChange {
  cleanup_warning?: boolean;
  history_sync?: "paused" | "archived";
  history_account?: string;
  reconnect_paused?: boolean;
}

export interface ProfileItem {
  purpose?: CredentialPurpose;
  binding?: string;
  keyring_sync?: boolean;
  purpose_unavailable?: boolean;
  name: string;
  username: string;
  credential: {
    provider: "keyring" | "env" | "file" | "prompt";
    reference?: string;
  };
  bind_ip?: string;
  switch?: "refuse" | "logout-current" | "";
  qr_provider?: QRProvider | "";
  is_default: boolean;
}

export interface AuthRecovery {
  state: "missing" | "corrupt" | "unavailable";
  revision?: string;
}

export interface ProfilesResponse {
  auth_recovery?: AuthRecovery;
  default_profile: string;
  profiles: ProfileItem[];
}

export interface OnlineSession {
  id: string;
  ip: string;
  started_at: string;
  location: string;
}

export interface AccountSummary {
  identity: {
    username: string;
    name: string;
  };
  package: {
    used_traffic_bytes: number;
    used_duration_seconds: number;
    package_cost?: Money | null;
    balance?: Money | null;
    overdue: boolean;
  };
  online_session_count: number;
  observed_at: string;
}

export interface KeepAliveConfig {
  enabled: boolean;
  profile?: string;
  bind_ip?: string;
  interval_seconds: number;
  max_backoff_seconds: number;
  auto_switch: boolean;
}

export interface KeepAliveRule {
  id: string;
  name?: string;
  enabled: boolean;
  profile?: string;
  bind_ip?: string;
  interval_seconds: number;
  max_backoff_seconds: number;
  auto_switch: boolean;
}

export type KeepAliveState =
  | "stopped"
  | "online"
  | "reconnecting"
  | "paused_conflict"
  | "paused_auth_error"
  | "paused_interaction"
  | "error";

export interface KeepAliveRuleStatus {
  pause_reason?: string;
  wake_retry?: boolean;
  rule: KeepAliveRule;
  state: KeepAliveState;
  username?: string;
  online_ip?: string;
  last_check_at?: string;
  next_check_at?: string;
  last_error_code?: string;
  last_help_id?: string;
  lock_reason?: "busy" | "unavailable" | "duplicate_rule";
  conflict_rule_id?: string;
  last_message?: string;
  consecutive_failures: number;
}

export interface KeepAliveSnapshot {
  enabled_count: number;
  online_count: number;
  alert_count: number;
  state: KeepAliveState;
  last_message?: string;
  rules: KeepAliveRuleStatus[];
  config: KeepAliveConfig;
}

export type QRProvider = "neu" | "wechat";

export interface QRPromptPayload {
  provider?: QRProvider;
  payload: string;
  expires_at: string;
  poll_interval_ms: number;
}

export interface QRLoginStatus {
  state: "idle" | "starting" | "waiting_scan" | "succeeded" | "failed" | "canceled";
  provider?: QRProvider;
  outcome?: string;
  expires_at?: string;
  error_code?: string;
  message?: string;
}

export interface ActivityEntry {
  id: number;
  timestamp: string;
  action: string;
  outcome: string;
  error_code?: string;
  message?: string;
}

export interface SMSCaptchaPayload {
  image_data_url: string;
}

export interface SMSLoginStatus {
  state:
    | "idle"
    | "starting"
    | "waiting_captcha"
    | "sending_sms"
    | "waiting_code"
    | "verifying"
    | "succeeded"
    | "failed"
    | "canceled";
  outcome?: string;
  error_code?: string;
  message?: string;
}

export interface NetworkInterface {
  name: string;
  index: number;
  ip: string;
}

export interface NetworkScanItem {
  interface: NetworkInterface;
  status?: GatewayStatus;
  error?: {
    code: string;
    message: string;
    retryable?: boolean;
  };
}

export interface UpdateChannelResult {
  current_version: string;
  latest_version?: string;
  update_available: boolean;
  platform: string;
  release_url?: string;
  error?: string;
}

export interface DualUpdateCheckResult {
  ui: UpdateChannelResult;
  core: UpdateChannelResult;
}

interface ApiEnvelope<T> {
  ok: boolean;
  data?: T;
  error?: {
    code: string;
    message: string;
    retryable?: boolean;
    succeeded?: number;
  };
}

export interface WebServerConfig {
  listen?: string;
  trust_proxy: boolean;
  trusted_proxies: string[];
  allowed_origins: string[];
  clickjacking_protection: boolean;
}

export interface WebConfigLocks {
  trust_proxy: boolean;
  trusted_proxies: boolean;
  allowed_origins: boolean;
  clickjacking_protection: boolean;
}

export interface WebConfigResponse {
  config_path: string;
  writable: boolean;
  config: WebServerConfig;
  locks: WebConfigLocks;
}

export class ApiError extends Error {
  code: string;
  status: number;
  retryable: boolean;
  succeeded: number;

  constructor(code: string, message: string, status: number, retryable = false, succeeded = 0) {
    super(message);
    this.code = code;
    this.status = status;
    this.retryable = retryable;
    this.succeeded = succeeded;
  }
}

const newHistoryWindow = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(18)), (b) => b.toString(16).padStart(2, "0")).join("");
export let historyWindow = newHistoryWindow();
export function renewHistoryWindow() {
  historyWindow = newHistoryWindow();
}

function send(path: string, init: RequestInit | undefined, session: string) {
  return fetch(path, {
    credentials: "same-origin",
    ...init,
    headers: {
      "Content-Type": "application/json",
      "X-History-Window": session,
      ...(init?.headers ?? {}),
    },
  });
}

function requireCurrentSession(session: string) {
  if (session !== historyWindow) throw new ApiError("session_changed", "管理会话已变化，请重试", 0);
}

async function readEnvelope<T>(res: Response, session: string): Promise<T> {
  const body = (await res.json().catch(() => null)) as ApiEnvelope<T> | null;
  // A late response from an expired window must never end the new session.
  requireCurrentSession(session);
  if (res.status === 401 && body?.error?.code === "unauthorized") {
    renewHistoryWindow();
    window.dispatchEvent(new Event("ipgw-session-ended"));
  }
  if (!res.ok || !body?.ok) {
    throw new ApiError(
      body?.error?.code ?? "http_error",
      body?.error?.message ?? `HTTP ${res.status}`,
      res.status,
      Boolean(body?.error?.retryable),
      body?.error?.succeeded,
    );
  }
  return body.data as T;
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const session = historyWindow;
  return readEnvelope<T>(await send(path, init, session), session);
}

export async function requestBlob(path: string, init: RequestInit): Promise<Blob> {
  const session = historyWindow;
  const response = await send(path, init, session);
  if (!response.ok) return readEnvelope<never>(response, session);
  const blob = await response.blob();
  requireCurrentSession(session);
  return blob;
}

async function changeSession(init: RequestInit) {
  const result = await request<{ authenticated: boolean }>("/api/v1/auth/session", init);
  renewHistoryWindow();
  return result;
}

// Public per-page correlation tag. Independent of the management and history sessions.
export const statusWindow = crypto.getRandomValues(new Uint32Array(1))[0] || 1;

export const api = {
  authStatus: () => request<AuthStatus>("/api/v1/auth/status"),
  loginSession: (token: string) => changeSession({ method: "POST", body: JSON.stringify({ token }) }),
  logoutSession: () => changeSession({ method: "DELETE" }),
  status: (profile?: string) => {
    const q = profile ? `?profile=${encodeURIComponent(profile)}` : "";
    return request<GatewayStatus>(`/api/v1/status${q}`, { headers: { "X-Status-Window": String(statusWindow) } });
  },
  login: (params: {
    profile?: string;
    expected_username?: string;
    bind_ip?: string;
    method?: "password" | "qr" | "key";
    qr_provider?: QRProvider;
    force_refresh?: boolean;
    switch?: boolean;
    password?: string;
  }) =>
    request<{ outcome?: string; status?: GatewayStatus; state?: string }>("/api/v1/login", {
      method: "POST",
      body: JSON.stringify(params),
    }),
  cancelQR: () =>
    request<QRLoginStatus>("/api/v1/login/qr", {
      method: "DELETE",
    }),
  logout: (profile?: string, bindIP?: string) =>
    request<{ outcome: string; status: GatewayStatus }>("/api/v1/logout", {
      method: "POST",
      body: JSON.stringify({ profile: profile ?? "", bind_ip: bindIP ?? "" }),
    }),
  logoutAll: () =>
    request<LogoutAllResult>("/api/v1/logout/all", {
      method: "POST",
    }),

  listProfiles: () => request<ProfilesResponse>("/api/v1/profiles"),
  upsertProfile: (payload: {
    create_only?: boolean;
    default_if_first?: boolean;
    binding?: string;
    purpose?: CredentialPurpose;
    name: string;
    username: string;
    provider: "keyring" | "env" | "file" | "prompt";
    reference: string;
    secret?: string;
    bind_ip?: string;
    switch?: "refuse" | "logout-current" | "";
    qr_provider?: QRProvider | "";
    set_default?: boolean;
  }) =>
    request<ProfileChange & { name: string; reference?: string }>("/api/v1/profiles", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  resetProfilePurposes: (revision: string) =>
    request<{ reset: true }>("/api/v1/profiles/purpose/reset", {
      method: "POST",
      body: JSON.stringify({ revision, confirm: true }),
    }),
  setProfilePurpose: (name: string, binding: string, purpose: CredentialPurpose) =>
    request<ProfileChange & { name: string }>("/api/v1/profiles/purpose", {
      method: "POST",
      body: JSON.stringify({ name, binding, purpose }),
    }),
  deleteProfile: (name: string, successor = "") =>
    request<ProfileChange & { deleted: string }>(`/api/v1/profiles/${encodeURIComponent(name)}?successor=${encodeURIComponent(successor)}`, {
      method: "DELETE",
    }),
  setDefaultProfile: (name: string) =>
    request<ProfileChange & { default_profile: string }>(`/api/v1/profiles/${encodeURIComponent(name)}/default`, {
      method: "POST",
    }),

  listSessions: (profile?: string, password?: string, automatic = false) => {
    if (password || automatic) {
      return request<{ sessions: OnlineSession[] }>("/api/v1/sessions", {
        method: "POST",
        body: JSON.stringify({ profile: profile ?? "", password, automatic: automatic || undefined }),
      });
    }
    const q = profile ? `?profile=${encodeURIComponent(profile)}` : "";
    return request<{ sessions: OnlineSession[] }>(`/api/v1/sessions${q}`);
  },
  kickSessions: (params: {
    profile?: string;
    ids?: string[];
    all?: boolean;
    confirm?: boolean;
    password?: string;
  }) =>
    request<{ succeeded: number; failed: number }>("/api/v1/sessions/kick", {
      method: "POST",
      body: JSON.stringify(params),
    }),

  accountSummary: (profile?: string, password?: string, automatic = false) => {
    if (password || automatic) {
      return request<AccountSummary>("/api/v1/account/summary", {
        method: "POST",
        body: JSON.stringify({ profile: profile ?? "", password, automatic: automatic || undefined }),
      });
    }
    const q = profile ? `?profile=${encodeURIComponent(profile)}` : "";
    return request<AccountSummary>(`/api/v1/account/summary${q}`);
  },

  getPreferences: () => request<Preferences>("/api/v1/preferences"),
  updatePreferences: (prefs: Preferences) =>
    request<Preferences>("/api/v1/preferences", {
      method: "PUT",
      body: JSON.stringify(prefs),
    }),

  getKeepAlive: () => request<KeepAliveSnapshot>("/api/v1/keepalive"),
  updateKeepAlive: (cfg: KeepAliveConfig) =>
    request<KeepAliveSnapshot>("/api/v1/keepalive", {
      method: "PUT",
      body: JSON.stringify(cfg),
    }),
  upsertKeepAliveRule: (rule: KeepAliveRule & { authorize?: boolean; binding?: string }) =>
    request<KeepAliveSnapshot>("/api/v1/keepalive/rules", {
      method: "POST",
      body: JSON.stringify(rule),
    }),
  deleteKeepAliveRule: (id: string) =>
    request<KeepAliveSnapshot>(`/api/v1/keepalive/rules/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  triggerKeepAlive: (rule_id?: string) =>
    request<KeepAliveSnapshot>("/api/v1/keepalive/trigger", {
      method: "POST",
      body: JSON.stringify({ rule_id: rule_id ?? "" }),
    }),

  listActivities: () => request<{ activities: ActivityEntry[] }>("/api/v1/activities"),

  getAutostart: () => request<{ available: boolean; enabled: boolean }>("/api/v1/desktop/autostart"),
  setAutostart: (enabled: boolean) =>
    request<{ available: boolean; enabled: boolean }>("/api/v1/desktop/autostart", {
      method: "PUT",
      body: JSON.stringify({ enabled }),
    }),
  getTrayMode: () => request<TrayModeStatus>("/api/v1/desktop/tray-mode"),
  setTrayMode: (mode: TrayMode) =>
    request<TrayModeStatus>("/api/v1/desktop/tray-mode", {
      method: "PUT",
      body: JSON.stringify({ mode }),
    }),
  toggleAllKeepAlive: (enabled: boolean) =>
    request<KeepAliveSnapshot>("/api/v1/keepalive/toggle-all", {
      method: "POST",
      body: JSON.stringify({ enabled }),
    }),

  windowAction: (
    action:
      | "minimize"
      | "maximize"
      | "close"
      | "drag"
      | "resize"
      | "set_mode"
      | "set_always_on_top"
      | "tray_drag"
      | "tray_drop"
      | "tray_close"
      | "tray_expand",
    edge?: "n" | "s" | "e" | "w" | "ne" | "nw" | "se" | "sw",
    extra?: { mode?: "full" | "mini"; enabled?: boolean; dx?: number; dy?: number; anchor_x?: number; anchor_y?: number }
  ) =>
    request<{ ok: boolean }>("/api/v1/desktop/window", {
      method: "POST",
      body: JSON.stringify({ action, edge, ...extra }),
    }),

  startSMSLogin: (params: {
    profile?: string;
    expected_username?: string;
    bind_ip?: string;
    switch?: boolean;
  }) =>
    request<SMSLoginStatus>("/api/v1/login/sms/start", {
      method: "POST",
      body: JSON.stringify(params),
    }),
  submitSMSCaptcha: (phone: string, captcha_code: string) =>
    request<SMSLoginStatus>("/api/v1/login/sms/captcha", {
      method: "POST",
      body: JSON.stringify({ phone, captcha_code }),
    }),
  submitSMSCode: (code: string) =>
    request<SMSLoginStatus>("/api/v1/login/sms/code", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
  cancelSMSLogin: () =>
    request<SMSLoginStatus>("/api/v1/login/sms", {
      method: "DELETE",
    }),

  startDashboardQR: (params: {
    profile?: string;
    expected_username?: string;
    qr_provider?: QRProvider;
  }) =>
    request<QRLoginStatus>("/api/v1/dashboard/qr/start", {
      method: "POST",
      body: JSON.stringify(params),
    }),

  listInterfaces: () => request<{ interfaces: NetworkInterface[] }>("/api/v1/network/interfaces"),
  scanNetwork: (scope: "all" | "bound" = "all", bind_ip?: string) =>
    request<{ results: NetworkScanItem[] }>("/api/v1/network/scan", {
      method: "POST",
      body: JSON.stringify({ scope, bind_ip }),
    }),

  claimDevPreview: () => request<{ show: boolean; deferred?: boolean }>("/api/v1/update/preview", { method: "POST" }),
  checkUpdate: () => request<DualUpdateCheckResult>("/api/v1/update/check"),
  getChangelog: (onlyCheck = false) =>
    request<ChangelogResponse>(`/api/v1/update/changelog${onlyCheck ? "?only_check=1&local=1" : ""}`),
  markChangelogSeen: (action: "seen" | "release" | "renew" | "dismiss_billing", claim?: string) =>
    request<{ last_seen_version: string }>("/api/v1/update/changelog/seen", {
      method: "POST",
      body: JSON.stringify({ action, claim }),
    }),
  getUpdateStatus: () => request<SelfUpdateStatus>("/api/v1/update/status"),
  applyUpdate: (version: string) =>
    request<SelfUpdateStatus>("/api/v1/update/apply", {
      method: "POST",
      body: JSON.stringify({ version }),
    }),

  getSystemInfo: () => request<SystemInfo>("/api/v1/system/info"),
  getWebConfig: () => request<WebConfigResponse>("/api/v1/system/web-config"),
  saveWebConfig: (payload: {
    trust_proxy: boolean;
    trusted_proxies: string[];
    allowed_origins: string[];
    clickjacking_protection: boolean;
  }) =>
    request<WebConfigResponse>("/api/v1/system/web-config", {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  openHelp: (target: "ipgw_key" | "cas_reset" | "website") =>
    request<{ opened: boolean }>("/api/v1/desktop/open-help", {method:"POST", body:JSON.stringify({target})}),
  openDesktopPath: (target: "config_dir" | "config_file" | "state_file" | "log_dir") =>
    request<{ opened: string }>("/api/v1/desktop/open-path", {
      method: "POST",
      body: JSON.stringify({ target }),
    }),
  exportBackup: () => request<ConfigBackup>("/api/v1/system/backup"),
  restoreBackup: (payload: ConfigBackup) =>
    request<{ profiles_restored: number; rules_restored: number; preferences: Preferences }>(
      "/api/v1/system/restore",
      {
        method: "POST",
        body: JSON.stringify(payload),
      }
    ),
  getDiagnostics: () => request<{ text: string }>("/api/v1/system/diagnostics"),

  getLogs: () => request<LogSnapshot>("/api/v1/logs"),
  setLogRecording: (enabled: boolean) =>
    request<LogSnapshot>("/api/v1/logs/recording", {
      method: "POST",
      body: JSON.stringify({ enabled }),
    }),
  setLogLevel: (level: LogLevel) =>
    request<LogSnapshot>("/api/v1/logs/level", {
      method: "PUT",
      body: JSON.stringify({ level }),
    }),
  clearLogs: () =>
    request<LogSnapshot>("/api/v1/logs", {
      method: "DELETE",
    }),
};
