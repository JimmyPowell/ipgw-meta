import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { CalendarDays } from "lucide-react";
import { deferred } from "../app/deferred";
import { GlobalDialogs } from "../app/GlobalDialogs";
import type { AppView } from "../app/useApplication";
import { TrafficHeatmap } from "../components/TrafficHeatmap";
import { Select, ToastBanner } from "../components/ui";
import { campusDay } from "../lib/history";
import type { ViewState } from "../lib/historyView";
import { annualCalendar, type CalendarMode } from "../lib/trends";
import { postHistory, type Stats } from "../lib/vault";

const send = (data: object) => window.parent.postMessage(data, location.origin);
const today = campusDay(new Date());
const currentYear = Number(today.slice(0, 4));
const years = [currentYear, currentYear - 1];
const modes = { day: "日", week: "周", cumulative: "月累计" };

// The parent only passes a calendar cell. Recreate the filter locally, using
// the same Sunday-based, year-clipped weeks as the chart.
export function billingView(view: ViewState, message: { mode?: unknown; date?: unknown }): ViewState {
  const { date, mode } = message;
  const next: ViewState = {
    ...view, kind: "usage", mode: mode === "week" || mode === "cumulative" ? mode : "day",
    collapsed: { ...view.collapsed, usage: false }, usageFocus: undefined,
  };
  if (typeof date !== "string" || date.length !== 10 || campusDay(date) !== date) return next;
  const year = Number(date.slice(0, 4));
  if (!years.includes(year)) return next;
  const cell = annualCalendar(year, [], next.mode).find(day => day.date === date);
  if (cell) {
    const monthEnd = new Date(Date.UTC(year, Number(date.slice(5, 7)), 0)).toISOString().slice(0, 10);
    next.usageFocus = { date, from: cell.from, to: next.mode === "cumulative" ? monthEnd : cell.to };
  }
  return next;
}

function DemoHeatmap({ app }: { app: AppView }) {
  const { activeHistory, vault } = app;
  const [date, setDate] = useState(today);
  const year = Number(date.slice(0, 4));
  const [mode, setMode] = useState<CalendarMode>("day");
  const [stats, setStats] = useState<Stats>();
  const [error, setError] = useState("");
  const [scroll, setScroll] = useState({});
  useEffect(() => {
    if (!activeHistory) return;
    let live = true;
    setError("");
    postHistory<Stats>("statistics", activeHistory, {
      filter: { kind: "usage", source: "combined", from: year + "-01-01", to: year + "-12-31" },
    }).then(result => {
      if (live) setStats(result);
    }).catch(() => {
      if (live) setError("未能读取演示流量");
    });
    return () => { live = false; };
  }, [activeHistory, year, vault.epoch]);
  useEffect(() => {
    send({ type: "ipgw-demo:heatmap", date, mode, open: false });
  }, [date, mode]);
  return (
    <section className="vault bg-card text-card-foreground p-4 min-[560px]:p-5">
      <div className="chart-head">
        <h2 className="hidden min-[460px]:flex items-center gap-2 text-sm font-semibold mr-auto">
          <CalendarDays size={17} className="text-teal-600 dark:text-teal-400" />上网流量
        </h2>
        <Select
          ariaLabel="年份" value={String(year)}
          options={years.map(y => ({ value: String(y), label: y + " 年" }))}
          onValueChange={y => {
            setStats(undefined);
            setScroll({});
            setDate(Number(y) === currentYear ? today : y + "-12-31");
          }}
        />
        <div className="v-switch">
          {(Object.keys(modes) as CalendarMode[]).map(m => (
            <button key={m} aria-pressed={mode === m} onClick={() => setMode(m)}>{modes[m]}</button>
          ))}
        </div>
      </div>
      <div className="chart-slot mt-2 h-[238px]">
        {error || vault.readError ? (
          <div className="chart-alert" role="alert">
            {error || vault.readError} <button onClick={vault.reload}>重试</button>
          </div>
        ) : !activeHistory && app.profileLoad === "ready" && !vault.loading ? (
          <p className="m-auto text-muted-foreground">请在客户端选择演示账号。</p>
        ) : activeHistory && stats ? (
          <TrafficHeatmap
            key={year} points={stats.points} year={year} mode={mode} scroll={scroll}
            initialDate={date} onSelect={setDate}
            onChoose={() => send({ type: "ipgw-demo:heatmap", date, mode, open: true })}
          />
        ) : <div className="chart-skeleton" role="status" aria-label="正在读取图表" />}
      </div>
    </section>
  );
}

const ReconnectPage = deferred(() => import("../pages/ReconnectPage").then(m => m.ReconnectPage));

// A fixed overlay cannot draw outside an iframe. Extend the same frame to the
// visible part of the page and keep the list at its original page coordinates.
function showRuleOverlay() {
  const frame = window.frameElement as HTMLIFrameElement | null;
  const card = frame?.parentElement;
  const host = card?.ownerDocument.defaultView;
  if (!frame || !host || card?.dataset.feature !== "network") return;
  const viewport = host.visualViewport;
  const header = host.document.querySelector(".page > header");
  const place = () => {
    const rect = card.getBoundingClientRect();
    const start = viewport?.offsetTop ?? 0;
    const top = Math.max(start, header?.getBoundingClientRect().bottom ?? 0);
    const height = start + (viewport?.height ?? host.innerHeight) - top;
    frame.style.setProperty("--rule-top", top - rect.top + "px");
    frame.style.setProperty("--rule-height", height + "px");
    document.documentElement.style.setProperty("--list-top", rect.top - top + "px");
    document.documentElement.style.setProperty("--rule-center", rect.top + rect.height / 2 - top + "px");
  };
  // The page remains visible. Only the card is blurred, and other controls
  // (including the full-screen simulator) stay inactive until dismissal.
  const blocked: HTMLElement[] = [];
  for (let node: HTMLElement = card; node.parentElement && node !== host.document.body; node = node.parentElement) {
    for (const sibling of node.parentElement.children) {
      if (sibling !== node && sibling instanceof host.HTMLElement && !sibling.inert) {
        sibling.inert = true;
        blocked.push(sibling);
      }
    }
  }
  frame.dataset.ruleDialog = host.innerWidth > host.document.documentElement.clientWidth ? "gutter" : "";
  place();
  const observer = new ResizeObserver(place);
  observer.observe(card);
  const controller = new AbortController();
  const { signal } = controller;
  host.addEventListener("pointerdown", event => event.preventDefault(), { capture: true, signal });
  host.addEventListener("resize", place, { signal });
  host.addEventListener("scroll", place, { signal });
  viewport?.addEventListener("resize", place, { signal });
  viewport?.addEventListener("scroll", place, { signal });
  return () => {
    observer.disconnect();
    controller.abort();
    delete frame.dataset.ruleDialog;
    frame.style.removeProperty("--rule-top");
    frame.style.removeProperty("--rule-height");
    document.documentElement.style.removeProperty("--list-top");
    document.documentElement.style.removeProperty("--rule-center");
    for (const sibling of blocked) sibling.inert = false;
  };
}

function DemoReconnect({ app }: { app: AppView }) {
  const dialog = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLElement>(null);
  const hiddenChecks = app.keepAlive?.rules.filter(item => !item.rule.enabled && item.last_check_at).length ?? 0;
  const open = app.ruleDialog.open || app.profileDialog.open || Boolean(app.pendingConfirm);
  useLayoutEffect(() => {
    if (!open) return;
    const restore = showRuleOverlay();
    const panel = dialog.current!;
    // A lazy form replaces its native loading dialog. Move focus back inside
    // after that handoff, without stealing focus from a select's portal.
    const focus = () => panel.focus({ preventScroll: true });
    const observer = new MutationObserver(focus);
    observer.observe(panel, { childList: true });
    focus();
    return () => {
      observer.disconnect();
      restore?.();
      // React removes inert from the trigger's ancestor after layout cleanup.
      queueMicrotask(() => trigger.current?.focus({ preventScroll: true }));
    };
  }, [open]);

  return (
    <section className="demo-reconnect">
      <div inert={open} onFocusCapture={event => { trigger.current = event.target; }}
        onClickCapture={event => { trigger.current = (event.target as Element).closest("button") ?? trigger.current; }}>
        <ReconnectPage app={app} />
        {/* Move each hidden timestamp's line and space-y-1 gap below the list.
            The real rule cards still collapse, and edits can resize the frame. */}
        <div aria-hidden="true" className="text-meta"
          style={{ height: `calc(${hiddenChecks} * (1lh + var(--spacing)))` }} />
      </div>
      {open && (
        <div className="demo-rule-dialog" ref={dialog} tabIndex={-1}
          role={app.profileDialog.open ? undefined : "dialog"}
          aria-modal={app.profileDialog.open ? undefined : true}
          aria-label={app.pendingConfirm?.title || "自动重连规则"}
          onKeyDown={event => {
            if (event.defaultPrevented || document.querySelector('[role="listbox"],dialog[open]')) return;
            if (event.key === "Tab") {
              const buttons = event.currentTarget.querySelectorAll<HTMLElement>('button:enabled, input:enabled, [tabindex="0"]');
              const first = buttons[0], last = buttons[buttons.length - 1];
              if (event.target === event.currentTarget || event.target === (event.shiftKey ? first : last)) {
                event.preventDefault();
                (event.shiftKey ? last : first)?.focus();
              }
              return;
            }
            if (event.key !== "Escape") return;
            event.preventDefault();
            if (app.pendingConfirm) app.setPendingConfirm(null);
            else if (app.profileDialog.open) app.setProfileDialog({ open: false, editing: null });
            else app.setRuleDialog({ open: false, editing: null });
          }}>
          <GlobalDialogs app={app} compact />
        </div>
      )}
      <ToastBanner toast={open && app.toast?.tone === "info" ? null : app.toast} onClose={() => app.setToast(null)} />
    </section>
  );
}

export function DemoFeature({ view, app }: { view: "heatmap" | "network"; app: AppView }) {
  const root = useRef<HTMLDivElement>(null);
  const awaitingRules = view === "network" && !app.keepAlive;
  useLayoutEffect(() => {
    if (awaitingRules) return;
    const node = root.current!;
    const observer = new ResizeObserver(() => {
      // The deferred placeholder measures 65% of this frame. Sending that back
      // to the host would shrink the frame on every tick until the list loads.
      if (view === "network" && !node.querySelector(".demo-reconnect h2")) return;
      const height = Math.ceil(node.getBoundingClientRect().height);
      if (height) send({ type: "ipgw-demo:height", height });
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [view, awaitingRules]);
  return (
    <div ref={root} className="bg-card text-card-foreground">
      {view === "heatmap" ? <DemoHeatmap app={app} /> : <DemoReconnect app={app} />}
    </div>
  );
}
