import React from "react";
import {
  Laptop,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  ScrollText,
  Settings,
  ShieldCheck,
  Users,
  Wallet,
  Wifi,
} from "lucide-react";
import { api } from "../lib/api";
import { Button } from "../components/ui";
import { MobileTopBar } from "../components/MobileNav";
import { type MobileTabKey as TabKey } from "../lib/mobileTabs";
import { type AppView } from "./useApplication";

export function Navigation({
  app,
  handleTopBarMouseDown,
  windowControls,
}: {
  app: AppView;
  windowControls: boolean;
  handleTopBarMouseDown: React.MouseEventHandler;
}) {
  const {
    sidebarCollapsed,
    setSidebarCollapsed,
    narrowViewport,
    auth,
    tab,
    selectTab,
    isMobileLayout,
    isDev,
    isBetaVersion,
    availableUpdate,
  } = app;

  const navGroups: { key: TabKey; label: string; icon: React.ReactNode }[][] = [
    [
      { key: "overview", label: "首页", icon: <Wifi className="h-4 w-4" /> },
      { key: "sessions", label: "在线设备", icon: <Laptop className="h-4 w-4" /> },
      { key: "account", label: "套餐与账单", icon: <Wallet className="h-4 w-4" /> },
    ],
    [
      { key: "profiles", label: "账号配置", icon: <Users className="h-4 w-4" /> },
      { key: "network", label: "网络网卡", icon: <Network className="h-4 w-4" /> },
      { key: "reconnect", label: "自动重连", icon: <ShieldCheck className="h-4 w-4" /> },
    ],
    [
      { key: "logs", label: "日志", icon: <ScrollText className="h-4 w-4" /> },
      { key: "settings", label: "设置与安全", icon: <Settings className="h-4 w-4" /> },
    ],
  ];

  const isCompactSidebar = sidebarCollapsed || narrowViewport;
  const channel = isDev ? "DEV" : isBetaVersion ? "BETA" : "";
  const toggleSidebar = () => {
    setSidebarCollapsed((prev) => {
      const next = !prev;
      localStorage.setItem("ipgw_sidebar_collapsed", next ? "1" : "0");
      return next;
    });
  };

  return (
    <>
      {/* Mobile Top Bar (WebUI < 640px or ?preview=mobile; never shown in Desktop GUI) */}
      {isMobileLayout && (
        <MobileTopBar activeTab={tab} onSelectTab={selectTab} hasUpdate={Boolean(availableUpdate)} />
      )}

      {/* Permanent Left Sidebar (Desktop GUI & WebUI >= 640px) */}
      {!isMobileLayout && (
        <aside
          className={`h-full shrink-0 border-r border-border bg-card/70 py-2.5 flex flex-col justify-between gap-2 motion-safe:transition-[width] duration-150 ${
            isCompactSidebar ? "w-16" : "w-56"
          }`}
        >
          {/* Anchor each icon at x = 32px from the left, independent of width or scrollbar. */}
          <div className="flex flex-col gap-2 min-h-0 px-2.5 overflow-x-hidden overflow-y-auto">
            <div
              onMouseDown={handleTopBarMouseDown}
              onDoubleClick={() => windowControls && auth.desktop_mode && void api.windowAction("maximize")}
              className="flex items-center gap-2.5 h-14 pl-1 select-none shrink-0"
            >
              <img src="/logo.png" alt="IPGW-Meta" draggable={false} className="size-9 shrink-0 object-contain" />
              {!isCompactSidebar && (
                <div className="flex flex-col items-start gap-0.5 overflow-hidden whitespace-nowrap">
                  <span className="font-semibold text-[15px]/5 tracking-tight">IPGW-Meta</span>
                  {channel && (
                    <span
                      className={`inline-flex items-center justify-center h-[15px] w-[54px] rounded border text-[10px] font-semibold tracking-wider ${
                        isDev
                          ? "bg-emerald-500/10 border-emerald-500/30 text-emerald-700 dark:text-emerald-400"
                          : "bg-amber-500/10 border-amber-500/30 text-amber-800 dark:text-amber-400"
                      }`}
                    >
                      {channel}
                    </span>
                  )}
                </div>
              )}
            </div>

            <nav className="flex flex-col shrink-0">
              {navGroups.map((group, groupIdx) => (
                <React.Fragment key={groupIdx}>
                  {groupIdx > 0 && (
                    <div role="separator" className="mx-2.5 my-2 border-t border-border/60" />
                  )}
                  <div className="flex flex-col gap-1">
                    {group.map((item) => (
                      <button
                        key={item.key}
                        type="button"
                        title={item.label}
                        aria-label={item.label}
                        aria-current={tab === item.key ? "page" : undefined}
                        onClick={() => selectTab(item.key)}
                        className={`relative flex items-center h-9 pl-3.5 gap-2.5 text-sm [&>svg]:shrink-0 rounded-lg font-medium transition-colors whitespace-nowrap cursor-pointer ${
                          tab === item.key
                            ? "bg-primary text-primary-foreground"
                            : "text-muted-foreground hover:bg-muted hover:text-foreground"
                        }`}
                      >
                        {item.icon}
                        {!isCompactSidebar && <span className="overflow-hidden">{item.label}</span>}
                        {item.key === "settings" && availableUpdate && (
                          <span
                            className={`absolute size-2 rounded-full bg-amber-500 ${
                              isCompactSidebar ? "top-1 left-8" : "right-3"
                            }`}
                            title={`可更新至 ${availableUpdate}`}
                          />
                        )}
                      </button>
                    ))}
                  </div>
                </React.Fragment>
              ))}
            </nav>
          </div>

          {!narrowViewport && (
            <div className="flex mx-2.5 border-t border-border pt-3 pl-1.5 shrink-0">
              <Button
                variant="ghost"
                size="icon"
                onClick={toggleSidebar}
                aria-expanded={!sidebarCollapsed}
                title={sidebarCollapsed ? "展开侧边栏" : "折叠侧边栏"}
              >
                {sidebarCollapsed ? (
                  <PanelLeftOpen className="h-3.5 w-3.5" />
                ) : (
                  <PanelLeftClose className="h-3.5 w-3.5" />
                )}
              </Button>
            </div>
          )}
        </aside>
      )}
    </>
  );
}
