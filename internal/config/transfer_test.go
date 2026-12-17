package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferSnapshotAndPermissions(t *testing.T) {
	root := t.TempDir()
	src := Store{Path: filepath.Join(root, "origin", "config.yaml")}
	cfg := Default()
	cfg.DefaultProfile = "campus"
	cfg.Profiles["campus"] = Profile{Username: "user-a", Credential: CredentialRef{Provider: ProviderEnv, Reference: "ORIGINAL_REF"}, QRProvider: QRProviderNEU, Switch: SwitchLogoutCurrent, Network: Network{BindIP: "192.0.2.4"}}
	cfg.Profiles["extra"] = Profile{Username: "user-b", Credential: CredentialRef{Provider: ProviderPrompt}}
	if err := src.Save(cfg); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "export.json")
	if n, err := src.ExportProfiles(t.Context(), path, "campus"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, err := src.ExportProfiles(t.Context(), path, ""); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	f, err := openRestrictedPasswordFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"ORIGINAL_REF", "credential", "192.0.", "logout-current", "user-b"} {
		if strings.Contains(string(data), v) {
			t.Fatal("unexpected non-portable data")
		}
	}
	dst := Store{Path: filepath.Join(root, "target", "config.yaml")}
	bindings := map[string]CredentialRef{"campus": {Provider: ProviderPrompt}}
	preview := func() *ImportPlan {
		plan, err := dst.PreviewImport(path, false, bindings)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	p := preview()
	if _, err := os.Stat(filepath.Dir(dst.Path)); !os.IsNotExist(err) {
		t.Fatal("preview mutated destination")
	}
	if err = os.WriteFile(path, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if err = dst.ApplyImport(t.Context(), p); !errors.Is(err, ErrImportChanged) {
		t.Fatal(err)
	}
	p = preview()
	if err = dst.Save(Default()); err != nil {
		t.Fatal(err)
	}
	if err = dst.ApplyImport(t.Context(), p); !errors.Is(err, ErrImportChanged) {
		t.Fatal(err)
	}
	p = preview()
	if err = dst.ApplyImport(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	got, _, err := dst.Load()
	if err != nil || got.DefaultProfile != "campus" || got.Profiles["campus"] != (Profile{Username: "user-a", Credential: bindings["campus"], QRProvider: QRProviderNEU, Switch: SwitchRefuse}) {
		t.Fatal("unsafe import", err)
	}
}

func TestInvalidExchange(t *testing.T) {
	for _, v := range []string{
		`{"schema_version":2,"profiles":[]}`,
		`{"schema_version":1,"profiles":[{"name":"p","username":"a","credential":{}}]}`,
		`{"schema_version":1,"profiles":[{"name":"p","username":"a","username":"b"}]}`,
		`{"schema_version":1,"profiles":[{"name":"p","username":"a"},{"name":"p","username":"b"}]}`,
		`{"schema_version":1,"profiles":[{"name":"p","username":"a","default":true},{"name":"q","username":"b","default":true}]}`,
		`{"schema_version":1,"profiles":[{"name":"p","username":"a"}]}{}`,
	} {
		if _, err := parseExchange([]byte(v)); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestTransferCommitBlocked(t *testing.T) {
	for _, blocker := range []string{"migration", "backup"} {
		t.Run(blocker, func(t *testing.T) {
			base := t.TempDir()
			dst := Store{Path: filepath.Join(base, "private", "config.yaml"), MigrationJournal: filepath.Join(base, "private", "pending")}
			if err := dst.Save(Default()); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(base, "import.json")
			if err := os.WriteFile(src, []byte(`{"schema_version":1,"profiles":[{"name":"a","username":"one"},{"name":"b","username":"two"}]}`), 0600); err != nil {
				t.Fatal(err)
			}
			p, err := dst.PreviewImport(src, false, map[string]CredentialRef{"a": {Provider: ProviderPrompt}, "b": {Provider: ProviderFile, Reference: filepath.Join(base, "local")}})
			if err != nil || !p.Report().Ready {
				t.Fatal("bad preview", err)
			}
			if blocker == "migration" {
				err = os.WriteFile(dst.MigrationJournal, nil, 0600)
			} else {
				err = os.Mkdir(dst.Path+".lkg", 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = dst.ApplyImport(t.Context(), p); err == nil || p.Report().Applied {
				t.Fatal("unexpected commit")
			}
			got, found, err := dst.Load()
			if err != nil || !found || len(got.Profiles) != 0 {
				t.Fatal("partial import", err)
			}
		})
	}
}

func TestSkippedImportStillChecksPreviewWithoutPublishing(t *testing.T) {
	for _, change := range []string{"unchanged", "config", "source", "migration"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			dst := Store{Path: filepath.Join(root, "private", "config.yaml"), MigrationJournal: filepath.Join(root, "private", "pending")}
			cfg := Default()
			cfg.Profiles["a"] = Profile{Username: "one", Credential: CredentialRef{Provider: ProviderPrompt}}
			if err := dst.Save(cfg); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(root, "profiles.json")
			if _, err := dst.ExportProfiles(t.Context(), src, "a"); err != nil {
				t.Fatal(err)
			}
			plan, err := dst.PreviewImport(src, true, nil)
			if err != nil || !plan.Report().Ready || plan.Report().Skipped != 1 {
				t.Fatal("bad preview", err)
			}
			switch change {
			case "config":
				err = dst.Save(Default())
			case "source":
				err = os.WriteFile(src, []byte("{}"), 0600)
			case "migration":
				err = os.WriteFile(dst.MigrationJournal, nil, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(dst.Path)
			if err != nil {
				t.Fatal(err)
			}
			err = dst.ApplyImport(t.Context(), plan)
			if change == "unchanged" {
				if err != nil || !plan.Report().Applied || plan.Report().Added != 0 {
					t.Fatal("skipped import failed", err)
				}
			} else if err == nil || plan.Report().Applied || (change != "migration" && !errors.Is(err, ErrImportChanged)) {
				t.Fatal("unexpected commit result", err)
			}
			after, err := os.Stat(dst.Path)
			if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("skipped import rewrote config", err)
			}
			if _, err := os.Stat(dst.Path + ".lkg"); change == "unchanged" && !os.IsNotExist(err) {
				t.Fatal("skipped import produced a backup")
			}
		})
	}
}

func TestApplyImportMissingPlan(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "missing", "config.yaml")}
	if err := store.ApplyImport(t.Context(), nil); !errors.Is(err, ErrImportPending) {
		t.Fatalf("ApplyImport(nil) error = %v, want ErrImportPending", err)
	}
	if _, err := os.Stat(filepath.Dir(store.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing plan should not touch destination, stat error = %v", err)
	}
}
