import { useCallback, useEffect, useRef } from "react";
import { api } from "../lib/api";
import { useMobileTabSwipe } from "../hooks/useMobileTabSwipe";
import type { MobileSwipeDirection } from "../lib/mobileSwipe";
import { neighboringMobileTab } from "../lib/mobileTabs";
import { type Preview } from "../components/WhatsNewModal";
import { type Core } from "../app/useCore";

export function useReleaseIntro(core: Core) {
  const {
    isTrayRoute,
    mobileViewport,
    isMobilePreview,
    mainScrollRef,
    swipeEntryRef,
    auth,
    isDev,
    versionText,
    tab,
    setTab,
    profileLoad,
    advancedSettingsOpen,
    prefs,
    systemInfo,
    logoutMenuOpen,
    qrOpen,
    smsOpen,
    oneTimeDialog,
    pendingPrompt,
    pendingConfirm,
    profileDialog,
    ruleDialog,
    whatsNewOpen,
    setWhatsNewOpen,
    setChangelogLoading,
    changelog,
    setChangelog,
    preferencesReady,
    preview,
    setPreview,
    setBillingIntro,
    introError,
    setIntroError,
    logRequest,
    changelogCheckedRef,
    notify,
    vault,
  } = core;
  const openReleaseNotes = useCallback(
    (simulation?: Preview) => {
      ++logRequest.current;
      setChangelog({ current_version: versionText, should_show_whats_new: false, releases: [] });
      setChangelogLoading(false);
      setPreview(simulation);
      setWhatsNewOpen(true);
    },
    [versionText],
  );

  const loadOlderReleases = async () => {
    const requestID = ++logRequest.current;
    setChangelogLoading(true);
    try {
      const { releases, error } = await api.getChangelog(false);
      if (requestID === logRequest.current) setChangelog((cur) => cur && { ...cur, releases, error });
    } catch {
      if (requestID === logRequest.current) setChangelog((cur) => cur && { ...cur, error: "请稍后重试" });
    } finally {
      if (requestID === logRequest.current) setChangelogLoading(false);
    }
  };

  const handleCloseWhatsNew = () => {
    ++logRequest.current;
    setWhatsNewOpen(false);
    setChangelog(null);
    setPreview(undefined);
    if (changelog?.claim && !preview && !isDev) {
      void api
        .markChangelogSeen("seen", changelog.claim)
        .catch(() => notify("error", "未能保存已读状态，下次启动将再次展示。"));
    }
  };

  function dismissBillingIntro() {
    setBillingIntro(false);
    void api
      .markChangelogSeen("dismiss_billing")
      .catch(() => notify("error", "未能保存账单引导偏好，下次可能再次展示。"));
  }

  const isMainMiniMode = !isTrayRoute && Boolean(auth?.desktop_mode) && prefs.window_mode === "mini";
  const isMobileLayout = (!auth?.desktop_mode && mobileViewport) || isMobilePreview;
  const overlayOpen =
    qrOpen ||
    smsOpen ||
    oneTimeDialog !== null ||
    pendingPrompt !== null ||
    pendingConfirm !== null ||
    profileDialog.open ||
    ruleDialog.open ||
    whatsNewOpen ||
    advancedSettingsOpen ||
    logoutMenuOpen;
  const historyConfigured = vault.list.some(
    (a) => !a.policy.archived && (a.policy.auto || Object.keys(a.policy.months).length > 0),
  );
  const introReady =
    auth?.authenticated &&
    preferencesReady &&
    !isTrayRoute &&
    !isMainMiniMode &&
    !overlayOpen &&
    !introError &&
    profileLoad === "ready" &&
    !vault.loading &&
    !vault.readError &&
    vault.storage === "ready" &&
    systemInfo?.data_directory_state !== "invalid";
  const readyRef = useRef(introReady);
  readyRef.current = introReady;
  useEffect(() => {
    if (!auth?.authenticated) {
      changelogCheckedRef.current = false;
      setWhatsNewOpen(false);
      setBillingIntro(false);
      setChangelog(null);
      return;
    }
    if (!introReady) return;
    let retry: number | undefined;
    let disposed = false;
    const later = (delay: number) => {
      changelogCheckedRef.current = false;
      if (!disposed) retry = window.setTimeout(check, delay);
    };
    const check = () => {
      if (document.hidden || changelogCheckedRef.current) return;
      window.clearTimeout(retry);
      changelogCheckedRef.current = true;
      if (isDev) {
        void api
          .claimDevPreview()
          .then(({ show, deferred }) => {
            if (deferred) later(3000);
            else if (show && readyRef.current) openReleaseNotes("startup");
          })
          .catch(() => {
            changelogCheckedRef.current = false;
            setIntroError(true);
          });
        return;
      }
      void api
        .getChangelog(true)
        .then((res) => {
          if (res.deferred || res.claimed_elsewhere) return later(res.deferred ? 3000 : 16000);
          if (!readyRef.current || document.hidden) {
            if (res.claim) void api.markChangelogSeen("release", res.claim).catch(() => {});
            later(1000);
            return;
          }
          setIntroError(false);
          setBillingIntro(!!res.billing_intro);
          if (res.should_show_whats_new && res.claim) {
            setPreview(undefined);
            setChangelog(res);
            setChangelogLoading(false);
            setWhatsNewOpen(true);
          }
        })
        .catch(() => {
          changelogCheckedRef.current = false;
          setIntroError(true);
        });
    };
    check();
    window.addEventListener("focus", check);
    document.addEventListener("visibilitychange", check);
    return () => {
      disposed = true;
      window.clearTimeout(retry);
      window.removeEventListener("focus", check);
      document.removeEventListener("visibilitychange", check);
    };
  }, [auth?.authenticated, introReady, isDev, openReleaseNotes, notify]);

  useEffect(() => {
    const id = changelog?.claim;
    if (!id || !whatsNewOpen) return;
    let live = true;
    const abandon = () => {
      if (!live) return;
      live = false;
      setWhatsNewOpen(false);
      setChangelog(null);
      changelogCheckedRef.current = false;
      void api.markChangelogSeen("release", id).catch(() => {});
    };
    const renew = () => {
      if (document.hidden) return abandon();
      void api.markChangelogSeen("renew", id).catch(abandon);
    };
    const timer = window.setInterval(renew, 15000);
    window.addEventListener("pagehide", abandon);
    document.addEventListener("visibilitychange", renew);
    if (isMainMiniMode) abandon();
    return () => {
      live = false;
      window.clearInterval(timer);
      window.removeEventListener("pagehide", abandon);
      document.removeEventListener("visibilitychange", renew);
    };
  }, [changelog?.claim, whatsNewOpen, isMainMiniMode]);

  const handleMobileSwipe = useCallback(
    (direction: MobileSwipeDirection) => {
      const next = neighboringMobileTab(tab, direction);
      if (!next) return;
      swipeEntryRef.current = { tab: next, direction };
      setTab(next);
    },
    [tab],
  );
  useMobileTabSwipe({
    contentRef: mainScrollRef,
    enabled:
      isMobileLayout &&
      !isTrayRoute &&
      !isMainMiniMode &&
      !overlayOpen &&
      Boolean(auth && (!auth.auth_required || auth.authenticated)),
    activeTab: tab,
    onSwipe: handleMobileSwipe,
  });

  return {
    openReleaseNotes,
    loadOlderReleases,
    handleCloseWhatsNew,
    dismissBillingIntro,
    isMainMiniMode,
    isMobileLayout,
    historyConfigured,
  };
}
