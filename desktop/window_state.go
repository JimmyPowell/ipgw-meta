package main

import (
	"math"
	"runtime"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/webui"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	trayOffset    = 6
	trayBlurGrace = 150 * time.Millisecond
	trayDragPoll  = 40 * time.Millisecond
)

// The controller owns the two native windows and serializes transitions on the UI thread.
type desktopWindowController struct {
	app          *application.App
	prefs        *webui.StateStore
	broker       *webui.EventBroker
	main         desktopFrame
	tray         desktopFrame
	positionTray func()
	onQuit       func()

	mode           string
	closing        bool
	fullBounds     application.Rect
	fullMaximised  bool
	miniDrop       *application.Rect
	clicks         trayClickSequence
	clickTimer     *time.Timer
	blurTimer      *time.Timer
	blurGeneration uint64
	drag           *trayDragSession
}

type desktopFrame interface {
	application.Window
	PhysicalBounds() application.Rect
	SetPhysicalBounds(application.Rect)
}

type trayDragSession struct {
	origin  application.Rect
	anchor  *application.Point
	timer   *time.Timer
	started bool
}

// A native Windows double-click arrives after the first up and before the second up.
// Keep the remaining clicks in that rapid sequence from opening the popover again.
type trayClickSequence struct {
	generation uint64
	quietUntil time.Time
}

func (s *trayClickSequence) single(now time.Time, interval time.Duration) (uint64, bool) {
	if now.Before(s.quietUntil) {
		s.quietUntil = now.Add(interval)
		return s.generation, false
	}
	s.generation++
	return s.generation, true
}

func (s *trayClickSequence) double(now time.Time, interval time.Duration) bool {
	quiet := now.Before(s.quietUntil)
	s.quietUntil = now.Add(interval)
	s.generation++
	return !quiet
}

func (w *desktopWindowController) bindEvents() {
	for _, event := range []events.WindowEventType{events.Common.WindowDidMove, events.Common.WindowDidResize, events.Common.WindowShow} {
		w.main.OnWindowEvent(event, func(*application.WindowEvent) {
			application.InvokeAsync(w.rememberFullBounds)
		})
	}
	w.main.OnWindowEvent(events.Common.WindowUnFullscreen, func(*application.WindowEvent) {
		application.InvokeAsync(func() {
			if !w.closing && w.mode == "mini" {
				w.sizeMini()
			}
		})
	})
	w.tray.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		application.InvokeSync(func() {
			if !w.closing {
				w.dismissTray()
				event.Cancel()
			}
		})
	})
	w.tray.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		application.InvokeAsync(w.trayLostFocus)
	})
	if runtime.GOOS == "windows" {
		for _, event := range []events.WindowEventType{events.Windows.WindowStartMove, events.Windows.WindowStartResize} {
			w.tray.OnWindowEvent(event, func(*application.WindowEvent) {
				application.InvokeAsync(func() {
					if w.drag != nil {
						w.drag.started = true
						w.drag.stopTimer()
					}
				})
			})
		}
		// Wails selects EndResize on button release and EndMove if the button is still down.
		w.tray.OnWindowEvent(events.Windows.WindowEndMove, func(*application.WindowEvent) {
			application.InvokeAsync(func() { w.finishNativeTrayDrag(false) })
		})
		w.tray.OnWindowEvent(events.Windows.WindowEndResize, func(*application.WindowEvent) {
			application.InvokeAsync(func() { w.finishNativeTrayDrag(true) })
		})
	}
}

func (w *desktopWindowController) cancelSingleClick() {
	w.clicks.generation++
	if w.clickTimer != nil {
		w.clickTimer.Stop()
		w.clickTimer = nil
	}
}

func (w *desktopWindowController) cancelTrayBlur() {
	w.blurGeneration++
	if w.blurTimer != nil {
		w.blurTimer.Stop()
		w.blurTimer = nil
	}
}

func (w *desktopWindowController) trayLostFocus() {
	if w.closing || w.drag != nil || !w.tray.IsVisible() || w.tray.IsFocused() {
		return
	}
	if runtime.GOOS != "windows" {
		w.dismissTray()
		return
	}
	// A tray press can take focus just before its mouse-up callback reaches Wails.
	w.cancelTrayBlur()
	gen := w.blurGeneration
	w.blurTimer = time.AfterFunc(trayBlurGrace, func() {
		application.InvokeAsync(func() {
			if gen == w.blurGeneration && !w.closing && w.drag == nil && !w.tray.IsFocused() {
				w.dismissTray()
			}
		})
	})
}

func (w *desktopWindowController) dismissTray() {
	w.cancelTrayBlur()
	if w.drag != nil {
		w.drag.stopTimer()
		w.drag = nil
	}
	if w.tray.IsVisible() {
		w.tray.Hide()
	}
}

func (w *desktopWindowController) clickTray() {
	if w.closing || w.drag != nil {
		return
	}
	if runtime.GOOS != "windows" {
		w.showQuick()
		return
	}
	interval := trayDoubleClickTime()
	gen, accepted := w.clicks.single(time.Now(), interval)
	if !accepted {
		return
	}
	if w.clickTimer != nil {
		w.clickTimer.Stop()
		w.clickTimer = nil
	}
	if w.tray.IsVisible() {
		w.cancelTrayBlur()
		w.tray.Focus()
		return // A delayed second focus could reopen the panel after a real blur.
	}
	w.clickTimer = time.AfterFunc(interval, func() {
		application.InvokeAsync(func() {
			if !w.closing && gen == w.clicks.generation {
				w.clickTimer = nil
				w.showQuick()
			}
		})
	})
}

func (w *desktopWindowController) doubleClickTray() {
	if !w.closing && w.clicks.double(time.Now(), trayDoubleClickTime()) {
		w.openMain("")
	}
}

func (w *desktopWindowController) showQuick() {
	if w.closing || w.drag != nil {
		return
	}
	if quickUsesVisibleMini(w.mode, w.main.IsVisible(), w.main.IsMinimised()) {
		w.showMain()
		return
	}
	w.cancelTrayBlur()
	if !w.tray.IsVisible() {
		w.positionTray()
		w.tray.Show()
	}
	w.tray.Focus()
}

func quickUsesVisibleMini(mode string, visible, minimised bool) bool {
	return mode == "mini" && visible && !minimised
}

func (w *desktopWindowController) showMain() {
	w.dismissTray()
	w.main.Show()
	w.main.UnMinimise()
	w.main.Focus()
}

// An empty mode restores the current layout, including a hidden Mini.
func (w *desktopWindowController) openMain(mode string) error {
	if w.closing {
		return nil
	}
	w.cancelSingleClick()
	if mode != "" {
		if err := w.changePreferences(mode, nil, nil); err != nil {
			return err
		}
	}
	w.showMain()
	return nil
}

func (w *desktopWindowController) rememberFullBounds() {
	if w.closing || w.mode != "full" || w.main.IsFullscreen() || w.main.IsMinimised() || w.main.IsMaximised() {
		return
	}
	if bounds := w.main.Bounds(); !bounds.IsEmpty() {
		w.fullBounds = bounds
	}
}

func (w *desktopWindowController) changePreferences(mode string, onTop *bool, drop *application.Rect) error {
	if w.closing {
		return nil
	}
	prefs, err := w.prefs.UpdateWindowPreferences(mode, onTop)
	if err != nil {
		return err
	}
	if mode != "" {
		w.cancelSingleClick()
		w.dismissTray()
		if mode != w.mode || drop != nil {
			// Windows sizes the minimised frame off-screen. Restore before applying new bounds.
			w.main.UnMinimise()
		}
	}
	w.applyPreferences(prefs, drop)
	w.broker.Publish(webui.EventPreferences, prefs)
	return nil
}

func (w *desktopWindowController) applyPreferences(prefs webui.Preferences, drop *application.Rect) {
	mode := normalizeWindowMode(prefs.WindowMode)
	if mode == "mini" {
		if w.mode != "mini" {
			w.rememberFullBounds()
			w.fullMaximised = w.main.IsMaximised()
			w.mode = mode
			w.dismissTray()
			w.main.UnMaximise()
			w.main.UnFullscreen()
			w.miniDrop = drop
			w.sizeMini()
		} else if drop != nil {
			w.placeMini(*drop)
		}
		w.main.SetAlwaysOnTop(prefs.MiniAlwaysOnTop)
		return
	}
	if w.mode == "full" {
		return
	}
	w.mode = mode
	w.miniDrop = nil
	w.dismissTray()
	w.main.SetAlwaysOnTop(false)
	w.main.SetResizable(true)
	w.main.SetMinSize(fullWindowMinWidth, fullWindowMinHeight)
	bounds := w.fullBounds
	if bounds.IsEmpty() {
		w.main.SetSize(fullWindowWidth, fullWindowHeight)
		bounds = w.main.Bounds()
	}
	w.main.SetBounds(fitWindow(bounds, w.app.Screen.ScreenNearestDipRect(bounds), false))
	if w.fullMaximised {
		w.main.Maximise()
	}
}

func (w *desktopWindowController) sizeMini() {
	if w.main.IsFullscreen() {
		return // AppKit completes this transition asynchronously.
	}
	w.main.SetResizable(false)
	w.main.SetMinSize(miniWindowWidth, miniWindowHeight)
	w.main.SetSize(miniWindowWidth, miniWindowHeight)
	if w.miniDrop != nil {
		w.placeMini(*w.miniDrop)
		w.miniDrop = nil
	}
}

func (w *desktopWindowController) placeMini(bounds application.Rect) {
	if runtime.GOOS == "windows" {
		w.main.SetPhysicalBounds(fitWindow(bounds, w.app.Screen.ScreenNearestPhysicalRect(bounds), true))
		return
	}
	bounds = fitWindow(bounds, w.app.Screen.ScreenNearestDipRect(bounds), false)
	w.main.SetPosition(bounds.X, bounds.Y)
}

func fitWindow(bounds application.Rect, screen *application.Screen, physical bool) application.Rect {
	if screen == nil {
		return bounds
	}
	work := screen.WorkArea
	if physical {
		work = screen.PhysicalWorkArea
	}
	if !work.IsEmpty() {
		bounds.Width = min(bounds.Width, work.Width)
		bounds.Height = min(bounds.Height, work.Height)
		bounds.X = max(work.X, min(bounds.X, work.X+work.Width-bounds.Width))
		bounds.Y = max(work.Y, min(bounds.Y, work.Y+work.Height-bounds.Height))
	}
	return bounds
}

func (w *desktopWindowController) applyTrayDrop(bounds application.Rect) error {
	if w.closing || !w.tray.IsVisible() {
		return nil
	}
	if err := w.changePreferences("mini", nil, &bounds); err != nil {
		return err
	}
	w.showMain()
	return nil
}

func (w *desktopWindowController) finishNativeTrayDrag(released bool) {
	if w.drag == nil {
		return
	}
	drag := w.drag
	drag.stopTimer()
	w.drag = nil
	if !released || trayLeftButtonDown() {
		return
	}
	bounds := w.tray.PhysicalBounds()
	if bounds.Origin() == drag.origin.Origin() && drag.anchor != nil {
		// If WebView2 handed off just before release, Windows may have had no
		// opportunity to move the popover. Use the original grab point instead.
		if x, y, ok := trayCursorPosition(); ok {
			cursor := application.Point{X: x, Y: y}
			if screen := w.app.Screen.ScreenNearestPhysicalPoint(cursor); screen != nil {
				bounds = miniBoundsAtCursor(cursor, *drag.anchor, screen.ScaleFactor)
			}
		}
	}
	if bounds.IsEmpty() || bounds.Origin() == drag.origin.Origin() {
		return
	}
	if err := w.applyTrayDrop(bounds); err != nil {
		w.broker.RecordActivity("window", "failed", "state_error", "无法切换到 Mini 窗口")
	}
}

func miniBoundsAtCursor(cursor, anchor application.Point, scale float32) application.Rect {
	pixels := func(value int) int { return int(math.Round(float64(value) * float64(scale))) }
	return application.Rect{
		X: cursor.X - pixels(anchor.X), Y: cursor.Y - pixels(anchor.Y),
		Width: pixels(miniWindowWidth), Height: pixels(miniWindowHeight),
	}
}

func (w *desktopWindowController) TrayDrag(anchorX, anchorY *int32) {
	application.InvokeSync(func() {
		if runtime.GOOS != "windows" || w.closing || w.drag != nil || !w.tray.IsVisible() {
			return
		}
		w.cancelTrayBlur()
		drag := &trayDragSession{origin: w.tray.PhysicalBounds()}
		if anchorX != nil && anchorY != nil {
			drag.anchor = &application.Point{X: int(*anchorX), Y: int(*anchorY)}
		}
		w.drag = drag
		if !trayLeftButtonDown() {
			w.finishNativeTrayDrag(true)
			return
		}
		w.pollTrayDrag(drag)
		startWindowDrag(w.tray)
	})
}

func (drag *trayDragSession) stopTimer() {
	if drag.timer != nil {
		drag.timer.Stop()
	}
}

func (w *desktopWindowController) pollTrayDrag(drag *trayDragSession) {
	drag.timer = time.AfterFunc(trayDragPoll, func() {
		application.InvokeAsync(func() {
			if w.drag != drag || drag.started {
				return
			}
			if trayLeftButtonDown() {
				w.pollTrayDrag(drag)
			} else {
				w.finishNativeTrayDrag(true)
			}
		})
	})
}

func (w *desktopWindowController) TrayDrop(dx, dy int) error {
	return application.InvokeSyncWithError(func() error { return w.dropTrayByOffset(dx, dy) })
}

func (w *desktopWindowController) dropTrayByOffset(dx, dy int) error {
	if w.closing || !w.tray.IsVisible() || (w.drag != nil && w.drag.started) {
		return nil
	}
	bounds := w.tray.Bounds()
	bounds.X += dx
	bounds.Y += dy
	if runtime.GOOS == "windows" {
		// The browser can receive mouse-up before the native move loop takes over.
		bounds = w.app.Screen.DipToPhysicalRect(bounds)
	}
	return w.applyTrayDrop(bounds)
}

func (w *desktopWindowController) Minimize() {
	application.InvokeSync(func() {
		w.rememberFullBounds()
		w.main.Minimise()
	})
}

func (w *desktopWindowController) ToggleMaximise() {
	application.InvokeSync(func() {
		if w.mode == "full" {
			w.rememberFullBounds()
			w.main.ToggleMaximise()
		}
	})
}

func (w *desktopWindowController) Close() {
	application.InvokeSync(func() {
		if w.prefs.Preferences().CloseToTray {
			w.rememberFullBounds()
			w.main.Hide()
		} else {
			w.onQuit()
		}
	})
}

func (w *desktopWindowController) StartDrag() { startWindowDrag(w.main) }

func (w *desktopWindowController) StartResize(edge string) { startWindowResize(w.main, edge) }

func (w *desktopWindowController) SetMode(mode string) error {
	return application.InvokeSyncWithError(func() error { return w.changePreferences(mode, nil, nil) })
}

func (w *desktopWindowController) SetAlwaysOnTop(enabled bool) error {
	return application.InvokeSyncWithError(func() error { return w.changePreferences("", &enabled, nil) })
}

// Preferences and backup restore can also change the layout through the WebUI API.
func (w *desktopWindowController) ApplyWindowPreferences() {
	application.InvokeSync(func() {
		if !w.closing {
			prefs := w.prefs.Preferences()
			w.applyPreferences(prefs, nil)
			w.broker.Publish(webui.EventPreferences, prefs)
		}
	})
}

func (w *desktopWindowController) TrayClose() {
	application.InvokeSync(func() {
		w.cancelSingleClick()
		w.dismissTray()
	})
}

func (w *desktopWindowController) TrayExpand() error {
	return application.InvokeSyncWithError(func() error { return w.openMain("full") })
}

// A hidden webview can report a visible document during silent startup.
func (w *desktopWindowController) MainWindowVisible() bool {
	visible := false
	application.InvokeSync(func() {
		visible = !w.closing && w.main != nil && w.mode == "full" && w.main.IsVisible() && !w.main.IsMinimised()
	})
	return visible
}
