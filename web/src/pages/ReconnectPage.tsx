import { paused, recovery, ruleTitle } from "../lib/keepalive";
import { Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";
import { api } from "../lib/api";
import { Badge, Button, Card, Switch } from "../components/ui";
import { type AppView } from "../app/useApplication";
import { useSectionFocus } from "../app/useNavigation";

export function ReconnectPage({ app }: { app: AppView }) {
  const {
    profiles,
    keepAlive,
    setKeepAlive,
    busy,
    triggeringRule,
    setRuleDialog,
    notify,
    requestCheck,
    handleToggleRule,
    loadNetworkInterfaces,
  } = app;
  useSectionFocus(app);
  return (
    <Card className="p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">自动重连规则（多网卡 / 多账号）</h2>
          <p className="text-note text-muted-foreground">同一出口只运行一条规则。检查并重连将在离线时尝试登录。</p>
        </div>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="outline" onClick={() => void loadNetworkInterfaces()}>
            刷新本地网卡
          </Button>
          <Button
            size="sm"
            onClick={() => setRuleDialog({ open: true, editing: null })}
            disabled={profiles.length === 0}
            title={profiles.length === 0 ? "请先添加至少一个账号配置" : "添加自动重连规则"}
          >
            <Plus className="h-3.5 w-3.5" />
            添加规则
          </Button>
        </div>
      </div>

      {keepAlive?.rules.some((r) => r.rule.enabled && !r.rule.bind_ip) &&
        keepAlive.rules.some((r) => r.rule.enabled && r.rule.bind_ip) && (
          <p className="text-xs text-amber-700 dark:text-amber-300">
            默认路由可能与指定网卡共用实际出口，请核对账号和自动换号设置。
          </p>
        )}
      {!keepAlive || keepAlive.rules.length === 0 ? (
        <p className="py-8 text-center text-xs text-muted-foreground">
          暂无自动重连规则，点击右上角「添加规则」创建。
        </p>
      ) : (
        <div className="space-y-2.5">
          {keepAlive.rules.map((item) => (
            <div
              key={item.rule.id}
              id={`keepalive-${item.rule.id}`}
              tabIndex={-1}
              className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border p-3.5 focus:ring-2 focus:ring-sky-500"
            >
              <div className="space-y-1 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-base font-semibold text-foreground">
                    {item.rule.name || item.rule.bind_ip || "默认网卡"}
                  </span>
                  <Badge
                    tone={
                      !item.rule.enabled
                        ? "neutral"
                        : item.state === "online"
                          ? "success"
                          : paused(item)
                            ? "danger"
                            : "warning"
                    }
                  >
                    {paused(item) ? "已暂停" : ruleTitle(item)}
                  </Badge>
                </div>
                <div className="text-muted-foreground text-note tabular-nums wrap-anywhere">
                  网卡：{item.rule.bind_ip ? <span className="font-mono">{item.rule.bind_ip}</span> : "默认路由"} · 配置：{item.rule.profile || "默认"} · 间隔{" "}
                  {item.rule.interval_seconds}s · 自动切换账号：{item.rule.auto_switch ? "开" : "关"}
                </div>
                {paused(item) && (
                  <div className="mt-2 space-y-1 rounded-lg border border-amber-500/25 bg-amber-500/5 p-3 text-note">
                    <p className="font-semibold text-amber-800 dark:text-amber-300">{ruleTitle(item)}</p>
                    <p>{recovery(item, keepAlive)}</p>
                    <p className="text-muted-foreground">
                      {item.lock_reason
                        ? "未占用出口。网络变化不会自动重试。"
                        : item.pause_reason
                          ? (item.wake_retry
                              ? "系统唤醒后最多自动重试一次。"
                              : "请手动处理，网络变化不会自动重试。") + "关闭规则可释放出口。"
                          : "定时检查已暂停，网络变化时可能重新检查。当前仍占用出口，关闭规则可释放。"}
                    </p>
                    {item.last_help_id && <code>{item.last_help_id}</code>}
                  </div>
                )}
                {item.rule.enabled && item.last_check_at && (
                  <p className="text-meta text-muted-foreground tabular-nums">
                    上次检查 {new Date(item.last_check_at).toLocaleString()}
                    {item.next_check_at &&
                      !paused(item) &&
                      ` · 下次检查 ${new Date(item.next_check_at).toLocaleTimeString()}`}
                  </p>
                )}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Switch
                  checked={item.rule.enabled}
                  onCheckedChange={(v) => void handleToggleRule(item.rule, v)}
                  ariaLabel="切换规则自动重连"
                />
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 px-2.5 text-xs"
                  disabled={busy}
                  onClick={() => setRuleDialog({ open: true, editing: item.rule })}
                  title="编辑规则参数"
                >
                  <Pencil className="h-3.5 w-3.5" />
                  编辑
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 px-2.5 text-xs"
                  disabled={!item.rule.enabled || triggeringRule !== null}
                  onClick={() =>
                    item.pause_reason === "reauthorize"
                      ? setRuleDialog({ open: true, editing: item.rule })
                      : requestCheck(item.rule.id)
                  }
                >
                  <RefreshCw className={`h-3.5 w-3.5 ${triggeringRule === item.rule.id ? "animate-spin" : ""}`} />
                  {item.pause_reason === "reauthorize" ? "重新授权" : "检查并重连"}
                </Button>
                {keepAlive.rules.length > 1 && !app.protectedRuleIds?.has(item.rule.id) && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={async () => {
                      try {
                        const snap = await api.deleteKeepAliveRule(item.rule.id);
                        setKeepAlive(snap);
                        notify("info", "已删除规则");
                      } catch (err) {
                        notify("error", err instanceof Error ? err.message : "删除失败");
                      }
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5 text-destructive" />
                  </Button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
