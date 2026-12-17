import { useEffect, useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import { Loader2, QrCode, RefreshCw, X } from "lucide-react";
import type { QRLoginStatus, QRPromptPayload, QRProvider } from "../lib/api";
import { Button, Card } from "./ui";

export function QrModal({
  open,
  provider,
  targetUsername,
  onEditUsername,
  onChangeProvider,
  onRefreshQR,
  status,
  prompt,
  onCancel,
  onClose,
}: {
  open: boolean;
  provider: QRProvider;
  targetUsername?: string;
  onEditUsername?: () => void;
  onChangeProvider: (next: QRProvider) => void;
  onRefreshQR?: () => void;
  status: QRLoginStatus | null;
  prompt: QRPromptPayload | null;
  onCancel: () => void;
  onClose: () => void;
}) {
  const [remainingSec, setRemainingSec] = useState<number | null>(null);
  const [cooldownSec, setCooldownSec] = useState(0);

  useEffect(() => {
    const exp = prompt?.expires_at ?? status?.expires_at;
    if (!open || !exp) {
      setRemainingSec(null);
      return;
    }
    const update = () => {
      const diff = Math.max(0, Math.floor((new Date(exp).getTime() - Date.now()) / 1000));
      setRemainingSec(diff);
    };
    update();
    const id = window.setInterval(update, 1000);
    return () => window.clearInterval(id);
  }, [open, prompt?.expires_at, status?.expires_at]);

  useEffect(() => {
    if (cooldownSec <= 0) return;
    const id = window.setTimeout(() => setCooldownSec((c) => Math.max(0, c - 1)), 1000);
    return () => window.clearTimeout(id);
  }, [cooldownSec]);

  if (!open) return null;

  const activeProvider: QRProvider = prompt?.provider ?? status?.provider ?? provider;
  const isFinished =
    status?.state === "succeeded" || status?.state === "failed" || status?.state === "canceled";
  const isLoading = status?.state === "starting";
  const switchLocked = cooldownSec > 0 || isLoading;

  const scanHint =
    activeProvider === "wechat"
      ? "请使用微信或企业微信扫码确认"
      : "请使用「智慧东大」App 扫码确认";

  const triggerProviderSwitch = (next: QRProvider) => {
    if (provider === next || switchLocked) return;
    setCooldownSec(3);
    onChangeProvider(next);
  };

  const triggerRefresh = () => {
    if (switchLocked || !onRefreshQR) return;
    setCooldownSec(3);
    onRefreshQR();
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
      <Card className="w-full sm:max-w-sm rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4">
        <div className="mx-auto -mt-1 mb-1 h-1 w-10 rounded-full bg-muted-foreground/30 sm:hidden" />
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 font-semibold text-sm whitespace-nowrap">
            <QrCode className="h-4 w-4 shrink-0" />
            <span>扫码登录 · 统一身份认证</span>
          </div>
          {/* Close icon hides modal cleanly without destroying unexpired QR session */}
          <Button variant="ghost" size="icon" onClick={onClose} title="收起弹窗">
            <X className="h-4 w-4" />
          </Button>
        </div>

        {targetUsername && (
          <div className="flex items-center justify-between rounded-lg bg-muted/50 px-3 py-1.5 text-xs">
            <span className="text-muted-foreground">
              核验学号：<span className="tabular-nums font-medium text-foreground">{targetUsername}</span>
            </span>
            {onEditUsername && (
              <button
                type="button"
                onClick={onEditUsername}
                className="text-primary inline-action"
              >
                修改
              </button>
            )}
          </div>
        )}

        {/* Provider Switcher with 3s cooldown anti-spam guard */}
        <div className="grid grid-cols-2 gap-1 rounded-lg bg-muted p-1 text-xs">
          <button
            type="button"
            disabled={switchLocked}
            onClick={() => triggerProviderSwitch("neu")}
            className={`rounded-md py-1.5 font-medium transition-colors cursor-pointer disabled:opacity-60 ${
              provider === "neu"
                ? "bg-card text-foreground shadow-2xs"
                : "text-muted-foreground hover:text-foreground"
            }`}
          >
            智慧东大 App
          </button>
          <button
            type="button"
            disabled={switchLocked}
            onClick={() => triggerProviderSwitch("wechat")}
            className={`rounded-md py-1.5 font-medium transition-colors cursor-pointer disabled:opacity-60 ${
              provider === "wechat"
                ? "bg-card text-foreground shadow-2xs"
                : "text-muted-foreground hover:text-foreground"
            }`}
          >
            微信 / 企业微信
          </button>
        </div>

        {/* Fixed-height stage prevents vertical jumping between loading / QR / result */}
        <div className="flex flex-col items-center justify-center rounded-xl border border-border bg-muted/40 p-5 h-[276px]">
          {status?.state === "waiting_scan" && prompt?.payload ? (
            <>
              <div className="rounded-xl bg-white p-3 shadow-xs">
                <QRCodeSVG value={prompt.payload} size={184} level="M" />
              </div>
              <p className="mt-3 text-xs text-muted-foreground text-center">
                {scanHint}
                {remainingSec !== null ? ` · 剩余 ${remainingSec}s` : ""}
              </p>
            </>
          ) : status?.state === "succeeded" ? (
            <div className="text-center space-y-1">
              <p className="text-sm font-medium text-emerald-600 dark:text-emerald-400">
                {status.outcome === "already_online"
                  ? "目标账号当前已在线，无需重复扫码"
                  : status.outcome === "dashboard_fetched"
                  ? "已通过扫码拉取自助服务数据！"
                  : "扫码登录成功！"}
              </p>
              {status.outcome === "already_online" && (
                <p className="text-note text-muted-foreground">
                  如需切换账号，请先注销当前会话再扫码登录
                </p>
              )}
            </div>
          ) : status?.state === "failed" ? (
            <div className="text-center space-y-1">
              <p className="text-sm font-medium text-destructive">扫码登录失败</p>
              <p className="text-note text-muted-foreground">{status.message || status.error_code}</p>
            </div>
          ) : (
            <div className="flex flex-col items-center gap-2.5 text-muted-foreground">
              <Loader2 className="h-6 w-6 animate-spin" />
              <span className="text-xs">{status?.message || "正在获取登录二维码…"}</span>
            </div>
          )}
        </div>

        <div className="flex items-center justify-between gap-2">
          {onRefreshQR && !isFinished ? (
            <Button variant="ghost" size="sm" onClick={triggerRefresh} disabled={switchLocked}>
              <RefreshCw className={`h-3.5 w-3.5 ${isLoading ? "animate-spin" : ""}`} />
              {cooldownSec > 0 ? `冷却 ${cooldownSec}s` : "刷新二维码"}
            </Button>
          ) : (
            <span />
          )}
          {isFinished ? (
            <Button size="sm" onClick={onClose}>
              完成
            </Button>
          ) : (
            <Button variant="outline" size="sm" onClick={onCancel}>
              取消扫码
            </Button>
          )}
        </div>
      </Card>
    </div>
  );
}
