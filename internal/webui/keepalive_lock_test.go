package webui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

func isolateKeepAliveLocks(t *testing.T) {
	base := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, base)
	}
}

func TestKeepAliveManagerProcessConflict(t *testing.T) {
	isolateKeepAliveLocks(t)
	var cli keepalive.Group
	release, err := cli.Acquire("192.0.2.3")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	calls := make(chan string, 4)
	gw := &requestOptionsGateway{onStatus: func(ctx context.Context, opts app.RequestOptions) (ipgw.Status, error) {
		calls <- opts.BindIP
		<-ctx.Done()
		return ipgw.Status{}, ctx.Err()
	}}
	manager := NewKeepAliveManager(gw, newFakeStore(), NewEventBroker(10), KeepAliveConfig{Enabled: true, Profile: "campus"}, nil)
	manager.Start(t.Context())
	defer manager.Stop()
	for _, s := range []KeepAliveSnapshot{manager.Snapshot(), manager.NotifyNetworkChanged(), manager.TriggerNow("")} {
		if s.AlertCount != 1 || s.Rules[0].LastErrorCode != "config" || len(calls) != 0 {
			t.Fatal("blocked rule woke up")
		}
	}
	release()
	manager.TriggerNow("")
	waitCall := func(want string) {
		t.Helper()
		select {
		case got := <-calls:
			if got != want {
				t.Fatal("wrong binding")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no request")
		}
	}
	waitCall("")
	_, err = manager.UpsertRule(KeepAliveRule{ID: "wifi", Enabled: true, BindIP: "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	waitCall("192.0.2.1")
	if _, err = cli.Acquire("192.0.2.3"); !errors.Is(err, keepalive.ErrBusy) {
		t.Fatal("default must exclude a different process")
	}
	if _, err = manager.DeleteRule("default"); err != nil {
		t.Fatal(err)
	}
	drop, err := cli.Acquire("192.0.2.3")
	if err != nil {
		t.Fatal(err)
	}
	drop()
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err = os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	manager.stateStore = NewStateStore(blocked)
	if _, err = manager.DeleteRule("wifi"); err == nil {
		t.Fatal("expected failed persistence")
	}
	waitCall("192.0.2.1")
	if manager.SetAllEnabled(false).EnabledCount != 1 {
		t.Fatal("lost rule on failed persistence")
	}
	if _, err = cli.Acquire(""); !errors.Is(err, keepalive.ErrBusy) {
		t.Fatal("lost lock on failed persistence")
	}
	manager.Stop()
	drop, err = cli.Acquire("")
	if err != nil {
		t.Fatal(err)
	}
	drop()
}
