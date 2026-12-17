import { triggerTargets, triggerResult } from "../lib/keepalive";
import { api, type KeepAliveRule, type Preferences, type ProfileItem } from "../lib/api";
import { type Core } from "../app/useCore";
import { type useProfileActions } from "./useProfileActions";

export function useReconnectActions(
  core: Core,
  declarePassword: ReturnType<typeof useProfileActions>["declarePassword"],
) {
  const {
    keepAlive,
    setKeepAlive,
    setPrefs,
    prefsEventRevision,
    setBusy,
    keepAliveEvents,
    triggeringRule,
    setTriggeringRule,
    setQrProvider,
    setPendingConfirm,
    ruleDialog,
    setRuleDialog,
    notify,
  } = core;
  const requestCheck = (id?: string) => {
    if (!keepAlive || triggeringRule) return;
    const targets = triggerTargets(keepAlive, id);
    const run = async () => {
      setTriggeringRule(id ?? "__all__");
      const revision = keepAliveEvents.current;
      try {
        const snap = await api.triggerKeepAlive(id);
        if (revision === keepAliveEvents.current) setKeepAlive(snap);
        notify("info", triggerResult(snap, id));
      } catch (err) {
        notify("error", err instanceof Error ? err.message : "检查请求失败");
      } finally {
        setTriggeringRule(null);
      }
    };
    const switching = targets.filter((item) => item.rule.auto_switch && (id || !item.pause_reason));
    if (switching.length === 0) return void run();
    setPendingConfirm({
      title: "确认检查并重连？",
      description: `本次检查 ${targets.length} 条规则，其中 ${switching.length} 条允许自动换号。可能断开原账号及当前远程连接。`,
      confirmLabel: "检查并重连",
      destructive: true,
      run,
    });
  };

  const handleToggleKeepAlive = async (enabled: boolean) => {
    try {
      const snap = await api.toggleAllKeepAlive(enabled);
      setKeepAlive(snap);
      notify("info", snap.enabled_count > 0 ? "自动重连已开启" : "自动重连已关闭");
    } catch (e) {
      notify("error", e instanceof Error ? e.message : "更新自动重连设置失败");
    }
  };

  const handleSavePrefs = async (next: Preferences) => {
    const prefsRevision = prefsEventRevision.current;
    try {
      const saved = await api.updatePreferences(next);
      if (prefsRevision === prefsEventRevision.current) {
        setPrefs(saved);
        setQrProvider(saved.default_qr_provider);
      }
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "保存偏好设置失败");
    }
  };

  const handleToggleRule = async (rule: KeepAliveRule, enabled: boolean) => {
    try {
      const snap = await api.upsertKeepAliveRule({ ...rule, enabled });
      setKeepAlive(snap);
      notify(
        "info",
        enabled ? `已开启自动重连：${rule.name || rule.bind_ip || "默认网卡"}` : "已关闭该规则自动重连",
      );
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "更新自动重连规则失败");
    }
  };

  const handleSaveKeepAliveRule = async (rule: KeepAliveRule, authorization?: ProfileItem) => {
    setBusy(true);
    try {
      const isEdit = Boolean(ruleDialog.editing);
      const source = authorization ? await declarePassword(authorization) : undefined;
      if (source && !source.binding) throw new Error("请重新确认目标配置。");
      const snap = await api.upsertKeepAliveRule({
        ...rule,
        ...(source && { authorize: true, binding: source.binding }),
        id: isEdit ? rule.id : "",
        enabled: isEdit ? rule.enabled : true,
        max_backoff_seconds: Math.max(300, rule.interval_seconds * 4),
      });
      setKeepAlive(snap);
      setRuleDialog({ open: false, editing: null });
      notify("info", isEdit ? "已更新自动重连规则" : "已添加自动重连规则");
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "保存规则失败");
    } finally {
      setBusy(false);
    }
  };

  return { requestCheck, handleToggleKeepAlive, handleSavePrefs, handleToggleRule, handleSaveKeepAliveRule };
}
