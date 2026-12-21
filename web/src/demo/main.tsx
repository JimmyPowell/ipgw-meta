import { useEffect, useLayoutEffect } from "react";
import { createRoot } from "react-dom/client";
import { AppShell } from "../app/AppShell";
import { CompactWindow } from "../app/CompactWindow";
import { useApplication, type AppView } from "../app/useApplication";
import { runDemoCommand } from "./cli";
import { InvalidInput } from "./errors";
import "../index.css";
import "./preview.css";
import { DemoFeature, billingView } from "./Features";
import { installMockBackend, protectedRuleIds } from "./mockServer";

const view = new URLSearchParams(location.search).get("view");
const tray = view === "tray";
if (view === "mobile") document.documentElement.classList.add("phone-preview");
const send = (message: object) => window.parent.postMessage(message, location.origin);
const scenes = ["overview", "account", "sessions", "reconnect", "network"] as const;

function Demo() {
  const model = useApplication();
  const { auth, notify, setTheme, selectTab, selectedProfile, profileLoad } = model;

  useLayoutEffect(() => {
    // The published app uses native dialogs and portals. Only allow free text in
    // local filters. Never ask a website visitor to type a credential.
    function protect() {
      for (const input of document.querySelectorAll<HTMLInputElement>("input:not([readonly])")) {
        if (!["text", "tel", "password", "email", "url"].includes(input.type)) continue;
        if (input.closest(".history-search") || input.placeholder === "过滤日志关键词…") continue;
        input.readOnly = true;
        input.autocomplete = "off";
        input.title = "演示模式仅使用预设资料";
        input.placeholder = "演示模式下不可输入";
      }
    }
    const observer = new MutationObserver(protect);
    observer.observe(document.body, { subtree: true, childList: true });
    protect();
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    function sync(event: Event) {
      const next = (event as CustomEvent).detail;
      model.setProfiles(next.profiles);
      model.followDefault.current = false;
      model.setSelectedProfile(next.selected);
      model.setPrefs(next.preferences);
      model.setQrProvider(next.preferences.default_qr_provider);
      model.setLogs(next.logs);
      model.setAutostart(next.autostart);
    }
    const notice = (event: Event) => notify("info", (event as CustomEvent<string>).detail);
    window.addEventListener("ipgw-demo:settings", sync);
    window.addEventListener("ipgw-demo:notice", notice);
    return () => {
      window.removeEventListener("ipgw-demo:settings", sync);
      window.removeEventListener("ipgw-demo:notice", notice);
    };
  }, [notify]);

  useEffect(() => {
    let billing: MutationObserver | undefined;
    async function receive(event: MessageEvent) {
      if (event.origin !== location.origin || event.source !== window.parent) return;
      const msg = event.data;
      if (msg?.type === "ipgw-demo:theme" && ["light", "dark"].includes(msg.theme)) setTheme(msg.theme);
      if (view && view !== "mobile") return;
      if (msg?.type === "ipgw-demo:navigate" && scenes.includes(msg.tab)) {
        billing?.disconnect();
        selectTab(msg.tab);
        // The shortcut points at the charts. Normal app navigation still starts at the summary.
        if (msg.tab === "account") {
          model.setHistoryView(current => billingView(current, msg));
          const reveal = () => {
            const scroller = model.mainScrollRef.current;
            const section = scroller?.querySelector(".vault");
            if (!scroller || !section) return;
            billing?.disconnect();
            scroller.scrollTop += section.getBoundingClientRect().top - scroller.getBoundingClientRect().top
              - parseFloat(getComputedStyle(scroller).paddingTop) - 14;
          };
          billing = new MutationObserver(reveal);
          billing.observe(document.body, { childList: true, subtree: true });
          reveal();
        } else model.mainScrollRef.current?.scrollTo({ top: 0 });
      }
      const port = event.ports[0];
      if (msg?.type !== "ipgw-demo:cli" || !port) return;
      try {
        port.postMessage(await runDemoCommand(msg, selectedProfile || undefined));
      } catch (cause) {
        port.postMessage({ error: cause instanceof InvalidInput ? cause.message : "演示请求未完成，请核对命令和设备编号" });
      } finally {
        port.close();
      }
    }
    window.addEventListener("message", receive);
    return () => {
      window.removeEventListener("message", receive);
      billing?.disconnect();
    };
  }, [selectedProfile, selectTab, setTheme, model.isMainMiniMode]);

  useEffect(() => {
    // The host replies with its theme. Navigation must not reset a local choice.
    if (auth?.authenticated && profileLoad === "ready") send({ type: "ipgw-demo:ready" });
  }, [auth?.authenticated, profileLoad]);

  // The website hosts the app in a separate document. Let the app consume
  // Escape for its own overlays before passing it to the outer full-screen UI.
  useEffect(() => {
    if (view && !tray && view !== "mobile") return;
    function escape(event: KeyboardEvent) {
      if (event.key !== "Escape" || event.defaultPrevented || event.isComposing ||
          document.querySelector('dialog[open],[role="listbox"]')) return;
      if (model.pendingConfirm) model.setPendingConfirm(null);
      else if (model.pendingPrompt) model.setPendingPrompt(null);
      else if (model.profileDialog.open) model.setProfileDialog({ open: false, editing: null });
      else if (model.ruleDialog.open) model.setRuleDialog({ open: false, editing: null });
      else if (model.oneTimeDialog) model.setOneTimeDialog(null);
      else if (model.qrOpen) model.setQrOpen(false);
      else if (!document.querySelector('[role="dialog"], .safe-bottom-sheet')) send({ type: "ipgw-demo:escape" });
      event.preventDefault();
    }
    window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, [model]);

  if (!auth?.authenticated) return <p role="status">正在加载演示…</p>;
  const mobile = !tray && (model.mobileViewport || model.isMobilePreview);
  const app: AppView = {
    ...model, auth: { ...auth, desktop_mode: !mobile },
    protectedRuleIds,
    isTrayRoute: tray, isMainMiniMode: false, isMobileLayout: mobile,
    selectProfile: name => window.dispatchEvent(new CustomEvent("ipgw-demo:select", { detail: name })),
    setOneTimeDialog: choice => {
      if (!choice) return model.setOneTimeDialog(null);
      if (typeof choice !== "function" && choice.mode === "qr") return void model.executeLogin("qr");
      notify("info", "演示不接收个人资料。请使用预设账号的托管登录或模拟扫码。");
    },
  };
  if (view === "heatmap" || view === "network") return <DemoFeature view={view} app={app} />;
  return <>
    {tray ? <CompactWindow app={app} allowDetach={false} /> : <AppShell app={app} windowControls={false} />}
    {app.qrOpen && app.qrStatus?.state === "waiting_scan" &&
      <div role="status" className="demo-qr fixed inset-x-0 top-0 z-[200] bg-emerald-800 text-white text-center text-sm py-2 pointer-events-none">
        仅作演示，无需扫码，稍后自动完成
      </div>}
  </>;
}

installMockBackend();
window.addEventListener("click", () => send({ type: "ipgw-demo:focus" }), true);
window.addEventListener("focusin", e => {
  if (e.target instanceof Element && e.target.matches(":focus-visible")) send({ type: "ipgw-demo:focus" });
});
createRoot(document.getElementById("root")!).render(<Demo />);
