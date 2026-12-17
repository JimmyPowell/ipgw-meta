package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

var errKeyringCleanupIncomplete = config.ErrKeyringCleanupIncomplete

type profilePasswordPrompt func(context.Context, string, config.ProviderOptions) (string, error)

type namedProfile struct {
	Name    string         `json:"name"`
	Default bool           `json:"default"`
	Profile config.Profile `json:"profile"`
}

func (r commandRuntime) runProfile(ctx context.Context, args []string) int {
	if hasPasswordArgument(args) {
		return r.render.failure("profile", passwordArgumentError())
	}
	if len(args) == 0 {
		return r.render.failure("profile", invalidArgument(fmt.Errorf("usage: profile <list|show|add|edit|default|remove|migrate|export|import>")))
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return r.render.failure("profile.list", invalidArgument(fmt.Errorf("profile list takes no arguments")))
		}
		return r.profileList()
	case "show":
		if len(args) > 2 {
			return r.render.failure("profile.show", invalidArgument(fmt.Errorf("usage: profile show [NAME]")))
		}
		name := r.profile
		if len(args) == 2 {
			if strings.HasPrefix(args[1], "-") {
				return r.render.failure("profile.show", invalidArgument(fmt.Errorf("invalid profile argument")))
			}
			name = args[1]
		}
		return r.profileShow(name)
	case "add":
		return r.profileSave(ctx, args[1:], "profile.add")
	case "edit":
		return r.profileEdit(ctx, args[1:], "profile.edit")
	case "default":
		if len(args) != 2 || strings.HasPrefix(args[1], "-") {
			return r.render.failure("profile.default", invalidArgument(fmt.Errorf("usage: profile default NAME")))
		}
		return r.profileDefault(args[1])
	case "remove":
		if len(args) != 2 || strings.HasPrefix(args[1], "-") {
			return r.render.failure("profile.remove", invalidArgument(fmt.Errorf("usage: profile remove NAME")))
		}
		return r.profileRemove(args[1])
	case "migrate":
		return r.runMigrate(args[1:])
	case "export":
		return r.exportProfiles(ctx, args[1:])
	case "import":
		return r.importProfiles(ctx, args[1:])
	default:
		return r.render.failure("profile", invalidArgument(fmt.Errorf("unknown profile command")))
	}
}

func (r commandRuntime) profileList() int {
	cfg, _, err := r.store.Load()
	if err != nil {
		return r.render.failure("profile.list", configFailure(err))
	}
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	profiles := make([]namedProfile, 0, len(names))
	rows := make([][]string, 0, len(names))
	p := r.palette()
	for _, name := range names {
		prof := cfg.Profiles[name]
		profiles = append(profiles, namedProfile{Name: name, Default: name == cfg.DefaultProfile, Profile: prof})
		if r.render.mode == outputHuman {
			marker := ""
			if name == cfg.DefaultProfile {
				marker = p.green("*")
			}
			bindIP := prof.Network.BindIP
			if bindIP == "" {
				bindIP = "-"
			}
			sw := string(prof.Switch)
			if sw == "" {
				sw = "refuse"
			}
			rows = append(rows, []string{marker, name, prof.Username, string(prof.Credential.Provider), bindIP, sw})
		}
	}
	if r.render.mode == outputHuman {
		if len(rows) == 0 {
			_, _ = fmt.Fprintln(r.render.out, "No profiles configured.")
		} else {
			renderTable(r.render.out, p, []string{"DEFAULT", "NAME", "USERNAME", "PROVIDER", "BIND IP", "SWITCH"}, rows, nil)
		}
	}
	return r.render.success("profile.list", map[string]any{"profiles": profiles})
}

func (r commandRuntime) profileShow(name string) int {
	cfg, _, err := r.store.Load()
	if err != nil {
		return r.render.failure("profile.show", configFailure(err))
	}
	profile, resolved, err := cfg.Profile(name)
	if err != nil {
		return r.render.failure("profile.show", configFailure(err))
	}
	wired := namedProfile{Name: resolved, Default: resolved == cfg.DefaultProfile, Profile: profile}
	if r.render.mode == outputHuman {
		p := r.palette()
		cred := string(profile.Credential.Provider)
		if profile.Credential.Reference != "" {
			cred += ":" + profile.Credential.Reference
		}
		bindIP := profile.Network.BindIP
		if bindIP == "" {
			bindIP = "-"
		}
		sw := string(profile.Switch)
		if sw == "" {
			sw = "refuse"
		}
		isDef := "no"
		if wired.Default {
			isDef = p.green("yes")
		}
		rows := []kvRow{
			{Label: "Profile", Value: resolved},
			{Label: "Default", Value: isDef},
			{Label: "Username", Value: profile.Username},
			{Label: "Credential", Value: cred},
			{Label: "Bind IP", Value: bindIP},
			{Label: "Switch", Value: sw},
		}
		if profile.QRProvider != "" {
			rows = append(rows, kvRow{Label: "QR Provider", Value: string(profile.QRProvider)})
		}
		renderKV(r.render.out, p, rows)
	}
	return r.render.success("profile.show", wired)
}

func (r commandRuntime) profileSave(ctx context.Context, args []string, command string) int {
	return r.profileSaveWithPrompt(ctx, args, command, config.PromptPassword)
}

func (r commandRuntime) profileSaveWithPrompt(ctx context.Context, args []string, command string, prompt profilePasswordPrompt) int {
	if hasPasswordArgument(args) {
		return r.render.failure(command, passwordArgumentError())
	}
	if len(args) == 0 {
		return r.render.failure(command, invalidArgument(fmt.Errorf("usage: profile add NAME --username USER --credential-provider PROVIDER")))
	}
	name := args[0]
	if strings.HasPrefix(name, "-") {
		return r.render.failure(command, invalidArgument(fmt.Errorf("invalid profile argument")))
	}
	values := map[string]string{}
	setDefault := false
	for i := 1; i < len(args); i++ {
		argument := args[i]
		if argument == "--default" {
			if setDefault {
				return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
			}
			setDefault = true
			continue
		}
		if !isProfileValueFlag(argument) {
			return r.render.failure(command, invalidArgument(fmt.Errorf("invalid profile argument")))
		}
		if _, duplicate := values[argument]; duplicate {
			return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
		}
		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
			return r.render.failure(command, invalidArgument(fmt.Errorf("profile flag requires a value")))
		}
		values[argument] = args[i+1]
		i++
	}
	profile := config.Profile{
		Username:   values["--username"],
		Credential: config.CredentialRef{Provider: config.CredentialProvider(values["--credential-provider"]), Reference: values["--credential-ref"]},
		Network:    config.Network{BindIP: values["--network-bind-ip"]},
		Switch:     config.SwitchPolicy(values["--switch"]),
		QRProvider: config.QRProvider(values["--qr-provider"]),
	}
	if profile.Credential.Provider == "" {
		profile.Credential.Provider = config.ProviderKeyring
	}
	if profile.Credential.Provider == config.ProviderKeyring && profile.Credential.Reference == "" {
		reference, err := config.NewOpaqueKeyringReference("profile-")
		if err != nil {
			return r.render.failure(command, configFailure(err))
		}
		profile.Credential.Reference = reference
	}
	if profile.Switch == "" {
		profile.Switch = config.SwitchRefuse
	}
	if err := profile.Validate(); err != nil {
		return r.render.failure(command, configFailure(err))
	}
	current, _, err := r.store.Load()
	if err != nil {
		return r.render.failure(command, configFailure(err))
	}
	if _, exists := current.Profiles[name]; exists {
		return r.render.failure(command, configFailure(fmt.Errorf("profile %q already exists", name)))
	}
	password := ""
	if profile.Credential.Provider == config.ProviderKeyring {
		if !r.isTTY || r.render.mode != outputHuman {
			return r.render.failure(command, configFailure(fmt.Errorf("keyring provisioning requires a human TTY; no password is accepted on the command line")))
		}
		if prompt == nil {
			return r.render.failure(command, configFailure(fmt.Errorf("keyring password prompt is unavailable")))
		}
		password, err = prompt(ctx, profile.Username, r.providerOptions)
		if err != nil {
			return r.render.failure(command, configFailure(err))
		}
	}
	savedAsDefault, err := r.commitProfileAddition(name, profile, setDefault, password)
	if err != nil {
		return r.render.failure(command, configFailure(err))
	}
	if r.render.mode == outputHuman {
		_, _ = fmt.Fprintf(r.render.out, "Saved profile %s (credentials remain in %s).\n", name, profile.Credential.Provider)
	}
	return r.render.success(command, namedProfile{Name: name, Default: savedAsDefault, Profile: profile})
}

func (r commandRuntime) commitProfileAddition(name string, profile config.Profile, setDefault bool, password string) (bool, error) {
	res, err := config.CommitProfileAdd(r.store, name, profile, setDefault, password, r.providerOptions)
	if err != nil {
		return false, err
	}
	return res.Default, nil
}

func (r commandRuntime) resolveProfileCommitError(profile config.Profile, keyringStored bool, commitErr error) error {
	return config.ResolveProfileCommitError(profile.Credential, keyringStored, commitErr, r.providerOptions)
}

func (r commandRuntime) profileEdit(ctx context.Context, args []string, command string) int {
	return r.profileEditWithPrompt(ctx, args, command, config.PromptPassword)
}

func (r commandRuntime) profileEditWithPrompt(ctx context.Context, args []string, command string, prompt profilePasswordPrompt) int {
	if hasPasswordArgument(args) {
		return r.render.failure(command, passwordArgumentError())
	}
	if len(args) == 0 {
		return r.render.failure(command, invalidArgument(fmt.Errorf("usage: profile edit NAME [flags]")))
	}
	name := args[0]
	if strings.HasPrefix(name, "-") {
		return r.render.failure(command, invalidArgument(fmt.Errorf("invalid profile argument")))
	}
	values := map[string]string{}
	var (
		setDefault       bool
		clearBindIP      bool
		clearQRProvider  bool
		rotateCredential bool
	)
	for i := 1; i < len(args); i++ {
		argument := args[i]
		switch argument {
		case "--default":
			if setDefault {
				return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
			}
			setDefault = true
			continue
		case "--clear-bind-ip":
			if clearBindIP {
				return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
			}
			clearBindIP = true
			continue
		case "--clear-qr-provider":
			if clearQRProvider {
				return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
			}
			clearQRProvider = true
			continue
		case "--rotate-credential":
			if rotateCredential {
				return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
			}
			rotateCredential = true
			continue
		}
		if !isProfileValueFlag(argument) {
			return r.render.failure(command, invalidArgument(fmt.Errorf("invalid profile argument")))
		}
		if _, duplicate := values[argument]; duplicate {
			return r.render.failure(command, invalidArgument(fmt.Errorf("duplicate profile flag")))
		}
		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
			return r.render.failure(command, invalidArgument(fmt.Errorf("profile flag requires a value")))
		}
		values[argument] = args[i+1]
		i++
	}
	if len(values) == 0 && !setDefault && !clearBindIP && !clearQRProvider && !rotateCredential {
		return r.render.failure(command, invalidArgument(fmt.Errorf("profile edit requires at least one change flag")))
	}
	if clearBindIP && values["--network-bind-ip"] != "" {
		return r.render.failure(command, invalidArgument(fmt.Errorf("--clear-bind-ip cannot be combined with --network-bind-ip")))
	}
	if clearQRProvider && values["--qr-provider"] != "" {
		return r.render.failure(command, invalidArgument(fmt.Errorf("--clear-qr-provider cannot be combined with --qr-provider")))
	}

	current, _, err := r.store.Load()
	if err != nil {
		return r.render.failure(command, configFailure(err))
	}
	existing, exists := current.Profiles[name]
	if !exists {
		return r.render.failure(command, configFailure(fmt.Errorf("profile %q does not exist", name)))
	}

	buildUpdated := func(base config.Profile, generatedKeyringRef string) (config.Profile, bool, error) {
		next := base
		if v, ok := values["--username"]; ok {
			next.Username = v
		}
		if clearBindIP {
			next.Network.BindIP = ""
		} else if v, ok := values["--network-bind-ip"]; ok {
			next.Network.BindIP = v
		}
		if v, ok := values["--switch"]; ok {
			next.Switch = config.SwitchPolicy(v)
		}
		if clearQRProvider {
			next.QRProvider = ""
		} else if v, ok := values["--qr-provider"]; ok {
			next.QRProvider = config.QRProvider(v)
		}

		providerChanged := false
		if v, ok := values["--credential-provider"]; ok {
			next.Credential.Provider = config.CredentialProvider(v)
			providerChanged = next.Credential.Provider != base.Credential.Provider
		}
		refProvided := false
		if v, ok := values["--credential-ref"]; ok {
			next.Credential.Reference = v
			refProvided = true
		}

		needKeyringSecret := false
		switch next.Credential.Provider {
		case config.ProviderKeyring:
			if rotateCredential || providerChanged || (refProvided && next.Credential.Reference != base.Credential.Reference) {
				needKeyringSecret = true
				if !refProvided || next.Credential.Reference == "" || next.Credential.Reference == base.Credential.Reference {
					if generatedKeyringRef != "" {
						next.Credential.Reference = generatedKeyringRef
					}
				}
			}
		case config.ProviderPrompt:
			if rotateCredential {
				return config.Profile{}, false, fmt.Errorf("--rotate-credential is only supported for keyring profiles")
			}
			if !refProvided {
				next.Credential.Reference = ""
			}
		case config.ProviderEnv, config.ProviderFile:
			if rotateCredential {
				return config.Profile{}, false, fmt.Errorf("--rotate-credential is only supported for keyring profiles")
			}
			if providerChanged && !refProvided {
				return config.Profile{}, false, fmt.Errorf("switching credential provider to %s requires --credential-ref", next.Credential.Provider)
			}
		}

		if err := next.Validate(); err != nil {
			return config.Profile{}, false, err
		}
		return next, needKeyringSecret, nil
	}

	generatedRef := ""
	preview, needKeyringSecret, err := buildUpdated(existing, "profile-preview-placeholder")
	if err != nil {
		return r.render.failure(command, configFailure(err))
	}
	if needKeyringSecret {
		if !r.isTTY || r.render.mode != outputHuman {
			return r.render.failure(command, configFailure(fmt.Errorf("keyring credential rotation requires a human TTY; no password is accepted on the command line")))
		}
		if prompt == nil {
			return r.render.failure(command, configFailure(fmt.Errorf("keyring password prompt is unavailable")))
		}
		if _, refProvided := values["--credential-ref"]; !refProvided || values["--credential-ref"] == existing.Credential.Reference {
			generatedRef, err = config.NewOpaqueKeyringReference("profile-")
			if err != nil {
				return r.render.failure(command, configFailure(err))
			}
		}
	}

	newPassword := ""
	if needKeyringSecret {
		newPassword, err = prompt(ctx, preview.Username, r.providerOptions)
		if err != nil {
			return r.render.failure(command, configFailure(err))
		}
	}

	commitRes, err := config.CommitProfileEdit(
		r.store,
		name,
		func(cur config.Profile) (config.Profile, error) {
			next, _, buildErr := buildUpdated(cur, generatedRef)
			return next, buildErr
		},
		setDefault,
		needKeyringSecret,
		newPassword,
		r.providerOptions,
	)
	if err != nil {
		return r.render.failure(command, configFailure(err))
	}
	if r.render.mode == outputHuman {
		_, _ = fmt.Fprintf(r.render.out, "Updated profile %s (credentials remain in %s).\n", name, commitRes.Profile.Credential.Provider)
		if commitRes.CleanupWarning != "" {
			_, _ = fmt.Fprintf(r.render.err, "Warning: %s\n", commitRes.CleanupWarning)
		}
	}
	return r.render.success(command, namedProfile{Name: name, Default: commitRes.Default, Profile: commitRes.Profile})
}

func isProfileValueFlag(argument string) bool {
	switch argument {
	case "--username", "--credential-provider", "--credential-ref", "--network-bind-ip", "--switch", "--qr-provider":
		return true
	default:
		return false
	}
}

func (r commandRuntime) profileDefault(name string) int {
	var selected config.Profile
	if err := r.store.Update(func(cfg *config.Config) error {
		profile, ok := cfg.Profiles[name]
		if !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		cfg.DefaultProfile = name
		selected = profile
		return nil
	}); err != nil {
		return r.render.failure("profile.default", configFailure(err))
	}
	wired := namedProfile{Name: name, Default: true, Profile: selected}
	if r.render.mode == outputHuman {
		p := r.palette()
		renderKV(r.render.out, p, []kvRow{
			{Label: "Default Profile", Value: p.green(name)},
			{Label: "Username", Value: selected.Username},
			{Label: "Provider", Value: string(selected.Credential.Provider)},
		})
	}
	return r.render.success("profile.default", wired)
}

func (r commandRuntime) profileRemove(name string) int {
	if err := r.store.Update(func(cfg *config.Config) error {
		if _, ok := cfg.Profiles[name]; !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		delete(cfg.Profiles, name)
		if cfg.DefaultProfile == name {
			cfg.DefaultProfile = ""
		}
		return nil
	}); err != nil {
		return r.render.failure("profile.remove", configFailure(err))
	}
	if r.render.mode == outputHuman {
		_, _ = fmt.Fprintf(r.render.out, "Removed profile %s; provider-owned credentials were not deleted.\n", name)
	}
	return r.render.success("profile.remove", map[string]string{"removed": name})
}
