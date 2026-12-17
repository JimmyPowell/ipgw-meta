import { QrCode, RefreshCw } from "lucide-react";
import { Badge, Button, Card, Select } from "../components/ui";
import { type AppView } from "../app/useApplication";

export function SessionsPage({ app }: { app: AppView }) {
  const {
    auth,
    profiles,
    selectedProfile,
    selectProfile,
    sessions,
    sessionsLoading,
    currentProfile,
    localIPSet,
    profileSelectOptions,
    loginMethod,
    startDashboardQRFetch,
    handleLoadSessionsClick,
    handleKickClick,
    isMobileLayout,
  } = app;

  return (
    <Card className="p-5 space-y-4 min-h-[240px]">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">在线设备管理（自助服务）</h2>
          <p className="text-note text-muted-foreground">
            {loginMethod === "key" ? "IPGW Key 仅用于网关登录。请扫码或临时输入密码。" : "查询并管理已登录终端"}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select
            value={selectedProfile}
            onValueChange={selectProfile}
            options={profileSelectOptions}
            placeholder="选择配置"
            disabled={profiles.length === 0}
            className="h-8 min-w-44"
          />
          <Button
            size="sm"
            variant="outline"
            onClick={handleLoadSessionsClick}
            disabled={
              sessionsLoading || !currentProfile || (loginMethod === "key" && !auth.secure_credential_transport)
            }
          >
            <RefreshCw className={`h-3.5 w-3.5 ${sessionsLoading ? "animate-spin" : ""}`} />
            {loginMethod === "key" ? "本次输入密码" : "查询在线设备"}
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => void startDashboardQRFetch()}
            disabled={sessionsLoading || !currentProfile}
          >
            <QrCode className="h-3.5 w-3.5" />
            扫码查询
          </Button>
          <Button
            size="sm"
            variant="destructive"
            onClick={() => handleKickClick(undefined, true)}
            disabled={sessionsLoading || sessions.length === 0}
          >
            全部下线
          </Button>
        </div>
      </div>

      {sessions.length === 0 ? (
        <p className="text-note text-muted-foreground py-6 text-center">
          点击「查询在线设备」从校园网自助服务拉取列表
        </p>
      ) : isMobileLayout ? (
        <div className="space-y-2.5">
          {sessions.map((s) => (
            <div key={s.id} className="rounded-lg border border-border bg-muted/25 p-3.5 space-y-2">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 min-w-0">
                  <span className="font-mono text-[15px] font-semibold leading-snug tabular-nums truncate">
                    {s.ip}
                  </span>
                  {localIPSet.has(s.ip.trim()) && <Badge tone="success">本机</Badge>}
                </div>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 px-2.5 text-xs"
                  onClick={() => handleKickClick([s.id], false)}
                  disabled={sessionsLoading}
                >
                  下线
                </Button>
              </div>
              <div className="space-y-0.5 text-xs text-muted-foreground">
                <div className="tabular-nums">
                  上线：{s.started_at ? new Date(s.started_at).toLocaleString() : "--"}
                </div>
                <div className="truncate">位置：{s.location || "--"}</div>
                <div className="font-mono tabular-nums">ID：{s.id}</div>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-note">
            <thead>
              <tr className="border-b border-border text-left text-xs text-muted-foreground">
                <th className="py-2 pr-3 whitespace-nowrap">Session ID</th>
                <th className="py-2 pr-3 whitespace-nowrap">IP 地址</th>
                <th className="py-2 pr-3 whitespace-nowrap">上线时间</th>
                <th className="py-2 pr-3 whitespace-nowrap">位置</th>
                <th className="py-2 text-right whitespace-nowrap">操作</th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((s) => (
                <tr key={s.id} className="border-b border-border/60">
                  <td className="py-2.5 pr-3 font-mono text-xs text-muted-foreground tabular-nums whitespace-nowrap">
                    {s.id}
                  </td>
                  <td className="py-2.5 pr-3 font-mono font-medium tabular-nums whitespace-nowrap">
                    <div className="inline-flex items-center gap-1.5">
                      <span>{s.ip}</span>
                      {localIPSet.has(s.ip.trim()) && <Badge tone="success">本机</Badge>}
                    </div>
                  </td>
                  <td className="py-2.5 pr-3 tabular-nums whitespace-nowrap">
                    {s.started_at ? new Date(s.started_at).toLocaleString() : "--"}
                  </td>
                  <td className="py-2.5 pr-3">{s.location || "--"}</td>
                  <td className="py-2.5 text-right whitespace-nowrap">
                    <Button
                      size="sm"
                      variant="outline"
                      className="h-7 px-2.5 text-xs"
                      onClick={() => handleKickClick([s.id], false)}
                      disabled={sessionsLoading}
                    >
                      下线
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}
