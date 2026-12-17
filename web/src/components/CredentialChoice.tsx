import { useState } from "react";
import type { ProfileItem } from "../lib/api";
import { manualChoice, purposeLabels, purposeOf } from "../lib/credentials";
import { Button, Input, Select } from "./ui";

type Choice = {
  profile: ProfileItem;
  method?: "password" | "key";
  secure: boolean;
  login?: boolean;
  dialog?: boolean;
  busy?: boolean;
  confirmLabel?: string;
  onConfirm: (password?: string, remember?: boolean, method?: "password" | "key") => void;
  onCancel: () => void;
};

export function CredentialChoice({
  profile,
  method: initial = "password",
  secure,
  login = false,
  dialog = false,
  busy,
  confirmLabel = "确认查询",
  onConfirm,
  onCancel,
}: Choice) {
  const buttonSize = dialog ? "md" : "sm";
  const [method, chooseMethod] = useState(initial);
  const mode = manualChoice(profile, method);
  const label = purposeLabels[method];
  const [choice, choose] = useState("stored");
  const needsInput = mode === "input" || mode === "mismatch" || choice === "input";
  const canRemember = mode === "confirm" && !login && !!profile.binding && !profile.purpose_unavailable;
  const options = [
    { value: "stored", label: mode === "confirm" ? "仅本次按" + label + "使用" : "使用已配置的" + label },
    ...(canRemember ? [{ value: "remember", label: "记住本机用途为统一身份认证密码（CAS）" }] : []),
    ...(secure ? [{ value: "input", label: "临时输入" + label }] : []),
  ];
  return (
    <form
      className={dialog ? "space-y-3 text-sm" : "space-y-3 text-xs"}
      onSubmit={(e) => {
        e.preventDefault();
        if (busy || (needsInput && !secure)) return;
        const field = e.currentTarget;
        const input = needsInput ? String(new FormData(field).get("credential") ?? "") : undefined;
        if (needsInput && !input) return;
        field.reset();
        onConfirm(input, !needsInput && canRemember && choice === "remember", method);
      }}
    >
      <p className={dialog ? "leading-relaxed wrap-anywhere" : "leading-relaxed break-words"}>
        「{profile.name}」{profile.username}{dialog ? <br /> : " · "}
        {mode === "mismatch"
          ? "已声明为 " + purposeLabels[purposeOf(profile)] + "，不能用作" + label + "。"
          : profile.purpose_unavailable
            ? "本机用途记录不可用，请临时输入" + label + "。"
            : mode === "input"
              ? "本次需要输入" + label + "。"
              : mode === "confirm"
                ? "凭据用途未声明，请确认使用方式。"
                : label}
        {mode === "confirm" && !login && "IPGW Key 不适用于自助服务。"}
      </p>
      {login && (
        <Select
          ariaLabel="本次登录方式"
          value={method}
          className="w-full"
          onValueChange={(v) => {
            chooseMethod(v as "password" | "key");
            choose("stored");
          }}
          options={[
            { value: "password", label: "统一身份认证密码（CAS）" },
            { value: "key", label: "IPGW Key" },
          ]}
        />
      )}
      {(mode === "confirm" || mode === "stored") && (
        <Select
          ariaLabel="凭据使用方式"
          className="w-full"
          options={options}
          value={choice}
          onValueChange={choose}
          disabled={busy}
        />
      )}
      {canRemember && choice === "remember" && (
        <p className="text-muted-foreground">执行前在本机记住用途，已有后台任务的授权需单独管理。</p>
      )}
      {needsInput &&
        (secure ? (
          <Input
            key={method}
            type="password"
            aria-label={label}
            placeholder={"临时输入" + label + "，不保存"}
            name="credential"
            autoComplete="off"
            required
            autoFocus
          />
        ) : (
          <p role="alert">请通过 HTTPS 或本机回环地址临时输入，或返回选择其他配置。</p>
        ))}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" size={buttonSize} onClick={onCancel} disabled={busy}>
          取消
        </Button>
        <Button type="submit" size={buttonSize} disabled={busy || (needsInput && !secure)}>
          {confirmLabel}
        </Button>
      </div>
    </form>
  );
}
