package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/webui"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	fullWindowWidth     = 1040
	fullWindowHeight    = 700
	fullWindowMinWidth  = 760
	fullWindowMinHeight = 520
	miniWindowWidth     = 332
	miniWindowHeight    = 360
)

var version = "dev"

func normalizeWindowMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "mini") {
		return "mini"
	}
	return "full"
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func shouldStartHidden(forceShow, startMinimized, silentStart bool) bool {
	return !forceShow && (startMinimized || silentStart)
}

func filterLaunchArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		// macOS LaunchServices may inject -psn_0_xxxxx when launching .app bundles.
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func run(args []string) int {
	fs := flag.NewFlagSet("ipgw-gui", flag.ContinueOnError)
	configPath := fs.String("config", os.Getenv("IPGW_CONFIG"), "Path to ipgw-meta config.yaml")
	startMinimized := fs.Bool("minimized", false, "Start minimized in the system tray")
	forceShow := fs.Bool("show", false, "Show main window on startup, overriding silent start")
	waitPID := fs.Int("wait-pid", 0, "Wait for a previous ipgw-gui process ID to exit before starting")
	keepAliveEnabled := fs.Bool("keepalive", false, "Enable background gateway keep-alive on startup")
	showVersion := fs.Bool("version", false, "Print version and exit")
	showVersionShort := fs.Bool("V", false, "Print version and exit")

	if err := fs.Parse(filterLaunchArgs(args)); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion || *showVersionShort {
		_, _ = fmt.Fprintf(os.Stdout, "IPGW-Meta Desktop %s\n", version)
		return 0
	}

	if *waitPID > 0 {
		waitForParentExit(*waitPID, 10*time.Second)
	}
	webui.CleanupOldExecutable()

	paths, err := config.DefaultPaths()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ipgw-gui: resolve config paths: %v\n", err)
		return 2
	}
	if *configPath != "" {
		paths = config.WithConfigPath(paths, *configPath)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ipgw-gui: bind local loopback: %v\n", err)
		return 1
	}
	baseURL := "http://" + ln.Addr().String()

	svc := app.New(paths, nil, io.Discard)
	kaCfg := webui.DefaultKeepAliveConfig()
	kaCfg.Enabled = *keepAliveEnabled

	var autostartMenuItem *application.MenuItem
	var keepAliveMenuItem *application.MenuItem
	var statusMenuItem *application.MenuItem
	winCtrl := &desktopWindowController{}
	var mainMenuItem, quickMenuItem, toggleMenuItem *application.MenuItem
	var trayModeCtrl *desktopTrayModeController
	applyTrayMode := func(compat bool) {
		if compat {
			winCtrl.dismissTray()
			mainMenuItem.SetLabel("打开完整面板")
			quickMenuItem.SetLabel("打开 Mini 面板")
		} else {
			mainMenuItem.SetLabel("打开主面板")
			quickMenuItem.SetLabel("打开快控面板")
		}
		toggleMenuItem.SetHidden(compat)
	}
	trayModeCtrl = newDesktopTrayModeController(func(_ bool) {
		application.InvokeAsync(func() {
			if !winCtrl.closing {
				applyTrayMode(trayModeCtrl.Compatibility())
			}
		})
	})
	trayCompatibility := func() bool { return trayModeCtrl != nil && trayModeCtrl.Compatibility() }

	showMainWindow := func() {
		application.InvokeAsync(func() { _ = winCtrl.openMain("") })
	}

	syncTrayAutostart := func(enabled bool) {
		if autostartMenuItem == nil {
			return
		}
		application.InvokeSync(func() {
			autostartMenuItem.SetChecked(enabled)
		})
	}

	syncTrayKeepAlive := func(enabled bool) {
		if keepAliveMenuItem == nil {
			return
		}
		application.InvokeSync(func() {
			keepAliveMenuItem.SetChecked(enabled)
		})
	}

	var srv *webui.Server
	autostartCtrl := &desktopAutostartController{
		onSync: func(enabled bool, broadcast bool) {
			syncTrayAutostart(enabled)
			if broadcast && srv != nil {
				srv.Broker().Publish(webui.EventAutostart, map[string]any{
					"available": true,
					"enabled":   enabled,
				})
			}
		},
	}

	quitApp := func() {
		application.InvokeAsync(func() {
			winCtrl.closing = true
			winCtrl.cancelSingleClick()
			winCtrl.dismissTray()
			winCtrl.main.Hide()
			winCtrl.app.Quit()
		})
	}
	winCtrl.onQuit = quitApp

	serverOpts := webui.Options{
		ListenAddr:      ln.Addr().String(),
		Version:         version,
		ConfigBaseDir:   paths.BaseDir,
		ConfigFilePath:  paths.ConfigFile,
		KeepAlive:       kaCfg,
		Gateway:         svc,
		Store:           svc.Store,
		OnOpenDashboard: showMainWindow,
		OpenPath:        openLocalPath,
		OpenHelp: func(url string) error {
			if winCtrl.app == nil {
				return fmt.Errorf("desktop not ready")
			}
			return winCtrl.app.Browser.OpenURL(url)
		},
		OnRequestRestart: quitApp,
		Autostart:        autostartCtrl,
		Window:           winCtrl,
	}
	if trayModeCtrl != nil {
		serverOpts.TrayMode = trayModeCtrl
	}
	srv, err = webui.NewServer(serverOpts)
	if err != nil {
		_ = ln.Close()
		_, _ = fmt.Fprintf(os.Stderr, "ipgw-gui: init webui server: %v\n", err)
		return 1
	}

	winCtrl.prefs = srv.StateStore()
	winCtrl.broker = srv.Broker()
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	defer cancelSrv()

	iconOffline := renderTrayIconPNG(trayIconOffline)
	iconOnline := renderTrayIconPNG(trayIconOnline)
	iconAlert := renderTrayIconPNG(trayIconAlert)

	wailsApp := application.New(application.Options{
		Name:        "IPGW-Meta",
		Description: "NEU Campus Network Gateway Client",
		Icon:        appIconPNG(),
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.unbalancedcat.ipgw-meta.desktop",
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				showMainWindow()
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})
	winCtrl.app = wailsApp

	initialPrefs := srv.StateStore().Preferences()
	winCtrl.mode = normalizeWindowMode(initialPrefs.WindowMode)
	mainOpts := application.WebviewWindowOptions{
		Title:     "IPGW-Meta",
		Width:     fullWindowWidth,
		Height:    fullWindowHeight,
		MinWidth:  fullWindowMinWidth,
		MinHeight: fullWindowMinHeight,
		Frameless: true,
		Hidden:    shouldStartHidden(*forceShow, *startMinimized, initialPrefs.SilentStart),
		URL:       baseURL + "/",
	}
	if winCtrl.mode == "mini" {
		mainOpts.Width = miniWindowWidth
		mainOpts.Height = miniWindowHeight
		mainOpts.MinWidth = miniWindowWidth
		mainOpts.MinHeight = miniWindowHeight
		mainOpts.DisableResize = true
		mainOpts.AlwaysOnTop = initialPrefs.MiniAlwaysOnTop
	}

	// Primary Dashboard Window (supports full <-> mini mode with remembered last mode)
	winCtrl.main = wailsApp.Window.NewWithOptions(mainOpts)
	winCtrl.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		application.InvokeSync(func() {
			if !winCtrl.closing {
				e.Cancel()
				winCtrl.Close()
			}
		})
	})

	// The reusable tray window only hosts the transient quick panel.
	winCtrl.tray = wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           "IPGW-Meta Quick Control",
		Width:           miniWindowWidth,
		Height:          miniWindowHeight,
		DisableResize:   true,
		Frameless:       true,
		AlwaysOnTop:     true,
		Hidden:          true,
		HideOnFocusLost: false,
		URL:             baseURL + "/tray",
	})
	winCtrl.bindEvents()

	// System Tray + Native Context Menu
	systray := wailsApp.SystemTray.New()
	winCtrl.positionTray = func() { _ = systray.PositionWindow(winCtrl.tray, trayOffset) }
	applyTrayIcon := func(icon []byte) {
		systray.SetIcon(icon)
		systray.SetDarkModeIcon(icon)
	}
	applyTrayIcon(iconOffline)
	systray.SetTooltip("IPGW-Meta · 检测中")
	systray.OnClick(func() {
		if runtime.GOOS == "linux" {
			showMainWindow()
			return
		}
		application.InvokeAsync(winCtrl.clickTray)
	})
	if runtime.GOOS == "windows" {
		systray.OnDoubleClick(func() { application.InvokeAsync(winCtrl.doubleClickTray) })
	}

	menu := wailsApp.NewMenu()
	statusMenuItem = menu.Add("状态：检测中…")
	statusMenuItem.SetEnabled(false)
	menu.AddSeparator()

	openMode := func(mode string) {
		if err := winCtrl.openMain(mode); err != nil {
			srv.Broker().RecordActivity("window", "failed", "state_error", "无法更新窗口模式")
		}
	}
	mainMenuItem = menu.Add("打开主面板").OnClick(func(_ *application.Context) {
		application.InvokeAsync(func() {
			if trayCompatibility() {
				openMode("full")
			} else {
				openMode("")
			}
		})
	})
	quickMenuItem = menu.Add("打开快控面板").OnClick(func(_ *application.Context) {
		application.InvokeAsync(func() {
			if trayCompatibility() {
				openMode("mini")
			} else {
				winCtrl.cancelSingleClick()
				winCtrl.showQuick()
			}
		})
	})
	toggleMenuItem = menu.Add("切换 Mini / 完整模式").OnClick(func(_ *application.Context) {
		application.InvokeAsync(func() {
			if winCtrl.mode == "mini" {
				openMode("full")
			} else {
				openMode("mini")
			}
		})
	})
	menu.Add("刷新状态").OnClick(func(_ *application.Context) {
		go func() {
			ctx, cancel := context.WithTimeout(srvCtx, 15*time.Second)
			defer cancel()
			if st, err := svc.Status(ctx, app.RequestOptions{}); err == nil {
				srv.Broker().Publish(webui.EventStatus, st)
			}
		}()
	})
	menu.Add("托管登录").OnClick(func(_ *application.Context) {
		go func() {
			ctx, cancel := context.WithTimeout(srvCtx, 25*time.Second)
			defer cancel()
			if res, err := svc.Login(ctx, app.LoginOptions{Method: ipgw.AuthMethodPassword}); err == nil {
				srv.Broker().Publish(webui.EventStatus, res.Status)
				srv.Broker().RecordActivity("tray_login", string(res.Outcome), "", "logged in from tray")
			} else {
				srv.Broker().RecordActivity("tray_login", "failed", "", "tray login failed")
			}
		}()
	})
	menu.Add("注销当前账号").OnClick(func(_ *application.Context) {
		go func() {
			ctx, cancel := context.WithTimeout(srvCtx, 15*time.Second)
			defer cancel()
			if res, err := svc.Logout(ctx, app.RequestOptions{}); err == nil {
				srv.Broker().Publish(webui.EventStatus, res.Status)
				srv.Broker().RecordActivity("tray_logout", string(res.Outcome), "", "logged out from tray")
			}
		}()
	})
	menu.AddSeparator()

	keepAliveMenuItem = menu.AddCheckbox("自动重连", srv.KeepAlive().Snapshot().EnabledCount > 0)
	keepAliveMenuItem.OnClick(func(ctx *application.Context) {
		snap := srv.KeepAlive().SetAllEnabled(ctx.IsChecked())
		syncTrayKeepAlive(snap.EnabledCount > 0)
	})

	autostartInitial, _ := autostartCtrl.IsEnabled()
	autostartMenuItem = menu.AddCheckbox("开机自启", autostartInitial)
	autostartMenuItem.OnClick(func(ctx *application.Context) {
		if err := autostartCtrl.SetEnabled(ctx.IsChecked()); err != nil {
			srv.Broker().RecordActivity("autostart", "failed", "", "failed to update autostart")
		}
	})

	menu.AddSeparator()
	menu.Add("退出 IPGW-Meta").OnClick(func(_ *application.Context) {
		cancelSrv()
		quitApp()
	})
	if trayModeCtrl != nil {
		trayModeCtrl.SetStore(srv.StateStore())
	}
	if trayCompatibility() {
		mainMenuItem.SetLabel("打开完整面板")
		quickMenuItem.SetLabel("打开 Mini 面板")
		toggleMenuItem.SetHidden(true)
	}
	systray.SetMenu(menu)

	setTrayStatus := func(icon []byte, label, detail string) {
		applyTrayIcon(icon)
		systray.SetTooltip("IPGW-Meta · " + label)
		if statusMenuItem != nil {
			application.InvokeSync(func() {
				statusMenuItem.SetLabel("状态：" + label + detail)
			})
		}
	}

	// Subscribe to SSE broker to keep tray icon, tooltip, and menu labels in sync
	// via in-place setters (avoids Wails v3.1.0 Menu.Update() clobbering Linux D-Bus bindings).
	eventCh, unsub := srv.Broker().Subscribe()
	defer unsub()

	go func() {
		for {
			select {
			case <-srvCtx.Done():
				return
			case ev, ok := <-eventCh:
				if !ok {
					return
				}
				switch ev.Type {
				case webui.EventStatus:
					if st, ok := webui.ExtractStatusPayload(ev.Data); ok {
						switch {
						case st.Session == ipgw.SessionOnline:
							label := "已在线"
							if st.Username != "" {
								label = fmt.Sprintf("已在线 (%s)", st.Username)
							}
							setTrayStatus(iconOnline, label, "")
						case st.LocalNetwork == webui.LocalNetworkNone:
							setTrayStatus(iconOffline, "无网络连接", "（等待网络恢复）")
						case st.Network == ipgw.NetworkUnreachable:
							setTrayStatus(iconOffline, "网络不可达", "（等待网络恢复）")
						default:
							setTrayStatus(iconOffline, "离线", "")
						}
					}
				case webui.EventKeepAlive:
					if snap, ok := ev.Data.(webui.KeepAliveSnapshot); ok {
						syncTrayKeepAlive(snap.EnabledCount > 0)
						switch {
						case snap.AlertCount > 0:
							setTrayStatus(iconAlert, "自动重连已暂停", "")
						case snap.EnabledCount > 0 && snap.OnlineCount == snap.EnabledCount:
							setTrayStatus(iconOnline, "已在线", "")
						case snap.EnabledCount > 0 && snap.State == webui.KeepAliveReconnecting:
							setTrayStatus(iconOffline, "自动重连中", "")
						}
					}
				}
			}
		}
	}()

	// Probe initial gateway status AFTER Wails finishes registering the OS tray
	// icon so ShellNotifyIcon(NIM_MODIFY) always updates the visible icon.
	wailsApp.Event.OnApplicationEvent(events.Common.SystemDidWake, func(_ *application.ApplicationEvent) {
		srv.SystemDidWake()
	})
	wailsApp.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
		if trayModeCtrl != nil {
			trayModeCtrl.Run(srvCtx)
		}
		go func() {
			time.Sleep(250 * time.Millisecond)
			if !webui.HasActiveLocalIPv4() {
				srv.Broker().Publish(webui.EventStatus, webui.StatusPayload{
					Status: ipgw.Status{
						Network:    ipgw.NetworkUnreachable,
						Session:    ipgw.SessionUnknown,
						ObservedAt: time.Now().UTC(),
					},
					LocalNetwork: webui.LocalNetworkNone,
				})
				return
			}
			ctx, cancel := context.WithTimeout(srvCtx, 10*time.Second)
			defer cancel()
			st, err := svc.Status(ctx, app.RequestOptions{})
			if err != nil {
				srv.Broker().Publish(webui.EventStatus, webui.StatusPayload{
					Status: ipgw.Status{
						Network:    ipgw.NetworkUnreachable,
						Session:    ipgw.SessionUnknown,
						ObservedAt: time.Now().UTC(),
					},
					LocalNetwork: webui.LocalNetworkState(),
				})
				srv.Broker().RecordActivity("startup_status", "failed", "", "启动时无法探测网关状态")
				return
			}
			srv.Broker().Publish(webui.EventStatus, webui.StatusPayload{
				Status:       st,
				LocalNetwork: webui.LocalNetworkAvailable,
			})
		}()
	})

	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.ServeListener(srvCtx, ln)
	}()
	if err := wailsApp.Run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ipgw-gui: %v\n", err)
		cancelSrv()
		<-srvDone
		return 1
	}

	cancelSrv()
	<-srvDone
	return 0
}

type desktopAutostartController struct {
	mu     sync.Mutex
	onSync func(enabled bool, broadcast bool)
}

func (c *desktopAutostartController) IsEnabled() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return isAutostartEnabled()
}

func (c *desktopAutostartController) SetEnabled(enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := setAutostartEnabled(enabled); err != nil {
		if actual, readErr := isAutostartEnabled(); readErr == nil && c.onSync != nil {
			c.onSync(actual, false)
		}
		return err
	}
	actual := enabled
	if verified, readErr := isAutostartEnabled(); readErr == nil {
		actual = verified
	}
	if c.onSync != nil {
		c.onSync(actual, true)
	}
	return nil
}

func wailsResizeBorder(edge string) (string, bool) {
	switch edge {
	case "n", "s", "w", "e", "nw", "ne", "sw", "se":
		return edge + "-resize", true
	default:
		return "", false
	}
}

func startWindowDrag(win application.Window) {
	if win == nil {
		return
	}
	win.HandleMessage("wails:drag")
}

func startWindowResize(win application.Window, edge string) {
	if win == nil {
		return
	}
	if border, ok := wailsResizeBorder(edge); ok {
		win.HandleMessage("wails:resize:" + border)
	}
}
