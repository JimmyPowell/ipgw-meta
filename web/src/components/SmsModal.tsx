import React, { useEffect, useState } from "react";
import { Loader2, MessageSquareText, X } from "lucide-react";
import type { SMSCaptchaPayload, SMSLoginStatus } from "../lib/api";
import { Button, Card, Input } from "./ui";

export function SmsModal({
  open,
  targetUsername,
  onEditUsername,
  status,
  captcha,
  onSubmitCaptcha,
  onSubmitCode,
  onCancel,
  onClose,
}: {
  open: boolean;
  targetUsername?: string;
  onEditUsername?: () => void;
  status: SMSLoginStatus | null;
  captcha: SMSCaptchaPayload | null;
  onSubmitCaptcha: (phone: string, captchaCode: string) => Promise<void>;
  onSubmitCode: (code: string) => Promise<void>;
  onCancel: () => void;
  onClose: () => void;
}) {
  const [phone, setPhone] = useState("");
  const [captchaCode, setCaptchaCode] = useState("");
  const [smsCode, setSmsCode] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open) {
      setPhone("");
      setCaptchaCode("");
      setSmsCode("");
      setSubmitting(false);
    }
  }, [open]);

  if (!open) return null;

  const isFinished =
    status?.state === "succeeded" || status?.state === "failed" || status?.state === "canceled";

  const handleCaptchaSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!phone.trim() || !captchaCode.trim()) return;
    setSubmitting(true);
    try {
      await onSubmitCaptcha(phone.trim(), captchaCode.trim());
    } finally {
      setSubmitting(false);
    }
  };

  const handleCodeSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!smsCode.trim()) return;
    setSubmitting(true);
    try {
      await onSubmitCode(smsCode.trim());
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
      <Card className="w-full sm:max-w-sm rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4">
        <div className="mx-auto -mt-1 mb-1 h-1 w-10 rounded-full bg-muted-foreground/30 sm:hidden" />
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 font-semibold text-sm whitespace-nowrap">
            <MessageSquareText className="h-4 w-4 shrink-0" />
            <span>短信验证码登录 · CAS</span>
          </div>
          <Button variant="ghost" size="icon" onClick={isFinished ? onClose : onCancel} title="关闭">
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

        {/* Fixed-height stage prevents vertical jump between loading / CAPTCHA / SMS code / result */}
        <div className="h-[284px] flex flex-col justify-between">
          {status?.state === "waiting_captcha" && captcha?.image_data_url ? (
            <form onSubmit={handleCaptchaSubmit} className="h-full flex flex-col justify-between">
              <div className="space-y-3">
                <div className="flex flex-col items-center rounded-xl border border-border bg-muted/40 p-3.5 space-y-2">
                  <div className="rounded-lg bg-white p-2 shadow-xs">
                    <img
                      src={captcha.image_data_url}
                      alt="官方图形验证码"
                      className="h-12 w-auto object-contain"
                    />
                  </div>
                  <p className="text-note text-muted-foreground">
                    请人工辨认上方官方图形验证码并输入绑定手机号
                  </p>
                </div>
                <Input
                  type="tel"
                  placeholder="校园网绑定手机号"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  autoFocus
                  required
                />
                <Input
                  placeholder="图中验证码"
                  value={captchaCode}
                  onChange={(e) => setCaptchaCode(e.target.value)}
                  required
                />
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <Button type="button" variant="outline" size="sm" onClick={onCancel}>
                  取消
                </Button>
                <Button type="submit" size="sm" disabled={submitting || !phone.trim() || !captchaCode.trim()}>
                  {submitting ? "发送中…" : "发送短信验证码"}
                </Button>
              </div>
            </form>
          ) : status?.state === "waiting_code" ? (
            <form onSubmit={handleCodeSubmit} className="h-full flex flex-col justify-between">
              <div className="space-y-3 pt-4">
                <p className="text-note text-muted-foreground leading-relaxed">
                  官方已向你的手机号发送 6 位短信验证码，请输入以完成登录（仅内存消费、绝不落盘）。
                </p>
                <Input
                  inputMode="numeric"
                  maxLength={6}
                  placeholder="6 位短信验证码"
                  value={smsCode}
                  onChange={(e) => setSmsCode(e.target.value)}
                  autoFocus
                  required
                />
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <Button type="button" variant="outline" size="sm" onClick={onCancel}>
                  取消
                </Button>
                <Button type="submit" size="sm" disabled={submitting || smsCode.trim().length < 4}>
                  {submitting ? "验证中…" : "验证并登录"}
                </Button>
              </div>
            </form>
          ) : status?.state === "succeeded" ? (
            <div className="h-full flex flex-col justify-between">
              <div className="flex-1 flex items-center justify-center rounded-xl border border-border bg-muted/40 p-6 text-center">
                <p className="text-sm font-medium text-emerald-600 dark:text-emerald-400">
                  {status.message || "短信登录成功！"}
                </p>
              </div>
              <div className="flex justify-end pt-3">
                <Button size="sm" onClick={onClose}>
                  完成
                </Button>
              </div>
            </div>
          ) : status?.state === "failed" ? (
            <div className="h-full flex flex-col justify-between">
              <div className="flex-1 flex flex-col items-center justify-center rounded-xl border border-border bg-muted/40 p-6 text-center space-y-1">
                <p className="text-sm font-medium text-destructive">短信登录失败</p>
                <p className="text-note text-muted-foreground">{status.message || status.error_code}</p>
              </div>
              <div className="flex justify-end pt-3">
                <Button size="sm" onClick={onClose}>
                  关闭
                </Button>
              </div>
            </div>
          ) : (
            <div className="h-full flex flex-col justify-between">
              <div className="flex-1 flex flex-col items-center justify-center rounded-xl border border-border bg-muted/40 p-6 gap-2.5 text-muted-foreground">
                <Loader2 className="h-6 w-6 animate-spin" />
                <span className="text-xs">{status?.message || "正在连接校园网认证服务…"}</span>
              </div>
              <div className="flex justify-end pt-3">
                <Button variant="outline" size="sm" onClick={onCancel}>
                  取消
                </Button>
              </div>
            </div>
          )}
        </div>
      </Card>
    </div>
  );
}
