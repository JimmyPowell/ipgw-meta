import { providerLabels, purposeLabels, purposeOf } from "../lib/credentials";
import { discardOrphan } from "../lib/vault";
import { Pencil, Plus, Trash2, UserCheck } from "lucide-react";
import { api } from "../lib/api";
import { Badge, Button, Card } from "../components/ui";
import { type AppView } from "../app/useApplication";

export function ProfilesPage({ app }: { app: AppView }) {
  const {
    profiles,
    keepAlive,
    defaultImpact,
    busy,
    setBusy,
    setPendingConfirm,
    setProfileDialog,
    notify,
    loadCoreData,
    vault,
    profileFeedback,
  } = app;

  return (
    <Card className="p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">已保存的账号配置（不含明文密码）</h2>
          <p className="text-note text-muted-foreground">管理账号、凭据保存方式和网络出口。</p>
        </div>
        <Button size="sm" onClick={() => setProfileDialog({ open: true, editing: null })} disabled={busy}>
          <Plus className="h-3.5 w-3.5" />
          新增配置
        </Button>
      </div>

      {profiles.length === 0 ? (
        <div className="flex flex-col items-center justify-center gap-3 py-10 text-center">
          <p className="text-note text-muted-foreground">添加常用账号后，无需每次填写学号或工号。</p>
          <Button size="sm" onClick={() => setProfileDialog({ open: true, editing: null })} disabled={busy}>
            <Plus className="h-3.5 w-3.5" />
            新增配置
          </Button>
        </div>
      ) : (
        <div className="space-y-2.5">
          {profiles.map((p) => (
            <div
              key={p.name}
              className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border p-3.5"
            >
              <div className="space-y-1 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[15px] font-semibold leading-snug text-foreground">{p.name}</span>
                  <span className="text-note font-medium text-foreground/80 tabular-nums">
                    {p.username}
                  </span>
                  {p.is_default && <Badge tone="success">默认</Badge>}
                </div>
                <div className="text-xs text-muted-foreground leading-relaxed break-all">
                  {p.credential.provider === "prompt"
                    ? "每次临时输入"
                    : p.purpose_unavailable
                      ? "用途不可用"
                      : purposeLabels[purposeOf(p)]}{" "}
                  · {providerLabels[p.credential.provider]}
                  {p.credential.reference ? ` (${p.credential.reference})` : ""}
                  {p.bind_ip ? ` · 绑定 IP: ${p.bind_ip}` : ""}
                </div>
              </div>
              <div className="flex items-center gap-1.5">
                {!p.is_default && (
                  <Button
                    size="sm"
                    variant="outline"
                    className="h-7 px-2.5 text-xs"
                    disabled={busy}
                    onClick={() =>
                      setPendingConfirm({
                        title: "设为默认配置",
                        description: "将「" + p.name + "」设为默认。" + defaultImpact,
                        confirmLabel: "设为默认",
                        run: async () => {
                          setBusy(true);
                          try {
                            const result = await api.setDefaultProfile(p.name);
                            await loadCoreData();
                            profileFeedback(result, `已将 ${p.name} 设为默认`);
                          } catch (err) {
                            notify("error", err instanceof Error ? err.message : "设置默认失败");
                          } finally {
                            setBusy(false);
                          }
                        },
                      })
                    }
                  >
                    <UserCheck className="h-3.5 w-3.5" />
                    设为默认
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 px-2.5 text-xs"
                  disabled={busy}
                  onClick={() => setProfileDialog({ open: true, editing: p })}
                  title="编辑配置"
                >
                  <Pencil className="h-3.5 w-3.5" />
                  编辑
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  title="删除配置"
                  aria-label={"删除配置 " + p.name}
                  onClick={() =>
                    setPendingConfirm({
                      title: `删除配置 ${p.name}？`,
                      successors: p.is_default
                        ? profiles.filter((other) => other.name !== p.name).map((other) => other.name)
                        : undefined,
                      description:
                        (p.is_default ? defaultImpact : "") +
                        (keepAlive?.rules.some((r) => r.rule.enabled && r.rule.profile === p.name)
                          ? "相关自动重连规则将暂停。"
                          : "") +
                        (vault.list.some(
                          (a) => a.user === p.username && a.policy.auto && a.policy.profile === p.name,
                        )
                          ? profiles.some((other) => other.username === p.username && other.name !== p.name)
                            ? "此配置正用于自动同步。删除后保留历史并暂停同步，需要在「账单与历史」重新授权。"
                            : "这是该账号最后一个配置。删除后自动同步关闭，历史默认归档。恢复时需添加同账号配置并重新关联。"
                          : "仅移除配置引用。最后一个关联配置移除时，历史默认归档，自动同步停止。可在设置与安全中删除归档。"),
                      confirmLabel: "确认删除",
                      destructive: true,
                      dontAskAgainLabel: vault.list.some(
                        (a) =>
                          a.user === p.username &&
                          !a.policy.archived &&
                          a.profiles?.length === 1 &&
                          Object.keys(a.policy.months).length > 0,
                      )
                        ? "同时永久删除该账号的本机历史"
                        : undefined,
                      run: async (removeHistory, successor) => {
                        setBusy(true);
                        try {
                          const result = await api.deleteProfile(p.name, successor);
                          await loadCoreData();
                          if (removeHistory) {
                            await discardOrphan(p.username);
                            await vault.reload();
                            notify(
                              "info",
                              result.history_sync
                                ? "配置和本机历史已删除，自动同步已关闭。"
                                : "配置和本机历史已删除。",
                            );
                          } else {
                            profileFeedback(result, "已删除 " + p.name);
                          }
                        } catch (err) {
                          notify("error", err instanceof Error ? err.message : "删除失败");
                        } finally {
                          setBusy(false);
                        }
                      },
                    })
                  }
                >
                  <Trash2 className="h-3.5 w-3.5 text-destructive" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
