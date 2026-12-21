import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { BatteryFull, Maximize, Minimize, Monitor, Mouse, RotateCcw, Scan, Signal, Smartphone, Terminal, Wifi, X } from "lucide-react";
import { routePreviewScroll } from "./scrollFocus";
import { bindDemoWheel } from "./demoWheel";
import { requestedTab } from "./demoScene";
import type { Parsed, Reply } from "./cliEngine";
import { XtermCli } from "./XtermCli";
import { storeKey } from "../../releases";

const url = "/app-demo/demo.html";
const wideLayout = "(min-width: 1024px)";
const handset = "(max-width: 639px), (pointer: coarse) and (max-width: 1023px) and (max-height: 639px)";
const scenes = [
  { label: "桌面", short: "桌面", tab: "desktop", icon: Monitor },
  { label: "命令行", short: "终端", tab: "cli", icon: Terminal },
  { label: "移动 WebUI", short: "移动 Web", tab: "mobile", icon: Smartphone },
] as const;
type View = typeof scenes[number]["tab"];
function defaultView(): View {
  return matchMedia(wideLayout).matches ? "desktop" : "mobile";
}

const featureTitles: Record<string, string> = {
  heatmap: "全年流量热力图", network: "多网卡独立重连", tray: "快控面板预览",
};

function featureFrames() {
  return document.querySelectorAll<HTMLIFrameElement>("[data-feature] iframe");
}

function sendTheme(frame: HTMLIFrameElement | null) {
  const theme = document.documentElement.dataset.theme === "dark" ? "dark" : "light";
  frame?.contentWindow?.postMessage({ type: "ipgw-demo:theme", theme }, location.origin);
}

function usePhoneFullscreen(mobile: boolean) {
  const stage = useRef<HTMLDivElement>(null);
  const [compact, setCompact] = useState(false);
  const [available, setAvailable] = useState(false);
  const [immersive, setImmersive] = useState(false);
  const [failed, setFailed] = useState(false);
  const flat = mobile && compact;

  // The top-level viewport controls display-cutout reporting, not the WebUI iframe.
  useLayoutEffect(() => {
    if (!flat) return;
    const viewport = document.querySelector<HTMLMetaElement>('meta[name="viewport"]');
    if (!viewport) return;
    const original = viewport.content;
    viewport.content = /viewport-fit\s*=/i.test(original)
      ? original.replace(/viewport-fit\s*=\s*[^,;\s]+/i, "viewport-fit=cover")
      : original + ", viewport-fit=cover";
    return () => { viewport.content = original; };
  }, [flat]);

  useEffect(() => {
    const screen = matchMedia(handset);
    const sync = () => {
      setCompact(screen.matches);
      setAvailable(document.fullscreenEnabled && !!stage.current?.requestFullscreen && !!document.exitFullscreen);
      setImmersive(document.fullscreenElement === stage.current);
    };
    sync();
    screen.addEventListener("change", sync);
    document.addEventListener("fullscreenchange", sync);
    return () => {
      screen.removeEventListener("change", sync);
      document.removeEventListener("fullscreenchange", sync);
    };
  }, []);

  useEffect(() => {
    if (flat) return;
    setFailed(false);
    if (immersive && document.fullscreenElement === stage.current) {
      void document.exitFullscreen().catch(() => setFailed(true));
    }
  }, [flat, immersive]);

  useEffect(() => {
    if (!failed) return;
    const timer = window.setTimeout(() => setFailed(false), 3200);
    return () => window.clearTimeout(timer);
  }, [failed]);

  async function toggle() {
    setFailed(false);
    try {
      if (document.fullscreenElement === stage.current) await document.exitFullscreen();
      else await stage.current?.requestFullscreen();
    } catch {
      setFailed(true);
    }
  }
  return { stage, flat, available, immersive, failed, toggle };
}

export function SimulatorShowcase({ documentTab, dismiss }: {
  documentTab?: string;
  dismiss?: () => void;
}) {
  const desktop = useRef<HTMLIFrameElement>(null);
  const phone = useRef<HTMLIFrameElement>(null);
  const tray = useRef<HTMLIFrameElement>(null);
  const trayButton = useRef<HTMLButtonElement>(null);
  const expandButton = useRef<HTMLButtonElement>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const terminalWindow = useRef<HTMLDivElement>(null);
  const [generation, setGeneration] = useState(0);
  const [ready, setReady] = useState(false);
  const [failed, setFailed] = useState(false);
  const [active, setActive] = useState<View>("desktop");
  const [engaged, engage] = useState<View>();
  const selection = useRef<{ date: string; mode: string } | undefined>(undefined);
  const [hosts, setHosts] = useState<HTMLElement[]>([]);
  const [trayOpen, setTrayOpen] = useState(false);
  const [online, setOnline] = useState(false);
  const [homeExpanded, setExpanded] = useState(false);
  const expanded = dismiss ? !!documentTab : homeExpanded;
  const fullscreen = usePhoneFullscreen(expanded && active === "mobile");
  const { flat, immersive, stage } = fullscreen;

  // Keep the same document and navigation state when the case disappears.
  const syncPhone = useCallback(() => {
    const root = phone.current?.contentDocument?.documentElement;
    if (!root || !stage.current) return;
    root.classList.toggle("phone-preview", !flat);
    root.classList.toggle("phone-flat", flat);
    root.classList.toggle("phone-immersive", flat && immersive);
    // The frame draws under the cutout. Only its controls need the host's inset.
    if (flat && immersive) root.style.setProperty("--phone-top", getComputedStyle(stage.current).paddingTop);
    else root.style.removeProperty("--phone-top");
  }, [flat, immersive, stage]);
  useLayoutEffect(() => {
    syncPhone();
    if (!flat || !immersive || !stage.current) return;
    // Safe-area changes also resize the host's content box without a rotation.
    const observer = new ResizeObserver(syncPhone);
    observer.observe(stage.current);
    // The exit button overlays the app, which can use a different theme.
    const host = stage.current;
    const root = phone.current?.contentDocument?.documentElement;
    const syncScheme = () => {
      if (root) host.style.setProperty("--phone-scheme", getComputedStyle(root).colorScheme);
    };
    const themeObserver = new MutationObserver(syncScheme);
    if (root) themeObserver.observe(root, { attributes: true, attributeFilter: ["class"] });
    syncScheme();
    return () => {
      observer.disconnect();
      themeObserver.disconnect();
      host.style.removeProperty("--phone-scheme");
    };
  }, [flat, immersive, syncPhone, stage]);
  const paused = !!dismiss && !expanded;
  const [pendingScene, setPendingScene] = useState<string>();
  // Mount the frames after hydration so that the first ready message is observed.
  useEffect(() => {
    setGeneration(1);
    if (dismiss) return;
    const breakpoint = matchMedia(wideLayout);
    const sync = () => {
      engage(undefined);
      setActive(defaultView());
    };
    sync();
    setHosts(Array.from(document.querySelectorAll<HTMLElement>("[data-feature]")));
    breakpoint.addEventListener("change", sync);
    return () => breakpoint.removeEventListener("change", sync);
  }, [dismiss]);

  useEffect(() => {
    if (dismiss || expanded || !generation) return;
    const demo = terminalWindow.current?.closest<HTMLElement>("#demo");
    if (demo) return bindDemoWheel(demo);
  }, [dismiss, expanded, generation]);

  // Preserve the desktop navigation on narrow screens. Beyond the comfortable
  // scaling limit the outer case scrolls sideways instead of switching to mobile.
  useEffect(() => {
    const desktopBox = desktop.current?.parentElement;
    const phoneBox = phone.current?.parentElement;
    if (!desktopBox || !phoneBox) return;
    const observer = new ResizeObserver(entries => {
      for (const { target, contentRect } of entries) {
        const scale = target === phoneBox ? contentRect.width / 440
          : Math.max(.72, Math.min(1, contentRect.width / 960));
        if (scale > 0) (target as HTMLElement).style.setProperty("--scale", String(scale));
      }
    });
    observer.observe(desktopBox);
    observer.observe(phoneBox);
    return () => observer.disconnect();
  }, [generation]);

  useEffect(() => {
    if (dismiss) return;
    // Plain #demo links scroll to the stage. Only specific tasks open a view.
    const links = document.querySelectorAll<HTMLAnchorElement>('a[href="#demo"][data-scene]');
    const open = (event: MouseEvent) => {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      engage(undefined);
      const link = event.currentTarget as HTMLAnchorElement;
      returnFocus.current = link;
      setPendingScene(link.dataset.scene);
      setExpanded(true);
    };
    const launch = (event: Event) => {
      const tab = requestedTab(event);
      if (!tab) return;
      engage(undefined);
      returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      setPendingScene(tab);
      setExpanded(true);
    };
    links.forEach(link => link.addEventListener("click", open));
    window.addEventListener("ipgw:demo", launch);
    return () => {
      links.forEach(link => link.removeEventListener("click", open));
      window.removeEventListener("ipgw:demo", launch);
    };
  }, [dismiss]);

  const scene = dismiss ? documentTab : pendingScene;
  useEffect(() => {
    if (!dismiss) return;
    for (const frame of [desktop.current, phone.current, tray.current]) {
      frame?.contentWindow?.postMessage({ type: "ipgw-demo:pause", paused }, location.origin);
    }
  }, [dismiss, paused, ready]);

  useEffect(() => {
    if (!expanded || !ready || !scene) return;
    setTrayOpen(scene === "tray");
    if (scene === "cli" || scene === "mobile") setActive(scene);
    else {
      setActive("desktop");
      const detail = returnFocus.current?.hasAttribute("data-detail") ? selection.current : undefined;
      if (scene !== "tray") desktop.current?.contentWindow?.postMessage({
        type: "ipgw-demo:navigate", tab: scene, ...detail,
      }, location.origin);
    }
    setPendingScene(undefined);
  }, [expanded, ready, scene]);

  useEffect(() => {
    if (!expanded) return;
    if (dismiss) {
      // showModal restores the original document control when the dialog closes.
      if (documentTab === "cli" && active === "cli") focusInput();
      else expandButton.current?.focus({ preventScroll: true });
      return;
    }
    if (returnFocus.current?.dataset.scene !== "cli") expandButton.current?.focus({ preventScroll: true });
    return () => {
      // A link inside the navigation closes its panel on activation.
      let target = returnFocus.current ?? expandButton.current;
      if (target?.closest(".home-nav") && !target.getClientRects().length) {
        const panel = target.closest(".nav-panel");
        const trigger = panel?.previousElementSibling;
        target = trigger instanceof HTMLElement && trigger.getClientRects().length
          ? trigger : document.querySelector<HTMLElement>("#menu");
      }
      target?.focus({ preventScroll: true });
      returnFocus.current = null;
    };
  }, [expanded, dismiss]);

  useEffect(() => {
    if (ready) return;
    const timeout = setTimeout(() => setFailed(true), 12000);
    return () => clearTimeout(timeout);
  }, [ready, generation]);

  useEffect(() => {
    const escape = () => {
      if (paused) return;
      if (document.fullscreenElement === fullscreen.stage.current) {
        void fullscreen.toggle();
        return;
      }
      engage(undefined);
      if (trayOpen) { setTrayOpen(false); trayButton.current?.focus({ preventScroll: true }); }
      else if (dismiss) dismiss();
      else { setPendingScene(undefined); setExpanded(false); }
    };
    function receive(event: MessageEvent) {
      if (event.origin !== location.origin || !event.source) return;
      const { type, snapshot, date, mode, height, open } = event.data ?? {};
      const client = event.source === phone.current?.contentWindow ? "mobile"
        : event.source === desktop.current?.contentWindow ? "desktop" : undefined;
      if (!client && event.source !== tray.current?.contentWindow) {
        const frame = Array.from(featureFrames()).find(item => item.contentWindow === event.source);
        if (!frame) return;
        const feature = frame.parentElement?.dataset.feature;
        if (type === "ipgw-demo:height" && Number.isFinite(height) && height > 0 && height < 16000) {
          // Keep the rule list's place even while its frame extends beyond it.
          const card = feature === "network" ? frame.parentElement! : frame;
          card.style.height = Math.ceil(height) + "px";
        }
        if (type === "ipgw-demo:heatmap" && feature === "heatmap" && /^\d{4}-\d{2}-\d{2}$/.test(date)
          && ["day", "week", "cumulative"].includes(mode)) {
          selection.current = { date, mode };
          if (open) document.querySelector<HTMLAnchorElement>("[data-detail]")?.click();
        }
        if (type === "ipgw-demo:open-dashboard" && feature === "tray") {
          returnFocus.current = frame;
          setActive("desktop"); setExpanded(true);
        }
        if (type === "ipgw-demo:focus") { setTrayOpen(false); engage(undefined); }
        if (type === "ipgw-demo:ready") sendTheme(frame);
        return;
      }
      if (type === "ipgw-demo:ready") {
        sendTheme(client === "desktop" ? desktop.current : client === "mobile" ? phone.current : tray.current);
        if (paused) (event.source as Window).postMessage({ type: "ipgw-demo:pause", paused }, location.origin);
        if (client === "desktop") { setReady(true); setFailed(false); }
      } else if (type === "ipgw-demo:state" && client === "desktop" && typeof snapshot?.online === "boolean") {
        setOnline(snapshot.online);
      } else if (type === "ipgw-demo:open-dashboard") {
        setTrayOpen(false); setActive("desktop");
        desktop.current?.focus({ preventScroll: true });
      } else if (type === "ipgw-demo:escape") escape();
      else if (type === "ipgw-demo:focus" && client) {
        setTrayOpen(false);
        setActive(client);
      }
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || paused) return;
      if (expanded) event.preventDefault();
      escape();
    };
    const outside = (event: PointerEvent) => {
      if (!(event.target instanceof Element)) return;
      if (!event.target.closest(".tray-control")) setTrayOpen(false);
      if (!event.target.closest(".demo-window, .release-scroll")) engage(undefined);
    };
    window.addEventListener("message", receive);
    // xterm handles Escape itself during the bubble phase.
    window.addEventListener("keydown", onKey, true);
    document.addEventListener("pointerdown", outside);
    const observer = new MutationObserver(() => { sendTheme(desktop.current); sendTheme(phone.current); sendTheme(tray.current);
      featureFrames().forEach(sendTheme);
    });
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    return () => {
      window.removeEventListener("message", receive);
      window.removeEventListener("keydown", onKey, true);
      document.removeEventListener("pointerdown", outside);
      observer.disconnect();
    };
  }, [trayOpen, expanded, paused, dismiss]);

  const request = useCallback(async ({ command, request: options }: Parsed): Promise<Reply> => {
    const target = desktop.current?.contentWindow;
    if (!target) throw new Error("演示尚未就绪");
    const { port1, port2 } = new MessageChannel();
    try {
      return await new Promise<Reply>((resolve, reject) => {
        const timeout = window.setTimeout(() => reject(new Error("演示响应超时")), 5000);
        port1.onmessage = ({ data }) => {
          clearTimeout(timeout);
          if (data?.command === command && data.data) resolve(data);
          else reject(new Error(data?.error || "演示请求失败"));
        };
        target.postMessage({ type: "ipgw-demo:cli", command, ...options }, location.origin, [port2]);
      });
    } finally {
      port1.close();
      port2.close();
    }
  }, []);

  function focusInput() {
    const box = terminalWindow.current;
    // While xterm is loading its host transfers focus to the textarea on mount.
    const target = box?.querySelector("textarea") ?? box?.querySelector<HTMLElement>(".terminal-body > div");
    target?.focus({ preventScroll: true });
  }

  // The frame can still be hidden when the scene request arrives. Wait for
  // React to show it, without taking focus away from a shortcut or a link.
  useEffect(() => {
    if (active === "cli" && !terminalWindow.current?.contains(document.activeElement)) focusInput();
  }, [active]);

  function navigate(next: View) {
    engage(undefined);
    setTrayOpen(false);
    setActive(next);
    if (next === "cli" && active === "cli") focusInput();
  }

  function listen(frame: HTMLIFrameElement, client: View) {
    sendTheme(frame);
    routePreviewScroll(frame);
    const inner = frame.contentWindow;
    if (!inner) return;
    let tapping = false;
    inner.addEventListener("pointerdown", event => {
      tapping = event.pointerType !== "mouse";
    }, true);
    inner.addEventListener("click", () => {
      engage(tapping ? client : undefined);
    }, true);
  }

  function interaction(view: View) {
    return {
      "data-engaged": engaged === view,
      "data-selected": active === view,
    };
  }

  function reset() {
    sessionStorage.removeItem(storeKey);
    localStorage.removeItem("ipgw_sidebar_collapsed");
    selection.current = undefined;
    engage(undefined);
    setActive(dismiss ? "desktop" : defaultView()); setTrayOpen(false);
    reloadFrames();
  }

  function reloadFrames() {
    setFailed(false); setReady(false);
    setGeneration(value => value + 1);
  }

  function toggleFullscreen() {
    engage(undefined);
    setTrayOpen(false);
    if (dismiss) dismiss();
    else {
      setPendingScene(undefined);
      setExpanded(value => !value);
    }
  }

  const trayStatus = online ? "在线" : "离线";
  return <div ref={stage} className="simulator" data-expanded={expanded} data-active={active}
    data-flat={flat || undefined} data-immersive={immersive || undefined}>
    {expanded && !flat && <button type="button" className="close-demo" aria-label="关闭全屏体验"
      title="退出全屏 (Esc)" onClick={toggleFullscreen}><X size={21}/></button>}
    <div className="demo-bar">
      <div role="group" aria-label="演示视图" className="scenes">
        {scenes.map(({ label, short, tab: value, icon: Icon }) => <button type="button" key={value}
          aria-label={label} title={label}
          aria-pressed={active === value}
          disabled={!ready} onClick={() => navigate(value)}><Icon size={17}/>
          <span>{label}</span>
          <small>{short}</small></button>)}
      </div>
      <div className="demo-tools">
        <div className="tray-control">
          <button type="button" ref={trayButton} disabled={!ready} className="tray-button" aria-expanded={trayOpen}
            aria-label="快控面板" title={"快控面板 · " + trayStatus} onClick={() => {
              if (!trayOpen) engage(undefined);
              setTrayOpen(value => !value);
            }}>
            <span data-online={online}></span>{flat ? "快控" : "快控面板"}
          </button>
          {trayOpen && <div className="tray-popover">
            <iframe ref={tray} src={url + "?view=tray"} title="快控面板" onLoad={() => sendTheme(tray.current)} />
          </div>}
        </div>
        <button type="button" title="重置演示" aria-label="重置演示" onClick={reset}><RotateCcw size={16}/></button>
        {flat && (fullscreen.available || immersive) && <button type="button" className="immersive-toggle"
          title={immersive ? "退出沉浸全屏" : "沉浸全屏"} aria-label={immersive ? "退出沉浸全屏" : "沉浸全屏"}
          onClick={fullscreen.toggle}>
          {immersive ? <Minimize size={19}/> : <><Scan size={17}/>沉浸全屏</>}
        </button>}
        <button type="button" ref={expandButton} title={expanded ? "退出全屏" : "全屏体验"} aria-label={expanded ? "退出全屏" : "全屏体验"}
          onClick={toggleFullscreen}>
          {flat ? <X size={19}/> : expanded ? <><Minimize size={17}/><span className="exit-label">退出全屏</span></> : <Maximize size={17}/>}
        </button>
      </div>
    </div>
    <div className="demo-window">
      <div ref={terminalWindow} className="terminal-window" {...interaction("cli")}
        onClick={event => {
          setActive("cli");
          engage(event.nativeEvent instanceof PointerEvent && event.nativeEvent.pointerType === "touch" ? "cli" : undefined);
        }}
        onFocus={e => { if (e.target.matches(":focus-visible")) setActive("cli"); }}>
        <XtermCli key={generation} ready={ready} paused={paused} selected={active === "cli"} request={request}/>
      </div>
      <div className="desktop-window" {...interaction("desktop")}>
        <div className="desktop-screen">{generation > 0 && <iframe key={generation} ref={desktop} src={url} title="IPGW-Meta 客户端交互演示"
          onLoad={e => listen(e.currentTarget, "desktop")} />}</div>
        {!ready && <div className="demo-cover" role="status">
          {failed ? <button type="button" onClick={reloadFrames}><RotateCcw size={18}/>演示未能加载，点击重试</button> : "正在加载交互演示…"}
        </div>}
      </div>
      {generation > 0 && <div className="phone-window" {...interaction("mobile")}>
        <div className="phone-status" aria-hidden="true">
          <span>9:41</span>
          <span className="phone-camera" />
          <span className="phone-indicators"><Signal/><Wifi/><BatteryFull/></span>
        </div>
        <div className="phone-screen">
          <iframe key={generation} ref={phone} src={url + "?view=mobile&preview=mobile"} title="IPGW-Meta 手机 WebUI 演示"
            onLoad={e => { syncPhone(); listen(e.currentTarget, "mobile"); }} />
        </div>
        <div className="phone-gesture" aria-hidden="true" />
      </div>}
    </div>
    {flat && fullscreen.failed && <p className="fullscreen-error" role="status">
      {immersive ? "请通过浏览器退出全屏" : "浏览器未允许沉浸全屏，可继续体验"}
    </p>}
    <p className="demo-note">
      {engaged && !expanded && <button className="release-scroll" onClick={() => engage(undefined)}>退出交互</button>}
      {!expanded && <span className="wheel-hint"><Mouse size={14} aria-hidden="true"/>演示区完整显示后，移入窗口滚动内容，移出后滚动网页。</span>}
      <span>移动 WebUI 通过手机浏览器访问，无需安装 App。</span>
      <span>离线模拟，请勿输入个人信息。</span>
    </p>
    {hosts.map(host => {
      const feature = host.dataset.feature!;
      return createPortal(<iframe key={generation} loading="lazy" title={featureTitles[feature]}
        src={url + "?view=" + feature} onLoad={e => {
          sendTheme(e.currentTarget);
          routePreviewScroll(e.currentTarget);
        }} />, host, feature);
    })}
  </div>;
}
export default SimulatorShowcase;
