package config

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ErrKeyringCleanupIncomplete indicates that a newly provisioned keyring item
// could not be cleaned up after a config write failure.
var ErrKeyringCleanupIncomplete = errors.New("keyring credential cleanup is incomplete; manual cleanup is required")

// ProfileCommitResult summarizes a committed profile addition or edit.
type ProfileCommitResult struct {
	Profile        Profile
	Default        bool
	CleanupWarning string
}

// CommitProfileAdd atomically provisions a new profile (and optional fresh
// keyring secret) under the store mutation lock, cleaning up the keyring item
// if config publication fails before visibility.
func CommitProfileAdd(store *Store, name string, profile Profile, setDefault bool, password string, opts ProviderOptions) (ProfileCommitResult, error) {
	if store == nil {
		return ProfileCommitResult{}, fmt.Errorf("config store is required")
	}
	if err := profile.Validate(); err != nil {
		return ProfileCommitResult{}, err
	}
	keyringStored := false
	savedAsDefault := false
	err := store.Update(func(cfg *Config) error {
		if cfg.Profiles == nil {
			cfg.Profiles = make(map[string]Profile)
		}
		if _, exists := cfg.Profiles[name]; exists {
			return fmt.Errorf("profile %q already exists", name)
		}
		if profile.Credential.Provider == ProviderKeyring {
			if err := SetFreshKeyringPassword(profile.Credential, password, opts); err != nil {
				return err
			}
			keyringStored = true
		}
		cfg.Profiles[name] = profile
		if setDefault || cfg.DefaultProfile == "" {
			cfg.DefaultProfile = name
		}
		savedAsDefault = cfg.DefaultProfile == name
		return nil
	})
	if err != nil {
		return ProfileCommitResult{}, resolveProfileCommitError(profile.Credential, keyringStored, err, opts)
	}
	return ProfileCommitResult{Profile: profile, Default: savedAsDefault}, nil
}

// CommitProfileEdit atomically updates an existing profile under the store
// mutation lock. When rotateKeyringSecret is true, a fresh keyring entry is
// provisioned before publishing the updated config; if publication fails, the
// new entry is cleaned up while leaving the previous entry untouched. After
// successful publication, a superseded keyring reference is best-effort deleted.
func CommitProfileEdit(
	store *Store,
	name string,
	mutate func(Profile) (Profile, error),
	setDefault bool,
	rotateKeyringSecret bool,
	newPassword string,
	opts ProviderOptions,
) (ProfileCommitResult, error) {
	if store == nil {
		return ProfileCommitResult{}, fmt.Errorf("config store is required")
	}
	if mutate == nil {
		return ProfileCommitResult{}, fmt.Errorf("profile edit mutator is required")
	}
	var (
		updated        Profile
		previousCred   CredentialRef
		keyringStored  bool
		savedAsDefault bool
	)
	var warning string
	err := store.updateThen(func(cfg *Config) error {
		existing, ok := cfg.Profiles[name]
		if !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		previousCred = existing.Credential
		next, err := mutate(existing)
		if err != nil {
			return err
		}
		if err := next.Validate(); err != nil {
			return err
		}
		if rotateKeyringSecret {
			if next.Credential.Provider != ProviderKeyring {
				return fmt.Errorf("keyring credential rotation requires provider keyring")
			}
			if previousCred.Provider == ProviderKeyring && next.Credential.Reference == previousCred.Reference {
				return fmt.Errorf("keyring credential rotation requires a fresh reference")
			}
			if err := SetFreshKeyringPassword(next.Credential, newPassword, opts); err != nil {
				return err
			}
			keyringStored = true
		}
		cfg.Profiles[name] = next
		if setDefault {
			cfg.DefaultProfile = name
		}
		updated = next
		savedAsDefault = cfg.DefaultProfile == name
		return nil
	}, func(cfg Config) {
		if rotateKeyringSecret && previousCred.Provider == ProviderKeyring && previousCred.Reference != "" && previousCred != updated.Credential {
			for _, other := range cfg.Profiles {
				if other.Credential == previousCred {
					return
				}
			}
			if err := DeleteKeyringPassword(previousCred, opts); err != nil {
				warning = "previous keyring credential could not be removed automatically; manual cleanup may be required"
			}
		}
	})
	if err != nil {
		return ProfileCommitResult{}, resolveProfileCommitError(updated.Credential, keyringStored, err, opts)
	}
	result := ProfileCommitResult{Profile: updated, Default: savedAsDefault, CleanupWarning: warning}
	return result, nil
}

// ResolveProfileCommitError cleans up a newly provisioned keyring entry when
// config publication fails before the file becomes visible.
func ResolveProfileCommitError(ref CredentialRef, keyringStored bool, commitErr error, opts ProviderOptions) error {
	return resolveProfileCommitError(ref, keyringStored, commitErr, opts)
}

func resolveProfileCommitError(ref CredentialRef, keyringStored bool, commitErr error, opts ProviderOptions) error {
	if !keyringStored || errors.Is(commitErr, ErrConfigPublishedDurabilityUnknown) {
		return commitErr
	}
	if cleanupErr := DeleteKeyringPassword(ref, opts); cleanupErr != nil {
		return ErrKeyringCleanupIncomplete
	}
	return commitErr
}

// InspectCredentialFile checks whether a file-based credential path exists and
// satisfies platform ownership/permission restrictions without reading its
// secret contents.
func InspectCredentialFile(ref CredentialRef, baseDir string) error {
	if ref.Provider != ProviderFile {
		return fmt.Errorf("credential provider is not file")
	}
	if err := ref.Validate(); err != nil {
		return err
	}
	path := ref.Reference
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	f, err := openRestrictedPasswordFile(path)
	if err != nil {
		return err
	}
	return f.Close()
}
