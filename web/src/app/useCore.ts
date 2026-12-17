import { manualChoice, purposeOf } from "../lib/credentials";
import { initialView, type Memory } from "../lib/historyView";
import { useVault } from "../lib/vault";
import { useAccountHistory } from "../lib/useAccountHistory";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { api, ApiError, type LogLevel, type NetworkInterface, type QRProvider } from "../lib/api";
import { type WindowState } from "./useWindowState";

export function useCore(state: WindowState) {
  const {
    isTrayRoute,
    auth,
    setAuth,
    isDev,
    setStatus,
    setAuthRecovery,
    coreRequest,
    profileRequest,
    setProfileLoad,
    profiles,
    setProfiles,
    setSelectedProfile,
    followDefault,
    setKeepAlive,
    setActivities,
    setAutostart,
    setPrefs,
    prefsEventRevision,
    setSystemInfo,
    setLogs,
    setSessions,
    setSessionsLoading,
    setInterfaces,
    logoutMenuOpen,
    setLogoutMenuOpen,
    logoutMenuRef,
    sessionsAutoLoadedRef,
    setQrProvider,
    setPendingPrompt,
    setPreferencesReady,
    currentProfile,
    notify,
    checkUIUpdate,
  } = state;
  const loadCoreData = useCallback(async () => {
    const core = ++coreRequest.current;
    const request = ++profileRequest.current;
    const prefsRevision = prefsEventRevision.current;
    // Window controls also need the platform when profile or gateway data is unavailable.
    void api
      .getSystemInfo()
      .then((info) => {
        if (core === coreRequest.current) setSystemInfo(info);
      })
      .catch(() => {});
    try {
      const [profRes, kaRes, actRes, autoRes, prefRes, ifaceRes, logRes] = await Promise.all([
        api.listProfiles(),
        api.getKeepAlive(),
        api.listActivities(),
        api.getAutostart().catch(() => ({ available: false, enabled: false })),
        api.getPreferences().catch(() => ({
          silent_start: false,
          close_to_tray: true,
          default_qr_provider: "neu" as QRProvider,
          log_level: "info" as LogLevel,
          auto_check_update: true,
          confirm_before_logout: true,
        })),
        api.listInterfaces().catch(() => ({ interfaces: [] as NetworkInterface[] })),
        api.getLogs().catch(() => null),
      ]);
      if (core !== coreRequest.current) return;
      // Declaring a purpose refreshes just the profile list, not the rest of the snapshot.
      if (request === profileRequest.current) {
        setAuthRecovery(profRes.auth_recovery);
        setProfileLoad("ready");
        setProfiles(profRes.profiles);
        setSelectedProfile((cur) => {
          if (!followDefault.current && cur && profRes.profiles.some((p) => p.name === cur)) return cur;
          return profRes.default_profile || "";
        });
      }
      setKeepAlive(kaRes);
      setActivities(actRes.activities.slice().reverse());
      setAutostart(autoRes);
      if (prefsRevision === prefsEventRevision.current) {
        setPrefs(prefRes);
        setQrProvider(prefRes.default_qr_provider || "neu");
      }
      setInterfaces(ifaceRes.interfaces ?? []);
      if (logRes) setLogs(logRes);
      setPreferencesReady(true);
      if (!isDev && prefRes.auto_check_update !== false) void checkUIUpdate();
    } catch (e) {
      if (core !== coreRequest.current || (e instanceof ApiError && e.code === "session_changed")) return;
      if (e instanceof ApiError && e.status === 401) {
        setAuth((cur) => (cur ? { ...cur, authenticated: false } : cur));
      } else {
        setProfileLoad("error");
        notify("error", e instanceof Error ? e.message : "加载配置失败");
      }
    }
  }, [checkUIUpdate, isDev, notify]);

  useEffect(() => {
    if (!logoutMenuOpen) return;
    const onPointerDown = (e: MouseEvent) => {
      if (logoutMenuRef.current && !logoutMenuRef.current.contains(e.target as Node)) {
        setLogoutMenuOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setLogoutMenuOpen(false);
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [logoutMenuOpen]);

  const loginMethod: "key" | "password" =
    currentProfile && purposeOf(currentProfile) === "key" ? "key" : "password";

  function runWithPromptIfNeeded(
    purpose: string,
    action: (password?: string) => Promise<void>,
    loginMethod?: "password" | "key",
  ) {
    if (!currentProfile) {
      notify("error", "请先选择账号配置。");
      return;
    }
    const method = loginMethod ?? "password";
    if (manualChoice(currentProfile, method) === "stored") return void action();
    setPendingPrompt({ purpose, profile: currentProfile, method, login: !!loginMethod, run: action });
  }

  const history = useAccountHistory(currentProfile, Boolean(auth?.authenticated), notify);
  const { account, setAccount, busy: accountLoading } = history;
  const vault = useVault(Boolean(auth?.authenticated) && !isTrayRoute, profiles, notify);
  const [historyView, setHistoryView] = useState(initialView);
  const activeHistory = vault.list.find((a) => a.user === currentProfile?.username);
  const historyIdentity = JSON.stringify([
    auth?.authenticated,
    currentProfile?.name,
    activeHistory?.id,
    vault.storage,
    activeHistory?.policy.data_revision ?? activeHistory?.policy.revision,
  ]);
  const historyMemory = useMemo<Memory>(() => ({}), [historyIdentity]);
  useLayoutEffect(() => setHistoryView(initialView), [historyIdentity]);
  const recent = vault.list.find((a) => a.user === currentProfile?.username && !a.policy.archived)?.recent;
  const summary =
    recent && (!account || recent.observed > Date.parse(account.observed_at))
      ? {
          identity: { username: currentProfile?.username, name: "" },
          package: {
            used_traffic_bytes: recent.value,
            balance: recent.balance == null ? undefined : { currency: "CNY", minor_units: recent.balance },
            overdue: recent.overdue,
          },
          online_session_count: recent.devices ?? 0,
          observed_at: new Date(recent.observed).toISOString(),
        }
      : account;
  const activeUser = useRef("");
  const deviceRequest = useRef(0);

  useLayoutEffect(() => {
    activeUser.current = currentProfile?.username ?? "";
    deviceRequest.current++;
    setSessions([]);
    setSessionsLoading(false);
    sessionsAutoLoadedRef.current = false;
    setPendingPrompt(null);
    if (!auth?.authenticated) {
      followDefault.current = true;
      coreRequest.current++;
      profileRequest.current++;
      setAuthRecovery(undefined);
      setProfileLoad("loading");
      setPreferencesReady(false);
      setProfiles([]);
      setSelectedProfile("");
      setStatus(null);
    }
  }, [history.scope, currentProfile?.bind_ip, auth?.authenticated]);

  useEffect(() => {
    const end = () => setAuth((prev) => (prev?.authenticated ? { ...prev, authenticated: false } : prev));
    window.addEventListener("ipgw-session-ended", end);
    return () => window.removeEventListener("ipgw-session-ended", end);
  }, []);

  return {
    ...state,
    loadCoreData,
    loginMethod,
    runWithPromptIfNeeded,
    history,
    account,
    setAccount,
    accountLoading,
    vault,
    historyView,
    setHistoryView,
    activeHistory,
    historyMemory,
    summary,
    activeUser,
    deviceRequest,
  };
}
export type Core = ReturnType<typeof useCore>;
