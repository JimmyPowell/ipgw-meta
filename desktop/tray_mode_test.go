package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/webui"
)

func TestTrayModeOverrideAndHostChanges(t *testing.T) {
	store := webui.NewStateStore(filepath.Join(t.TempDir(), "config"))
	var transitions []bool
	c := &desktopTrayModeController{onEffectiveChange: func(compatible bool) {
		transitions = append(transitions, compatible)
	}}
	c.SetStore(store)
	if info := c.Status(); info.Mode != webui.TrayModeAuto || info.Effective != webui.TrayModePopover {
		t.Fatalf("initial status = %+v", info)
	}
	setMode := func(mode webui.TrayMode, want bool) {
		t.Helper()
		if _, err := c.SetMode(mode); err != nil {
			t.Fatal(err)
		}
		if c.Compatibility() != want || store.DesktopTrayMode() != mode {
			t.Fatalf("set %q, status = %+v", mode, c.Status())
		}
	}
	c.setGNOMEHost(true)
	setMode(webui.TrayModePopover, false)
	c.setGNOMEHost(false)
	c.setGNOMEHost(true)
	if c.Compatibility() {
		t.Fatal("host change overrode manual popover mode")
	}
	setMode(webui.TrayModeAuto, true)
	c.setGNOMEHost(false)
	setMode(webui.TrayModeMainWindow, true)
	c.setGNOMEHost(false)
	if !c.Compatibility() {
		t.Fatal("auto detection overrode the manual reuse setting")
	}
	if want := []bool{true, false, true, false, true}; !reflect.DeepEqual(transitions, want) {
		t.Fatalf("effective tray changes = %v, want %v", transitions, want)
	}
}
