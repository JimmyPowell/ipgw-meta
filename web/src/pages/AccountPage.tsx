import { HistoryCenter } from "../components/HistoryCenter";
import { campusTime } from "../lib/history";
import { QrCode, RefreshCw } from "lucide-react";
import { formatBytes, formatMoney } from "../lib/utils";
import { Badge, Button, Card, Select } from "../components/ui";
import { BillingIntro } from "../components/WhatsNewModal";
import { type AppView } from "../app/useApplication";

export function AccountPage({ app }: { app: AppView }) {
  const {
    auth,
    profiles,
    selectedProfile,
    selectProfile,
    billingIntro,
    currentProfile,
    profileSelectOptions,
    openHistorySettings,
    loginMethod,
    accountLoading,
    vault,
    historyView,
    setHistoryView,
    activeHistory,
    historyMemory,
    summary,
    startDashboardQRFetch,
    declarePassword,
    dismissBillingIntro,
    handleLoadAccountClick,
    historyConfigured,
  } = app;

  return (
    <div className="space-y-4">
      {billingIntro && !historyConfigured && !vault.loading && !vault.readError && (
        <BillingIntro
          close={dismissBillingIntro}
          settings={() => {
            dismissBillingIntro();
            openHistorySettings(activeHistory?.id);
          }}
        />
      )}
      {/* Top Card: Standalone Account Package Summary */}
      <Card className="p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold">套餐总览</h2>
            <p className="text-note text-muted-foreground">
              {summary
                ? "套餐快照 · " + campusTime(summary.observed_at)
                : loginMethod === "key"
                  ? "IPGW Key 仅用于网关登录。请扫码或本次输入密码。"
                  : "查询需要统一身份认证密码或扫码。"}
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
              onClick={() => void startDashboardQRFetch()}
              disabled={accountLoading || !currentProfile}
            >
              <QrCode className="h-3.5 w-3.5" />
              扫码查询
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => handleLoadAccountClick(true)}
              disabled={
                accountLoading || !currentProfile || (loginMethod === "key" && !auth.secure_credential_transport)
              }
            >
              <RefreshCw className={`h-3.5 w-3.5 ${accountLoading ? "animate-spin" : ""}`} />
              {loginMethod === "key" ? "本次输入密码" : "刷新总览"}
            </Button>
          </div>
        </div>

        {!summary ? (
          <p className="text-note text-muted-foreground py-4 text-center">
            {loginMethod === "key"
              ? "点击「本次输入密码」或「扫码查询」查看套餐。"
              : "点击「刷新总览」或「扫码查询」查询当前套餐、流量与余额"}
          </p>
        ) : (
          <div className="grid grid-cols-2 @[560px]:grid-cols-4 gap-3">
            <div className="rounded-lg bg-muted/50 p-3 min-w-0">
              <div className="text-meta text-muted-foreground">账号 / 姓名</div>
              <div className="mt-1 text-sm font-semibold tabular-nums truncate">
                {summary.identity.username || "--"}
              </div>
              {summary.identity.name && (
                <div className="text-xs text-muted-foreground truncate">{summary.identity.name}</div>
              )}
            </div>
            <div className="rounded-lg bg-muted/50 p-3 min-w-0">
              <div className="text-meta text-muted-foreground">套餐已用流量</div>
              <div className="mt-1 text-sm font-semibold tabular-nums truncate">
                {formatBytes(summary.package.used_traffic_bytes)}
              </div>
            </div>
            <div className="rounded-lg bg-muted/50 p-3 min-w-0">
              <div className="text-meta text-muted-foreground">账户余额</div>
              <div className="mt-1 text-sm font-semibold tabular-nums truncate">
                {formatMoney(summary.package.balance)}
              </div>
            </div>
            <div className="rounded-lg bg-muted/50 p-3 min-w-0">
              <div className="text-meta text-muted-foreground">在线设备数</div>
              <div className="mt-1 flex items-center gap-2 text-sm font-semibold tabular-nums">
                <span>{summary.online_session_count} 台</span>
                {summary.package.overdue && <Badge tone="danger">欠费</Badge>}
              </div>
            </div>
          </div>
        )}
      </Card>

      <Card className="min-w-0 p-3 sm:p-5">
        <HistoryCenter
          memory={historyMemory}
          vault={vault}
          profile={currentProfile}
          declarePassword={declarePassword}
          secure={!!auth.secure_credential_transport}
          view={historyView}
          change={setHistoryView}
        />
      </Card>
    </div>
  );
}
