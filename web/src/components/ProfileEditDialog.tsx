import React, { useState } from "react";
import { Pencil, Plus, X } from "lucide-react";
import { CredentialHelp, CredentialHint } from "./CredentialHelp";
import { purposeLabels, purposeOf, providerLabels } from "../lib/credentials";
import type { CredentialPurpose, NetworkInterface, ProfileItem } from "../lib/api";
import { BindIPField } from "./BindIPField";
import { Button, Card, DisclosureChevron, Switch, Input, Select } from "./ui";

export type EditableProvider = "env" | "file" | "keyring" | "prompt";

type Props = {
  first?: boolean;
  reconnect?: boolean;
  onlineUser?: string;
  defaultImpact?: string;
  open: boolean;
  profile: ProfileItem | null;
  syncUser?: string;
  suggestedName?: string;
  interfaces: NetworkInterface[];
  runtimeMode?: "desktop" | "docker" | "local_web";
  secureTransport: boolean;
  keyringSync: boolean;
  busy: boolean;
  onSave: (payload: {
    name: string;
    username: string;
    provider: EditableProvider;
    purpose: CredentialPurpose;
    reference: string;
    secret?: string;
    bind_ip: string;
    set_default: boolean;
  }) => Promise<void>;
  onCancel: () => void;
};

export function ProfileEditDialog(props: Props) {
  return props.open ? <ProfileForm key={props.profile?.name ?? props.syncUser ?? "new"} {...props} /> : null;
}

type Source = "keep" | "new" | "existing";

function ProfileForm({
  reconnect,
  first,
  onlineUser,
  defaultImpact,
  profile,
  syncUser,
  interfaces,
  suggestedName,
  runtimeMode,
  secureTransport,
  keyringSync,
  busy,
  onSave,
  onCancel,
}: Props) {
  const desktop = runtimeMode === "desktop";
  const [name, setName] = useState(profile?.name ?? suggestedName ?? "campus");
  const [username, setUsername] = useState(profile?.username ?? syncUser ?? "");
  const [bindIP, setBindIP] = useState(profile?.bind_ip ?? "");
  const [isDefault, setDefault] = useState(false);
  const [advanced, expand] = useState(Boolean(profile || syncUser));
  const [provider, setProvider] = useState<EditableProvider>(
    profile?.credential.provider ??
      (syncUser
        ? keyringSync || (desktop && reconnect)
          ? "keyring"
          : "file"
        : desktop
          ? "keyring"
          : "prompt"),
  );
  const [source, setSource] = useState<Source>(profile ? "keep" : secureTransport ? "new" : "existing");
  const [purpose, setPurpose] = useState<CredentialPurpose>(
    profile
      ? purposeOf(profile)
      : syncUser || (source === "new" && provider !== "prompt")
        ? "password"
        : "unknown",
  );
  const [reference, setReference] = useState(profile?.credential.reference ?? "");
  const [secret, setSecret] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [error, setError] = useState("");
  const stored = provider !== "prompt";
  const writing = stored && source === "new";
  const needsConsent = Boolean(syncUser && source === "existing");
  const unavailable = profile?.purpose_unavailable;
  const providers = (Object.keys(providerLabels) as EditableProvider[]).filter((p) => {
    if (syncUser)
      return p === "env" || p === "file" || (p === "keyring" && (keyringSync || (desktop && reconnect)));
    return runtimeMode !== "docker" || p !== "keyring" || profile?.credential.provider === "keyring";
  });

  function clearInput() {
    setSecret("");
    setError("");
    setConfirmed(false);
    if (!writing && !syncUser) setPurpose("unknown");
  }

  function changeSource(next: Source, kind: EditableProvider = provider) {
    clearInput();
    setSource(next);
    setProvider(kind);
    setReference(next === "keep" ? (profile?.credential.reference ?? "") : "");
    setPurpose(
      kind === "prompt" || unavailable
        ? "unknown"
        : syncUser
          ? "password"
          : next === "keep" && profile && profile.username === username.trim()
            ? purposeOf(profile)
            : next === "new"
              ? purpose === "key"
                ? "key"
                : "password"
              : "unknown",
    );
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (!username.trim()) return setError("请填写学号或工号。");
    if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(name.trim())) {
      expand(true);
      return setError("配置名限 1–64 位，以字母或数字开头，可包含点、下划线和短横线。");
    }
    if (writing && (!secureTransport || !secret)) return setError("请填写新凭据，或选择使用已有引用。");
    if (stored && !writing && !reference.trim()) return setError("请填写" + referenceLabel + "。");
    if (needsConsent && !confirmed) return setError("请确认已有引用保存的是统一身份认证密码。");
    setError("");
    await onSave({
      name: name.trim(),
      username: username.trim(),
      provider,
      purpose: stored ? purpose : "unknown",
      reference: !stored || writing ? "" : reference.trim(),
      secret: writing ? secret : undefined,
      bind_ip: bindIP.trim(),
      set_default: isDefault,
    });
  }

  const referenceLabel =
    provider === "env" ? "环境变量名" : provider === "file" ? "受限文件路径" : "钥匙串引用名";
  const changing =
    profile &&
    (username.trim() !== profile.username ||
      source !== "keep" ||
      purposeOf(profile) !== purpose ||
      bindIP.trim() !== (profile.bind_ip ?? ""));
  return (
    <div
      className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 sm:p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-label="账号配置"
    >
      <Card className="w-full sm:max-w-lg rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4">
        <div className="flex items-center justify-between gap-2">
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            {profile ? <Pencil size={16} /> : <Plus size={16} />}
            {profile
              ? "编辑账号配置 · " + profile.name
              : reconnect
                ? "添加重连配置"
                : syncUser
                  ? "添加同步配置"
                  : "新增账号配置"}
          </h2>
          <Button variant="ghost" size="icon" onClick={onCancel} disabled={busy} aria-label="关闭">
            <X size={16} />
          </Button>
        </div>
        <form onSubmit={submit} className="space-y-3 text-xs" noValidate>
          <div className="space-y-1">
            <div className="flex justify-between">
              <label htmlFor="profile-user">学号 / 工号</label>
              {!profile && !syncUser && onlineUser && (
                <button
                  type="button"
                  className="inline-action"
                  onClick={() => {
                    setUsername(onlineUser);
                    clearInput();
                  }}
                >
                  使用当前在线账号
                </button>
              )}
            </div>
            <Input
              id="profile-user"
              value={username}
              readOnly={!!syncUser}
              onChange={(e) => {
                setUsername(e.target.value);
                clearInput();
              }}
            />
          </div>
          {stored && (
            <div className="space-y-1.5">
              <div className="inline-flex items-center gap-1">
                凭据用途 <CredentialHelp desktop={desktop} />
              </div>
              <Select
                ariaLabel="凭据用途"
                value={purpose}
                disabled={!!syncUser || !!unavailable}
                className="w-full"
                options={Object.entries(purposeLabels)
                  .filter(([v]) => !writing || !!unavailable || v !== "unknown")
                  .map(([value, label]) => ({ value, label }))}
                onValueChange={(value) => {
                  setPurpose(value as CredentialPurpose);
                  setSecret("");
                  setError("");
                }}
              />
              <CredentialHint purpose={purpose} desktop={desktop} />
            </div>
          )}
          <div className="space-y-1.5">
            <div className="inline-flex items-center gap-1">
              保存方式 {!stored && <CredentialHelp desktop={desktop} />}
            </div>
            <Select
              ariaLabel="保存方式"
              value={provider}
              className="w-full"
              options={providers.map((value) => ({
                value,
                label: providerLabels[value],
                description: value,
              }))}
              onValueChange={(v) =>
                changeSource(
                  v === profile?.credential.provider
                    ? "keep"
                    : v === "env" || !secureTransport
                      ? "existing"
                      : "new",
                  v as EditableProvider,
                )
              }
            />
          </div>
          {!stored && <p className="text-muted-foreground">登录时选择方式，不保存密码或 Key。</p>}
          {stored && (
            <>
              {source === "keep" && (
                <div className="break-all text-muted-foreground">保留当前引用 · {reference}</div>
              )}
              {writing && (
                <label className="block space-y-1">
                  <span>{purpose === "unknown" ? "新凭据" : purposeLabels[purpose]}</span>
                  <Input
                    type="password"
                    autoComplete="new-password"
                    value={secret}
                    disabled={!secureTransport}
                    onChange={(e) => setSecret(e.target.value)}
                  />
                </label>
              )}
              {source === "existing" && (
                <label className="block space-y-1">
                  <span>{referenceLabel}</span>
                  <Input
                    value={reference}
                    autoComplete="off"
                    onChange={(e) => {
                      setReference(e.target.value);
                      clearInput();
                    }}
                  />
                </label>
              )}
              <div className="flex gap-4 flex-wrap">
                {provider !== "env" &&
                  secureTransport &&
                  !writing &&
                  !(runtimeMode === "docker" && provider === "keyring") && (
                    <button className="inline-action" type="button" onClick={() => changeSource("new")}>
                      输入新凭据
                    </button>
                  )}
                {source !== "existing" && (
                  <button className="inline-action" type="button" onClick={() => changeSource("existing")}>
                    使用已有{referenceLabel}
                  </button>
                )}
                {profile && source !== "keep" && (
                  <button
                    className="inline-action"
                    type="button"
                    onClick={() => changeSource("keep", profile.credential.provider)}
                  >
                    保留当前凭据
                  </button>
                )}
              </div>
              {needsConsent && (
                <label className="flex gap-2 items-center">
                  <Switch ariaLabel="确认已有凭据用途" checked={confirmed} onCheckedChange={setConfirmed} />
                  此引用保存的是统一身份认证密码
                </label>
              )}
              <div className="rounded-lg bg-muted/50 p-3 text-muted-foreground leading-relaxed">
                {!secureTransport && <p>请通过 HTTPS 或本机回环地址输入新凭据。</p>}
                {provider === "file" && (
                  <p>
                    受限文件保存在{desktop ? "本机" : "服务端"}，内容未加密。
                    {writing && "将在配置目录的 secrets 下创建独立文件。"}
                  </p>
                )}
                {provider === "keyring" && (
                  <p>
                    使用{desktop ? "本机" : "服务端"}系统钥匙串。
                    {!keyringSync && "仅 Windows 桌面版支持钥匙串自动同步。"}
                  </p>
                )}
                {provider === "env" && <p>只填写运行端的环境变量名，不要填写凭据内容。</p>}
                {unavailable ? (
                  <p>本机用途记录不可用，请先修复后再确认。</p>
                ) : purpose === "password" ? (
                  <p>支持静默读取时，首页和设备页可按需查询。自动重连和账单同步需另行开启。</p>
                ) : (
                  purpose === "key" && <p>仅用于网关登录。查询账单和设备请扫码或临时输入密码。</p>
                )}
              </div>
            </>
          )}
          <details open={advanced} onToggle={(e) => expand(e.currentTarget.open)} className="space-y-2">
            <summary className="disclosure py-1">
              <DisclosureChevron /> 更多选项 · {name || "配置名"}
            </summary>
            <label className="block space-y-1">
              <span>配置名</span>
              <Input value={name} disabled={!!profile} onChange={(e) => setName(e.target.value)} />
            </label>
            <div>绑定出站 IPv4</div>
            <BindIPField value={bindIP} onChange={setBindIP} interfaces={interfaces} disabled={busy} />
            {!syncUser &&
              (profile?.is_default ? (
                <span>当前默认</span>
              ) : first ? (
                <span>首个配置将设为默认</span>
              ) : (
                <label className="flex items-center gap-2">
                  <Switch ariaLabel="设为默认配置" checked={isDefault} onCheckedChange={setDefault} />
                  设为默认配置
                </label>
              ))}
            {isDefault && defaultImpact && <p className="text-amber-600">{defaultImpact}</p>}
          </details>
          {changing && (
            <p className="text-amber-600">更换账号、凭据、用途或出口可能暂停相关后台任务，需要重新授权。</p>
          )}
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" size="sm" variant="outline" onClick={onCancel} disabled={busy}>
              取消
            </Button>
            <Button type="submit" size="sm" disabled={busy}>
              {profile ? "保存修改" : "保存配置"}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}
