import React from "react";
import * as RadixSelect from "@radix-ui/react-select";
import * as RadixCheckbox from "@radix-ui/react-checkbox";
import { AlertCircle, Check, CheckCircle2, ChevronDown, ChevronRight, Minus, Plus, X } from "lucide-react";
import { cn } from "../lib/utils";

export function DisclosureChevron() {
  return <ChevronRight size={15} className="disclosure-chevron" aria-hidden />;
}

export function VersionBadge({ isDev, isBetaVersion }: { isDev: boolean; isBetaVersion: boolean }) {
  if (!isDev && !isBetaVersion) return null;
  return (
    <span
      className={cn(
        "inline-flex items-center justify-center h-[15px] w-[54px] rounded border text-[10px] font-semibold tracking-wider",
        isDev
          ? "bg-emerald-500/10 border-emerald-500/30 text-emerald-700 dark:text-emerald-400"
          : "bg-amber-500/10 border-amber-500/30 text-amber-800 dark:text-amber-400",
      )}
    >
      {isDev ? "DEV" : "BETA"}
    </span>
  );
}

export function Card({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        "rounded-xl border border-border bg-card text-card-foreground shadow-xs",
        className
      )}
      {...props}
    />
  );
}

interface ButtonProps extends React.ComponentPropsWithRef<"button"> {
  variant?: "primary" | "secondary" | "outline" | "ghost" | "destructive";
  size?: "sm" | "md" | "icon";
}

export function Button({
  className,
  variant = "primary",
  size = "md",
  ...props
}: ButtonProps) {
  const variants: Record<NonNullable<ButtonProps["variant"]>, string> = {
    primary: "bg-primary text-primary-foreground hover:opacity-90",
    secondary: "bg-muted text-foreground hover:bg-muted/80",
    outline: "border border-border bg-transparent hover:bg-muted/60",
    ghost: "bg-transparent hover:bg-muted/60",
    destructive: "bg-destructive text-destructive-foreground hover:opacity-90",
  };
  const sizes: Record<NonNullable<ButtonProps["size"]>, string> = {
    sm: "h-8 px-3 text-xs/4.5 rounded-lg",
    md: "h-9 px-4 text-sm/5.5 rounded-lg",
    icon: "h-8 w-8 rounded-lg justify-center",
  };
  return (
    <button
      className={cn(
        "inline-flex items-center gap-1.5 font-medium whitespace-nowrap shrink-0 transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed",
        variants[variant],
        sizes[size],
        className
      )}
      {...props}
    />
  );
}

export function Switch({
  checked,
  onCheckedChange,
  disabled,
  ariaLabel,
}: {
  checked: boolean;
  onCheckedChange: (next: boolean) => void;
  disabled?: boolean;
  ariaLabel?: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={() => onCheckedChange(!checked)}
      className={cn(
        "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors cursor-pointer disabled:opacity-50",
        checked ? "bg-emerald-500 border-emerald-500" : "bg-muted border-border"
      )}
    >
      <span
        className={cn(
          "pointer-events-none block h-4 w-4 rounded-full bg-white shadow-xs transition-transform",
          checked ? "translate-x-4" : "translate-x-0.5"
        )}
      />
    </button>
  );
}

export function Checkbox({
  checked,
  onCheckedChange,
  label,
  id,
}: {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  label?: string;
  id?: string;
}) {
  return (
    <label htmlFor={id} className="inline-flex items-center gap-2 cursor-pointer select-none">
      <RadixCheckbox.Root
        id={id}
        checked={checked}
        onCheckedChange={(v) => onCheckedChange(v === true)}
        className="flex h-4 w-4 shrink-0 items-center justify-center rounded-[4px] border border-border bg-background transition-colors data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/30 cursor-pointer"
      >
        <RadixCheckbox.Indicator>
          <Check className="h-3 w-3 stroke-[2.5]" />
        </RadixCheckbox.Indicator>
      </RadixCheckbox.Root>
      {label && <span className="text-xs text-foreground">{label}</span>}
    </label>
  );
}

export const DialogHost=React.createContext<HTMLElement|null>(null)

export interface SelectOption {
  disabled?: boolean;
  value: string;
  label: string;
  description?: string;
}

export function Select({
  value,
  onValueChange,
  options,
  ariaLabel,
  placeholder = "请选择…",
  className,
  disabled,
}: {
  value: string;
  onValueChange: (val: string) => void;
  options: SelectOption[];
  ariaLabel?: string;
  placeholder?: string;
  className?: string;
  disabled?: boolean;
}) {
  return (
    <RadixSelect.Root value={value} onValueChange={onValueChange} disabled={disabled}>
      <RadixSelect.Trigger aria-label={ariaLabel}
        className={cn(
          "inline-flex h-9 items-center justify-between gap-2 rounded-lg border border-border bg-background px-3 text-xs font-medium text-foreground shadow-2xs transition-colors enabled:hover:bg-muted/40 disabled:cursor-not-allowed focus:outline-none focus:ring-2 focus:ring-primary/25 disabled:opacity-50 cursor-pointer",
          className
        )}
      >
        <RadixSelect.Value placeholder={placeholder} />
        <RadixSelect.Icon className="text-muted-foreground">
          <ChevronDown className="h-3.5 w-3.5" />
        </RadixSelect.Icon>
      </RadixSelect.Trigger>

      <RadixSelect.Portal container={React.useContext(DialogHost)}>
        <RadixSelect.Content
          position="popper"
          sideOffset={6}
          className="z-[160] max-w-[calc(100vw-1rem)] min-w-[var(--radix-select-trigger-width)] max-h-64 overflow-hidden rounded-xl border border-border bg-popover text-popover-foreground shadow-lg"
        >
          <RadixSelect.Viewport className="p-1">
            {options.map((opt) => (
              <RadixSelect.Item
                key={opt.value}
                value={opt.value}
                disabled={opt.disabled}
                className="relative data-[disabled]:opacity-45 data-[disabled]:cursor-not-allowed flex w-full cursor-pointer select-none items-center rounded-lg py-2 pl-8 pr-3 text-xs outline-none transition-colors data-[highlighted]:bg-muted data-[state=checked]:font-medium"
              >
                <span className="absolute left-2.5 flex h-3.5 w-3.5 items-center justify-center text-primary">
                  <RadixSelect.ItemIndicator>
                    <Check className="h-3.5 w-3.5" />
                  </RadixSelect.ItemIndicator>
                </span>
                <div className="flex flex-col">
                  <RadixSelect.ItemText>{opt.label}</RadixSelect.ItemText>
                  {opt.description && (
                    <span className="text-meta text-muted-foreground">{opt.description}</span>
                  )}
                </div>
              </RadixSelect.Item>
            ))}
          </RadixSelect.Viewport>
        </RadixSelect.Content>
      </RadixSelect.Portal>
    </RadixSelect.Root>
  );
}

export function NumberStepper({
  value,
  onChange,
  min = 15,
  max = 3600,
  step = 15,
  unit = "秒",
}: {
  value: number;
  onChange: (next: number) => void;
  min?: number;
  max?: number;
  step?: number;
  unit?: string;
}) {
  const clamp = (n: number) => Math.min(max, Math.max(min, n));
  return (
    <div className="inline-flex h-9 w-full items-center rounded-lg border border-border bg-background overflow-hidden focus-within:ring-2 focus-within:ring-primary/25">
      <button
        type="button"
        onClick={() => onChange(clamp(value - step))}
        disabled={value <= min}
        className="flex h-full w-9 shrink-0 items-center justify-center border-r border-border text-muted-foreground hover:bg-muted/60 hover:text-foreground disabled:opacity-40 cursor-pointer"
        aria-label="减少"
      >
        <Minus className="h-3.5 w-3.5" />
      </button>
      <div className="flex min-w-0 flex-1 items-center justify-center gap-1 px-2">
        <input
          type="number"
          min={min}
          max={max}
          value={value}
          onChange={(e) => {
            const parsed = parseInt(e.target.value, 10);
            if (!Number.isNaN(parsed)) onChange(parsed);
          }}
          onBlur={() => onChange(clamp(value))}
          className="w-16 min-w-0 bg-transparent text-center tabular-nums text-sm font-medium text-foreground focus:outline-none"
        />
        {unit && <span className="shrink-0 whitespace-nowrap text-xs text-muted-foreground select-none">{unit}</span>}
      </div>
      <button
        type="button"
        onClick={() => onChange(clamp(value + step))}
        disabled={value >= max}
        className="flex h-full w-9 shrink-0 items-center justify-center border-l border-border text-muted-foreground hover:bg-muted/60 hover:text-foreground disabled:opacity-40 cursor-pointer"
        aria-label="增加"
      >
        <Plus className="h-3.5 w-3.5" />
      </button>
    </div>
  );
}

export function Badge({
  children,
  tone = "neutral",
  className,
}: {
  children: React.ReactNode;
  tone?: "neutral" | "success" | "warning" | "danger";
  className?: string;
}) {
  const tones = {
    neutral: "bg-muted text-muted-foreground border-border",
    success: "bg-emerald-500/12 text-emerald-600 dark:text-emerald-400 border-emerald-500/25",
    warning: "bg-amber-500/12 text-amber-600 dark:text-amber-400 border-amber-500/25",
    danger: "bg-red-500/12 text-red-600 dark:text-red-400 border-red-500/25",
  };
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium whitespace-nowrap shrink-0",
        tones[tone],
        className
      )}
    >
      {children}
    </span>
  );
}

export function Input({ className, ...props }: React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={cn(
        "h-9 w-full rounded-lg border border-border bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-primary/25 disabled:opacity-50 disabled:cursor-not-allowed",
        className
      )}
      {...props}
    />
  );
}

export type ToastMessage = {
  tone: "info" | "error";
  text: string;
  action?: { label: string; run: () => void };
};

export function ToastBanner({
  toast,
  onClose,
}: {
  toast: ToastMessage | null;
  onClose: () => void;
}) {
  if (!toast) return null;
  const isError = toast.tone === "error";
  return (
    <div className="fixed bottom-24 left-3 right-3 sm:bottom-4 sm:left-auto sm:right-4 z-50 sm:max-w-md animate-in fade-in">
      <div
        className={cn(
          "flex items-start gap-2.5 rounded-xl border px-3.5 py-3 text-xs shadow-lg backdrop-blur-sm",
          isError
            ? "border-destructive/40 bg-card text-destructive"
            : "border-emerald-500/35 bg-card text-emerald-700 dark:text-emerald-300"
        )}
      >
        {isError ? (
          <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
        ) : (
          <CheckCircle2 className="h-4 w-4 shrink-0 mt-0.5" />
        )}
        <span role={isError ? "alert" : "status"} className="flex-1 leading-relaxed break-words">{toast.text}</span>
        {toast.action && (
          <button type="button" className="shrink-0 inline-action"
            onClick={() => { onClose(); toast.action?.run(); }}>
            {toast.action.label}
          </button>
        )}
        <button
          type="button"
          onClick={onClose}
          className="text-muted-foreground hover:text-foreground cursor-pointer"
          aria-label="关闭提示"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>
    </div>
  );
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = "确认",
  destructive = false,
  dontAskAgainLabel, successors,
  onConfirm,
  onCancel,
}: {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  destructive?: boolean;
  dontAskAgainLabel?: string;
  successors?: string[];
  onConfirm: (dontAskAgain?: boolean, successor?: string) => void;
  onCancel: () => void;
}) {
  const [successor,setSuccessor] = React.useState("");
  const [dontAskAgain, setDontAskAgain] = React.useState(false);

  React.useEffect(() => {
    if (!open) {setDontAskAgain(false);setSuccessor("");}
  }, [open]);

  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
      <Card className="w-full sm:max-w-sm rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4">
        <div className="mx-auto -mt-1 mb-1 h-1 w-10 rounded-full bg-muted-foreground/30 sm:hidden" />
        <div className="space-y-1">
          <h3 className="text-sm font-semibold">{title}</h3>
          <p className="text-note text-muted-foreground leading-relaxed">{description}</p>
        </div>
        {!!successors?.length && <div className="space-y-1 text-xs">删除后的默认配置
          <Select className="w-full" ariaLabel="接替默认配置" value={successor || "#none"}
            onValueChange={v=>setSuccessor(v==="#none"?"":v)}
            options={[{value:"#none",label:"暂不设置"},...successors.map(value=>({value,label:value}))]}/>
        </div>}
        {dontAskAgainLabel && (
          <div className="pt-0.5">
            <Checkbox
              id="confirm-dialog-dont-ask-again"
              checked={dontAskAgain}
              onCheckedChange={setDontAskAgain}
              label={dontAskAgainLabel}
            />
          </div>
        )}
        <div className="flex justify-end gap-2">
          <Button variant="outline" size="sm" onClick={onCancel}>
            取消
          </Button>
          <Button
            variant={destructive ? "destructive" : "primary"}
            size="sm"
            onClick={() => onConfirm(dontAskAgain,successor)}
          >
            {confirmLabel}
          </Button>
        </div>
      </Card>
    </div>
  );
}
