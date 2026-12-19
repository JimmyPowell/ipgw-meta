import { useState, type MouseEvent } from "react";
import { ArrowUpRight, Copy, Download, RefreshCw, Sparkles } from "lucide-react";
import { Badge, Button, Card } from "../components/ui";
import { type AppView } from "../app/useApplication";
import { api } from "../lib/api";
import { projectWebsite } from "../lib/website";

export function VersionCard({ app }: { app: AppView }) {
  const {
    auth,
    isDev,
    versionText,
    systemInfo,
    selfUpdate,
    updateCheck,
    updateChecking,
    openReleaseNotes,
    handleCheckUpdate,
    handleApplySelfUpdate,
    copyText,
    availableUpdate,
    uiReleaseURL,
  } = app;

  const [showWebsiteAddress, setShowWebsiteAddress] = useState(false);
  function openWebsite(event: MouseEvent<HTMLAnchorElement>) {
    if (event.button !== 0 && event.button !== 1) return;
    if (!auth.desktop_mode) {
      // A native new-tab link cannot report whether the browser blocked it.
      setShowWebsiteAddress(true);
      return;
    }
    event.preventDefault();
    void api.openHelp("website")
      .then(({ opened }) => setShowWebsiteAddress(!opened))
      .catch(() => setShowWebsiteAddress(true));
  }

  return (
    <Card className="@container p-5 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="space-y-0.5 min-w-0">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h2 className="flex items-center gap-2 text-base font-semibold">
              <Download className="h-4 w-4 text-muted-foreground shrink-0" />
              版本与安全更新
            </h2>
            <a
              href={projectWebsite}
              target="_blank"
              rel="noopener noreferrer"
              onClick={openWebsite}
              onAuxClick={openWebsite}
              className="inline-flex items-center gap-0.5 text-xs font-medium text-muted-foreground hover:text-foreground hover:underline underline-offset-4"
            >
              IPGW-Meta 官网
              <ArrowUpRight className="h-3.5 w-3.5" aria-hidden />
            </a>
          </div>
          <p className="text-note text-muted-foreground">内置协议内核随客户端一起发布。</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="outline" onClick={() => openReleaseNotes()}>
            <Sparkles className="h-3.5 w-3.5" />
            查看更新日志
          </Button>
          <Button size="sm" variant="outline" onClick={() => void handleCheckUpdate()} disabled={updateChecking}>
            <RefreshCw className={`h-3.5 w-3.5 ${updateChecking ? "animate-spin" : ""}`} />
            检查更新
          </Button>
        </div>
      </div>

      {showWebsiteAddress && (
        <div role="status" className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span>{auth.desktop_mode ? "无法打开浏览器，请手动访问" : "若未打开，可手动访问"}</span>
          <span className="select-text break-all">{projectWebsite}</span>
          <Button size="sm" variant="outline" onClick={() => void copyText(projectWebsite, "官网网址")}>
            <Copy className="h-3.5 w-3.5" />
            复制网址
          </Button>
        </div>
      )}

      <div className="divide-y divide-border rounded-lg border border-border bg-muted/30 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5">
          <div className="flex flex-wrap items-center gap-2 min-w-0">
            <span className="font-medium">客户端界面 ({auth.desktop_mode ? "Desktop GUI" : "WebUI"})</span>
            <span className="font-mono text-muted-foreground">{versionText}</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {isDev ? (
              <Badge tone="success">开发版，已视为最新</Badge>
            ) : updateCheck?.kind === "error" ? (
              <Badge tone="danger">检查失败</Badge>
            ) : availableUpdate ? (
              <span title={`可更新至 ${availableUpdate}`}>
                <Badge tone="warning">
                  可更新<span className="hidden @[420px]:inline">至 {availableUpdate}</span>
                </Badge>
              </span>
            ) : updateCheck?.kind === "no_update" ? (
              <span title={`最新发布 ${updateCheck.version}`}>
                <Badge tone="success">无可用更新</Badge>
              </span>
            ) : updateCheck?.kind === "no_release" ? (
              <Badge>暂无发布</Badge>
            ) : null}
            {availableUpdate &&
              systemInfo?.can_self_update === true &&
              systemInfo.update_method === "in_place" && (
                <Button
                  size="sm"
                  disabled={
                    selfUpdate !== null &&
                    ["downloading", "verifying", "applying", "restarting"].includes(selfUpdate.state)
                  }
                  onClick={() => void handleApplySelfUpdate(availableUpdate)}
                >
                  <Download className="h-3.5 w-3.5" />
                  {selfUpdate && ["downloading", "verifying", "applying", "restarting"].includes(selfUpdate.state)
                    ? "更新中…"
                    : "立即更新并重启"}
                </Button>
              )}
            {uiReleaseURL && (
              <a
                href={uiReleaseURL}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-0.5 font-medium text-foreground hover:underline whitespace-nowrap shrink-0"
              >
                Release
                <ArrowUpRight className="h-3.5 w-3.5" />
              </a>
            )}
          </div>
        </div>

        {updateCheck?.kind === "error" && (
          <div role="status" className="px-3.5 py-2.5 break-words text-destructive">
            {updateCheck.detail}
          </div>
        )}

        {selfUpdate && selfUpdate.state !== "idle" && (
          <div className="px-3.5 py-2.5 space-y-1.5 bg-muted/40">
            <div className="flex items-center justify-between text-meta">
              <span className={selfUpdate.state === "error" ? "text-destructive" : "text-foreground"}>
                {selfUpdate.error ? `更新失败：${selfUpdate.error}` : selfUpdate.message}
              </span>
              <span className="tabular-nums text-muted-foreground">{selfUpdate.progress_percent}%</span>
            </div>
            <div className="h-1.5 w-full rounded-full bg-muted overflow-hidden">
              <div
                className={`h-full transition-all duration-200 ${
                  selfUpdate.state === "error" ? "bg-destructive" : "bg-emerald-500"
                }`}
                style={{ width: `${Math.min(100, Math.max(0, selfUpdate.progress_percent))}%` }}
              />
            </div>
          </div>
        )}

        {availableUpdate && systemInfo && systemInfo.can_self_update === false && (
          <div className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-meta text-muted-foreground bg-muted/20">
            {systemInfo.update_method === "docker" ? (
              <>
                <span>
                  容器模式不支持应用内直接替换二进制，请执行{" "}
                  <span className="font-mono text-foreground">
                    docker compose pull &amp;&amp; docker compose up -d
                  </span>{" "}
                  完成升级。
                </span>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 px-2.5 text-meta"
                  onClick={() => void copyText("docker compose pull && docker compose up -d", "Docker 升级命令")}
                >
                  <Copy className="h-3 w-3" />
                  复制命令
                </Button>
              </>
            ) : systemInfo.update_method === "deb" ? (
              <>
                <span>
                  当前通过 Debian / Ubuntu 系统包（位于{" "}
                  <span className="font-mono text-foreground">{systemInfo.install_dir || "/usr/bin"}</span>
                  ）安装，请运行一键安装脚本或下载新版 `.deb` 由 `apt` 升级。
                </span>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 px-2.5 text-meta"
                  onClick={() =>
                    void copyText(
                      "curl -fsSL https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.sh | bash",
                      "Linux 升级命令",
                    )
                  }
                >
                  <Copy className="h-3 w-3" />
                  复制升级命令
                </Button>
              </>
            ) : systemInfo.update_method === "rpm" ? (
              <span>
                当前通过 RPM 系统包（位于{" "}
                <span className="font-mono text-foreground">{systemInfo.install_dir || "/usr/bin"}</span>
                ）安装，请通过右侧 Release 页面下载新版包并使用系统包管理器（如 `dnf` / `rpm`）升级。
              </span>
            ) : (
              <span>
                {systemInfo.self_update_disabled_reason === "install_dir_not_writable"
                  ? `当前安装目录（${systemInfo.install_dir || "系统目录"}）不可写，普通用户无法应用内就地替换；请使用安装脚本、管理员权限或右侧 Release 页面手动升级。`
                  : "当前运行平台不支持应用内自动替换，请通过右侧 Release 页面下载新版本手动升级。"}
              </span>
            )}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5">
          <div className="flex flex-wrap items-center gap-2 min-w-0">
            <span className="font-medium">内置协议内核</span>
            <span className="font-mono text-muted-foreground">{auth.core_version || "—"}</span>
            {auth.source_build && (
              <Badge>
                源码构建{auth.build_revision && <span className="ml-1 font-mono">{auth.build_revision}</span>}
              </Badge>
            )}
          </div>
        </div>
      </div>
    </Card>
  );
}
