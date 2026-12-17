import { purposeOf } from "../lib/credentials";
import { api, ApiError, type ProfileItem, type ProfileChange, type CredentialPurpose } from "../lib/api";
import { type Core } from "../app/useCore";

export function useProfileActions(core: Core) {
  const {
    selectTab,
    setAuthRecovery,
    profileRequest,
    setProfiles,
    selectProfile,
    setBusy,
    setAddedSource,
    profileDialog,
    setProfileDialog,
    notify,
    openHistorySettings,
    loadCoreData,
    refreshStatus,
    vault,
  } = core;
  function profileFeedback(result: ProfileChange, success: string) {
    const history = result.history_sync;
    const cleanup = result.cleanup_warning ? " 旧凭据可能仍在原处，确认不再共用后请手动清理。" : "";
    if (history || result.reconnect_paused) {
      const changes = [
        history === "archived" ? "自动同步已关闭，历史已归档" : history ? "自动同步已暂停" : "",
        result.reconnect_paused ? "自动重连已暂停" : "",
      ].filter(Boolean);
      notify(
        "error",
        changes.join("，") + (history === "archived" ? "。" : "，请重新授权。") + cleanup,
        history
          ? { label: "前往设置", run: () => openHistorySettings(result.history_account) }
          : { label: "查看重连", run: () => selectTab("reconnect") },
      );
    } else notify("info", success + cleanup);
  }

  // Declaring a purpose is a separate action from authorizing a background task.
  async function declarePassword(profile: ProfileItem) {
    if (purposeOf(profile) === "password") return profile;
    if (
      !profile.binding ||
      profile.purpose_unavailable ||
      purposeOf(profile) === "key" ||
      profile.credential.provider === "prompt"
    )
      throw new Error("请先在账号配置中确认凭据用途。");
    const result = await api.setProfilePurpose(profile.name, profile.binding, "password");
    const request = ++profileRequest.current;
    const { profiles: fresh, auth_recovery } = await api.listProfiles();
    if (request === profileRequest.current) {
      setAuthRecovery(auth_recovery);
      setProfiles(fresh);
    }
    if (result.history_sync || result.reconnect_paused) {
      await vault.reload();
      profileFeedback(result, "");
    }
    const next = fresh.find((p) => p.name === profile.name && p.username === profile.username);
    if (
      !next ||
      purposeOf(next) !== "password" ||
      next.credential.provider !== profile.credential.provider ||
      (next.credential.reference ?? "") !== (profile.credential.reference ?? "") ||
      next.bind_ip !== profile.bind_ip
    )
      throw new Error("账号配置已变化，请重新确认。");
    return next;
  }

  const handleSaveProfileDialog = async (payload: {
    name: string;
    username: string;
    provider: "env" | "file" | "keyring" | "prompt";
    purpose: CredentialPurpose;
    reference: string;
    secret?: string;
    bind_ip: string;
    set_default: boolean;
  }) => {
    setBusy(true);
    try {
      const { editing, syncUser, home, reconnectUser } = profileDialog;
      const result = await api.upsertProfile({
        ...payload,
        binding: editing?.binding,
        create_only: !editing,
        default_if_first: !syncUser && !reconnectUser && !editing,
        username: syncUser ?? payload.username,
        set_default: !syncUser && payload.set_default,
        purpose: editing?.purpose_unavailable ? undefined : payload.purpose,
        switch: editing?.switch,
        qr_provider: editing?.qr_provider,
      });
      setProfileDialog({ open: false, editing: null });
      await loadCoreData();
      if (reconnectUser) selectTab("reconnect");
      if (home) {
        selectProfile(payload.name);
        void refreshStatus(payload.name);
      }
      if (editing || syncUser) await vault.reload();
      if (syncUser) {
        setAddedSource(payload.name);
        openHistorySettings(vault.list.find((a) => a.user === syncUser)?.id);
      }
      profileFeedback(
        result,
        syncUser
          ? "已保存同步配置。请核对同步范围后确认授权。"
          : editing
            ? "已更新配置 " + payload.name
            : "已保存配置 " + payload.name,
      );
    } catch (err) {
      if (err instanceof ApiError && (err.status >= 500 || err.status === 409)) {
        if (["purpose_save_failed", "commit_uncertain"].includes(err.code))
          setProfileDialog({ open: false, editing: null });
        await loadCoreData();
        await vault.reload();
      }
      notify("error", err instanceof Error ? err.message : "保存配置失败");
    } finally {
      setBusy(false);
    }
  };

  return { profileFeedback, declarePassword, handleSaveProfileDialog };
}
