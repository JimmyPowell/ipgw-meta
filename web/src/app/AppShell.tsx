import { SyncIndicator } from "../components/SyncIndicator";
import React from "react";
import { Minimize2, Minus, Square, X } from "lucide-react";
import { api, type TrayMode } from "../lib/api";
import { Button, Card, Select, ToastBanner } from "../components/ui";
import { MobileBottomDock } from "../components/MobileNav";
import { MOBILE_NAV_GROUPS, groupForTab, type MobileGroupKey } from "../lib/mobileTabs";
import { type AppView } from "./useApplication";
import { ActivePage } from "./ActivePage";
import { Navigation } from "./Navigation";
import { GlobalDialogs } from "./GlobalDialogs";
import { StartupAlerts } from "./StartupAlerts";

export function AppShell({ app, windowControls = true }: { app: AppView; windowControls?: boolean }) {
  const {
    mainScrollRef,
    mainTabContentRef,
    groupLastTabRef,
    auth,
    tab,
    selectTab,
    trayMode,
    savingTrayMode,
    advancedSettingsOpen,
    prefs,
    toast,
    setToast,
    vault,
    handleChangeTrayMode,
    closeAdvancedSettings,
    isMobileLayout,
    setDesktopMode,
    availableUpdate,
  } = app;

  const handleSelectMobileGroup = (groupKey: MobileGroupKey) => {
    const currentGroup = groupForTab(tab);
    const groupDef = MOBILE_NAV_GROUPS.find((g) => g.key === groupKey);
    if (!groupDef) return;
    if (currentGroup === groupKey) {
      selectTab(groupDef.tabs[0].key);
    } else {
      selectTab(groupLastTabRef.current[groupKey] || groupDef.tabs[0].key);
    }
  };

  const handleTopBarMouseDown = (e: React.MouseEvent) => {
    if (!windowControls || !auth.desktop_mode || e.button !== 0) return;
    if ((e.target as HTMLElement).closest("button, a, input, select")) return;
    void api.windowAction("drag");
  };

  const handleResizeMouseDown =
    (edge: "n" | "s" | "e" | "w" | "ne" | "nw" | "se" | "sw") => (e: React.MouseEvent) => {
      if (!auth.desktop_mode || e.button !== 0) return;
      e.preventDefault();
      void api.windowAction("resize", edge);
    };

  return (
    <div
      className={`h-[100dvh] w-screen overflow-hidden flex relative ${isMobileLayout ? "flex-col" : "flex-row"}`}
    >
      <SyncIndicator vault={vault} />
      {/* Native 8-directional resize handles for frameless desktop window */}
      {auth.desktop_mode && windowControls && (
        <>
          <div
            onMouseDown={handleResizeMouseDown("n")}
            className="fixed top-0 left-2 right-2 h-1.5 z-40 cursor-ns-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("s")}
            className="fixed bottom-0 left-2 right-2 h-1.5 z-40 cursor-ns-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("w")}
            className="fixed left-0 top-2 bottom-2 w-1.5 z-40 cursor-ew-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("e")}
            className="fixed right-0 top-2 bottom-2 w-1.5 z-40 cursor-ew-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("nw")}
            className="fixed top-0 left-0 h-3 w-3 z-50 cursor-nwse-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("ne")}
            className="fixed top-0 right-0 h-3 w-3 z-50 cursor-nesw-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("sw")}
            className="fixed bottom-0 left-0 h-3 w-3 z-50 cursor-nesw-resize"
          />
          <div
            onMouseDown={handleResizeMouseDown("se")}
            className="fixed bottom-0 right-0 h-3 w-3 z-50 cursor-nwse-resize"
          />
        </>
      )}

      <Navigation app={app} windowControls={windowControls} handleTopBarMouseDown={handleTopBarMouseDown} />
      {/* Main Column (independent viewport-locked scroll container; outer window has no scrollbar) */}
      <div className="flex-1 h-full flex flex-col min-w-0 overflow-hidden">
        {auth.desktop_mode && (
          <header
            onMouseDown={handleTopBarMouseDown}
            onDoubleClick={windowControls ? () => void api.windowAction("maximize") : undefined}
            className="h-9 shrink-0 flex items-center justify-end pl-2 pr-0 select-none"
          >
            <div className="flex items-stretch h-full" inert={!windowControls}>
              <button
                disabled={!windowControls}
                type="button"
                onClick={() => setDesktopMode("mini")}
                title="切换 Mini 模式"
                className="flex h-full w-11 items-center justify-center text-muted-foreground hover:bg-muted hover:text-foreground transition-colors cursor-pointer"
              >
                <Minimize2 className="h-3.5 w-3.5" />
              </button>
              <button
                disabled={!windowControls}
                type="button"
                onClick={() => void api.windowAction("minimize")}
                title="最小化"
                className="flex h-full w-11 items-center justify-center text-muted-foreground hover:bg-muted hover:text-foreground transition-colors cursor-pointer"
              >
                <Minus className="h-3.5 w-3.5" />
              </button>
              <button
                disabled={!windowControls}
                type="button"
                onClick={() => void api.windowAction("maximize")}
                title="最大化 / 还原"
                className="flex h-full w-11 items-center justify-center text-muted-foreground hover:bg-muted hover:text-foreground transition-colors cursor-pointer"
              >
                <Square className="h-3 w-3" />
              </button>
              <button
                disabled={!windowControls}
                type="button"
                onClick={() => void api.windowAction("close")}
                title={prefs.close_to_tray ? "隐藏到托盘" : "退出应用"}
                className="flex h-full w-11 items-center justify-center text-muted-foreground hover:bg-destructive hover:text-destructive-foreground transition-colors cursor-pointer"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          </header>
        )}

        <main
          ref={mainScrollRef}
          className={`flex-1 overflow-y-auto ${
            isMobileLayout
              ? "px-3 pt-[calc(4.25rem+env(safe-area-inset-top,0px))] pb-28 scroll-pt-[calc(4.25rem+env(safe-area-inset-top,0px))] scroll-pb-28"
              : `px-5 md:px-6 pb-6 ${auth.desktop_mode ? "pt-1" : "pt-5"}`
          }`}
        >
          <div ref={mainTabContentRef} className="max-w-5xl w-full mx-auto space-y-5">
            <StartupAlerts app={app} />
            <ActivePage app={app} />
          </div>
        </main>
      </div>

      {tab === "settings" && trayMode?.available && advancedSettingsOpen && (
        <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
          <Card
            role="dialog"
            aria-modal="true"
            aria-labelledby="advanced-settings-title"
            className="w-full sm:max-w-md rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet sm:pb-5 max-h-[88dvh] overflow-y-auto space-y-4"
            onKeyDown={(event) => {
              if (event.key === "Escape" && !event.defaultPrevented) {
                event.preventDefault();
                closeAdvancedSettings();
              }
            }}
          >
            <div className="mx-auto -mt-1 mb-1 h-1 w-10 rounded-full bg-muted-foreground/30 sm:hidden" />
            <div className="flex items-center justify-between gap-2">
              <h3 id="advanced-settings-title" className="text-sm font-semibold">
                高级设置
              </h3>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={closeAdvancedSettings}
                aria-label="关闭"
                autoFocus
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </Button>
            </div>
            <div className="space-y-2 text-xs">
              <label className="flex flex-wrap items-center justify-between gap-2 font-medium">
                托盘快控方式
                <Select
                  value={trayMode.mode ?? "auto"}
                  onValueChange={(value) => void handleChangeTrayMode(value as TrayMode)}
                  disabled={savingTrayMode}
                  className="w-full sm:w-44"
                  options={[
                    { value: "auto", label: "自动" },
                    { value: "main_window", label: "复用主窗口" },
                    { value: "popover", label: "贴边快控" },
                  ]}
                />
              </label>
              <p className="text-muted-foreground">
                当前方式为「{trayMode.effective === "main_window" ? "复用主窗口" : "贴边快控"}
                」。设置仅保存在本机。
              </p>
            </div>
          </Card>
        </div>
      )}

      <GlobalDialogs app={app} />
      {isMobileLayout && (
        <MobileBottomDock
          activeTab={tab}
          onSelectGroup={handleSelectMobileGroup}
          hasUpdate={Boolean(availableUpdate)}
        />
      )}

      <ToastBanner toast={toast} onClose={() => setToast(null)} />
    </div>
  );
}
