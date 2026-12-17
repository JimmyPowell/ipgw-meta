import { LogIn, LogOut, RefreshCw } from "lucide-react";
import { type NetworkScanItem } from "../lib/api";
import { Badge, Button, Card } from "../components/ui";
import { type AppView } from "../app/useApplication";

export function NetworkPage({ app }: { app: AppView }) {
  const {
    interfaces,
    scanResults,
    networkLoading,
    busy,
    loggingOutBindIP,
    setOneTimeDialog,
    handleNetworkLogout,
    loadNetworkInterfaces,
    handleScanNetwork,
    isMobileLayout,
  } = app;

  return (
    <Card className="p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">多网卡枚举与校园网状态扫描</h2>
          <p className="text-note text-muted-foreground">
            仅枚举本地 UP 非回环 IPv4 网卡；扫描将逐一绑定网卡探测网关状态
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            size="sm"
            variant="outline"
            onClick={() => void loadNetworkInterfaces()}
            disabled={networkLoading}
          >
            枚举网卡
          </Button>
          <Button size="sm" onClick={() => void handleScanNetwork()} disabled={networkLoading}>
            <RefreshCw className={`h-3.5 w-3.5 ${networkLoading ? "animate-spin" : ""}`} />
            扫描全部网卡
          </Button>
        </div>
      </div>

      {scanResults.length === 0 && interfaces.length === 0 ? (
        <p className="text-note text-muted-foreground py-6 text-center">
          点击「枚举网卡」查看本地 IPv4 网卡，或「扫描全部网卡」探测各网卡的校园网在线状态
        </p>
      ) : isMobileLayout ? (
        <div className="space-y-2.5">
          {(scanResults.length > 0
            ? scanResults
            : interfaces.map((iface) => ({ interface: iface }) as NetworkScanItem)
          ).map((item) => (
            <div
              key={`${item.interface.index}-${item.interface.ip}`}
              className="rounded-lg border border-border bg-muted/25 p-3 space-y-2.5 text-xs"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 space-y-0.5">
                  <div className="text-[15px] font-semibold leading-snug text-foreground truncate">
                    {item.interface.name}
                  </div>
                  <div className="font-mono text-note text-muted-foreground tabular-nums">
                    {item.interface.ip}
                  </div>
                </div>
                {item.error ? (
                  <Badge tone={item.error.code === "network" ? "neutral" : "danger"}>
                    {item.error.code === "network"
                      ? "网关不可达"
                      : item.error.code === "canceled"
                        ? "已取消"
                        : `异常 (${item.error.code})`}
                  </Badge>
                ) : item.status ? (
                  <Badge tone={item.status.session === "online" ? "success" : "neutral"}>
                    {item.status.session === "online" ? `在线 (${item.status.username || "--"})` : "离线"}
                  </Badge>
                ) : (
                  <Badge tone="neutral">未扫描</Badge>
                )}
              </div>
              <div className="grid grid-cols-2 gap-2 pt-0.5">
                <Button
                  size="sm"
                  variant="secondary"
                  className="h-7.5 w-full justify-center text-xs"
                  onClick={() =>
                    setOneTimeDialog({
                      mode: "password",
                      bindIP: item.interface.ip,
                      allowModeSwitch: true,
                    })
                  }
                >
                  <LogIn className="h-3.5 w-3.5" />
                  登录
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7.5 w-full justify-center text-xs"
                  disabled={loggingOutBindIP === item.interface.ip || busy}
                  onClick={() => void handleNetworkLogout(item.interface.ip)}
                >
                  <LogOut className="h-3.5 w-3.5" />
                  {loggingOutBindIP === item.interface.ip ? "下线中…" : "下线"}
                </Button>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-note">
            <thead>
              <tr className="border-b border-border text-left text-xs text-muted-foreground">
                <th className="py-2 pr-3 whitespace-nowrap">网卡名称</th>
                <th className="py-2 pr-3 whitespace-nowrap">IPv4 地址</th>
                <th className="py-2 px-3 text-center whitespace-nowrap">网关状态</th>
                <th className="py-2 pl-3 text-center whitespace-nowrap">快捷操作</th>
              </tr>
            </thead>
            <tbody>
              {(scanResults.length > 0
                ? scanResults
                : interfaces.map((iface) => ({ interface: iface }) as NetworkScanItem)
              ).map((item) => (
                <tr key={`${item.interface.index}-${item.interface.ip}`} className="border-b border-border/60">
                  <td className="py-2.5 pr-3 font-medium">{item.interface.name}</td>
                  <td className="py-2.5 pr-3 font-mono">{item.interface.ip}</td>
                  <td className="py-2.5 px-3 text-center">
                    {item.error ? (
                      <span
                        title={
                          item.error.code === "network"
                            ? `无法经该网卡连通校园网网关（常见于虚拟机 / WSL / 本地虚拟网卡）：${item.error.message || "network"}`
                            : item.error.message || item.error.code
                        }
                      >
                        <Badge tone={item.error.code === "network" ? "neutral" : "danger"}>
                          {item.error.code === "network"
                            ? "网关不可达"
                            : item.error.code === "canceled"
                              ? "已取消"
                              : `异常 (${item.error.code})`}
                        </Badge>
                      </span>
                    ) : item.status ? (
                      <Badge tone={item.status.session === "online" ? "success" : "neutral"}>
                        {item.status.session === "online" ? `在线 (${item.status.username || "--"})` : "离线"}
                      </Badge>
                    ) : (
                      <span className="text-muted-foreground">未扫描</span>
                    )}
                  </td>
                  <td className="py-2.5 pl-3 text-center">
                    <div className="inline-flex items-center justify-center gap-1.5">
                      <Button
                        size="sm"
                        variant="secondary"
                        className="h-7 px-2.5 text-xs"
                        onClick={() =>
                          setOneTimeDialog({
                            mode: "password",
                            bindIP: item.interface.ip,
                            allowModeSwitch: true,
                          })
                        }
                      >
                        <LogIn className="h-3.5 w-3.5" />
                        登录
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-7 px-2.5 text-xs"
                        disabled={loggingOutBindIP === item.interface.ip || busy}
                        onClick={() => void handleNetworkLogout(item.interface.ip)}
                      >
                        <LogOut className="h-3.5 w-3.5" />
                        {loggingOutBindIP === item.interface.ip ? "下线中…" : "下线"}
                      </Button>
                    </div>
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
