import { providerLabels, purposeLabels, purposeOf } from "../lib/credentials";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  type ActivityEntry,
  type AuthStatus,
  type AuthRecovery,
  type ChangelogResponse,
  type KeepAliveRule,
  type KeepAliveSnapshot,
  type LogSnapshot,
  type NetworkInterface,
  type NetworkScanItem,
  type OnlineSession,
  type Preferences,
  type ProfileItem,
  type QRLoginStatus,
  type QRPromptPayload,
  type QRProvider,
  type SelfUpdateStatus,
  type SMSCaptchaPayload,
  type SMSLoginStatus,
  type SystemInfo,
  type TrayModeStatus,
} from "../lib/api";
import { uiVersion, uiUpdateState, type UIUpdateState } from "../lib/update";
import { type ToastMessage } from "../components/ui";
import { type Preview } from "../components/WhatsNewModal";
import { type OneTimeMode } from "../components/OneTimeLoginDialog";
import { useNavigation } from "./useNavigation";
import { useGatewayStatus } from "./useGatewayStatus";

interface PendingPromptAction {
  purpose: string;
  method: "password" | "key";
  profile: ProfileItem;
  login: boolean;
  run: (password?: string) => Promise<void>;
}

interface PendingConfirm {
  title: string;
  description: string;
  confirmLabel: string;
  destructive?: boolean;
  dontAskAgainLabel?: string;
  successors?: string[];
  run: (dontAskAgain?: boolean, successor?: string) => Promise<void>;
}

export function useDialogs() {
  // Dialogs
  const [qrOpen, setQrOpen] = useState(false);
  const [qrMode, setQrMode] = useState<"login" | "dashboard">("login");
  const [qrProvider, setQrProvider] = useState<QRProvider>("neu");
  const [qrTargetUser, setQrTargetUser] = useState<string>("");
  const [qrBindIP, setQrBindIP] = useState<string | undefined>(undefined);
  const [qrStatus, setQrStatus] = useState<QRLoginStatus | null>(null);
  const [qrPrompt, setQrPrompt] = useState<QRPromptPayload | null>(null);

  const [smsOpen, setSmsOpen] = useState(false);
  const [smsTargetUser, setSmsTargetUser] = useState<string>("");
  const [smsBindIP, setSmsBindIP] = useState<string | undefined>(undefined);
  const [smsStatus, setSmsStatus] = useState<SMSLoginStatus | null>(null);
  const [smsCaptcha, setSmsCaptcha] = useState<SMSCaptchaPayload | null>(null);
  const [oneTimeDialog, setOneTimeDialog] = useState<{
    mode: OneTimeMode;
    bindIP?: string;
    allowModeSwitch?: boolean;
  } | null>(null);

  const [pendingPrompt, setPendingPrompt] = useState<PendingPromptAction | null>(null);
  const [pendingConfirm, setPendingConfirm] = useState<PendingConfirm | null>(null);

  // Modal states (Profile add/edit, KeepAlive rule add/edit, What's New changelog)
  const [addedSource, setAddedSource] = useState("");
  const [profileDialog, setProfileDialog] = useState<{
    open: boolean;
    editing: ProfileItem | null;
    home?: boolean;
    reconnectUser?: string;
    syncUser?: string;
    suggestedName?: string;
  }>({
    open: false,
    editing: null,
  });
  const [ruleDialog, setRuleDialog] = useState<{ open: boolean; editing: KeepAliveRule | null }>({
    open: false,
    editing: null,
  });
  return {
    qrOpen,
    setQrOpen,
    qrMode,
    setQrMode,
    qrProvider,
    setQrProvider,
    qrTargetUser,
    setQrTargetUser,
    qrBindIP,
    setQrBindIP,
    qrStatus,
    setQrStatus,
    qrPrompt,
    setQrPrompt,
    smsOpen,
    setSmsOpen,
    smsTargetUser,
    setSmsTargetUser,
    smsBindIP,
    setSmsBindIP,
    smsStatus,
    setSmsStatus,
    smsCaptcha,
    setSmsCaptcha,
    oneTimeDialog,
    setOneTimeDialog,
    pendingPrompt,
    setPendingPrompt,
    pendingConfirm,
    setPendingConfirm,
    addedSource,
    setAddedSource,
    profileDialog,
    setProfileDialog,
    ruleDialog,
    setRuleDialog,
  };
}
export function useWindowState() {
  const navigation = useNavigation();
  const { tab } = navigation;
  const dialogs = useDialogs();
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const { isDev, versionText } = uiVersion(auth);
  const [tokenInput, setTokenInput] = useState("");
  const [authError, setAuthError] = useState("");

  const [authRecovery, setAuthRecovery] = useState<AuthRecovery>();
  const coreRequest = useRef(0);
  const profileRequest = useRef(0);
  const [profileLoad, setProfileLoad] = useState<"loading" | "error" | "ready">("loading");
  useEffect(() => {
    try {
      localStorage.removeItem("ipgw_last_username");
    } catch {
      /* storage disabled */
    }
  }, []);
  const [profiles, setProfiles] = useState<ProfileItem[]>([]);
  const [selectedProfile, setSelectedProfile] = useState("");
  const followDefault = useRef(true);
  const selectProfile = (name: string) => {
    followDefault.current = false;
    setSelectedProfile(name);
  };
  const [keepAlive, setKeepAlive] = useState<KeepAliveSnapshot | null>(null);
  const defaultFollowers =
    keepAlive?.rules.filter((r) => r.rule.enabled && !r.rule.profile).map((r) => r.rule.name || r.rule.id) ?? [];
  const defaultImpact = defaultFollowers.length
    ? "更改默认配置将影响跟随默认项的自动重连规则，需重新确认。" + defaultFollowers.join("、")
    : "";
  const [activities, setActivities] = useState<ActivityEntry[]>([]);
  const [autostart, setAutostart] = useState<{ available: boolean; enabled: boolean } | null>(null);
  const [trayMode, setTrayMode] = useState<TrayModeStatus | null>(null);
  const [savingTrayMode, setSavingTrayMode] = useState(false);
  const [advancedSettingsOpen, setAdvancedSettingsOpen] = useState(false);
  const advancedSettingsTriggerRef = useRef<HTMLButtonElement>(null);
  const [prefs, setPrefs] = useState<Preferences>({
    silent_start: false,
    close_to_tray: true,
    default_qr_provider: "neu",
    log_level: "info",
    auto_check_update: true,
    confirm_before_logout: true,
  });
  const prefsEventRevision = useRef(0);
  const [systemInfo, setSystemInfo] = useState<SystemInfo | null>(null);
  const [logs, setLogs] = useState<LogSnapshot | null>(null);
  const [selfUpdate, setSelfUpdate] = useState<SelfUpdateStatus | null>(null);

  const [sessions, setSessions] = useState<OnlineSession[]>([]);
  const [sessionsLoading, setSessionsLoading] = useState(false);
  const [interfaces, setInterfaces] = useState<NetworkInterface[]>([]);
  const [scanResults, setScanResults] = useState<NetworkScanItem[]>([]);
  const [networkLoading, setNetworkLoading] = useState(false);

  const [updateCheck, setUpdateCheck] = useState<UIUpdateState | null>(null);
  const [updateChecking, setUpdateChecking] = useState(false);
  const updateRequestRef = useRef<Promise<UIUpdateState> | null>(null);

  const [busy, setBusy] = useState(false);
  const [logoutMenuOpen, setLogoutMenuOpen] = useState(false);
  const logoutMenuRef = useRef<HTMLDivElement | null>(null);
  const networkAutoScannedRef = useRef(false);
  const sessionsAutoLoadedRef = useRef(false);
  const [loggingOutBindIP, setLoggingOutBindIP] = useState<string | null>(null);
  const keepAliveEvents = useRef(0);
  const [triggeringRule, setTriggeringRule] = useState<string | null>(null);
  const [toast, setToast] = useState<ToastMessage | null>(null);
  const [historyTarget, setHistoryTarget] = useState("");
  useEffect(() => {
    if (tab !== "settings" || !auth?.authenticated) setHistoryTarget("");
  }, [tab, auth?.authenticated]);
  const [whatsNewOpen, setWhatsNewOpen] = useState(false);
  const [changelogLoading, setChangelogLoading] = useState(false);
  const [changelog, setChangelog] = useState<ChangelogResponse | null>(null);
  const [preferencesReady, setPreferencesReady] = useState(false);
  const [preview, setPreview] = useState<Preview>();
  const [billingIntro, setBillingIntro] = useState(false);
  const [introError, setIntroError] = useState(false);
  const logRequest = useRef(0);
  const changelogCheckedRef = useRef(false);

  const currentProfile = useMemo(
    () => profiles.find((p) => p.name === selectedProfile) ?? null,
    [profiles, selectedProfile],
  );

  const notify = useCallback((tone: "info" | "error", text: string, action?: ToastMessage["action"]) => {
    const next = { tone, text, action };
    setToast(next);
    window.setTimeout(() => setToast((cur) => (cur === next ? null : cur)), action ? 12000 : 5500);
  }, []);

  const gateway = useGatewayStatus(!!auth?.authenticated, selectedProfile, currentProfile, notify);
  const { status } = gateway;
  const localIPSet = useMemo(() => {
    const set = new Set<string>();
    for (const iface of interfaces) {
      if (iface.ip) set.add(iface.ip.trim());
    }
    if (status?.online_ip) set.add(status.online_ip.trim());
    return set;
  }, [interfaces, status?.online_ip]);

  const profileSelectOptions = useMemo(
    () =>
      profiles.map((p) => ({
        value: p.name,
        label: `${p.name} (${p.username})`,
        description: `${providerLabels[p.credential.provider]} · ${purposeLabels[purposeOf(p)]}${p.bind_ip ? ` · ${p.bind_ip}` : ""}${
          p.is_default ? " · 默认" : ""
        }`,
      })),
    [profiles],
  );

  function openHistorySettings(account = "") {
    setHistoryTarget(account);
    navigation.openSettingsSection();
  }
  const checkUIUpdate = useCallback(() => {
    if (!updateRequestRef.current) {
      updateRequestRef.current = api
        .checkUpdate()
        .then(uiUpdateState)
        .catch(
          (err: unknown): UIUpdateState => ({
            kind: "error",
            detail: err instanceof Error && err.message ? err.message : "请求失败",
          }),
        )
        .then((result) => {
          setUpdateCheck(result);
          return result;
        })
        .finally(() => {
          updateRequestRef.current = null;
        });
    }
    return updateRequestRef.current;
  }, []);

  useEffect(() => {
    setAdvancedSettingsOpen(false);
    if (!auth?.authenticated || !auth.desktop_mode || tab !== "settings") return;
    let canceled = false;
    setTrayMode(null);
    api
      .getTrayMode()
      .then((mode) => {
        if (!canceled) setTrayMode(mode);
      })
      .catch(() => {});
    return () => {
      canceled = true;
    };
  }, [auth?.authenticated, auth?.desktop_mode, tab]);

  const setDesktopMode = (mode: "full" | "mini") => {
    void api.windowAction("set_mode", undefined, { mode }).catch(() => {
      notify("error", "切换窗口模式失败");
    });
  };
  return {
    ...navigation,
    ...dialogs,
    auth,
    setAuth,
    isDev,
    versionText,
    tokenInput,
    setTokenInput,
    authError,
    setAuthError,
    ...gateway,
    authRecovery,
    setAuthRecovery,
    coreRequest,
    profileRequest,
    profileLoad,
    setProfileLoad,
    profiles,
    setProfiles,
    selectedProfile,
    setSelectedProfile,
    followDefault,
    selectProfile,
    keepAlive,
    setKeepAlive,
    defaultFollowers,
    defaultImpact,
    activities,
    setActivities,
    autostart,
    setAutostart,
    trayMode,
    setTrayMode,
    savingTrayMode,
    setSavingTrayMode,
    advancedSettingsOpen,
    setAdvancedSettingsOpen,
    advancedSettingsTriggerRef,
    prefs,
    setPrefs,
    prefsEventRevision,
    systemInfo,
    setSystemInfo,
    logs,
    setLogs,
    selfUpdate,
    setSelfUpdate,
    sessions,
    setSessions,
    sessionsLoading,
    setSessionsLoading,
    interfaces,
    setInterfaces,
    scanResults,
    setScanResults,
    networkLoading,
    setNetworkLoading,
    updateCheck,
    setUpdateCheck,
    updateChecking,
    setUpdateChecking,
    updateRequestRef,
    busy: busy || gateway.refreshing,
    setBusy,
    logoutMenuOpen,
    setLogoutMenuOpen,
    logoutMenuRef,
    networkAutoScannedRef,
    sessionsAutoLoadedRef,
    loggingOutBindIP,
    setLoggingOutBindIP,
    keepAliveEvents,
    triggeringRule,
    setTriggeringRule,
    toast,
    setToast,
    historyTarget,
    setHistoryTarget,
    whatsNewOpen,
    setWhatsNewOpen,
    changelogLoading,
    setChangelogLoading,
    changelog,
    setChangelog,
    preferencesReady,
    setPreferencesReady,
    preview,
    setPreview,
    billingIntro,
    setBillingIntro,
    introError,
    setIntroError,
    logRequest,
    changelogCheckedRef,
    currentProfile,
    localIPSet,
    profileSelectOptions,
    notify,
    openHistorySettings,
    checkUIUpdate,
    setDesktopMode,
  };
}
export type WindowState = ReturnType<typeof useWindowState>;
