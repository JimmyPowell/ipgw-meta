import { canAutoQuery, verifiedLogin } from "../lib/credentials";
import { useEffect } from "react";
import { api, type QRProvider } from "../lib/api";
import { type OneTimeMode } from "../components/OneTimeLoginDialog";
import { type Core } from "../app/useCore";

export function useLoginActions(core: Core) {
  const {
    isTrayRoute,
    auth,
    tab,
    status,
    setStatus,
    setStatusError,
    selectedProfile,
    prefs,
    setPrefs,
    prefsEventRevision,
    interfaces,
    setBusy,
    setLogoutMenuOpen,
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
    setSmsOpen,
    setSmsTargetUser,
    setSmsBindIP,
    setSmsStatus,
    setSmsCaptcha,
    setOneTimeDialog,
    setPendingConfirm,
    currentProfile,
    notify,
    loadCoreData,
    refreshStatus,
    runWithPromptIfNeeded,
    history,
    account,
  } = core;
  const executeLogin = async (
    method: "password" | "key" | "qr",
    forceSwitch = false,
    password?: string,
    providerOverride?: QRProvider,
    expectedUsernameOverride?: string,
    bindIPOverride?: string,
    forceRefresh = false,
  ) => {
    setBusy(true);
    try {
      const activeQRProvider = providerOverride ?? qrProvider;
      if (method === "qr") {
        const nextTargetUser = expectedUsernameOverride || currentProfile?.username || "";
        const canReuseLocal =
          !forceRefresh &&
          qrMode === "login" &&
          qrStatus?.state === "waiting_scan" &&
          qrPrompt !== null &&
          qrPrompt.provider === activeQRProvider &&
          qrTargetUser === nextTargetUser &&
          qrBindIP === bindIPOverride &&
          (!qrPrompt.expires_at || new Date(qrPrompt.expires_at).getTime() > Date.now() + 2000);

        setQrMode("login");
        setQrTargetUser(nextTargetUser);
        setQrBindIP(bindIPOverride);
        if (!canReuseLocal) {
          setQrPrompt(null);
          setQrStatus({
            state: "starting",
            provider: activeQRProvider,
            message: "正在初始化扫码登录…",
          });
        }
        setQrOpen(true);
      }
      const res = await api.login({
        profile: expectedUsernameOverride ? undefined : selectedProfile || undefined,
        expected_username: expectedUsernameOverride,
        bind_ip: bindIPOverride,
        method,
        qr_provider: method === "qr" ? activeQRProvider : undefined,
        force_refresh: method === "qr" && forceRefresh ? true : undefined,
        switch: forceSwitch,
        password,
      });
      if (method !== "qr") {
        if (res.status) {
          setStatus(res.status);
          setStatusError("");
        }
        if (res.outcome === "already_online") {
          const onlineUser = res.status?.username || expectedUsernameOverride || currentProfile?.username || "";
          notify(
            "info",
            onlineUser ? `账号 ${onlineUser} 当前已在线，无需重复登录` : "当前账号已在线，无需重复登录",
          );
        } else {
          notify("info", `登录成功 (${res.outcome || "ok"})`);
        }
      }
      return res;
    } catch (e) {
      if (method === "qr") setQrOpen(false);
      notify("error", e instanceof Error ? e.message : "登录失败");
    } finally {
      setBusy(false);
    }
  };

  const startDashboardQRFetch = async (providerOverride?: QRProvider) => {
    const activeQRProvider = providerOverride ?? qrProvider;
    setQrMode("dashboard");
    setQrTargetUser(currentProfile?.username || "");
    setQrBindIP(undefined);
    setQrPrompt(null);
    setQrStatus({
      state: "starting",
      provider: activeQRProvider,
      message: "正在初始化自助服务扫码认证…",
    });
    setQrOpen(true);
    try {
      await api.startDashboardQR({
        profile: selectedProfile || undefined,
        qr_provider: activeQRProvider,
      });
    } catch (e) {
      setQrOpen(false);
      notify("error", e instanceof Error ? e.message : "启动自助服务扫码失败");
    }
  };

  const handleChangeQRProvider = (next: QRProvider) => {
    setQrProvider(next);
    localStorage.setItem("ipgw_qr_provider", next);
    if (qrMode === "dashboard") {
      void startDashboardQRFetch(next);
    } else {
      const overrideUser = selectedProfile ? undefined : qrTargetUser || undefined;
      void executeLogin("qr", false, undefined, next, overrideUser, qrBindIP, true);
    }
  };

  const handleRefreshQR = () => {
    if (qrMode === "dashboard") {
      void startDashboardQRFetch(qrProvider);
    } else {
      const overrideUser = selectedProfile ? undefined : qrTargetUser || undefined;
      void executeLogin("qr", false, undefined, qrProvider, overrideUser, qrBindIP, true);
    }
  };

  const handleStartSMSLogin = async (expectedUsernameOverride?: string, bindIPOverride?: string) => {
    if (!auth?.secure_credential_transport) {
      notify("error", "局域网明文 HTTP 禁止短信登录，请通过本机回环或 HTTPS 访问");
      return;
    }
    let resolvedOverride = expectedUsernameOverride;
    if (!resolvedOverride && !selectedProfile) {
      setOneTimeDialog({ mode: "sms", bindIP: bindIPOverride });
      return;
    }
    const targetUser = resolvedOverride || currentProfile?.username || "";
    if (!bindIPOverride && status?.session === "online" && targetUser && status.username === targetUser) {
      notify("info", `账号 ${targetUser} 当前已在线，无需重复登录`);
      return;
    }
    setSmsTargetUser(targetUser);
    setSmsBindIP(bindIPOverride);
    setSmsCaptcha(null);
    setSmsStatus({ state: "starting", message: "正在获取官方图形验证码…" });
    setSmsOpen(true);
    try {
      await api.startSMSLogin({
        profile: resolvedOverride ? undefined : selectedProfile || undefined,
        expected_username: resolvedOverride,
        bind_ip: bindIPOverride,
      });
    } catch (e) {
      setSmsOpen(false);
      notify("error", e instanceof Error ? e.message : "启动短信登录失败");
    }
  };

  // Do not open self-service while displaying saved bills.
  useEffect(() => {
    if (
      tab !== "overview" ||
      isTrayRoute ||
      !auth?.authenticated ||
      status?.session !== "online" ||
      status.summary ||
      account ||
      !currentProfile ||
      !canAutoQuery(currentProfile) ||
      (status.username && currentProfile.username !== status.username)
    )
      return;
    void history.summary(undefined, false, true);
  }, [
    tab,
    isTrayRoute,
    auth?.authenticated,
    status?.session,
    status?.summary,
    status?.username,
    account,
    history.scope,
    currentProfile?.purpose,
    currentProfile?.keyring_sync,
  ]);

  const handleLoginClick = (method: "password" | "key" | "qr") => {
    if (!selectedProfile) {
      if ((method === "password" || method === "key") && !auth?.secure_credential_transport) {
        notify("error", "当前连接不允许输入密码或 IPGW Key。请使用 HTTPS、本机回环地址或扫码登录。");
        return;
      }
      setOneTimeDialog({ mode: method });
      return;
    }
    if (status?.session === "online" && currentProfile?.username && status.username === currentProfile.username) {
      notify("info", `账号 ${status.username} 当前已在线，无需重复登录`);
      return;
    }
    if (method === "qr") {
      void executeLogin("qr");
      return;
    }
    runWithPromptIfNeeded(
      method === "key" ? "IPGW Key 登录" : "校园网登录",
      async (pw) => {
        await executeLogin(method, false, pw);
      },
      method,
    );
  };

  const handleOneTimeSubmit = async (payload: {
    mode: OneTimeMode;
    username: string;
    secret?: string;
    bindIP?: string;
    rememberAsProfile?: boolean;
    profileName?: string;
  }) => {
    setOneTimeDialog(null);

    if (payload.mode === "sms") {
      await handleStartSMSLogin(payload.username, payload.bindIP);
      return;
    }
    if (payload.mode === "qr") {
      if (!payload.bindIP && status?.session === "online" && status.username === payload.username) {
        notify("info", `账号 ${payload.username} 当前已在线，无需重复扫码`);
        return;
      }
      await executeLogin("qr", false, undefined, undefined, payload.username, payload.bindIP);
      return;
    }

    const result = await executeLogin(
      payload.mode,
      false,
      payload.secret,
      undefined,
      payload.username,
      payload.bindIP,
    );
    if (!result) return;
    if (!verifiedLogin(result.outcome, result.status, payload.username)) {
      if (payload.rememberAsProfile)
        notify(
          "info",
          result.outcome === "already_online"
            ? "账号已在线，本次未验证凭据，未保存配置。"
            : "未确认登录结果，未保存配置。",
        );
      return;
    }
    if (payload.rememberAsProfile && payload.secret && payload.profileName) {
      try {
        await api.upsertProfile({
          name: payload.profileName,
          create_only: true,
          purpose: payload.mode,
          username: payload.username,
          provider: auth?.desktop_mode ? "keyring" : "file",
          reference: "",
          secret: payload.secret,
          bind_ip: payload.bindIP,
          default_if_first: true,
        });
        await loadCoreData();
        notify("info", `已保存账号配置 ${payload.profileName}`);
      } catch (e) {
        notify("error", `登录已完成，但保存账号配置失败：${e instanceof Error ? e.message : "未知错误"}`);
      }
    }
  };

  const executeLogoutTarget = async (bindIP?: string, targetLabel?: string) => {
    setBusy(true);
    try {
      const res = await api.logout(bindIP ? undefined : selectedProfile || undefined, bindIP);
      if (!bindIP && res.status) {
        setStatus(res.status);
        setStatusError("");
      } else {
        void refreshStatus();
      }
      notify("info", `${targetLabel ? `${targetLabel} ` : ""}已注销 (${res.outcome})`);
    } catch (e) {
      notify("error", e instanceof Error ? e.message : "注销失败");
    } finally {
      setBusy(false);
    }
  };

  const executeLogoutAll = async () => {
    setBusy(true);
    try {
      const res = await api.logoutAll();
      if (res.status) {
        setStatus(res.status);
        setStatusError("");
      }
      if (res.failed === 0) {
        notify("info", `本机全部注销完成（${res.succeeded}/${res.total}）`);
      } else if (res.succeeded > 0) {
        notify("error", `部分网卡注销失败（成功 ${res.succeeded}/${res.total}，失败 ${res.failed}）`);
      } else {
        notify("error", `全部注销失败（0/${res.total}）`);
      }
    } catch (e) {
      notify("error", e instanceof Error ? e.message : "全部注销失败");
    } finally {
      setBusy(false);
    }
  };

  const maybeDisableLogoutConfirm = async (dontAskAgain?: boolean) => {
    if (!dontAskAgain) return;
    const prefsRevision = prefsEventRevision.current;
    try {
      const saved = await api.updatePreferences({ ...prefs, confirm_before_logout: false });
      if (prefsRevision === prefsEventRevision.current) setPrefs(saved);
    } catch {
      // Ignore preference save error so logout still completes.
    }
  };

  const requestLogoutWithConfirm = (bindIP?: string, targetLabel?: string) => {
    setLogoutMenuOpen(false);
    const label = targetLabel || (bindIP ? `网卡 ${bindIP}` : "默认路由");
    if (prefs.confirm_before_logout === false) {
      void executeLogoutTarget(bindIP, label);
      return;
    }
    setPendingConfirm({
      title: `确认注销「${label}」？`,
      description: bindIP
        ? `将仅注销绑定网卡 ${label} 的校园网网关会话。`
        : "将注销当前默认路由的校园网网关会话，操作后该路由将断开校园网。",
      confirmLabel: "确认注销",
      destructive: true,
      dontAskAgainLabel: "不再提醒（可在「设置与安全」中重新开启）",
      run: async (dontAskAgain) => {
        await maybeDisableLogoutConfirm(dontAskAgain);
        await executeLogoutTarget(bindIP, label);
      },
    });
  };

  const requestLogoutAllWithConfirm = () => {
    setLogoutMenuOpen(false);
    if (prefs.confirm_before_logout === false) {
      void executeLogoutAll();
      return;
    }
    const countDesc = interfaces.length > 0 ? `本机全部 ${interfaces.length} 张活跃 IPv4 网卡` : "本机默认路由";
    setPendingConfirm({
      title: "确认执行本机全部注销？",
      description: `将逐一对${countDesc}执行校园网网关注销（不影响其他手机/电脑等远端设备的会话）。`,
      confirmLabel: "确认全部注销",
      destructive: true,
      dontAskAgainLabel: "不再提醒（可在「设置与安全」中重新开启）",
      run: async (dontAskAgain) => {
        await maybeDisableLogoutConfirm(dontAskAgain);
        await executeLogoutAll();
      },
    });
  };

  return {
    executeLogin,
    startDashboardQRFetch,
    handleChangeQRProvider,
    handleRefreshQR,
    handleStartSMSLogin,
    handleLoginClick,
    handleOneTimeSubmit,
    executeLogoutTarget,
    requestLogoutWithConfirm,
    requestLogoutAllWithConfirm,
  };
}
