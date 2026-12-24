package updater

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStandaloneFailureReportsWhetherRollbackCompleted(t *testing.T) {
	names := expectedBinaryNames(runtime.GOOS)
	fill := func(dir, content string) {
		t.Helper()
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir, stage := t.TempDir(), t.TempDir()
	fill(dir, "OLD")
	fill(stage, "NEW")
	_, err := applyStandaloneDirectory(dir, stage, runtime.GOOS, 2, func() error { return nil })
	if err == nil || errors.Is(err, ErrStateUnconfirmed) {
		t.Fatalf("a complete rollback must not be reported as unconfirmed: %v", err)
	}
	for _, name := range names {
		if content, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(content) != "OLD" {
			t.Fatalf("%s was not restored: %q, %v", name, content, err)
		}
	}

	// The backup of the second entry is gone, but the first one is still restored.
	plans := make([]plannedEntry, 2)
	for i := range plans {
		target := filepath.Join(dir, names[i])
		plans[i] = plannedEntry{target: target, backup: target + ".old", hadOld: true, backedUp: true, swapped: true}
		if err := os.WriteFile(target, []byte("NEW"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(plans[0].backup, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}
	if restoreEntries(plans) {
		t.Fatal("a missing backup must be reported")
	}
	if content, err := os.ReadFile(plans[0].target); err != nil || string(content) != "OLD" {
		t.Fatalf("the remaining entry was not restored: %q, %v", content, err)
	}
}
