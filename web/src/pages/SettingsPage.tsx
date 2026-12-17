import { Help } from "../components/Overlays";
import { ConfigDirectoryBadge } from "../components/ConfigDirectoryBadge";
import { AuthRecoveryCard } from "../components/AuthRecoveryCard";
import { HistorySettings } from "../components/HistorySettings";
import { renewHistoryWindow } from "../lib/api";
import {
  CheckCircle2,
  ChevronRight,
  Copy,
  Cpu,
  Download,
  FolderOpen,
  LogOut,
  Moon,
  ShieldAlert,
  Sun,
  Upload,
} from "lucide-react";
import { api, type LogLevel } from "../lib/api";
import { Badge, Button, Card, Select, Switch } from "../components/ui";
import { WebSecurityCard } from "../components/WebSecurityCard";
import { DiagnosticsExport } from "../components/DiagnosticsExport";
import { type AppView } from "../app/useApplication";
import { VersionCard } from "../components/VersionCard";
import { useSectionFocus } from "../app/useNavigation";

export function SettingsPage({ app }: { app: AppView }) {
  const {
    theme,
    setTheme,
    auth,
    setAuth,
    isDev,
    authRecovery,
    profiles,
    autostart,
    setAutostart,
    trayMode,
    setAdvancedSettingsOpen,
    advancedSettingsTriggerRef,
    prefs,
    systemInfo,
    logs,
    historyTarget,
    setHistoryTarget,
    addedSource,
    setAddedSource,
    setProfileDialog,
    currentProfile,
    notify,
    loadCoreData,
    vault,
    handleSavePrefs,
    declarePassword,
    openReleaseNotes,
    handleOpenPath,
    copyText,
    handleExportBackup,
    handleImportBackupFile,
    handleChangeLogLevel,
    isMobileLayout,
  } = app;
  useSectionFocus(app);
  return (
    <div className="space-y-4">
      {/* CC Switch / Clash Verge inspired Window & Startup Card */}
      {(autostart?.available || trayMode?.available) && (
        <Card className="overflow-hidden">
          <div className="px-5 py-3.5 border-b border-border">
            <h2 className="text-base font-semibold">窗口与启动</h2>
          </div>
          <div className="divide-y divide-border text-xs">
            {autostart?.available && (
              <div className="flex items-center justify-between px-5 py-3.5">
                <span className="font-medium">开机自启</span>
                <Switch
                  checked={autostart.enabled}
                  ariaLabel="切换开机自启"
                  onCheckedChange={async (next) => {
                    try {
                      const res = await api.setAutostart(next);
                      setAutostart(res);
                      notify("info", next ? "已开启开机自启" : "已关闭开机自启");
                    } catch (err) {
                      notify("error", err instanceof Error ? err.message : "更新开机自启失败");
                    }
                  }}
                />
              </div>
            )}
            <div className="flex items-center justify-between px-5 py-3.5">
              <div className="inline-flex items-center gap-1">
                <span className="font-medium">静默启动</span>
                <Help label="启动时不弹出主窗口，直接驻留系统托盘">启动时不弹出主窗口，直接驻留系统托盘</Help>
              </div>
              <Switch
                checked={prefs.silent_start}
                ariaLabel="切换静默启动"
                onCheckedChange={(next) => void handleSavePrefs({ ...prefs, silent_start: next })}
              />
            </div>
            <div className="flex items-center justify-between px-5 py-3.5">
              <div className="inline-flex items-center gap-1">
                <span className="font-medium">关闭时最小化到托盘</span>
                <Help label="开启时点击关闭按钮隐藏到托盘；关闭则直接退出应用">
                  开启时点击关闭按钮隐藏到托盘；关闭则直接退出应用
                </Help>
              </div>
              <Switch
                checked={prefs.close_to_tray}
                ariaLabel="切换关闭时最小化到托盘"
                onCheckedChange={(next) => void handleSavePrefs({ ...prefs, close_to_tray: next })}
              />
            </div>
            {trayMode?.available && (
              <button
                ref={advancedSettingsTriggerRef}
                type="button"
                aria-haspopup="dialog"
                onClick={() => setAdvancedSettingsOpen(true)}
                className="w-full flex items-center justify-between px-5 py-3.5 hover:bg-muted/50 transition-colors cursor-pointer text-left"
              >
                <span className="font-medium">高级设置</span>
                <ChevronRight className="h-4 w-4 text-muted-foreground shrink-0" aria-hidden="true" />
              </button>
            )}
          </div>
        </Card>
      )}

      {/* General Preferences Card (Theme, Default QR Provider, Log Level) */}
      <Card className="overflow-hidden">
        <div className="px-5 py-3.5 border-b border-border">
          <h2 className="text-base font-semibold">通用偏好</h2>
        </div>
        <div className="divide-y divide-border text-xs">
          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
            <div className="inline-flex items-center gap-1">
              <span className="font-medium">外观主题</span>
              <Help label="切换应用界面浅色、深色或跟随系统外观">切换应用界面浅色、深色或跟随系统外观</Help>
            </div>
            <div className="inline-flex rounded-lg bg-muted p-1 gap-1">
              <button
                type="button"
                onClick={() => setTheme("light")}
                className={`inline-flex items-center gap-1 rounded-md px-3 py-1 font-medium transition-colors cursor-pointer ${
                  theme === "light"
                    ? "bg-card text-foreground shadow-2xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Sun className="h-3.5 w-3.5" />
                浅色
              </button>
              <button
                type="button"
                onClick={() => setTheme("dark")}
                className={`inline-flex items-center gap-1 rounded-md px-3 py-1 font-medium transition-colors cursor-pointer ${
                  theme === "dark"
                    ? "bg-card text-foreground shadow-2xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Moon className="h-3.5 w-3.5" />
                深色
              </button>
              <button
                type="button"
                onClick={() => setTheme("system")}
                className={`inline-flex items-center gap-1 rounded-md px-3 py-1 font-medium transition-colors cursor-pointer ${
                  theme === "system"
                    ? "bg-card text-foreground shadow-2xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Cpu className="h-3.5 w-3.5" />
                跟随系统
              </button>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
            <div className="inline-flex items-center gap-1">
              <span className="font-medium">默认扫码方式</span>
              <Help label="全局扫码登录默认展示的二维码类型，扫码弹窗内仍可临时切换">
                全局扫码登录默认展示的二维码类型，扫码弹窗内仍可临时切换
              </Help>
            </div>
            <div className="inline-flex rounded-lg bg-muted p-1 gap-1">
              <button
                type="button"
                onClick={() => void handleSavePrefs({ ...prefs, default_qr_provider: "neu" })}
                className={`rounded-md px-3 py-1 font-medium transition-colors cursor-pointer ${
                  prefs.default_qr_provider === "neu"
                    ? "bg-card text-foreground shadow-2xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                智慧东大 App
              </button>
              <button
                type="button"
                onClick={() => void handleSavePrefs({ ...prefs, default_qr_provider: "wechat" })}
                className={`rounded-md px-3 py-1 font-medium transition-colors cursor-pointer ${
                  prefs.default_qr_provider === "wechat"
                    ? "bg-card text-foreground shadow-2xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                微信 / 企业微信
              </button>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
            <div className="inline-flex items-center gap-1">
              <span className="font-medium">日志等级</span>
              <Help label="控制内存缓冲与手动磁盘日志记录的最低采集级别，不含任何敏感凭据">
                控制内存缓冲与手动磁盘日志记录的最低采集级别，不含任何敏感凭据
              </Help>
            </div>
            <div className="w-44 ml-auto">
              <Select
                value={logs?.level ?? prefs.log_level ?? "info"}
                onValueChange={(v) => void handleChangeLogLevel(v as LogLevel)}
                className="w-full"
                options={[
                  { value: "debug", label: "Debug" },
                  { value: "info", label: "Info" },
                  { value: "warn", label: "Warn" },
                  { value: "error", label: "Error" },
                ]}
              />
            </div>
          </div>

          {!isDev && (
            <div className="flex items-center justify-between gap-3 px-5 py-3.5">
              <div className="inline-flex items-center gap-1">
                <span className="font-medium">启动时自动检查更新</span>
                <Help label="启动时静默检查新版本并在侧边栏显示提示圆点，不会自动重启">
                  启动时静默检查新版本并在侧边栏显示提示圆点，不会自动重启
                </Help>
              </div>
              <Switch
                checked={prefs.auto_check_update !== false}
                ariaLabel="切换启动时自动检查更新"
                onCheckedChange={(next) => void handleSavePrefs({ ...prefs, auto_check_update: next })}
              />
            </div>
          )}

          <div className="flex items-center justify-between gap-3 px-5 py-3.5">
            <div className="inline-flex items-center gap-1">
              <span className="font-medium">注销 / 全部注销前二次确认</span>
              <Help label="开启后，在首页执行注销或本机全部注销前会弹出确认窗口；在弹窗勾选「不再提醒」后可在此重新开启">
                开启后，在首页执行注销或本机全部注销前会弹出确认窗口；在弹窗勾选「不再提醒」后可在此重新开启
              </Help>
            </div>
            <Switch
              checked={prefs.confirm_before_logout !== false}
              ariaLabel="切换注销前二次确认"
              onCheckedChange={(next) => void handleSavePrefs({ ...prefs, confirm_before_logout: next })}
            />
          </div>
        </div>
      </Card>

      {authRecovery && (
        <AuthRecoveryCard
          key={authRecovery.revision ?? authRecovery.state}
          recovery={authRecovery}
          notify={notify}
          reload={async () => {
            await Promise.all([loadCoreData(), vault.reload()]);
          }}
        />
      )}

      <HistorySettings
        keyringSync={!!auth.keyring_sync}
        declarePassword={declarePassword}
        addedSource={addedSource}
        onSourceSelected={() => setAddedSource("")}
        editProfile={(editing) => setProfileDialog({ open: true, editing })}
        secure={!!auth.secure_credential_transport}
        profiles={profiles}
        current={currentProfile}
        vault={vault}
        id={historyTarget}
        choose={setHistoryTarget}
        addSource={(syncUser) => {
          const names = new Set(profiles.map((p) => p.name));
          let suggestedName = "history-sync";
          for (let suffix = 2; names.has(suggestedName); suffix++) suggestedName = "history-sync-" + suffix;
          setProfileDialog({ open: true, editing: null, syncUser, suggestedName });
        }}
      />

      {isDev && (
        <Card className="p-5 space-y-3">
          <h2 className="font-semibold text-base">开发调试</h2>
          <div className="flex items-center gap-3 flex-wrap text-xs">
            <span className="mr-auto">启动时演示新版本体验</span>
            <Switch
              ariaLabel="启动时演示新版本体验"
              checked={prefs.dev_history_preview !== false}
              onCheckedChange={(next) => void handleSavePrefs({ ...prefs, dev_history_preview: next })}
            />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="outline" onClick={() => openReleaseNotes("fresh")}>
              首次安装
            </Button>
            <Button size="sm" variant="outline" onClick={() => openReleaseNotes("upgrade")}>
              老用户升级
            </Button>
            <Button size="sm" variant="outline" onClick={() => openReleaseNotes("billing")}>
              账单引导
            </Button>
          </div>
        </Card>
      )}

      {/* Clash Verge Style Directory, Runtime & Backup Card */}
      <Card className="overflow-hidden">
        <div className="px-5 py-3.5 border-b border-border flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <FolderOpen className="h-4 w-4 text-muted-foreground" />
            <h2 className="text-base font-semibold">目录、运行环境与备份</h2>
          </div>
          {systemInfo && (
            <div className="flex items-center gap-1.5">
              <Badge tone="neutral">
                {systemInfo.runtime_mode === "desktop"
                  ? "Desktop GUI"
                  : systemInfo.runtime_mode === "docker"
                    ? "Docker 容器"
                    : "本机 WebUI"}
              </Badge>
              <ConfigDirectoryBadge info={systemInfo} />
            </div>
          )}
        </div>

        <div className="divide-y divide-border text-xs">
          {systemInfo?.can_open_paths ? (
            <>
              <button
                type="button"
                onClick={() => void handleOpenPath("config_dir")}
                className="w-full flex items-center justify-between px-5 py-3.5 hover:bg-muted/50 transition-colors cursor-pointer text-left"
              >
                <div className="min-w-0 pr-3">
                  <div className="font-medium">配置目录</div>
                  <div className="text-meta font-mono text-muted-foreground truncate">
                    {systemInfo.config_dir || "--"}
                  </div>
                </div>
                <ChevronRight className="h-4 w-4 text-muted-foreground shrink-0" />
              </button>
              <button
                type="button"
                onClick={() => void handleOpenPath("config_file")}
                className="w-full flex items-center justify-between px-5 py-3.5 hover:bg-muted/50 transition-colors cursor-pointer text-left"
              >
                <div className="min-w-0 pr-3">
                  <div className="font-medium">当前配置（config.yaml）</div>
                  <div className="text-meta font-mono text-muted-foreground truncate">
                    {systemInfo.config_file || "--"}
                  </div>
                </div>
                <ChevronRight className="h-4 w-4 text-muted-foreground shrink-0" />
              </button>
              <button
                type="button"
                onClick={() => void handleOpenPath("log_dir")}
                className="w-full flex items-center justify-between px-5 py-3.5 hover:bg-muted/50 transition-colors cursor-pointer text-left"
              >
                <div className="min-w-0 pr-3">
                  <div className="font-medium">日志目录</div>
                  <div className="text-meta font-mono text-muted-foreground truncate">
                    {systemInfo.log_dir || "--"}
                  </div>
                </div>
                <ChevronRight className="h-4 w-4 text-muted-foreground shrink-0" />
              </button>
            </>
          ) : (
            <div className="px-5 py-3.5 space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-muted-foreground shrink-0">配置目录</span>
                <div className="flex items-center gap-1.5 min-w-0">
                  <span className="font-mono truncate">{systemInfo?.config_dir || "--"}</span>
                  {systemInfo?.config_dir && (
                    <Button
                      size="icon"
                      variant="ghost"
                      onClick={() => void copyText(systemInfo.config_dir, "配置目录路径")}
                      title="复制路径"
                    >
                      <Copy className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              </div>
              <div className="flex items-center justify-between gap-2">
                <span className="text-muted-foreground shrink-0">日志目录</span>
                <div className="flex items-center gap-1.5 min-w-0">
                  <span className="font-mono truncate">{systemInfo?.log_dir || "--"}</span>
                  {systemInfo?.log_dir && (
                    <Button
                      size="icon"
                      variant="ghost"
                      onClick={() => void copyText(systemInfo.log_dir, "日志目录路径")}
                      title="复制路径"
                    >
                      <Copy className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              </div>
              {systemInfo?.runtime_mode === "docker" && (
                <p className="text-note text-muted-foreground">
                  容器模式已将配置、UI 偏好、自动重连规则与日志统一持久化至挂载卷{" "}
                  <span className="font-mono">/data</span>。
                </p>
              )}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2 px-5 py-3.5">
            <div>
              <div className="font-medium">配置备份与恢复（无秘密）</div>
              <div className="text-meta text-muted-foreground">
                仅包含 Profile 引用、偏好设置与自动重连规则，绝不含密码、Key 或 Token
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button size="sm" variant="outline" onClick={() => void handleExportBackup()}>
                <Download className="h-3.5 w-3.5" />
                导出备份
              </Button>
              <label className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-border bg-card px-3 text-xs font-medium text-foreground hover:bg-muted transition-colors cursor-pointer">
                <Upload className="h-3.5 w-3.5" />
                导入备份
                <input
                  type="file"
                  accept="application/json,.json"
                  className="hidden"
                  onChange={(e) => void handleImportBackupFile(e)}
                />
              </label>
            </div>
          </div>

          <DiagnosticsExport notify={notify} />
        </div>
      </Card>

      {/* Mobile shows the version and update card in About. */}
      {!isMobileLayout && <VersionCard app={app} />}

      <Card className="p-5 space-y-3">
        <h2 className="text-base font-semibold">传输与凭据安全</h2>
        <div className="flex items-start gap-2.5 rounded-lg border border-border bg-muted/40 p-3 text-xs">
          {auth.secure_credential_transport ? (
            <CheckCircle2 className="h-4 w-4 text-emerald-500 shrink-0 mt-0.5" />
          ) : (
            <ShieldAlert className="h-4 w-4 text-amber-500 shrink-0 mt-0.5" />
          )}
          <div className="space-y-1">
            <div className="font-medium">
              {auth.secure_credential_transport
                ? "当前为本机回环或受信任 HTTPS 传输"
                : "当前为局域网明文 HTTP 连接（已启用凭据写保护）"}
            </div>
            <p className="text-muted-foreground">
              所有校园网密码均由本地 profile 托管（env / file / keyring），绝不写入配置文件或前端存储；非回环明文
              HTTP 下自动禁止提交明文密码。
            </p>
          </div>
        </div>
      </Card>

      {!auth.desktop_mode && (
        <WebSecurityCard
          onNotify={notify}
          onSaved={() => {
            void api
              .authStatus()
              .then((st) => {
                if (!st.authenticated) renewHistoryWindow();
                setAuth(st);
              })
              .catch(() => {});
          }}
        />
      )}

      {auth.auth_required && (
        <Card className="p-5 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-base font-semibold">WebUI 会话</h2>
            <p className="text-note text-muted-foreground">
              退出当前浏览器的控制台登录状态，下次访问需重新输入 WebUI 管理令牌。
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={async () => {
              try {
                await api.logoutSession();
                setAuth({ ...auth, authenticated: false });
              } catch (err) {
                notify("error", err instanceof Error ? err.message : "退出失败");
              }
            }}
          >
            <LogOut className="h-3.5 w-3.5" />
            退出控制台
          </Button>
        </Card>
      )}
    </div>
  );
}
