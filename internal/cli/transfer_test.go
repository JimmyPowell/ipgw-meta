package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

func TestTransferCLI(t *testing.T) {
	root := t.TempDir()
	src := config.Store{Path: filepath.Join(root, "source", "config.yaml")}
	dst := config.Store{Path: filepath.Join(root, "target", "config.yaml")}
	file := filepath.Join(root, "profiles.json")
	cfg := config.Default()
	cfg.Profiles["a"] = config.Profile{Username: "original-user", Credential: config.CredentialRef{Provider: config.ProviderPrompt}}
	cfg.Profiles["b"] = cfg.Profiles["a"]
	cfg.DefaultProfile = "a"
	if err := src.Save(cfg); err != nil {
		t.Fatal(err)
	}
	gw := &recordingGateway{}
	run := func(path string, exit int, args ...string) map[string]any {
		t.Helper()
		code, out, diag := executeWithRecordingGateway(t.Context(), ModeMeta, append([]string{"--config", path, "--json", "profile"}, args...), false, gw)
		if code != exit || diag != "" || strings.Contains(out, "original-user") || strings.Contains(out, "LOCAL_REF") {
			t.Fatalf("exit=%d want %d", code, exit)
		}
		return decodeSingleEnvelope(t, []byte(out))
	}
	run(src.Path, 2, "export", file)
	run(src.Path, 2, "export", file, "--profile", "a", "--all")
	run(src.Path, 0, "export", file, "--all")
	run(dst.Path, 0, "import", file)
	run(dst.Path, 2, "import", file, "--yes", "--credential", "a=prompt")
	run(dst.Path, 2, "import", file, "--yes", "--credential", "a=keyring")
	if _, err := os.Stat(dst.Path); !os.IsNotExist(err) {
		t.Fatal("unexpected write")
	}
	delete(cfg.Profiles, "a")
	cfg.DefaultProfile = "b"
	if err := dst.Save(cfg); err != nil {
		t.Fatal(err)
	}
	run(dst.Path, 2, "import", file, "--credential", "a=env:LOCAL_REF", "--yes")
	result := run(dst.Path, 0, "import", file, "--skip-existing", "--credential", "a=env:LOCAL_REF", "--yes")
	if objectField(t, result, "data")["added"] != float64(1) {
		t.Fatal("missing addition")
	}
	got, _, err := dst.Load()
	if err != nil || got.DefaultProfile != "b" || got.Profiles["a"].Credential.Reference != "LOCAL_REF" {
		t.Fatal("wrong merge")
	}
	run(dst.Path, 0, "import", file, "--skip-existing", "--yes")
	if gw.totalCalls() != 0 {
		t.Fatal("unexpected network activity")
	}
}

func TestTransferOptionOrder(t *testing.T) {
	t.Chdir(t.TempDir())
	src := config.Store{Path: filepath.Join(t.TempDir(), "src", "config.yaml")}
	dst := filepath.Join(t.TempDir(), "dst", "config.yaml")
	cfg := config.Default()
	for _, n := range []string{"a", "b"} {
		cfg.Profiles[n] = config.Profile{Username: "sample-" + n, Credential: config.CredentialRef{Provider: config.ProviderPrompt}}
	}
	if err := src.Save(cfg); err != nil {
		t.Fatal(err)
	}
	gw := &recordingGateway{}
	run := func(path string, want int, args ...string) map[string]any {
		t.Helper()
		code, out, diag := executeWithRecordingGateway(t.Context(), ModeMeta, append([]string{"--json", "--config", path}, args...), false, gw)
		if code != want || diag != "" || strings.Contains(out, "sample-") || strings.Contains(out, "LOCAL_REF") {
			t.Fatalf("code %d, want %d", code, want)
		}
		return decodeSingleEnvelope(t, []byte(out))
	}
	run(src.Path, 0, "profile", "export", "--all", "--", "-backup.json")
	run(src.Path, 0, "--profile=a", "profile", "export", "a.json")
	run(src.Path, 0, "profile", "export", "--profile", "a", "--", "--help")
	run(src.Path, 0, "profile", "export", "--all", "./-profiles.json")
	for _, file := range []string{"-backup.json", "a.json", "--help", "-profiles.json"} {
		if _, err := os.Stat(file); err != nil {
			t.Fatal(err)
		}
	}
	for i, a := range [][]string{
		{"--all", "--all", "out"}, {"--profile=a", "out", "--profile", "b"}, {"--profile=", "out", "--all"},
		{"--bind-ip=", "out", "--all"}, {"--all", "out", "a.json"}, {"--all", "out", "--", "more"},
		{"--all", "--"}, {"--all", "--", "out", "--yes"}, {"--all", "-backup"}, {"--all", "--", "-profiles"},
	} {
		t.Run(fmt.Sprint("export", i), func(t *testing.T) { run(src.Path, 2, append([]string{"profile", "export"}, a...)...) })
	}
	if _, err := os.Stat("out"); !os.IsNotExist(err) {
		t.Fatal("invalid export wrote a file")
	}
	for i, a := range [][]string{
		{"--credential", "--skip-existing", "a=prompt", "a.json", "--yes"},
		{"--credential", "--json", "a=prompt", "a.json", "--yes"},
		{"--credential=a=prompt", "a.json", "--credential", "a=prompt", "-y"},
		{"--credential=a=prompt", "a.json", "-y", "--yes"}, {"--skip-existing", "a.json", "--skip-existing"},
		{"--credential", "a=file:relative", "a.json"}, {"--credential=a=keyring", "a.json"},
		{"--credential", "a.json"}, {"--profile=", "a.json"}, {"a.json", "--", "--yes"}, {"a.json", "a.json"},
	} {
		t.Run(fmt.Sprint("import", i), func(t *testing.T) { run(dst, 2, append([]string{"profile", "import"}, a...)...) })
	}
	run(dst, 0, "profile", "import", "--skip-existing", "--", "--help")
	run(dst, 0, "profile", "import", "--credential", "a=prompt", "a.json")
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("invalid import or preview wrote config")
	}
	result := run(dst, 0, "profile", "import", "--credential=a=prompt", "./-backup.json", "--skip-existing", "-y", "--credential", "b=env:LOCAL_REF")
	if objectField(t, result, "data")["added"] != float64(2) || gw.totalCalls() != 0 {
		t.Fatal("wrong transfer or network activity")
	}
}
