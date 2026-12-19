import { api } from "../lib/api";
import { ToastBanner } from "../components/ui";
import { TrayView } from "../tray/TrayView";
import { type AppView } from "./useApplication";
import { GlobalDialogs } from "./GlobalDialogs";

export function CompactWindow({ app, allowDetach = true }: { app: AppView; allowDetach?: boolean }) {
  const {
    isTrayRoute,
    auth,
    status,
    profiles,
    selectedProfile,
    selectProfile,
    keepAlive,
    prefs,
    systemInfo,
    busy,
    toast,
    setToast,
    notify,
    refreshStatus,
    loginMethod,
    handleLoginClick,
    executeLogoutTarget,
    requestLogoutWithConfirm,
    handleToggleKeepAlive,
    isMainMiniMode,
    setDesktopMode,
  } = app;

  const canTearOff = allowDetach && isTrayRoute && Boolean(auth.desktop_mode);
  const useNativeTearOff = canTearOff && systemInfo?.os === "windows";
  return (
    <>
      <TrayView
        variant={isMainMiniMode ? "mini" : "popover"}
        status={status}
        profiles={profiles}
        selectedProfile={selectedProfile}
        onSelectProfile={selectProfile}
        keepAlive={keepAlive}
        busy={busy}
        alwaysOnTop={Boolean(prefs.mini_always_on_top)}
        onToggleAlwaysOnTop={(enabled) => {
          void api.windowAction("set_always_on_top", undefined, { enabled }).catch(() => {
            notify("error", "更新窗口置顶设置失败");
          });
        }}
        onStartDrag={isMainMiniMode ? () => void api.windowAction("drag") : undefined}
        onDetachDrag={
          useNativeTearOff
            ? (anchorX, anchorY) => {
                void api
                  .windowAction("tray_drag", undefined, { anchor_x: anchorX, anchor_y: anchorY })
                  .catch(() => {
                    notify("error", "拖离快控面板失败");
                  });
              }
            : undefined
        }
        onDetachDrop={
          canTearOff
            ? (dx, dy) => {
                void api.windowAction("tray_drop", undefined, { dx, dy }).catch(() => {
                  notify("error", "拖离快控面板失败");
                });
              }
            : undefined
        }
        onExpandFull={
          auth.desktop_mode
            ? () => {
                if (isMainMiniMode) {
                  setDesktopMode("full");
                } else {
                  void api.windowAction("tray_expand").catch(() => notify("error", "打开完整面板失败"));
                }
              }
            : undefined
        }
        onCloseWindow={isMainMiniMode ? () => void api.windowAction("close") : undefined}
        onRefresh={() => void refreshStatus()}
        onLogin={() => handleLoginClick(loginMethod)}
        onQRLogin={() => handleLoginClick("qr")}
        onLogout={() => {
          if (isMainMiniMode) {
            requestLogoutWithConfirm(undefined, "默认路由");
          } else {
            void executeLogoutTarget(undefined, "默认路由");
          }
        }}
        onToggleKeepAlive={(enabled) => void handleToggleKeepAlive(enabled)}
      />
      <GlobalDialogs app={app} compact />
      <ToastBanner toast={toast} onClose={() => setToast(null)} />
    </>
  );
}
