import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Settings, SlidersHorizontal, Wifi } from "lucide-react";

import { groupForTab, MOBILE_NAV_GROUPS, type MobileGroupKey, type MobileTabKey } from "../lib/mobileTabs";

const groupIcons: Record<MobileGroupKey, React.ReactNode> = {
  status: <Wifi className="h-[21px] w-[21px]" />,
  config: <SlidersHorizontal className="h-[21px] w-[21px]" />,
  system: <Settings className="h-[21px] w-[21px]" />,
};

function useMobileBottomAvoidance(): boolean {
  const [needsGestureAvoidance, setNeedsGestureAvoidance] = useState(false);
  const minHeightRef = useRef<number>(
    typeof window !== "undefined" ? window.innerHeight : 0
  );

  useEffect(() => {
    if (typeof window === "undefined") return;

    const standaloneMQ = window.matchMedia(
      "(display-mode: standalone), (display-mode: fullscreen)"
    );

    const evaluate = () => {
      const h = window.innerHeight;
      if (h > 0 && (minHeightRef.current === 0 || h < minHeightRef.current)) {
        minHeightRef.current = h;
      }
      const isFullscreenOrPWA =
        standaloneMQ.matches ||
        Boolean(document.fullscreenElement) ||
        Boolean((navigator as Navigator & { standalone?: boolean }).standalone);
      const toolbarCollapsed =
        minHeightRef.current > 0 && h - minHeightRef.current >= 36;
      setNeedsGestureAvoidance(isFullscreenOrPWA || toolbarCollapsed);
    };

    evaluate();
    window.addEventListener("resize", evaluate);
    document.addEventListener("fullscreenchange", evaluate);
    standaloneMQ.addEventListener("change", evaluate);
    window.visualViewport?.addEventListener("resize", evaluate);

    return () => {
      window.removeEventListener("resize", evaluate);
      document.removeEventListener("fullscreenchange", evaluate);
      standaloneMQ.removeEventListener("change", evaluate);
      window.visualViewport?.removeEventListener("resize", evaluate);
    };
  }, []);

  return needsGestureAvoidance;
}

export function MobileTopBar({
  activeTab,
  onSelectTab,
  hasUpdate,
}: {
  activeTab: MobileTabKey;
  onSelectTab: (tab: MobileTabKey) => void;
  hasUpdate: boolean;
}) {
  const activeGroupKey = groupForTab(activeTab);
  const activeGroup = MOBILE_NAV_GROUPS.find((g) => g.key === activeGroupKey) ?? MOBILE_NAV_GROUPS[0];

  const rowRef = useRef<HTMLDivElement>(null);
  const activeButtonRef = useRef<HTMLButtonElement>(null);

  useLayoutEffect(() => {
    const row = rowRef.current;
    const button = activeButtonRef.current;
    if (!row || !button) return;

    const reveal = () => {
      const viewport = row.getBoundingClientRect();
      const selected = button.getBoundingClientRect();
      if (selected.left < viewport.left) row.scrollLeft += selected.left - viewport.left;
      else if (selected.right > viewport.right) row.scrollLeft += selected.right - viewport.right;
    };

    reveal();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(reveal);
    observer.observe(row);
    observer.observe(button);
    return () => observer.disconnect();
  }, [activeTab]);

  return (
    <header className="safe-top-bar fixed top-0 left-0 right-0 z-30 pointer-events-none">
      {/* Extended progressive-blur immersive backdrop: stays solid behind title text, fades smoothly lower down */}
      <div className="harmony-topbar-bg absolute inset-0 -bottom-9 pointer-events-none" />

      <div ref={rowRef} className="relative z-10 pointer-events-auto flex h-[56px] items-end gap-5 px-4 pb-3 overflow-x-auto">
        {activeGroup.tabs.map((item) => {
          const active = item.key === activeTab;
          return (
            <button
              key={item.key}
              ref={active ? activeButtonRef : undefined}
              type="button"
              aria-current={active ? "page" : undefined}
              onClick={() => onSelectTab(item.key)}
              className={`relative inline-flex items-end shrink-0 whitespace-nowrap leading-none transition-all duration-200 cursor-pointer select-none ${
                active
                  ? "text-[26px] font-bold tracking-tight text-foreground"
                  : "text-[18px] font-medium text-muted-foreground/80 hover:text-foreground"
              }`}
            >
              <span>{item.label}</span>
              {item.key === "about" && hasUpdate && (
                <span className="pointer-events-none absolute -top-0.5 -right-2 h-1.5 w-1.5 rounded-full bg-amber-500" />
              )}
            </button>
          );
        })}
      </div>
    </header>
  );
}

export function MobileBottomDock({
  activeTab,
  onSelectGroup,
  hasUpdate,
}: {
  activeTab: MobileTabKey;
  onSelectGroup: (group: MobileGroupKey) => void;
  hasUpdate: boolean;
}) {
  const needsGestureAvoidance = useMobileBottomAvoidance();
  const activeGroupKey = groupForTab(activeTab);
  const activeIdx = Math.max(
    0,
    MOBILE_NAV_GROUPS.findIndex((g) => g.key === activeGroupKey)
  );
  const count = MOBILE_NAV_GROUPS.length;

  const trackRef = useRef<HTMLDivElement | null>(null);
  const longPressTimerRef = useRef<number | null>(null);
  const pointerIdRef = useRef<number | null>(null);
  const startXRef = useRef(0);
  const trackMetricsRef = useRef({ left: 0, width: 1 });
  const dragActiveRef = useRef(false);
  const hoverIdxRef = useRef(activeIdx);

  const [dragging, setDragging] = useState(false);
  const [dragLeftPx, setDragLeftPx] = useState<number | null>(null);
  const [hoverIdx, setHoverIdx] = useState<number>(activeIdx);

  useEffect(() => {
    if (!dragging) {
      setHoverIdx(activeIdx);
      hoverIdxRef.current = activeIdx;
    }
  }, [activeIdx, dragging]);

  useEffect(() => {
    return () => {
      if (longPressTimerRef.current !== null) {
        window.clearTimeout(longPressTimerRef.current);
      }
    };
  }, []);

  const clearLongPress = () => {
    if (longPressTimerRef.current !== null) {
      window.clearTimeout(longPressTimerRef.current);
      longPressTimerRef.current = null;
    }
  };

  const updateDragPosition = (clientX: number) => {
    const { left, width } = trackMetricsRef.current;
    if (width <= 0) return;
    const slotW = width / count;
    const relX = clientX - left;
    const clampedLeft = Math.max(0, Math.min(width - slotW, relX - slotW / 2));
    const idx = Math.max(0, Math.min(count - 1, Math.floor(relX / slotW)));
    setDragLeftPx(clampedLeft);
    if (idx !== hoverIdxRef.current) {
      hoverIdxRef.current = idx;
      setHoverIdx(idx);
      if (typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
        navigator.vibrate(8);
      }
    }
  };

  const handlePointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 && e.pointerType === "mouse") return;
    const track = trackRef.current;
    if (!track) return;
    const rect = track.getBoundingClientRect();
    trackMetricsRef.current = { left: rect.left, width: rect.width };
    pointerIdRef.current = e.pointerId;
    startXRef.current = e.clientX;
    dragActiveRef.current = false;

    try {
      track.setPointerCapture(e.pointerId);
    } catch {
      // Ignore if pointer capture is unsupported.
    }

    const downX = e.clientX;
    clearLongPress();
    longPressTimerRef.current = window.setTimeout(() => {
      dragActiveRef.current = true;
      setDragging(true);
      updateDragPosition(downX);
      if (typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
        navigator.vibrate(10);
      }
    }, 140);
  };

  const handlePointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (pointerIdRef.current !== e.pointerId) return;
    if (!dragActiveRef.current && Math.abs(e.clientX - startXRef.current) > 5) {
      clearLongPress();
      dragActiveRef.current = true;
      setDragging(true);
    }
    if (dragActiveRef.current) {
      updateDragPosition(e.clientX);
    }
  };

  const finishPointer = (e: React.PointerEvent<HTMLDivElement>, cancelled: boolean) => {
    if (pointerIdRef.current !== e.pointerId) return;
    clearLongPress();
    pointerIdRef.current = null;

    const track = trackRef.current;
    if (track) {
      try {
        if (track.hasPointerCapture(e.pointerId)) {
          track.releasePointerCapture(e.pointerId);
        }
      } catch {
        // Ignore release errors.
      }
    }

    const wasDragging = dragActiveRef.current;
    dragActiveRef.current = false;
    setDragging(false);
    setDragLeftPx(null);

    if (cancelled) return;

    if (wasDragging) {
      const target = MOBILE_NAV_GROUPS[hoverIdxRef.current];
      if (target) onSelectGroup(target.key);
    } else {
      const { left, width } = trackMetricsRef.current;
      const idx = Math.max(0, Math.min(count - 1, Math.floor(((e.clientX - left) / width) * count)));
      const target = MOBILE_NAV_GROUPS[idx];
      if (target) onSelectGroup(target.key);
    }
  };

  const highlightedIdx = dragging ? hoverIdx : activeIdx;
  const pillStyle: React.CSSProperties =
    dragging && dragLeftPx !== null
      ? {
          width: `calc(100% / ${count})`,
          transform: `translate3d(${dragLeftPx}px, 0, 0) scale(1.04)`,
          transition: "transform 38ms linear, background 160ms ease",
        }
      : {
          width: `calc(100% / ${count})`,
          transform: `translate3d(${activeIdx * 100}%, 0, 0) scale(1)`,
          transition: "transform 340ms cubic-bezier(0.32, 0.72, 0, 1), background 200ms ease",
        };

  const bottomOffset = needsGestureAvoidance
    ? "max(28px, env(safe-area-inset-bottom, 0px))"
    : "max(12px, env(safe-area-inset-bottom, 0px))";

  return (
    <nav
      aria-label="主导航"
      style={{ bottom: bottomOffset }}
      className="fixed left-1/2 -translate-x-1/2 z-40 w-[min(calc(100%-4rem),204px)] transition-[bottom] duration-200"
    >
      <div className="apple-liquid-dock rounded-full p-1">
        <div
          ref={trackRef}
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={(e) => finishPointer(e, false)}
          onPointerCancel={(e) => finishPointer(e, true)}
          className="relative grid grid-cols-3 touch-none select-none"
        >
          {/* Soft borderless active / scrubbing capsule strictly aligned to 1/3 slot */}
          <div
            aria-hidden="true"
            style={pillStyle}
            className={`pointer-events-none absolute top-0 bottom-0 left-0 rounded-full will-change-transform ${
              dragging ? "apple-liquid-pill-dragging" : "apple-liquid-pill"
            }`}
          />

          {MOBILE_NAV_GROUPS.map((group, idx) => {
            const active = idx === highlightedIdx;
            return (
              <button
                key={group.key}
                type="button"
                aria-current={idx === activeIdx ? "page" : undefined}
                onClick={(e) => {
                  if (e.detail === 0) onSelectGroup(group.key);
                }}
                className={`relative z-10 flex h-[44px] flex-col items-center justify-center gap-0.5 rounded-full transition-colors duration-150 cursor-pointer select-none ${
                  active
                    ? "text-[#007AFF] dark:text-[#4ca6ff] font-semibold"
                    : "text-foreground/70 dark:text-foreground/75 hover:text-foreground"
                }`}
              >
                <span
                  className={`relative transition-transform duration-150 ${
                    active && dragging ? "scale-110" : ""
                  }`}
                >
                  {groupIcons[group.key]}
                  {group.key === "system" && hasUpdate && (
                    <span className="absolute -top-0.5 -right-1 h-2 w-2 rounded-full bg-amber-500 ring-2 ring-background/80" />
                  )}
                </span>
                <span className="text-meta leading-none">{group.label}</span>
              </button>
            );
          })}
        </div>
      </div>
    </nav>
  );
}
