import React from "react";
import { api, type ConfigBackup, type LogLevel, type TrayMode } from "../lib/api";
import { type Core } from "../app/useCore";

export function useSettingsActions(core: Core) {
  const {
    isDev,
    setTrayMode,
    setSavingTrayMode,
    setAdvancedSettingsOpen,
    advancedSettingsTriggerRef,
    setPrefs,
    setLogs,
    setSelfUpdate,
    setUpdateChecking,
    notify,
    checkUIUpdate,
    loadCoreData,
  } = core;
  const handleCheckUpdate = async () => {
    if (isDev) {
      notify("info", "开发版，已视为最新");
      return;
    }
    setUpdateChecking(true);
    try {
      const result = await checkUIUpdate();
      if (result.kind === "error") {
        notify("error", `检查客户端更新失败：${result.detail}`);
      } else if (result.kind === "available") {
        notify("info", `客户端可更新至 ${result.version}`);
      } else if (result.kind === "no_release") {
        notify("info", "暂无客户端发布");
      } else {
        notify("info", "暂无可用的客户端更新");
      }
    } finally {
      setUpdateChecking(false);
    }
  };

  const handleApplySelfUpdate = async (targetVersion: string) => {
    try {
      const st = await api.applyUpdate(targetVersion);
      setSelfUpdate(st);
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "启动应用内更新失败");
    }
  };

  const handleOpenPath = async (target: "config_dir" | "config_file" | "state_file" | "log_dir") => {
    try {
      await api.openDesktopPath(target);
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "打开本地路径失败");
    }
  };

  const copyText = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      notify("info", `已复制${label}`);
    } catch {
      notify("error", `复制${label}失败，请检查剪贴板权限`);
    }
  };

  const handleExportBackup = async () => {
    try {
      const data = await api.exportBackup();
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `ipgw-meta-backup-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
      notify("info", "已导出无秘密配置备份（不含密码/Token）");
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "导出配置备份失败");
    }
  };

  const handleImportBackupFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    try {
      const raw = await file.text();
      const parsed = JSON.parse(raw) as ConfigBackup;
      const res = await api.restoreBackup(parsed);
      await loadCoreData();
      notify("info", `已恢复 ${res.profiles_restored} 个配置与 ${res.rules_restored} 条自动重连规则`);
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "导入配置备份失败");
    }
  };

  const handleChangeTrayMode = async (mode: TrayMode) => {
    setSavingTrayMode(true);
    try {
      setTrayMode(await api.setTrayMode(mode));
    } catch {
      notify("error", "保存托盘快控方式失败");
    } finally {
      setSavingTrayMode(false);
    }
  };

  const closeAdvancedSettings = () => {
    setAdvancedSettingsOpen(false);
    advancedSettingsTriggerRef.current?.focus();
  };

  const handleToggleLogRecording = async (enabled: boolean) => {
    try {
      const snap = await api.setLogRecording(enabled);
      setLogs(snap);
      notify("info", enabled ? "已开启磁盘日志记录（5 MB × 3 自动轮转）" : "已暂停磁盘日志记录");
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "切换日志记录状态失败");
    }
  };

  const handleChangeLogLevel = async (level: LogLevel) => {
    try {
      const snap = await api.setLogLevel(level);
      setLogs(snap);
      setPrefs((prev) => ({ ...prev, log_level: level }));
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "更新日志等级失败");
    }
  };

  const handleClearLogs = async () => {
    try {
      const snap = await api.clearLogs();
      setLogs(snap);
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "清空日志失败");
    }
  };

  return {
    handleCheckUpdate,
    handleApplySelfUpdate,
    handleOpenPath,
    copyText,
    handleExportBackup,
    handleImportBackupFile,
    handleChangeTrayMode,
    closeAdvancedSettings,
    handleToggleLogRecording,
    handleChangeLogLevel,
    handleClearLogs,
  };
}
