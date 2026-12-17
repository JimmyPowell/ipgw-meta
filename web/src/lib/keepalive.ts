import { pauseGuidance } from "./credentials.ts";
import type { KeepAliveRule, KeepAliveRuleStatus, KeepAliveSnapshot } from "./api";

export const paused = (item: KeepAliveRuleStatus) =>
  item.rule.enabled && (item.state.startsWith("paused_") || item.state === "error");

export function ruleTitle(item: KeepAliveRuleStatus): string {
  if (!item.rule.enabled) return "已关闭";
  if (item.lock_reason === "busy") return "其他进程占用出口";
  if (item.lock_reason === "unavailable") return "无法取得保活锁";
  if (item.lock_reason === "duplicate_rule") return item.conflict_rule_id ? "出口重复" : "等待手动接替";
  if (paused(item)) return item.last_message || "已暂停";
  return item.state === "online" ? "在线" : item.last_message || "检查中";
}

const help: Record<string, string> = {
  "SRUN-ARREARAGE-001": "请通过官方渠道充值。充值不会直接通知客户端，完成后点击「检查并重连」。",
  "SRUN-RECONNECT-001": "请重连 Wi-Fi 或有线网络，必要时更新 DHCP，再检查并重连。",
  "SRUN-DEVICE-LIMIT-001": "请核对本规则账号，在「在线设备」中手动下线不需要的设备，再回到此处重试。",
  "CAS-CREDENTIALS-001": "请检查本规则的账号配置和凭据来源，修正后再试。",
  authentication: "请检查账号、凭据及官方门户状态，再手动重试。",
  session_conflict: "请核对当前在线账号和规则目标，确认后手动处理账号冲突。",
  interaction_required: "请先通过官方门户完成验证，再重试。",
  config: "请检查账号配置、凭据来源和绑定的网卡地址。",
  invalid_argument: "请检查规则参数和网卡地址。",
  unsupported: "请更换受支持的配置。",
  protocol_changed: "请检查官方门户是否正常及客户端是否有更新。",
  network: "请检查网络连接和系统证书，运行网络诊断后再试。",
};

export function recovery(item: KeepAliveRuleStatus, snap: KeepAliveSnapshot): string {
  switch (item.lock_reason) {
    case "busy":
      return "请先停止占用出口的保活任务，再手动重试。不同进程之间，默认路由与所有绑定地址互斥。";
    case "unavailable":
      return "请检查本机配置目录权限和文件系统锁支持，再手动重试。";
    case "duplicate_rule": {
      const owner = snap.rules.find((r) => r.rule.id === item.conflict_rule_id)?.rule;
      return owner ? `请先关闭同出口规则「${owner.name || owner.id}」，再手动重试。` : "原规则已释放出口，请手动检查并重连。";
    }
    default:
      if (item.pause_reason === "reauthorize") return "请确认当前账号和凭据用途，再单独授权本条规则。";
      if (item.pause_reason) return pauseGuidance(item.pause_reason) || item.last_message || "请检查账号配置。";
      return help[item.last_help_id || ""] || help[item.last_error_code || ""] || "请检查客户端版本及脱敏诊断信息。";
  }
}

export const triggerTargets = (snap: KeepAliveSnapshot, id?: string) =>
  snap.rules.filter((item) => item.rule.enabled && (!id || item.rule.id === id));

export function triggerResult(snap: KeepAliveSnapshot, id?: string) {
  const targets = triggerTargets(snap, id);
  const blocked = targets.filter((item) => item.lock_reason || item.pause_reason).length;
  return id && blocked ? ruleTitle(targets[0]) + "，请查看规则指引"
    : `已受理 ${targets.length - blocked} 条，受阻 ${blocked} 条。请查看规则状态。`;
}

export function ruleNeedsGrant(
  old: KeepAliveRule | null,
  target: Pick<KeepAliveRule, "auto_switch" | "profile" | "bind_ip">,
  reason?: string,
) {
  return !old || reason === "reauthorize" || (old.profile || "") !== (target.profile || "") ||
    (old.bind_ip || "") !== (target.bind_ip || "") || old.auto_switch !== target.auto_switch;
}
