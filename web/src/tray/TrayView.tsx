import React, { useCallback, useEffect, useRef } from "react";
import {
  ExternalLink,
  LogIn,
  LogOut,
  Maximize2,
  Pin,
  PinOff,
  QrCode,
  RefreshCw,
  ShieldCheck,
  X,
} from "lucide-react";
import type { GatewayStatus, KeepAliveSnapshot, ProfileItem } from "../lib/api";
import { Badge, Button, Switch } from "../components/ui";
import { formatBytes, formatDuration } from "../lib/utils";

const TEAR_OFF_THRESHOLD_PX = 6;

function isHeaderControl(target: EventTarget) {
  return target instanceof Element && Boolean(target.closest("button, a, input, select"));
}

export function TrayView({
  variant = "popover",
  status,
  profiles,
  selectedProfile,
  onSelectProfile,
  keepAlive,
  busy,
  alwaysOnTop = false,
  onToggleAlwaysOnTop,
  onStartDrag,
  onDetachDrag,
  onDetachDrop,
  onExpandFull,
  onCloseWindow,
  onRefresh,
  onLogin,
  onQRLogin,
  onLogout,
  onToggleKeepAlive,
}: {
  variant?: "popover" | "mini";
  status: GatewayStatus | null;
  profiles: ProfileItem[];
  selectedProfile: string;
  onSelectProfile: (name: string) => void;
  keepAlive: KeepAliveSnapshot | null;
  busy: boolean;
  alwaysOnTop?: boolean;
  onToggleAlwaysOnTop?: (enabled: boolean) => void;
  onStartDrag?: () => void;
  onDetachDrag?: (anchorX: number, anchorY: number) => void;
  onDetachDrop?: (dx: number, dy: number) => void;
  onExpandFull?: () => void;
  onCloseWindow?: () => void;
  onRefresh: () => void;
  onLogin: () => void;
  onQRLogin: () => void;
  onLogout: () => void;
  onToggleKeepAlive: (enabled: boolean) => void;
}) {
  const online = status?.session === "online";
  const isMini = variant === "mini";
  const canTearOff = !isMini && Boolean(onDetachDrag || onDetachDrop);
  const gestureCleanup = useRef<(() => void) | null>(null);

  const cancelGesture = useCallback(() => {
    const cleanup = gestureCleanup.current;
    gestureCleanup.current = null;
    cleanup?.();
  }, []);

  useEffect(() => cancelGesture, [canTearOff, cancelGesture]);

  const handlePointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!canTearOff || !e.isPrimary || e.button !== 0 || isHeaderControl(e.target)) return;
    cancelGesture();
    const { currentTarget: header, pointerId, clientX, clientY } = e;
    const moveEvent = onDetachDrag ? "mousemove" : "pointermove";
    const upEvent = onDetachDrag ? "mouseup" : "pointerup";
    let crossedThreshold = false;

    const isCurrentPointer = (event: MouseEvent) =>
      !("pointerId" in event) || event.pointerId === pointerId;
    const onMove = (event: MouseEvent) => {
      if (!isCurrentPointer(event)) return;
      if ((event.buttons & 1) === 0) {
        cancelGesture();
        return;
      }
      const dx = event.clientX - clientX;
      const dy = event.clientY - clientY;
      if (crossedThreshold || Math.hypot(dx, dy) < TEAR_OFF_THRESHOLD_PX) return;
      crossedThreshold = true;
      onDetachDrag?.(Math.round(clientX), Math.round(clientY));
    };
    const onUp = (event: MouseEvent) => {
      if (!isCurrentPointer(event)) return;
      cancelGesture();
      const dx = event.clientX - clientX;
      const dy = event.clientY - clientY;
      if ((!onDetachDrag && crossedThreshold) || Math.hypot(dx, dy) >= TEAR_OFF_THRESHOLD_PX) {
        onDetachDrop?.(Math.round(dx), Math.round(dy));
      }
    };
    const onCancel = (event: PointerEvent) => {
      if (event.pointerId === pointerId) cancelGesture();
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") cancelGesture();
    };

    // Windows takes over the original press for its native move loop.
    if (!onDetachDrag) header.setPointerCapture(pointerId);
    window.addEventListener(moveEvent, onMove);
    window.addEventListener(upEvent, onUp);
    window.addEventListener("pointercancel", onCancel);
    window.addEventListener("blur", cancelGesture);
    window.addEventListener("keydown", onKeyDown);
    header.addEventListener("lostpointercapture", onCancel);
    gestureCleanup.current = () => {
      window.removeEventListener(moveEvent, onMove);
      window.removeEventListener(upEvent, onUp);
      window.removeEventListener("pointercancel", onCancel);
      window.removeEventListener("blur", cancelGesture);
      window.removeEventListener("keydown", onKeyDown);
      header.removeEventListener("lostpointercapture", onCancel);
      if (header.hasPointerCapture(pointerId)) header.releasePointerCapture(pointerId);
    };
  };

  const handleExpandClick = async () => {
    if (onExpandFull) {
      onExpandFull();
      return;
    }
    try {
      const res = await fetch("/api/v1/desktop/open-dashboard", {
        method: "POST",
        credentials: "same-origin",
      });
      const body = (await res.json().catch(() => null)) as {
        ok?: boolean;
        data?: { handled?: boolean };
      } | null;
      if (body?.ok && body.data?.handled) return;
    } catch {}
    window.open("/", "_blank");
  };

  return (
    <div className="h-dvh w-full bg-background p-2.5 flex flex-col justify-between gap-2">
      {/* The fixed 332×360 window leaves only the profile list free to shrink and scroll. */}
      <div className="flex min-h-0 flex-col gap-2">
        <div
          onMouseDown={(e) => {
            if (isMini && e.button === 0 && !isHeaderControl(e.target)) onStartDrag?.();
          }}
          onPointerDown={handlePointerDown}
          title={canTearOff ? "拖动顶栏，把主窗口切换为 Mini 模式" : isMini ? "按住拖动窗口" : undefined}
          className={`flex shrink-0 items-center justify-between pb-1.5 border-b border-border select-none ${canTearOff || isMini ? "cursor-grab active:cursor-grabbing" : ""}`}
        >
          <div className="flex items-center gap-2 min-w-0">
            <img
              src="/logo.png"
              alt="IPGW-Meta"
              draggable={false}
              className="h-5 w-5 shrink-0 object-contain"
            />
            <span className="text-sm font-semibold truncate">IPGW-Meta</span>
            <Badge tone={online ? "success" : "neutral"} className="shrink-0">
              {online ? "已在线" : "离线"}
            </Badge>
          </div>
          <div className="flex items-center gap-0.5 shrink-0">
            <Button variant="ghost" size="icon" onClick={onRefresh} disabled={busy} title="刷新状态">
              <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} />
            </Button>
            {isMini && onToggleAlwaysOnTop && (
              <Button
                variant="ghost"
                size="icon"
                onClick={() => onToggleAlwaysOnTop(!alwaysOnTop)}
                title={alwaysOnTop ? "取消置顶" : "窗口置顶"}
                className={alwaysOnTop ? "text-primary" : ""}
              >
                {alwaysOnTop ? <Pin className="h-3.5 w-3.5" /> : <PinOff className="h-3.5 w-3.5" />}
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon"
              onClick={() => void handleExpandClick()}
              title={isMini ? "切换完整窗口" : "打开完整仪表盘"}
            >
              {isMini ? (
                <Maximize2 className="h-3.5 w-3.5" />
              ) : (
                <ExternalLink className="h-3.5 w-3.5" />
              )}
            </Button>
            {isMini && onCloseWindow && (
              <Button
                variant="ghost"
                size="icon"
                onClick={onCloseWindow}
                title="关闭 Mini 窗口"
                className="hover:bg-destructive hover:text-destructive-foreground"
              >
                <X className="h-3.5 w-3.5" />
              </Button>
            )}
          </div>
        </div>

        {/* Status Card */}
        <div className="shrink-0 rounded-lg border border-border bg-card p-2.5 space-y-1 text-xs tabular-nums">
          <div className="flex justify-between gap-2">
            <span className="shrink-0 text-muted-foreground">当前账号</span>
            <span className="truncate font-medium">{status?.username || "--"}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-muted-foreground">IPv4 地址</span>
            <span className="font-mono">{status?.online_ip || "--"}</span>
          </div>
          {status?.summary && (
            <div className="flex justify-between gap-2 pt-1 border-t border-border/60">
              <span className="shrink-0 text-muted-foreground">本次用量</span>
              <span className="truncate">
                {formatBytes(status.summary.traffic_bytes)} ·{" "}
                {formatDuration(status.summary.duration_seconds)}
              </span>
            </div>
          )}
        </div>

        {/* Quick Profile Switcher */}
        {profiles.length > 0 && (
          <div className="flex min-h-0 flex-col gap-1">
            <div className="shrink-0 text-xs font-medium text-muted-foreground px-0.5">账号配置</div>
            <div className="flex min-h-0 max-h-32 flex-col gap-1 overflow-y-auto">
              {profiles.map((p) => (
                <button
                  key={p.name}
                  type="button"
                  onClick={() => onSelectProfile(p.name)}
                  className={`flex shrink-0 items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-xs text-left transition-colors cursor-pointer ${
                    selectedProfile === p.name
                      ? "border-primary bg-primary/8 font-medium"
                      : "border-border bg-card hover:bg-muted/60"
                  }`}
                >
                  <span className="truncate">{p.name}</span>
                  <span className="max-w-[55%] shrink-0 truncate tabular-nums text-muted-foreground">{p.username}</span>
                </button>
              ))}
            </div>
          </div>
        )}

        {/* Quick Actions */}
        <div className="grid shrink-0 grid-cols-3 gap-1.5">
          <Button size="sm" onClick={onLogin} disabled={busy} className="justify-center">
            <LogIn className="h-3.5 w-3.5" />
            登录
          </Button>
          <Button size="sm" variant="outline" onClick={onQRLogin} disabled={busy} className="justify-center">
            <QrCode className="h-3.5 w-3.5" />
            扫码
          </Button>
          <Button size="sm" variant="secondary" onClick={onLogout} disabled={busy || !online} className="justify-center">
            <LogOut className="h-3.5 w-3.5" />
            注销
          </Button>
        </div>
      </div>

      {/* Footer Auto-Reconnect */}
      <div className="flex shrink-0 items-center justify-between rounded-lg border border-border bg-card px-3 py-2">
        <div className="flex items-center gap-2 min-w-0">
          <ShieldCheck className="h-4 w-4 text-muted-foreground shrink-0" />
          <div className="truncate">
            <div className="text-xs font-medium">自动重连</div>
            <div className="text-xs tabular-nums text-muted-foreground truncate">
              {keepAlive && keepAlive.enabled_count > 0
                ? `${keepAlive.online_count}/${keepAlive.enabled_count} 在线 · 暂停 ${keepAlive.alert_count}`
                : "已关闭"}
            </div>
          </div>
        </div>
        <Switch
          checked={Boolean(keepAlive && keepAlive.enabled_count > 0)}
          onCheckedChange={onToggleKeepAlive}
          ariaLabel="切换自动重连"
        />
      </div>
    </div>
  );
}
