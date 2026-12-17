package config

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/UnbalancedCat/ipgw-meta/internal/wirejson"
)

// Intentionally separate from Config, UI backups and the legacy migrator.
// A new local profile field must never become portable implicitly.
type portableProfile struct {
	Name       string     `json:"name"`
	Username   string     `json:"username"`
	QRProvider QRProvider `json:"qr_provider,omitempty"`
	Default    bool       `json:"default,omitempty"`
}
type exchange struct {
	Version  int               `json:"schema_version"`
	Profiles []portableProfile `json:"profiles"`
}

var (
	ErrInvalidExchange = errors.New("invalid profile exchange")
	ErrImportChanged   = errors.New("source or destination changed during import")
	ErrImportPending   = errors.New("resolve import conflicts and credential mappings")
)

func (s *Store) ExportProfiles(ctx context.Context, path, name string) (int, error) {
	cfg, _, err := s.Load()
	if err != nil {
		return 0, err
	}
	doc := exchange{Version: 1}
	for _, n := range slices.Sorted(maps.Keys(cfg.Profiles)) {
		if name != "" && n != name {
			continue
		}
		p := cfg.Profiles[n]
		doc.Profiles = append(doc.Profiles, portableProfile{n, p.Username, p.QRProvider, n == cfg.DefaultProfile})
	}
	if len(doc.Profiles) == 0 {
		return 0, ErrInvalidExchange
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil || len(data) >= maxConfigBytes {
		return 0, ErrInvalidExchange
	}
	if err = publishExport(ctx, path, append(data, '\n')); err != nil {
		return 0, err
	}
	return len(doc.Profiles), nil
}

// Link publishes a complete private file only if the name is still unused.
// Never change the permissions of an arbitrary user-selected parent directory.
func publishExport(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".ipgw-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = restrictPrivateFile(f.Name(), 0600); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Link(f.Name(), path); err != nil {
		return err
	}
	if err := syncParentDirectory(dir); err != nil {
		return ErrConfigPublishedDurabilityUnknown
	}
	return nil
}

func readExchange(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
		return nil, ErrInvalidExchange
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrImportChanged
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return nil, ErrInvalidExchange
	}
	return data, nil
}

func parseExchange(data []byte) (exchange, error) {
	var doc exchange
	// Reject duplicates (including escaped keys), trailing data and fields
	// outside the exact v1 allowlist. encoding/json alone folds field names.
	obj, err := wirejson.DecodeObjectOrJSONP(data)
	if err != nil || !utf8.Valid(data) || !slices.Equal(obj.Names(), []string{"profiles", "schema_version"}) || decodeStrictJSON(data, &doc) != nil || doc.Version != 1 || len(doc.Profiles) == 0 {
		return exchange{}, ErrInvalidExchange
	}
	raw, _ := obj.Raw("profiles")
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil {
		return exchange{}, ErrInvalidExchange
	}
	seen := make(map[string]bool)
	hasDefault := false
	for i, item := range doc.Profiles {
		fields, err := wirejson.DecodeObjectOrJSONP(entries[i])
		if err != nil {
			return exchange{}, ErrInvalidExchange
		}
		for _, key := range fields.Names() {
			value, _ := fields.Raw(key)
			if string(value) == "null" || (key != "name" && key != "username" && key != "qr_provider" && key != "default") {
				return exchange{}, ErrInvalidExchange
			}
		}
		p := Profile{Username: item.Username, QRProvider: item.QRProvider, Credential: CredentialRef{Provider: ProviderPrompt}}
		if !profileNamePattern.MatchString(item.Name) || seen[item.Name] || item.Default && hasDefault || p.Validate() != nil {
			return exchange{}, ErrInvalidExchange
		}
		seen[item.Name] = true
		hasDefault = hasDefault || item.Default
	}
	return doc, nil
}

type ImportItem struct {
	Name     string             `json:"name"`
	Action   string             `json:"action"`
	Provider CredentialProvider `json:"provider,omitempty"`
	Default  bool               `json:"default"`
}
type ImportReport struct {
	Items   []ImportItem `json:"items"`
	Ready   bool         `json:"ready"`
	Applied bool         `json:"applied"`
	Added   int          `json:"added"`
	Skipped int          `json:"skipped"`
}
type ImportPlan struct {
	report     ImportReport
	source     string
	digest     [sha256.Size]byte
	before     Config
	found      bool
	additions  map[string]Profile
	newDefault string
}

func (p *ImportPlan) Report() ImportReport {
	r := p.report
	r.Items = slices.Clone(r.Items)
	return r
}

func (s *Store) PreviewImport(path string, skip bool, bindings map[string]CredentialRef) (*ImportPlan, error) {
	data, err := readExchange(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseExchange(data)
	if err != nil {
		return nil, err
	}
	cfg, found, err := s.Load()
	if err != nil {
		return nil, err
	}
	plan := &ImportPlan{source: path, digest: sha256.Sum256(data), before: cfg, found: found, additions: make(map[string]Profile)}
	plan.report.Ready = true
	remaining := maps.Clone(bindings)
	for _, p := range doc.Profiles {
		value := ImportItem{Name: p.Name, Action: "add"}
		ref, mapped := bindings[p.Name]
		delete(remaining, p.Name)
		if mapped && (ref.Validate() != nil || ref.Provider == ProviderKeyring || ref.Provider == ProviderFile && !filepath.IsAbs(ref.Reference)) {
			return nil, ErrInvalidExchange
		}
		if _, exists := cfg.Profiles[p.Name]; exists {
			if skip {
				value.Action = "skip"
				plan.report.Skipped++
			} else {
				value.Action = "conflict"
				plan.report.Ready = false
			}
		} else {
			if p.Default && len(cfg.Profiles) == 0 {
				plan.newDefault = p.Name
				value.Default = true
			}
			if !mapped {
				value.Action = "needs_credential"
				plan.report.Ready = false
			} else {
				value.Provider = ref.Provider
				plan.additions[p.Name] = Profile{Username: p.Username, Credential: ref, QRProvider: p.QRProvider, Switch: SwitchRefuse}
			}
		}
		plan.report.Items = append(plan.report.Items, value)
	}
	if len(remaining) > 0 {
		return nil, ErrInvalidExchange
	}
	return plan, nil
}

func (s *Store) ApplyImport(ctx context.Context, p *ImportPlan) error {
	if p == nil || !p.report.Ready {
		return ErrImportPending
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.withMutationLock(func(l *lockedStore) error {
		if err := l.rejectPendingMigration(); err != nil {
			return err
		}
		cfg, found, err := l.load()
		if err != nil {
			return err
		}
		if found != p.found || cfg.SchemaVersion != p.before.SchemaVersion || cfg.DefaultProfile != p.before.DefaultProfile || !maps.Equal(cfg.Profiles, p.before.Profiles) {
			return ErrImportChanged
		}
		source, err := readExchange(p.source)
		if err != nil || sha256.Sum256(source) != p.digest {
			return ErrImportChanged
		}
		if len(p.additions) == 0 {
			// A skipped import must still validate the preview, without publishing.
			return ctx.Err()
		}
		maps.Copy(cfg.Profiles, p.additions)
		if p.newDefault != "" {
			cfg.DefaultProfile = p.newDefault
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return l.save(cfg)
	})
	if err == nil || errors.Is(err, ErrConfigPublishedDurabilityUnknown) {
		p.report.Applied = true
		p.report.Added = len(p.additions)
	}
	return err
}
