import type { CredentialPurpose, GatewayStatus, ProfileItem } from "./api";

export const purposeLabels = {
  unknown: "使用时确认",
  password: "统一身份认证密码（CAS）",
  key: "IPGW Key（网关密钥）",
};

export function purposeOf(profile: ProfileItem): CredentialPurpose {
  if (profile.credential.provider === "prompt" || profile.purpose_unavailable) return "unknown";
  return profile.purpose ?? "unknown";
}

export function syncSource(profile: ProfileItem): boolean {
  const provider = profile.credential.provider;
  return provider === "env" || provider === "file" || (provider === "keyring" && !!profile.keyring_sync);
}

export function canAutoQuery(profile: ProfileItem): boolean {
  return purposeOf(profile) === "password" && syncSource(profile);
}

export function manualChoice(profile: ProfileItem, method: "password" | "key") {
  if (profile.credential.provider === "prompt" || profile.purpose_unavailable) return "input";
  const purpose = purposeOf(profile);
  if (purpose === "unknown") return "confirm";
  return purpose === method ? "stored" : "mismatch";
}

export function verifiedLogin(
  outcome: string | undefined,
  status: GatewayStatus | undefined,
  username: string,
) {
  return outcome === "logged_in" && status?.session === "online" && status.username === username;
}

export type DeclarePassword = (profile: ProfileItem) => Promise<ProfileItem>;

export const providerLabels = {
  env: "环境变量",
  file: "受限文件",
  keyring: "系统钥匙串",
  prompt: "每次输入",
};

export function scheduleRequiresDeclaration(
  source: ProfileItem,
  policy: { auto: boolean; profile?: string; pause?: string; pause_reason?: string },
) {
  const legacy =
    policy.auto &&
    policy.profile === source.name &&
    !policy.pause &&
    !policy.pause_reason &&
    source.credential.provider !== "keyring";
  return purposeOf(source) === "unknown" && !legacy;
}

export function canShortenRetention(previous: number | undefined, next: number) {
  return previous !== undefined && (previous === 0 || (next > 0 && next <= previous));
}

const pauseMessages: Record<string, string> = {
  keyring_temporary: "暂时无法静默读取系统钥匙串，请解锁系统后重试。",
  keyring_missing: "未找到钥匙串中的凭据，请编辑账号配置后重新授权。",
  keyring_denied: "无法访问系统钥匙串，请检查访问权限或更换凭据来源。",
  credential_unavailable: "无法读取凭据，请检查账号配置及本机存储。",
  credentials_rejected: "统一认证拒绝了账号或凭据，请核对账号和统一身份认证密码（CAS）。",
  authorization_changed: "授权已变化，请确认配置后重新授权。",
  lock_unavailable: "设置已保存，自动同步未能启动。请检查本机锁目录的权限和可用空间后重试。",
};

export function pauseGuidance(reason?: string) {
  return reason ? pauseMessages[reason] : undefined;
}

export function suggestProfileName(items: Pick<ProfileItem, "name">[], base = "campus") {
  const names = new Set(items.map(item => item.name));
  let name = base;
  for (let n = 2; names.has(name); n++) name = base + "-" + n;
  return name;
}
