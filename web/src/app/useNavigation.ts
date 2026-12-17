import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { MobileSwipeDirection } from "../lib/mobileSwipe";
import { groupForTab, type MobileGroupKey, type MobileTabKey as TabKey } from "../lib/mobileTabs";

type ThemeMode = "system" | "light" | "dark";
function applyTheme(mode: ThemeMode) {
  const root = document.documentElement;
  const dark =
    mode === "dark" || (mode === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  root.classList.toggle("dark", dark);
}
export function useNavigation() {
  const isTrayRoute = window.location.pathname === "/tray";

  const [theme, setTheme] = useState<ThemeMode>(
    () => (localStorage.getItem("ipgw_theme") as ThemeMode) || "system",
  );
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(
    () => localStorage.getItem("ipgw_sidebar_collapsed") === "1",
  );
  const [narrowViewport, setNarrowViewport] = useState<boolean>(
    () => typeof window !== "undefined" && window.matchMedia("(max-width: 919px)").matches,
  );
  const [mobileViewport, setMobileViewport] = useState<boolean>(
    () => typeof window !== "undefined" && window.matchMedia("(max-width: 639px)").matches,
  );
  const isMobilePreview = useMemo(
    () =>
      typeof window !== "undefined" && new URLSearchParams(window.location.search).get("preview") === "mobile",
    [],
  );
  const mainScrollRef = useRef<HTMLElement | null>(null);
  const mainTabContentRef = useRef<HTMLDivElement>(null);
  const swipeEntryRef = useRef<{ tab: TabKey; direction: MobileSwipeDirection } | null>(null);
  const groupLastTabRef = useRef<Record<MobileGroupKey, TabKey>>({
    status: "overview",
    config: "profiles",
    system: "settings",
  });
  const [tab, setTab] = useState<TabKey>("overview");
  const selectTab = useCallback((next: TabKey) => {
    swipeEntryRef.current = null;
    setTab(next);
  }, []);
  useEffect(() => {
    applyTheme(theme);
    localStorage.setItem("ipgw_theme", theme);
    if (theme !== "system") return;
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const listener = () => applyTheme("system");
    mq.addEventListener("change", listener);
    return () => mq.removeEventListener("change", listener);
  }, [theme]);

  useEffect(() => {
    const mq = window.matchMedia("(max-width: 919px)");
    const update = () => setNarrowViewport(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    const mq = window.matchMedia("(max-width: 639px)");
    const update = () => setMobileViewport(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    if (!mobileViewport && !isMobilePreview && tab === "about") {
      selectTab("settings");
    }
  }, [mobileViewport, isMobilePreview, tab, selectTab]);

  useLayoutEffect(() => {
    groupLastTabRef.current[groupForTab(tab)] = tab;
    mainScrollRef.current?.scrollTo({ top: 0 });

    const entry = swipeEntryRef.current;
    swipeEntryRef.current = null;
    if (entry?.tab !== tab || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

    const distance = entry.direction === "left" ? 12 : -12;
    const animation = mainTabContentRef.current?.animate?.(
      [{ transform: "translateX(" + distance + "px)" }, { transform: "translateX(0)" }],
      { duration: 160, easing: "ease-out" },
    );
    return () => animation?.cancel();
  }, [tab]);

  const [section, setSection] = useState<{ tab: TabKey; id: string; block: ScrollLogicalPosition } | null>(null);
  useLayoutEffect(() => {
    if (section && section.tab !== tab) setSection(null);
  }, [tab, section]);
  function openRule(id: string) {
    selectTab("reconnect");
    setSection({ tab: "reconnect", id: "keepalive-" + id, block: "center" });
  }
  function openSettingsSection() {
    selectTab("settings");
    setSection({ tab: "settings", id: "history-settings", block: "start" });
  }
  return {
    isTrayRoute,
    theme,
    setTheme,
    sidebarCollapsed,
    setSidebarCollapsed,
    narrowViewport,
    mobileViewport,
    isMobilePreview,
    mainScrollRef,
    mainTabContentRef,
    swipeEntryRef,
    groupLastTabRef,
    tab,
    setTab,
    selectTab,
    section,
    setSection,
    openRule,
    openSettingsSection,
  };
}
export function useSectionFocus({
  section,
  setSection,
}: Pick<ReturnType<typeof useNavigation>, "section" | "setSection">) {
  // The highlight outlives the navigation request but not the target page.
  const highlight = useRef<number>(undefined);
  useLayoutEffect(() => () => window.clearTimeout(highlight.current), []);

  // Run after the destination page mounts, including its first lazy load.
  useLayoutEffect(() => {
    if (!section) return;
    const frame = requestAnimationFrame(() => {
      const node = document.getElementById(section.id);
      node?.focus({ preventScroll: true });
      node?.scrollIntoView({ block: section.block });
      if (node?.id === "history-settings") {
        window.clearTimeout(highlight.current);
        node.dataset.highlight = "";
        highlight.current = window.setTimeout(() => {
          delete node.dataset.highlight;
        }, 2000);
      }
      setSection((current) => (current === section ? null : current));
    });
    return () => cancelAnimationFrame(frame);
  }, [section, setSection]);
}
