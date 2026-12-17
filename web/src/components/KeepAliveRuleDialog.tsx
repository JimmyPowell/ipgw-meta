import React, { useEffect, useState } from "react";
import { Pencil, Plus, X } from "lucide-react";
import { ruleNeedsGrant } from "../lib/keepalive";
import { purposeOf } from "../lib/credentials";
import type { KeepAliveRule, NetworkInterface, ProfileItem } from "../lib/api";
import { Button, Card, Switch, Input, NumberStepper, Select, type SelectOption } from "./ui";

export function KeepAliveRuleDialog({
  open,
  editingRule,
  interfaces,
  profileOptions, addPassword,
  defaultProfile,
  profiles,
  reason,
  busy,
  onSave,
  onCancel,
}: {
  open: boolean;
  editingRule: KeepAliveRule | null;
  interfaces: NetworkInterface[];
  profileOptions: SelectOption[];
  addPassword: (username: string) => void;
  defaultProfile: string;
  profiles: ProfileItem[];
  reason?: string;
  busy: boolean;
  onSave: (rule: KeepAliveRule, authorization?: ProfileItem) => Promise<void>;
  onCancel: () => void;
}) {
  const [name, setName] = useState("");
  const [bindIP, setBindIP] = useState("__default__");
  const [profile, setProfile] = useState("");
  const [intervalSeconds, setIntervalSeconds] = useState(60);
  const [declared, setDeclared] = useState(false);
  const [autoSwitch, setAutoSwitch] = useState(false);

  useEffect(() => {
    if (!open) return;
    setDeclared(false);
    if (editingRule) {
      setName(editingRule.name || "");
      setBindIP(editingRule.bind_ip || "__default__");
      setProfile(editingRule.profile || "");
      setIntervalSeconds(editingRule.interval_seconds || 60);
      setAutoSwitch(Boolean(editingRule.auto_switch));
    } else {
      setName("");
      setBindIP("__default__");
      setProfile(defaultProfile);
      setIntervalSeconds(60);
      setAutoSwitch(false);
    }
  }, [open, editingRule, defaultProfile]);

  if (!open) return null;

  const isEdit = editingRule !== null;
  const source = profiles.find((p) => (profile ? p.name === profile : p.is_default));
  const target = { profile, bind_ip: bindIP === "__default__" ? "" : bindIP.trim(), auto_switch: autoSwitch };
  const authorize = ruleNeedsGrant(editingRule, target, reason);
  const unknown = source && purposeOf(source) === "unknown";
  const interactive = source?.credential.provider === "keyring" && !source.keyring_sync;
  const blocked = !source
    ? "未找到目标配置，请选择有效的账号配置。"
    : source.credential.provider === "prompt"
      ? "后台无法手动输入密码，请选择托管统一身份认证密码（CAS）的配置。"
      : source.purpose_unavailable || !source.binding
        ? "当前无法确认凭据用途，请检查本机存储。"
        : purposeOf(source) === "key"
          ? "自动重连只支持统一身份认证密码（CAS）。请选择其他配置。"
          : "";
  const disabled = busy || (authorize && (!!blocked || (!!unknown && !declared)));

  const nicOptions: SelectOption[] = [
    { value: "__default__", label: "默认路由（不绑定特定网卡）" },
    ...interfaces.map((iface) => ({
      value: iface.ip,
      label: `${iface.name} (${iface.ip})`,
    })),
  ];
  if (bindIP && bindIP !== "__default__" && !interfaces.some((i) => i.ip === bindIP)) {
    nicOptions.push({ value: bindIP, label: `当前绑定 (${bindIP})` });
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (disabled) return;
    const resolvedBindIP = target.bind_ip;
    const rule: KeepAliveRule = {
      id: editingRule?.id || `rule-${Date.now()}`,
      name: name.trim() || (resolvedBindIP ? `网卡 ${resolvedBindIP}` : "默认网卡"),
      enabled: editingRule ? editingRule.enabled : false,
      profile,
      bind_ip: resolvedBindIP,
      interval_seconds: intervalSeconds,
      max_backoff_seconds: editingRule?.max_backoff_seconds || 300,
      auto_switch: autoSwitch,
    };
    await onSave(rule, authorize ? source : undefined);
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
      <Card className="w-full sm:max-w-md rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4">
        <div className="mx-auto -mt-1 mb-1 h-1 w-10 rounded-full bg-muted-foreground/30 sm:hidden" />
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-semibold">
            {isEdit ? <Pencil className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
            <span>{isEdit ? "编辑自动重连规则" : "添加自动重连规则"}</span>
          </div>
          <Button variant="ghost" size="icon" onClick={onCancel} title="关闭">
            <X className="h-4 w-4" />
          </Button>
        </div>

        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3 text-xs">
          <div className="space-y-1">
            <label className="text-meta font-medium text-muted-foreground">规则备注</label>
            <Input
              placeholder="如 宿舍有线 / 实验室 Wi-Fi"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </div>

          <div className="space-y-1">
            <label className="text-meta font-medium text-muted-foreground">绑定网卡 / 路由</label>
            <Select value={bindIP} onValueChange={setBindIP} options={nicOptions} className="w-full" />
          </div>

          <div className="space-y-1">
            <label className="text-meta font-medium text-muted-foreground">目标账号配置（Profile）</label>
            <Select
              ariaLabel="目标账号配置"
              value={profile ? "named:" + profile : "default"}
              onValueChange={(value) => {
                setProfile(value === "default" ? "" : value.slice(6));
                setDeclared(false);
              }}
              options={[
                { value: "default", label: "跟随默认配置" },
                ...profileOptions.map((opt) => ({ ...opt, value: "named:" + opt.value })),
              ]}
              placeholder="选择目标 Profile"
              disabled={profileOptions.length === 0}
              className="w-full"
            />
          </div>

          <div className="space-y-1">
            <label className="text-meta font-medium text-muted-foreground">状态检测间隔</label>
            <NumberStepper
              value={intervalSeconds}
              min={15}
              max={3600}
              step={15}
              unit="秒"
              onChange={setIntervalSeconds}
            />
          </div>

          <div className="pt-1">
            <label className="inline-flex items-center gap-2 text-xs">
              <Switch
                ariaLabel="检测到其他账号在线时自动注销并切换（默认关闭，防止误踢他人）"
                checked={autoSwitch}
                onCheckedChange={setAutoSwitch}
              />
              检测到其他账号在线时自动注销并切换（默认关闭，防止误踢他人）
            </label>
          </div>

          {(blocked || authorize || interactive) && (
            <div className="rounded-lg bg-muted/50 p-3 text-xs leading-relaxed space-y-2">
              {blocked ? (
                <div role="alert">{blocked}
                  {source && (purposeOf(source)==="key" || source.credential.provider==="prompt") &&
                    <button className="inline-action ml-2" type="button" onClick={()=>addPassword(source.username)}>添加同账号密码配置</button>}
                </div>
              ) : (
                <>
                  {authorize && (
                    <p>
                      允许本规则使用「{source?.name}」的统一身份认证密码（CAS）自动重连。
                      {autoSwitch && "自动换号可能断开原账号和远程连接。"}
                    </p>
                  )}
                  {authorize && unknown && (
                    <label className="flex items-center gap-2">
                      <Switch ariaLabel="这是统一身份认证密码（CAS）" checked={declared} onCheckedChange={setDeclared} />
                      这是统一身份认证密码（CAS），记住本机用途
                    </label>
                  )}
                  {interactive && (
                    <p>此环境读取钥匙串可能要求解锁。离线时仍可重连，无法静默读取时不会自动断开其他账号。</p>
                  )}
                </>
              )}
            </div>
          )}
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" size="sm" onClick={onCancel} disabled={busy}>
              取消
            </Button>
            <Button type="submit" size="sm" disabled={disabled}>
              {authorize ? (isEdit ? "授权并保存" : "授权并添加") : "保存修改"}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}
