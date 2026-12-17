import { useState } from "react";
import { ExternalLink } from "lucide-react";
import { api, type CredentialPurpose } from "../lib/api";
import { Help } from "./Overlays";

const pages = {
  key: { name: "获取 IPGW Key", target: "ipgw_key", url: "https://ipgw.neu.edu.cn/ipgw-key/" },
  password: { name: "忘记密码", target: "cas_reset", url: "https://pass.neu.edu.cn/tpass/pwd" },
} as const;

function SchoolLink({ desktop, method }: { desktop: boolean; method: keyof typeof pages }) {
  const page = pages[method];
  const [failed, fail] = useState(false);
  const [copied, copy] = useState(false);
  return (
    <span className="inline-flex flex-wrap items-center gap-1">
      <a
        className="inline-flex items-center gap-1 text-foreground underline underline-offset-4"
        target="_blank"
        rel="noreferrer noopener"
        href={page.url}
        onClick={
          desktop
            ? (e) => {
                e.preventDefault();
                void api.openHelp(page.target).catch(() => fail(true));
              }
            : undefined
        }
      >
        {page.name}
        <ExternalLink size={12} />
      </a>
      {failed && (
        <span role="alert" className="break-all select-text">
          请在浏览器打开 {page.url}{" "}
          <button
            type="button"
            className="inline-action"
            onClick={() =>
              void navigator.clipboard
                ?.writeText(page.url)
                .then(() => copy(true))
                .catch(() => copy(false))
            }
          >
            {copied ? "已复制" : "复制网址"}
          </button>
        </span>
      )}
    </span>
  );
}

export function CredentialHint({ purpose, desktop }: { purpose: CredentialPurpose; desktop: boolean }) {
  return (
    <div className="min-h-10 sm:min-h-6 flex flex-wrap items-center justify-between gap-1 text-xs text-muted-foreground">
      {purpose === "unknown" ? (
        "使用时再确认是密码还是网关密钥。"
      ) : (
        <>
          <span>
            {purpose === "key" ? "学校提供的网关专用登录密钥。" : "登录学校统一身份认证时使用的密码。"}
          </span>
          <SchoolLink key={purpose} method={purpose} desktop={desktop} />
        </>
      )}
    </div>
  );
}

export function CredentialHelp({ desktop }: { desktop: boolean }) {
  return (
    <Help info label="密码和 IPGW Key 怎么选">
      <div className="space-y-2">
        <strong>密码和 IPGW Key 怎么选</strong>
        <div>统一身份认证密码（CAS）可用于网关和自助服务。只需登录网关时，也可使用 IPGW Key。</div>
        <table className="w-full text-center text-xs">
          <thead>
            <tr>
              <th className="text-left">功能</th>
              <th>密码</th>
              <th>IPGW Key</th>
            </tr>
          </thead>
          <tbody>
            {["校园网登录", "套餐与账单", "在线设备管理", "UI 自动重连", "账单自动同步", "CLI 前台保活"].map(
              (label, i) => (
                <tr key={label}>
                  <td className="py-0.5 text-left">{label}</td>
                  <td>✓</td>
                  <td>{i === 0 || i === 5 ? "✓" : "—"}</td>
                </tr>
              ),
            )}
          </tbody>
        </table>
        <div className="flex justify-between gap-2">
          <SchoolLink desktop={desktop} method="password" />
          <SchoolLink desktop={desktop} method="key" />
        </div>
      </div>
    </Help>
  );
}
