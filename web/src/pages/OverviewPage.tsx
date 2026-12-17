import { TemporaryLogin } from "../components/TemporaryLogin";
import { paused, ruleTitle } from "../lib/keepalive";
import {
  Activity,
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  LogIn,
  LogOut,
  Plus,
  RefreshCw,
  ShieldCheck,
} from "lucide-react";
import { formatBytes, formatDuration, formatMoney } from "../lib/utils";
import { Badge, Button, Card, Select, Switch } from "../components/ui";
import { type AppView } from "../app/useApplication";

export function OverviewPage({ app }: { app: AppView }) {
  const {
    auth,
    selectTab,
    status,
    statusError,
    profileLoad,
    profiles,
    selectedProfile,
    selectProfile,
    keepAlive,
    activities,
    interfaces,
    busy,
    logoutMenuOpen,
    setLogoutMenuOpen,
    logoutMenuRef,
    triggeringRule,
    setOneTimeDialog,
    setProfileDialog,
    currentProfile,
    profileSelectOptions,
    refreshStatus,
    loginMethod,
    account,
    accountLoading,
    handleLoginClick,
    requestLogoutWithConfirm,
    requestLogoutAllWithConfirm,
    requestCheck,
    openRule,
    handleToggleRule,
    handleLoadAccountClick,
    isMobileLayout,
  } = app;

  const online = status?.session === "online";
  const kaTone =
    keepAlive?.state === "online"
      ? "success"
      : keepAlive?.state?.startsWith("paused_")
        ? "danger"
        : keepAlive?.enabled_count
          ? "warning"
          : "neutral";
  return (
    <div className="space-y-4">
      {/* Hero Status Card */}
      <Card className="@container p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <h2 className="text-base/6 font-semibold">校园网连接状态</h2>
              <Badge
                tone={
                  online
                    ? "success"
                    : statusError
                      ? "danger"
                      : status?.network === "unreachable" && status?.local_network !== "none"
                        ? "warning"
                        : "neutral"
                }
              >
                {online
                  ? "已在线"
                  : status?.session === "offline"
                    ? "离线"
                    : status?.network === "unreachable" && status?.local_network === "none"
                      ? "无网络连接"
                      : status?.network === "unreachable"
                        ? "网关不可达"
                        : statusError
                          ? "探测异常"
                          : "未知"}
              </Badge>
            </div>
            <p className="text-note text-muted-foreground">
              {status?.network === "unreachable" && status?.local_network === "none"
                ? "未检测到可用本地网络连接，请检查 Wi-Fi 或网线"
                : status?.network === "unreachable"
                  ? "当前网络无法访问校园网认证网关（可能处于非校园网环境）"
                  : "实时同步校园网网关在线状态"}
            </p>
          </div>
          <Button variant="outline" size="sm" onClick={() => void refreshStatus()} disabled={busy}>
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} />
            刷新状态
          </Button>
        </div>

        {statusError && (
          <div className="flex items-start gap-2 rounded-lg border border-amber-500/35 bg-amber-500/10 px-3 py-2 text-note text-amber-700 dark:text-amber-300">
            <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
            <span>{statusError}</span>
          </div>
        )}

        <div className="grid grid-cols-2 @[560px]:grid-cols-4 gap-3">
          <div className="rounded-lg bg-muted/50 p-3 min-w-0">
            <div className="text-meta text-muted-foreground">当前账号</div>
            <div className="mt-1 text-sm font-semibold tabular-nums truncate">
              {status?.username || "--"}
            </div>
          </div>
          <div className="rounded-lg bg-muted/50 p-3 min-w-0">
            <div className="text-meta text-muted-foreground">在线 IPv4</div>
            <div
              className="mt-1 text-sm font-semibold font-mono tabular-nums truncate"
              title={status?.online_ip || undefined}
            >
              {status?.online_ip || "--"}
            </div>
          </div>
          <div className="rounded-lg bg-muted/50 p-3 min-w-0">
            <div className="text-meta text-muted-foreground">已用流量</div>
            <div className="mt-1 text-sm font-semibold tabular-nums truncate">
              {online ? (
                status?.summary ? (
                  formatBytes(status.summary.traffic_bytes)
                ) : account ? (
                  formatBytes(account.package.used_traffic_bytes)
                ) : (
                  <button
                    type="button"
                    onClick={() => handleLoadAccountClick(true)}
                    disabled={accountLoading}
                    className="text-xs inline-action disabled:opacity-50"
                  >
                    {accountLoading ? "拉取中…" : "从自助服务拉取"}
                  </button>
                )
              ) : (
                "--"
              )}
            </div>
          </div>
          <div className="rounded-lg bg-muted/50 p-3 min-w-0">
            <div className="text-meta text-muted-foreground">余额 / 时长</div>
            <div className="mt-1 text-sm font-semibold tabular-nums truncate">
              {online ? (
                status?.summary?.balance ? (
                  formatMoney(status.summary.balance)
                ) : account?.package.balance ? (
                  formatMoney(account.package.balance)
                ) : status?.summary ? (
                  formatDuration(status.summary.duration_seconds)
                ) : account ? (
                  formatDuration(account.package.used_duration_seconds)
                ) : (
                  <button
                    type="button"
                    onClick={() => handleLoadAccountClick(true)}
                    disabled={accountLoading}
                    className="text-xs inline-action disabled:opacity-50"
                  >
                    {accountLoading ? "拉取中…" : "从自助服务拉取"}
                  </button>
                )
              ) : (
                "--"
              )}
            </div>
          </div>
        </div>

        <div className="space-y-3 pt-3 border-t border-border">
          {profileLoad === "loading" && (
            <div role="status" className="text-note text-muted-foreground">
              正在读取账号配置…
            </div>
          )}
          {profileLoad === "ready" && profiles.length === 0 && online && (
            <Button size="sm" onClick={() => setProfileDialog({ open: true, editing: null, home: true })}>
              <Plus size={14} />
              添加账号配置
            </Button>
          )}
          {/* Primary Row: Mobile stacks full-width Select + 2-col actions; Desktop keeps single adaptive row */}
          <div className={isMobileLayout ? "space-y-2" : "flex items-center gap-2 min-w-0"}>
            {profiles.length > 0 && profileLoad === "ready" && (
              <div className={isMobileLayout ? "flex items-center gap-2" : "contents"}>
                <span
                  className={`text-xs text-muted-foreground shrink-0 ${isMobileLayout ? "" : "hidden @[430px]:inline"}`}
                >
                  目标配置
                </span>
                <Select
                  value={selectedProfile}
                  onValueChange={(val) => {
                    selectProfile(val);
                    void refreshStatus(val);
                  }}
                  options={profileSelectOptions}
                  placeholder="选择账号配置"
                  disabled={profiles.length === 0}
                  className="h-8 flex-1 min-w-32"
                />
              </div>
            )}
            <div className={isMobileLayout ? "grid grid-cols-2 gap-2" : "contents"}>
              {profiles.length > 0 && profileLoad === "ready" && (
                <Button
                  size="sm"
                  className={isMobileLayout ? "w-full justify-center" : undefined}
                  onClick={() => handleLoginClick(loginMethod)}
                  disabled={busy || !selectedProfile}
                >
                  <LogIn className="h-3.5 w-3.5 shrink-0" />
                  {loginMethod === "key" ? (
                    "IPGW Key 登录"
                  ) : currentProfile?.credential.provider === "prompt" ? (
                    "临时输入登录"
                  ) : isMobileLayout ? (
                    "托管登录"
                  ) : (
                    <span>
                      <span className="hidden @[520px]:inline">托管</span>登录
                    </span>
                  )}
                </Button>
              )}
              <div className={`relative ${isMobileLayout ? "w-full" : "shrink-0"}`} ref={logoutMenuRef}>
                <Button
                  size="sm"
                  variant="secondary"
                  className={isMobileLayout ? "w-full justify-center" : undefined}
                  onClick={() => setLogoutMenuOpen((prev) => !prev)}
                  disabled={busy}
                  aria-expanded={logoutMenuOpen}
                  aria-haspopup="menu"
                >
                  <LogOut className="h-3.5 w-3.5 shrink-0" />
                  注销
                  <ChevronDown className="h-3.5 w-3.5 opacity-75 shrink-0" />
                </Button>
                {logoutMenuOpen && (
                  <div
                    role="menu"
                    className="absolute right-0 mt-1.5 z-40 min-w-56 max-h-72 overflow-y-auto rounded-xl border border-border bg-popover p-1 text-popover-foreground shadow-lg"
                  >
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => requestLogoutWithConfirm(undefined, "默认路由")}
                      className="flex w-full flex-col items-start rounded-lg px-3 py-2 text-left text-xs transition-colors hover:bg-muted cursor-pointer"
                    >
                      <span className="font-medium">注销 · 默认路由</span>
                      <span className="text-meta text-muted-foreground">系统默认出站路由</span>
                    </button>
                    {interfaces.length > 0 && <div className="my-1 border-t border-border/60" />}
                    {interfaces.map((iface) => (
                      <button
                        key={`${iface.index}-${iface.ip}`}
                        type="button"
                        role="menuitem"
                        onClick={() => requestLogoutWithConfirm(iface.ip, `${iface.name} (${iface.ip})`)}
                        className="flex w-full flex-col items-start rounded-lg px-3 py-2 text-left text-xs transition-colors hover:bg-muted cursor-pointer"
                      >
                        <span className="font-medium truncate max-w-full">注销 · {iface.name}</span>
                        <span className="font-mono text-meta text-muted-foreground">{iface.ip}</span>
                      </button>
                    ))}
                    <div className="my-1 border-t border-border/60" />
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => requestLogoutAllWithConfirm()}
                      className="flex w-full flex-col items-start rounded-lg px-3 py-2 text-left text-xs transition-colors hover:bg-destructive/10 text-destructive cursor-pointer"
                    >
                      <span className="font-medium">全部注销</span>
                      <span className="text-meta opacity-80">逐一注销本机全部 IPv4 网卡</span>
                    </button>
                  </div>
                )}
              </div>
            </div>
            {!isMobileLayout && (
              <Button
                size="sm"
                variant="outline"
                className="hidden @[600px]:inline-flex"
                onClick={() => requestLogoutAllWithConfirm()}
                disabled={busy}
                title="逐一注销本机全部 IPv4 网卡的校园网会话"
              >
                <LogOut className="h-3.5 w-3.5 shrink-0" />
                全部注销
              </Button>
            )}
          </div>

          {profileLoad === "ready" && (
            <TemporaryLogin
              desktop={!!auth.desktop_mode}
              busy={busy}
              onLogin={(mode) => setOneTimeDialog({ mode, allowModeSwitch: true })}
              onAddProfile={
                !profiles.length && !online
                  ? () => setProfileDialog({ open: true, editing: null, home: true })
                  : undefined
              }
            />
          )}
        </div>
      </Card>

      {/* Auto-Reconnect & Activity Grid (fixed equal height h-64) */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <Card className="@container p-5 h-64 flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2 shrink-0 min-w-0">
            <div className="flex items-center gap-2 min-w-0">
              <ShieldCheck className="h-4 w-4 text-emerald-500 shrink-0" />
              <h3 className="text-base/6 font-semibold whitespace-nowrap shrink-0">自动重连</h3>
              <Badge tone={kaTone} className="whitespace-nowrap shrink-0 tabular-nums">
                {keepAlive && keepAlive.enabled_count > 0
                  ? `在线 ${keepAlive.online_count}/${keepAlive.enabled_count} · 暂停 ${keepAlive.alert_count}`
                  : "已关闭"}
              </Badge>
            </div>
            <div className="flex items-center gap-1 shrink-0">
              <Button
                size="sm"
                variant="ghost"
                className="whitespace-nowrap px-2"
                onClick={() => selectTab("reconnect")}
              >
                管理规则
              </Button>
              <Button
                size="sm"
                variant="outline"
                className="whitespace-nowrap px-2"
                title="全部检查并重连"
                aria-label="全部检查并重连"
                disabled={!keepAlive?.enabled_count || busy || triggeringRule !== null}
                onClick={() => requestCheck()}
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 shrink-0 ${triggeringRule === "__all__" ? "animate-spin" : ""}`}
                />
                <span className="hidden @[420px]:inline">全部检查并重连</span>
              </Button>
            </div>
          </div>

          <div className="flex-1 overflow-y-auto space-y-1.5 pr-1 text-note">
            {!keepAlive || keepAlive.rules.length === 0 ? (
              <p className="text-muted-foreground py-4 text-center">
                暂无自动重连规则，点击右上角「管理规则」添加
              </p>
            ) : (
              keepAlive.rules.map((item) => {
                const dotColor = !item.rule.enabled
                  ? "bg-zinc-400"
                  : item.state === "online"
                    ? "bg-emerald-500"
                    : paused(item)
                      ? "bg-amber-500"
                      : "bg-sky-500 animate-pulse";
                return (
                  <div
                    key={item.rule.id}
                    className="flex items-center justify-between gap-2 rounded-lg bg-muted/40 pr-3"
                  >
                    <button
                      className="rule-link flex items-center gap-2.5 min-w-0 flex-1 text-left"
                      onClick={() => openRule(item.rule.id)}
                      title="查看规则与恢复指引"
                    >
                      <span className={`h-2 w-2 rounded-full shrink-0 ${dotColor}`} />
                      <div className="min-w-0 space-y-0.5">
                        <div className="text-sm font-semibold leading-snug truncate">
                          {item.rule.name || item.rule.bind_ip || "默认网卡"}
                          {item.rule.bind_ip && (
                            <span className="ml-1.5 font-mono text-xs font-normal text-muted-foreground tabular-nums">
                              {item.rule.bind_ip}
                            </span>
                          )}
                        </div>
                        <div className="text-note text-muted-foreground truncate">
                          {item.rule.profile || "默认配置"} · {ruleTitle(item)}
                        </div>
                      </div>
                      <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                    </button>
                    <Switch
                      checked={item.rule.enabled}
                      onCheckedChange={(v) => void handleToggleRule(item.rule, v)}
                      ariaLabel={`切换 ${item.rule.name || item.rule.id} 自动重连`}
                    />
                  </div>
                );
              })
            )}
          </div>
        </Card>

        <Card className="p-5 h-64 flex flex-col gap-3">
          <div className="flex items-center gap-2 shrink-0">
            <Activity className="h-4 w-4 text-muted-foreground" />
            <h3 className="text-base/6 font-semibold">最近活动</h3>
          </div>
          <div className="flex-1 overflow-y-auto space-y-1.5 pr-1 text-note">
            {activities.length === 0 ? (
              <p className="text-muted-foreground py-4 text-center">暂无操作记录</p>
            ) : (
              activities.slice(0, 20).map((a) => (
                <div
                  key={a.id}
                  className="flex items-center justify-between gap-2 rounded-md bg-muted/40 px-3 py-2"
                >
                  <span className="text-note truncate">
                    <span className="font-medium text-foreground">{a.action}</span> ·{" "}
                    <span className="text-muted-foreground">{a.message || a.outcome}</span>
                  </span>
                  <span className="text-meta text-muted-foreground shrink-0 tabular-nums">
                    {new Date(a.timestamp).toLocaleTimeString()}
                  </span>
                </div>
              ))
            )}
          </div>
        </Card>
      </div>
    </div>
  );
}
