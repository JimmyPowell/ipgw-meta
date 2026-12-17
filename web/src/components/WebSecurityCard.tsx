import { useEffect, useState } from "react";
import { RefreshCw, Save, Shield } from "lucide-react";
import { api, type WebConfigResponse } from "../lib/api";
import { Badge, Button, Card, Switch } from "./ui";

function parseLines(raw: string): string[] {
  return raw
    .split(/[\n,;]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function WebSecurityCard({
  onNotify,
  onSaved,
}: {
  onNotify: (tone: "info" | "error", msg: string) => void;
  onSaved?: () => void;
}) {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [resp, setResp] = useState<WebConfigResponse | null>(null);
  const [trustProxy, setTrustProxy] = useState(false);
  const [trustedProxiesText, setTrustedProxiesText] = useState("");
  const [allowedOriginsText, setAllowedOriginsText] = useState("");
  const [clickjacking, setClickjacking] = useState(true);

  const load = async () => {
    setLoading(true);
    try {
      const data = await api.getWebConfig();
      setResp(data);
      setTrustProxy(Boolean(data.config.trust_proxy));
      setTrustedProxiesText((data.config.trusted_proxies ?? []).join(", "));
      setAllowedOriginsText((data.config.allowed_origins ?? []).join("\n"));
      setClickjacking(data.config.clickjacking_protection !== false);
    } catch (err) {
      onNotify("error", err instanceof Error ? err.message : "读取反代安全配置失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const handleSave = async () => {
    setSaving(true);
    try {
      const data = await api.saveWebConfig({
        trust_proxy: trustProxy,
        trusted_proxies: parseLines(trustedProxiesText),
        allowed_origins: parseLines(allowedOriginsText),
        clickjacking_protection: clickjacking,
      });
      setResp(data);
      setTrustProxy(Boolean(data.config.trust_proxy));
      setTrustedProxiesText((data.config.trusted_proxies ?? []).join(", "));
      setAllowedOriginsText((data.config.allowed_origins ?? []).join("\n"));
      setClickjacking(data.config.clickjacking_protection !== false);
      onNotify("info", "反向代理与访问安全配置已保存并立即生效");
      onSaved?.();
    } catch (err) {
      onNotify("error", err instanceof Error ? err.message : "保存配置失败");
    } finally {
      setSaving(false);
    }
  };

  const locks = resp?.locks;

  return (
    <Card className="p-5 space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <Shield className="h-4 w-4 text-primary" />
            <h2 className="text-base font-semibold">反向代理与访问安全</h2>
            {resp?.config_path && (
              <Badge tone="neutral" className="font-mono text-[0.6875rem]/4">
                ipgw-web.yaml
              </Badge>
            )}
          </div>
          <p className="text-note text-muted-foreground">
            适配极空间 / 群晖自带远程访问及 Nginx / Caddy 反向代理，保存后立即热生效并持久化到{" "}
            <code className="rounded bg-muted px-1 py-0.5 font-mono text-meta">
              {resp?.config_path || "/data/ipgw-web.yaml"}
            </code>
            。
          </p>
        </div>
        <Button size="sm" variant="ghost" onClick={() => void load()} disabled={loading || saving}>
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
          刷新
        </Button>
      </div>

      {loading && !resp ? (
        <div className="py-4 text-xs text-muted-foreground">正在加载服务端安全配置…</div>
      ) : (
        <div className="space-y-4 text-xs">
          {/* Reverse proxy toggle */}
          <div className="rounded-lg border border-border bg-muted/25 p-3.5 space-y-3">
            <div className="flex items-center justify-between gap-3">
              <div className="space-y-0.5">
                <div className="flex items-center gap-2 font-medium text-foreground">
                  <span>启用反向代理支持</span>
                  {locks?.trust_proxy && <Badge tone="warning">由环境变量锁定</Badge>}
                </div>
                <p className="text-note text-muted-foreground">
                  开启后自动识别反代传入的 <code className="font-mono">X-Forwarded-Host</code> 与{" "}
                  <code className="font-mono">X-Forwarded-Proto / Forwarded</code>，解决代理改写 Host 导致的跨域拒绝与 HTTPS 识别问题。
                </p>
              </div>
              <Switch
                checked={trustProxy}
                disabled={Boolean(locks?.trust_proxy) || saving}
                onCheckedChange={setTrustProxy}
              />
            </div>

            {trustProxy && (
              <div className="space-y-1.5 pt-1 border-t border-border/60">
                <div className="flex items-center gap-2">
                  <label className="font-medium text-foreground">受信任的代理 IP / CIDR（可选）</label>
                  {locks?.trusted_proxies && <Badge tone="warning">由环境变量锁定</Badge>}
                </div>
                <input
                  type="text"
                  value={trustedProxiesText}
                  disabled={Boolean(locks?.trusted_proxies) || saving}
                  onChange={(e) => setTrustedProxiesText(e.target.value)}
                  placeholder="留空信任所有代理转发头；或填 127.0.0.1, 172.16.0.0/12, 192.168.0.0/16"
                  className="w-full rounded-md border border-border bg-background px-3 py-2 font-mono text-xs text-foreground placeholder:text-muted-foreground/70 focus:outline-none focus:ring-1 focus:ring-primary disabled:opacity-60"
                />
              </div>
            )}
          </div>

          {/* Allowed Origins / Domains */}
          <div className="rounded-lg border border-border bg-muted/25 p-3.5 space-y-2">
            <div className="flex items-center gap-2">
              <label className="font-medium text-foreground">允许的来源 / 域名白名单（可选）</label>
              {locks?.allowed_origins && <Badge tone="warning">由环境变量锁定</Badge>}
            </div>
            <p className="text-note text-muted-foreground">
              若代理既改写 Host 又不透传 <code className="font-mono">X-Forwarded-Host</code>，可在此按行填写允许访问的 Origin 或域名（支持通配如{" "}
              <code className="font-mono">https://*.zspace.cn</code> 或 <code className="font-mono">*.example.com</code>，禁止填裸 <code className="font-mono">*</code>）。
            </p>
            <textarea
              rows={2}
              value={allowedOriginsText}
              disabled={Boolean(locks?.allowed_origins) || saving}
              onChange={(e) => setAllowedOriginsText(e.target.value)}
              placeholder={"https://*.zspace.cn\nhttps://nas.example.com:8443"}
              className="w-full rounded-md border border-border bg-background px-3 py-2 font-mono text-xs text-foreground placeholder:text-muted-foreground/70 focus:outline-none focus:ring-1 focus:ring-primary disabled:opacity-60"
            />
          </div>

          {/* Clickjacking protection */}
          <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-muted/25 p-3.5">
            <div className="space-y-0.5">
              <div className="flex items-center gap-2 font-medium text-foreground">
                <span>启用「点击劫持」保护</span>
                {locks?.clickjacking_protection && <Badge tone="warning">由环境变量锁定</Badge>}
              </div>
              <p className="text-note text-muted-foreground">
                默认开启（输出 <code className="font-mono">X-Frame-Options: DENY</code>）；若通过极空间等 NAS 远程门户以 iframe 嵌入打开被拦截，可按需关闭。
              </p>
            </div>
            <Switch
              checked={clickjacking}
              disabled={Boolean(locks?.clickjacking_protection) || saving}
              onCheckedChange={setClickjacking}
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <span className="text-meta text-muted-foreground">
              优先级：命令行参数 &gt; 环境变量（IPGW_WEB_*）&gt; ipgw-web.yaml
            </span>
            <Button size="sm" onClick={() => void handleSave()} disabled={saving}>
              <Save className="h-3.5 w-3.5" />
              {saving ? "保存中…" : "保存并立即生效"}
            </Button>
          </div>
        </div>
      )}
    </Card>
  );
}
