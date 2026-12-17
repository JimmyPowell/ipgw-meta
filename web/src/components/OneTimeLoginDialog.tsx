import { CredentialHint } from "./CredentialHelp";
import React, { useEffect, useState } from "react";
import { KeyRound, LogIn, X } from "lucide-react";
import type { NetworkInterface } from "../lib/api";
import { Button, Card, Checkbox, Input, Select } from "./ui";

export type OneTimeMode = "password" | "key" | "qr" | "sms";

export function OneTimeLoginDialog({
  open,
  mode,
  bindIP,
  interfaces = [],
  allowModeSwitch = false,
  canSaveSecret,
  desktop,
  defaultUsername,
  onlineUser,
  suggestedName = "campus",
  onSubmit,
  onCancel,
}: {
  open: boolean;
  mode: OneTimeMode;
  bindIP?: string;
  interfaces?: NetworkInterface[];
  allowModeSwitch?: boolean;
  canSaveSecret: boolean;
  desktop: boolean;
  defaultUsername?: string;
  onlineUser?: string;
  suggestedName?: string;
  onSubmit: (payload: {
    mode: OneTimeMode;
    username: string;
    secret?: string;
    bindIP?: string;
    rememberAsProfile?: boolean;
    profileName?: string;
  }) => void;
  onCancel: () => void;
}) {
  const [activeMode, setActiveMode] = useState<OneTimeMode>(mode);
  const [username, setUsername] = useState("");
  const [secret, setSecret] = useState("");
  const [selectedBindIP, setSelectedBindIP] = useState<string>("__default__");
  const [remember, setRemember] = useState(false);
  const [profileName, setProfileName] = useState("");

  useEffect(() => {
    if (!open) {
      setSecret("");
    } else {
      setActiveMode(mode);
      setUsername(defaultUsername || "");
      setSecret("");
      setSelectedBindIP(bindIP || "__default__");
      setRemember(false);
      setProfileName("");
    }
  }, [open, mode, bindIP]);

  if (!open) return null;

  const needsSecret = activeMode === "password" || activeMode === "key";
  const titles: Record<OneTimeMode, string> = {
    password: "一次性密码登录",
    key: "一次性 IPGW Key 登录",
    qr: "一次性扫码登录",
    sms: "一次性短信登录",
  };

  const nicOptions = [
    { value: "__default__", label: "默认路由（不绑定特定网卡）" },
    ...interfaces.map((iface) => ({
      value: iface.ip,
      label: `${iface.name} (${iface.ip})`,
    })),
  ];
  if (bindIP && !interfaces.some((i) => i.ip === bindIP)) {
    nicOptions.push({ value: bindIP, label: `指定网卡 (${bindIP})` });
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const u = username.trim();
    if (!u) return;
    if (needsSecret && (!canSaveSecret || !secret)) return;
    const resolvedBindIP = selectedBindIP === "__default__" ? undefined : selectedBindIP;
    onSubmit({
      mode: activeMode,
      username: u,
      secret: needsSecret ? secret : undefined,
      bindIP: resolvedBindIP,
      rememberAsProfile: needsSecret && canSaveSecret && remember,
      profileName: profileName.trim() || suggestedName,
    });
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
      <Card className="w-full sm:max-w-sm rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4">
        <div className="mx-auto -mt-1 mb-1 h-1 w-10 rounded-full bg-muted-foreground/30 sm:hidden" />
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 font-semibold text-sm">
            {activeMode === "key" ? <KeyRound className="h-4 w-4" /> : <LogIn className="h-4 w-4" />}
            <span>{selectedBindIP !== "__default__" ? "指定网卡临时登录" : titles[activeMode]}</span>
          </div>
          <Button variant="ghost" size="icon" onClick={onCancel} title="关闭">
            <X className="h-4 w-4" />
          </Button>
        </div>

        {allowModeSwitch && (
          <div className="grid grid-cols-4 gap-1 rounded-lg bg-muted p-1 text-xs">
            {(
              [
                ["qr", "扫码"],
                ["password", "密码"],
                ["key", "IPGW Key"],
                ["sms", "短信"],
              ] as [OneTimeMode, string][]
            ).map(([k, label]) => (
              <button
                key={k}
                type="button"
                onClick={() => {
                  setActiveMode(k);
                  setSecret("");
                  setRemember(false);
                }}
                disabled={!canSaveSecret && (k === "password" || k === "key")}
                className={`rounded-md py-1 font-medium transition-colors enabled:cursor-pointer disabled:cursor-not-allowed disabled:opacity-50 ${
                  activeMode === k
                    ? "bg-card text-foreground shadow-2xs"
                    : "text-muted-foreground enabled:hover:text-foreground"
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        )}

        <p className="text-note text-muted-foreground leading-relaxed">
          请填写学号或工号，用于核对最终上线账号。
          {!canSaveSecret && (needsSecret || allowModeSwitch) && (
            <span className="block mt-1 text-amber-700 dark:text-amber-300">
              当前连接不允许输入密码或 IPGW Key。请改用 HTTPS 或本机回环地址。
            </span>
          )}
        </p>

        <form onSubmit={handleSubmit} className="space-y-3">
          <Input
            placeholder="目标学号 / 工号"
            value={username}
            onChange={(e) => {
              setUsername(e.target.value);
              setSecret("");
            }}
            autoFocus
            required
          />

          {!defaultUsername && onlineUser && (
            <button
              type="button"
              className="text-xs inline-action"
              onClick={() => {
                setUsername(onlineUser);
                setSecret("");
              }}
            >
              使用当前在线账号
            </button>
          )}
          {needsSecret && (
            <CredentialHint purpose={activeMode === "key" ? "key" : "password"} desktop={desktop} />
          )}
          {needsSecret && (
            <Input
              type="password"
              disabled={!canSaveSecret}
              autoComplete="off"
              placeholder={activeMode === "key" ? "IPGW Key（网关密钥）" : "统一身份认证密码（CAS）"}
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
              required
            />
          )}

          <div className="space-y-1">
            <div className="text-meta text-muted-foreground">出口网卡（可选）</div>
            <Select
              value={selectedBindIP}
              onValueChange={setSelectedBindIP}
              options={nicOptions}
              className="w-full"
            />
          </div>

          {needsSecret && canSaveSecret && (
            <div className="space-y-2 pt-1">
              <Checkbox
                id="onetime-remember"
                checked={remember}
                onCheckedChange={setRemember}
                label={
                  `登录验证成功后保存为配置（` +
                  (desktop ? "系统钥匙串" : "服务端受限文件，内容未加密") +
                  "）"
                }
              />
              {remember && activeMode === "password" && (
                <p className="text-note text-muted-foreground">
                  支持静默读取时，首页和设备页可按需查询。自动重连与同步需另行开启。
                </p>
              )}
              {remember && (
                <Input
                  placeholder={"配置名（默认 " + suggestedName + "）"}
                  value={profileName}
                  onChange={(e) => setProfileName(e.target.value)}
                />
              )}
            </div>
          )}

          <div className="flex justify-end gap-2 pt-1">
            <Button type="button" variant="outline" size="sm" onClick={onCancel}>
              取消
            </Button>
            <Button
              type="submit"
              size="sm"
              disabled={!username.trim() || (needsSecret && (!canSaveSecret || !secret))}
            >
              继续登录
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}
