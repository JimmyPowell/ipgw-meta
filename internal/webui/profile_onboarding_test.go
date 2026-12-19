package webui

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHelpDestinations(t *testing.T) {
	var opened string
	s, err := NewServer(Options{Store: newFakeStore(), Gateway: &fakeGateway{}, Window: &testDesktopWindow{}, OpenHelp: func(url string) error { opened = url; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	for name, url := range map[string]string{
		"ipgw_key":  "https://ipgw.neu.edu.cn/ipgw-key/",
		"cas_reset": "https://pass.neu.edu.cn/tpass/pwd",
		"website":   "https://ipgw-meta.unbalancedcat.cn/",
	} {
		opened = ""
		w := trendRequest(s, "POST", "/api/v1/desktop/open-help", map[string]string{"target": name})
		if opened != url || w.Code != 200 {
			t.Fatal(name, w.Code)
		}
	}
	for _, req := range []map[string]string{
		{"target": "other"},
		{"target": "https://ipgw-meta.unbalancedcat.cn/"},
		{"target": "https://ipgw.unbalancedcat.cn/"},
		{"target": "website", "url": "https://example.invalid/"},
	} {
		opened = ""
		w := trendRequest(s, "POST", "/api/v1/desktop/open-help", req)
		if w.Code != 400 || opened != "" {
			t.Fatal("unexpected help destination", w.Code)
		}
	}
}
func TestDeleteDefaultSuccessor(t *testing.T) {
	for _, name := range []string{"", "another", "missing"} {
		st := newFakeStore()
		st.cfg.DefaultProfile = "campus"
		st.cfg.Profiles["another"] = config.Profile{Username: "another", Credential: config.CredentialRef{Provider: config.ProviderPrompt}}
		s := testBillServer(t, privateTestDir(t), st, &fakeGateway{})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("DELETE", "/api/v1/profiles/campus?successor="+name, nil))
		if name == "missing" {
			if w.Code == 200 || st.cfg.DefaultProfile != "campus" {
				t.Fatal("invalid successor")
			}
		} else if w.Code != 200 || st.cfg.DefaultProfile != name {
			t.Fatal(w.Code, st.cfg.DefaultProfile)
		}
	}
}

func TestProfileIndependentFileAndDefaults(t *testing.T) {
	dir := privateTestDir(t)
	st := &config.Store{Path: filepath.Join(dir, "config.yaml")}
	s, err := NewServer(Options{ConfigBaseDir: dir, Store: st, Gateway: &fakeGateway{}})
	if err != nil {
		t.Fatal(err)
	}
	save := func(name string, first, create bool) config.Config {
		data, _ := json.Marshal(map[string]any{"provider": "file", "username": "sample", "name": name, "secret": rand.Text(), "purpose": "password", "default_if_first": first, "create_only": create})
		r := httptest.NewRequest("POST", "/api/v1/profiles", bytes.NewReader(data))
		r.RemoteAddr = "127.0.0.1:8888"
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		cfg, _, e := st.Load()
		if e != nil {
			t.Fatal(e)
		}
		return cfg
	}
	a := save("campus", true, true)
	if a.DefaultProfile != "campus" {
		t.Fatal("first ordinary profile")
	}
	f := a.Profiles["campus"].Credential.Reference
	if err := st.Update(func(c *config.Config) error {
		c.DefaultProfile = ""
		c.Profiles["shared"] = c.Profiles["campus"]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	initial, _ := os.ReadFile(filepath.Join(dir, f))
	b := save("campus", false, false)
	old, e := os.ReadFile(filepath.Join(dir, f))
	if e != nil || len(old) == 0 || !bytes.Equal(old, initial) || b.Profiles["campus"].Credential.Reference == f || b.Profiles["shared"].Credential.Reference != f {
		t.Fatal("shared file changed")
	}
	if save("history-sync", false, true).DefaultProfile != "" {
		t.Fatal("sync changed default")
	}
}
