import { Info, KeyRound, LogIn, MessageSquareText, QrCode } from "lucide-react";
import { cn } from "../lib/utils";
import { CredentialHelp } from "./CredentialHelp";
import type { OneTimeMode } from "./OneTimeLoginDialog";
import { Button } from "./ui";

const methods = [
  { mode: "qr", label: "扫码登录", Icon: QrCode },
  { mode: "password", label: "密码登录", Icon: LogIn },
  { mode: "key", label: "IPGW Key 登录", Icon: KeyRound },
  { mode: "sms", label: "短信登录", Icon: MessageSquareText },
] as const;

type TemporaryLoginProps =
  | { preview: true }
  | {
      preview?: false;
      desktop: boolean;
      busy: boolean;
      onLogin: (mode: OneTimeMode) => void;
      onAddProfile?: () => void;
    };

export function TemporaryLogin(props: TemporaryLoginProps) {
  const showSetup = props.preview || !!props.onAddProfile;
  const previewStyle = props.preview && "pointer-events-none disabled:opacity-100";
  return (
    <section aria-label="临时登录" className="@container space-y-3">
      <div className="flex flex-col gap-2 rounded-lg bg-muted/40 px-1.5 py-2 @[280px]:px-2.5 @[550px]:flex-row @[550px]:items-center @[550px]:px-3">
        <span className="inline-flex w-fit shrink-0 items-center gap-1 px-0.5 text-meta font-medium text-muted-foreground">
          <span>临时登录</span>
          {props.preview ? <Info size={16} aria-hidden /> : <CredentialHelp desktop={props.desktop} />}
        </span>
        <div className="grid min-w-0 grid-cols-1 gap-1.5 @[240px]:grid-cols-2 @[280px]:gap-2 @[460px]:flex">
          {methods.map(({ mode, label, Icon }) => (
            <Button
              key={mode}
              type="button"
              size="sm"
              variant={mode === "qr" && showSetup ? "primary" : "ghost"}
              className={cn(
                "justify-center gap-1 border border-border/60 px-0.5 @[280px]:gap-1.5 @[280px]:px-2.5 @[600px]:px-3",
                !(mode === "qr" && showSetup) && "bg-background/70 hover:bg-background",
                previewStyle,
              )}
              onClick={props.preview ? undefined : () => props.onLogin(mode)}
              disabled={props.preview || props.busy}
            >
              <Icon className="h-3.5 w-3.5 shrink-0" />
              {label}
            </Button>
          ))}
        </div>
      </div>
      {showSetup && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3 text-note text-muted-foreground">
          经常在这台设备上使用？
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className={cn("px-1 @[300px]:px-3", previewStyle)}
            disabled={props.preview}
            onClick={props.preview ? undefined : props.onAddProfile}
          >
            添加账号配置 →
          </Button>
        </div>
      )}
    </section>
  );
}

export function FreshInstallPreview() {
  return (
    <section className="space-y-4 rounded-xl border border-border p-3 sm:p-4">
      <h4 className="text-base/6 font-semibold">校园网未连接</h4>
      <TemporaryLogin preview />
    </section>
  );
}
