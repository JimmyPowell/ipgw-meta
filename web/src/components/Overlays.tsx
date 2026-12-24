import { autoUpdate, detectOverflow, offset, flip, shift, size, useFloating, type Middleware } from "@floating-ui/react-dom";
import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { HelpCircle, Info, X } from "lucide-react";
import { Button, DialogHost } from "./ui";

type Close = () => void;

export function Sheet({
  title,
  children,
  close,
  large = false,
}: {
  title: string;
  children: ReactNode;
  close: Close;
  large?: boolean;
}) {
  const el = useRef<HTMLDialogElement>(null);
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const id = useId();
  useLayoutEffect(() => {
    const node = el.current!;
    node.showModal();
    return () => node.close();
  }, []);
  return createPortal(
    <dialog
      ref={el}
      className={"ip-sheet vault" + (large ? " ip-sheet-wide" : "")}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === el.current) close();
      }}
      data-no-tab-swipe=""
    >
      <DialogHost.Provider value={host}>
        <div className="flex items-center justify-between border-b border-border px-5 py-3">
          <h2 className="font-semibold text-base" id={id}>
            {title}
          </h2>
          <Button size="icon" variant="ghost" aria-label="关闭" onClick={close}>
            <X size={17} />
          </Button>
        </div>
        {/* flex-1 has a 0% basis, which collapses the body in WebKit when the dialog height is auto. */}
        <div className="p-5 space-y-4 overflow-y-auto min-h-0 flex-auto">{children}</div>
        <div ref={setHost} />
      </DialogHost.Provider>
    </dialog>,
    document.body,
  );
}

// Shifting on both axes lets size() use the whole visual viewport.
const fittedPanel: Middleware[] = [
  flip({ padding: 10, crossAxis: false }),
  shift({ padding: 10, crossAxis: true }),
  size({
    padding: 10,
    apply({ elements, availableWidth, availableHeight }) {
      elements.floating.style.maxWidth = availableWidth + "px";
      elements.floating.style.maxHeight = availableHeight + "px";
    },
  }),
  {
    name: "centerHeightLimitedPanel",
    async fn(state) {
      const { left, right, top, bottom } = await detectOverflow(state, { padding: 10 });
      // Negative overflow is spare space. Stay anchored unless the height limit is reached.
      if (top + bottom < -1) return {};
      return { x: state.x + (left - right) / 2, y: state.y + (top - bottom) / 2 };
    },
  },
];

export function Float({
  anchor,
  close,
  children,
  enter,
  leave,
  id,
  soft,
  align = "top",
  focus = false,
  fitViewport = false,
}: {
  anchor: HTMLElement | SVGElement;
  close: Close;
  children: ReactNode;
  enter?: Close;
  leave?: Close;
  id?: string;
  soft?: boolean;
  align?: "top" | "bottom-end";
  focus?: boolean;
  fitViewport?: boolean;
}) {
  const { refs, floatingStyles } = useFloating({
    placement: align,
    strategy: "fixed",
    middleware: [offset(8), ...(fitViewport ? fittedPanel : [flip({ padding: 10 }), shift({ padding: 10 })])],
    whileElementsMounted: autoUpdate,
    elements: { reference: anchor },
  });
  const handler = useRef(close);
  handler.current = close;
  useLayoutEffect(() => {
    const node = refs.floating.current;
    if (focus) node?.querySelector<HTMLElement>("button:not(:disabled)")?.focus({ preventScroll: true });
    function outside(e: PointerEvent) {
      if (!anchor.contains(e.target as Node) && !node?.contains(e.target as Node)) handler.current();
    }
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        if (!soft) anchor.focus({ preventScroll: true });
        handler.current();
      }
    }
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("keydown", key, true);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("keydown", key, true);
    };
  }, [anchor, refs, focus, soft]);
  return createPortal(
    <div
      id={id}
      ref={refs.setFloating}
      style={floatingStyles}
      data-no-tab-swipe=""
      className={"ip-float " + (soft ? "ip-tip" : fitViewport ? "ip-fitted" : "")}
      role={soft ? "tooltip" : "dialog"}
      onMouseEnter={enter}
      onMouseLeave={leave}
      onClick={(e) => e.stopPropagation()}
    >
      {children}
    </div>,
    anchor.closest("dialog") ?? document.body,
  );
}

export function Help({
  trigger,
  children,
  info = false,
  label = "说明",
}: {
  children: ReactNode;
  info?: boolean;
  trigger?: string;
  label?: string;
}) {
  const id = useId();
  const ref = useRef<HTMLButtonElement>(null);
  const [mode, set] = useState<"hover" | "fixed" | null>(null);
  const timer = useRef(0);
  const stop = () => window.clearTimeout(timer.current);
  useEffect(() => stop, []);
  const close = () => {
    stop();
    set(null);
  };
  const leave = () => {
    stop();
    timer.current = window.setTimeout(() => set((m) => (m === "fixed" ? m : null)), 140);
  };
  return (
    <>
      <button
        ref={ref}
        type="button"
        className="help-trigger text-muted-foreground hover:text-foreground"
        aria-label={label}
        aria-expanded={!!mode}
        aria-describedby={mode ? id : undefined}
        onMouseEnter={() => {
          stop();
          timer.current = window.setTimeout(() => set((m) => m ?? "hover"), 100);
        }}
        onMouseLeave={leave}
        onFocus={(e) => {
          if (e.target.matches(":focus-visible")) set((m) => m ?? "hover");
        }}
        onBlur={leave}
        onClick={() => {
          stop();
          set((m) => (m === "fixed" ? null : "fixed"));
        }}
      >
        {trigger}{info ? <Info size={16} /> : <HelpCircle size={14} />}
      </button>
      {mode && ref.current && (
        <Float soft anchor={ref.current} close={close} enter={stop} leave={leave} id={id}>
          {children}
        </Float>
      )}
    </>
  );
}

export function Menu({
  label,
  button,
  children,
  className = "v-btn",
  disabled = false,
  fitViewport = false,
}: {
  label: string;
  button: ReactNode;
  children: (close: Close) => ReactNode;
  className?: string;
  disabled?: boolean;
  fitViewport?: boolean;
}) {
  const [anchor, set] = useState<HTMLButtonElement | null>(null);
  const close = useCallback(() => set(null), []);
  return (
    <>
      <button
        type="button"
        aria-label={label}
        className={className}
        disabled={disabled}
        aria-expanded={!!anchor}
        aria-haspopup="dialog"
        onClick={(e) => set(anchor ? null : e.currentTarget)}
      >
        {button}
      </button>
      {anchor && (
        <Float align="bottom-end" focus fitViewport={fitViewport} anchor={anchor} close={close}>
          {fitViewport ? children(close) : <div className="ip-menu">{children(close)}</div>}
        </Float>
      )}
    </>
  );
}
