package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/transport"
)

// BindPolicy controls how outbound IPv4 selection interacts with profile bind_ip.
type BindPolicy uint8

const (
	// BindInherit preserves legacy behavior: explicit BindIP wins; empty BindIP
	// falls back to profile.Network.BindIP.
	BindInherit BindPolicy = iota
	// BindDefaultRoute forces the system default route and ignores profile.Network.BindIP.
	BindDefaultRoute
	// BindExplicitIP requires a non-empty BindIP and never falls back to profile.Network.BindIP.
	BindExplicitIP
)

// SwitchPolicyOverride controls how Login resolves account switching relative
// to profile.Switch.
type SwitchPolicyOverride uint8

const (
	// SwitchInherit preserves legacy behavior: options.Switch==true or
	// profile.Switch==logout-current enables switching.
	SwitchInherit SwitchPolicyOverride = iota
	// SwitchForceRefuse refuses switching even if profile.Switch is logout-current.
	SwitchForceRefuse
	// SwitchForceLogout enables switching regardless of profile.Switch.
	SwitchForceLogout
)

type RequestOptions struct {
	Profile    string
	BindIP     string
	BindPolicy BindPolicy
}

type LoginOptions struct {
	RequestOptions
	Switch           bool
	SwitchPolicy     SwitchPolicyOverride
	Method           ipgw.AuthMethod
	QRProvider       ipgw.QRProvider
	Interactions     ipgw.InteractionHandler
	SMSInteractions  ipgw.SMSInteractionHandler
	ExpectedUsername string
	Credentials      ipgw.CredentialProvider
	// Optional pin for the source checked by the UI before service resolution.
	ExpectedCredential *config.CredentialRef
}

type LogoutAllItem struct {
	Interface ipgw.Interface
	Outcome   ipgw.LogoutOutcome
	Status    *ipgw.Status
	Error     error
}

type LogoutAllResult struct {
	Items     []LogoutAllItem
	Succeeded int
	Failed    int
}

type DashboardOptions struct {
	RequestOptions
	Method           ipgw.AuthMethod
	QRProvider       ipgw.QRProvider
	Interactions     ipgw.InteractionHandler
	SMSInteractions  ipgw.SMSInteractionHandler
	ExpectedUsername string
	Credentials      ipgw.CredentialProvider
	// Optional pin for the source checked by the UI before service resolution.
	ExpectedCredential *config.CredentialRef
}

type DashboardSession interface {
	ListSessions(context.Context) ([]ipgw.OnlineSession, error)
	AccountSummary(context.Context) (ipgw.AccountSummary, error)
	KickSessions(context.Context, []string) (ipgw.SessionKickResult, error)
	KickAllSessions(context.Context) (ipgw.SessionKickResult, error)
	ListDailyTraffic(context.Context) ([]ipgw.DailyTraffic, error)
	ListUsageHistory(context.Context, ipgw.PageRequest) ([]ipgw.UsageRecord, error)
	ListBills(context.Context, ipgw.PageRequest) ([]ipgw.BillRecord, error)
	ListRecharges(context.Context, ipgw.PageRequest) ([]ipgw.RechargeRecord, error)
	Close() error
}

type Service struct {
	Paths     config.Paths
	Store     *config.Store
	Input     *os.File
	Output    io.Writer
	decorate  func(http.RoundTripper) http.RoundTripper
	exitMu    sync.Mutex
	exitLocks map[string]chan struct{}
}

type resolvedLoginTarget struct {
	ProfileName string
	Profile     config.Profile
	Credentials ipgw.CredentialProvider
}

func New(paths config.Paths, input *os.File, output io.Writer) *Service {
	return &Service{
		Paths: paths,
		Store: &config.Store{Path: paths.ConfigFile, MigrationJournal: paths.MigrationJournal},
		Input: input, Output: output,
	}
}

// NewObserved is an internal development seam. The ordinary product continues
// to use New. The decorator receives the default, source-bound transport; it
// must preserve requests, responses, errors and credential handling.
func NewObserved(paths config.Paths, input *os.File, output io.Writer, decorate func(http.RoundTripper) http.RoundTripper) *Service {
	s := New(paths, input, output)
	s.decorate = decorate
	return s
}

func (s *Service) Status(ctx context.Context, options RequestOptions) (ipgw.Status, error) {
	profile, _, err := s.optionalProfile(options.Profile)
	if err != nil {
		return ipgw.Status{}, configError(err)
	}
	client, _, err := s.clientForOptions(options, profile.Network.BindIP)
	if err != nil {
		return ipgw.Status{}, configError(err)
	}
	return client.Status(ctx)
}

func (s *Service) Login(ctx context.Context, options LoginOptions) (ipgw.LoginResult, error) {
	var cfg *config.Config
	if loginRequiresConfig(options) {
		loaded, _, err := s.Store.Load()
		if err != nil {
			return ipgw.LoginResult{}, configError(err)
		}
		cfg = &loaded
	}
	target, err := resolveLoginTarget(cfg, options)
	if err != nil {
		return ipgw.LoginResult{}, configError(err)
	}
	profile := target.Profile
	client, exitKey, err := s.clientForOptions(options.RequestOptions, profile.Network.BindIP)
	if err != nil {
		return ipgw.LoginResult{}, configError(err)
	}
	unlock, err := s.lockExit(ctx, exitKey)
	if err != nil {
		return ipgw.LoginResult{}, &ipgw.Error{Code: ipgw.CodeNetwork, Message: "login was canceled while waiting for another session change", Retryable: true, Cause: err}
	}
	defer unlock()

	switchPolicy := resolveSwitchPolicy(options, profile.Switch)
	method := options.Method
	if method == "" {
		method = ipgw.AuthMethodPassword
	}
	credentials := target.Credentials
	if method == ipgw.AuthMethodPassword || method == ipgw.AuthMethodKey {
		if !credentialProviderPresent(credentials) {
			credentials = ManagedCredentials(profile.Credential, config.ProviderOptions{
				BaseDir: filepath.Dir(s.Paths.ConfigFile), Input: s.Input, Output: s.Output,
			})
		}
	}
	qrProvider := options.QRProvider
	if qrProvider == "" && profile.QRProvider != "" {
		qrProvider = ipgw.QRProvider(profile.QRProvider)
	}
	if qrProvider == "" && method == ipgw.AuthMethodTerminalQR {
		qrProvider = ipgw.QRProviderNEU
	}
	return client.Login(ctx, ipgw.LoginRequest{
		Method: method, QRProvider: qrProvider, ExpectedUsername: profile.Username,
		Credentials: credentials, Switch: switchPolicy, Interactions: options.Interactions,
		SMSInteractions: options.SMSInteractions,
	})
}

func loginRequiresConfig(options LoginOptions) bool {
	if options.ExpectedUsername != "" {
		if options.Method == ipgw.AuthMethodTerminalQR || options.Method == ipgw.AuthMethodSMS {
			return false
		}
		if credentialProviderPresent(options.Credentials) {
			return false
		}
	}
	return true
}

// resolveLoginTarget is deliberately pure: it selects profile metadata and a
// provider reference without invoking a credential provider. This preserves
// the SDK guarantee that an already-online or conflicting session is resolved
// before any credential is read.
func resolveLoginTarget(cfg *config.Config, options LoginOptions) (resolvedLoginTarget, error) {
	if !loginRequiresConfig(options) {
		return resolvedLoginTarget{
			Profile: config.Profile{
				Username: options.ExpectedUsername,
				Switch:   config.SwitchRefuse,
			},
			Credentials: options.Credentials,
		}, nil
	}
	if cfg == nil {
		return resolvedLoginTarget{}, fmt.Errorf("login profile configuration is required")
	}

	profile, name, err := ResolveConfiguredLoginProfile(*cfg, options.Profile, options.ExpectedUsername)
	if err != nil {
		return resolvedLoginTarget{}, err
	}
	if options.ExpectedCredential != nil && profile.Credential != *options.ExpectedCredential {
		return resolvedLoginTarget{}, fmt.Errorf("credential source changed before login")
	}
	return resolvedLoginTarget{ProfileName: name, Profile: profile, Credentials: options.Credentials}, nil
}

var (
	ErrLoginUsernameMismatch  = errors.New("not the explicitly requested username")
	ErrLoginUsernameMissing   = errors.New("no profile has username")
	ErrLoginUsernameAmbiguous = errors.New("matches multiple profiles")
)

// ResolveConfiguredLoginProfile lets the UI check the same source the service
// would select before invoking a provider. The UI uses errors.Is to present
// a sanitized reason instead of displaying these detailed errors.
func ResolveConfiguredLoginProfile(cfg config.Config, explicitProfile, expectedUsername string) (config.Profile, string, error) {
	if explicitProfile != "" {
		profile, name, err := cfg.Profile(explicitProfile)
		if err != nil {
			return config.Profile{}, "", err
		}
		if expectedUsername != "" && profile.Username != expectedUsername {
			return config.Profile{}, "", fmt.Errorf(
				"profile %q has username %q, %w %q",
				name, profile.Username, ErrLoginUsernameMismatch, expectedUsername,
			)
		}
		return profile, name, nil
	}

	if expectedUsername == "" {
		return cfg.Profile("")
	}

	if cfg.DefaultProfile != "" {
		profile, name, err := cfg.Profile(cfg.DefaultProfile)
		if err != nil {
			return config.Profile{}, "", err
		}
		if profile.Username == expectedUsername {
			return profile, name, nil
		}
	}

	var matches []string
	for name, profile := range cfg.Profiles {
		if profile.Username == expectedUsername {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	switch len(matches) {
	case 0:
		return config.Profile{}, "", fmt.Errorf("%w %q", ErrLoginUsernameMissing, expectedUsername)
	case 1:
		name := matches[0]
		return cfg.Profiles[name], name, nil
	default:
		return config.Profile{}, "", fmt.Errorf(
			"username %q %w: %s; select one explicitly",
			expectedUsername, ErrLoginUsernameAmbiguous, strings.Join(matches, ", "),
		)
	}
}

func credentialProviderPresent(provider ipgw.CredentialProvider) bool {
	if provider == nil {
		return false
	}
	value := reflect.ValueOf(provider)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !value.IsNil()
	default:
		return true
	}
}

// ManagedCredentials pins the reference, loading its value only on demand.
func ManagedCredentials(ref config.CredentialRef, options config.ProviderOptions) ipgw.CredentialProvider {
	return ipgw.CredentialProviderFunc(func(ctx context.Context, request ipgw.CredentialRequest) (ipgw.Credential, error) {
		provider, err := config.NewPasswordProvider(ref, options)
		if err != nil {
			return ipgw.Credential{}, configError(err)
		}
		password, err := provider.Password(ctx, request.Username)
		if err != nil {
			return ipgw.Credential{}, configError(err)
		}
		return ipgw.Credential{Password: password}, nil
	})
}

func (s *Service) Logout(ctx context.Context, options RequestOptions) (ipgw.LogoutResult, error) {
	profile, _, err := s.optionalProfile(options.Profile)
	if err != nil {
		return ipgw.LogoutResult{}, configError(err)
	}
	client, exitKey, err := s.clientForOptions(options, profile.Network.BindIP)
	if err != nil {
		return ipgw.LogoutResult{}, configError(err)
	}
	unlock, err := s.lockExit(ctx, exitKey)
	if err != nil {
		return ipgw.LogoutResult{}, &ipgw.Error{Code: ipgw.CodeNetwork, Message: "logout was canceled while waiting for another session change", Retryable: true, Cause: err}
	}
	defer unlock()
	return client.Logout(ctx)
}

// LogoutAll enumerates usable local IPv4 interfaces, deduplicates them by
// canonical IPv4 address, and logs out each interface sequentially. Interface
// enumeration failures or an empty usable interface list fail explicitly
// without falling back to the system default route.
func (s *Service) LogoutAll(ctx context.Context) (LogoutAllResult, error) {
	if err := ctx.Err(); err != nil {
		return LogoutAllResult{}, err
	}
	ifaces, err := s.ListInterfaces(ctx)
	if err != nil {
		return LogoutAllResult{}, err
	}
	targets := deduplicateInterfaces(ifaces)
	if len(targets) == 0 {
		return LogoutAllResult{}, &ipgw.Error{
			Code:      ipgw.CodeNetwork,
			Message:   "no usable IPv4 interfaces found",
			Retryable: false,
		}
	}
	result := LogoutAllResult{
		Items: make([]LogoutAllItem, 0, len(targets)),
	}
	var firstErr error
	for _, iface := range targets {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		res, logoutErr := s.Logout(ctx, RequestOptions{
			BindPolicy: BindExplicitIP,
			BindIP:     iface.IP.String(),
		})
		if logoutErr != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			result.Failed++
			result.Items = append(result.Items, LogoutAllItem{
				Interface: iface,
				Error:     logoutErr,
			})
			if firstErr == nil {
				firstErr = logoutErr
			}
			continue
		}
		statusCopy := res.Status
		result.Succeeded++
		result.Items = append(result.Items, LogoutAllItem{
			Interface: iface,
			Outcome:   res.Outcome,
			Status:    &statusCopy,
		})
	}
	return result, firstErr
}

func deduplicateInterfaces(ifaces []ipgw.Interface) []ipgw.Interface {
	seen := make(map[string]struct{}, len(ifaces))
	out := make([]ipgw.Interface, 0, len(ifaces))
	for _, iface := range ifaces {
		if !iface.IP.IsValid() || !iface.IP.Is4() {
			continue
		}
		key := iface.IP.String()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, iface)
	}
	return out
}

func (s *Service) ListInterfaces(ctx context.Context) ([]ipgw.Interface, error) {
	client, _, err := s.clientForOptions(RequestOptions{BindPolicy: BindDefaultRoute}, "")
	if err != nil {
		return nil, configError(err)
	}
	return client.ListInterfaces(ctx)
}

func (s *Service) OpenDashboard(ctx context.Context, options DashboardOptions) (DashboardSession, error) {
	loginOpts := LoginOptions{
		RequestOptions:     options.RequestOptions,
		Method:             options.Method,
		Interactions:       options.Interactions,
		ExpectedUsername:   options.ExpectedUsername,
		ExpectedCredential: options.ExpectedCredential,
		Credentials:        options.Credentials,
	}
	var cfg *config.Config
	if loginRequiresConfig(loginOpts) {
		loaded, _, err := s.Store.Load()
		if err != nil {
			return nil, configError(err)
		}
		cfg = &loaded
	}
	target, err := resolveLoginTarget(cfg, loginOpts)
	if err != nil {
		return nil, configError(err)
	}
	profile := target.Profile
	client, _, err := s.clientForOptions(options.RequestOptions, profile.Network.BindIP)
	if err != nil {
		return nil, configError(err)
	}
	method := options.Method
	if method == "" {
		method = ipgw.AuthMethodPassword
	}
	credentials := target.Credentials
	if method == ipgw.AuthMethodPassword && !credentialProviderPresent(credentials) {
		credentials = ManagedCredentials(profile.Credential, config.ProviderOptions{
			BaseDir: filepath.Dir(s.Paths.ConfigFile), Input: s.Input, Output: s.Output,
		})
	}
	qrProvider := options.QRProvider
	if qrProvider == "" && profile.QRProvider != "" {
		qrProvider = ipgw.QRProvider(profile.QRProvider)
	}
	if qrProvider == "" && method == ipgw.AuthMethodTerminalQR {
		qrProvider = ipgw.QRProviderNEU
	}
	return client.OpenDashboard(ctx, ipgw.DashboardAuthRequest{
		Method:           method,
		QRProvider:       qrProvider,
		ExpectedUsername: profile.Username,
		Credentials:      credentials,
		Interactions:     options.Interactions,
		SMSInteractions:  options.SMSInteractions,
	})
}

func (s *Service) optionalProfile(name string) (config.Profile, string, error) {
	cfg, found, err := s.Store.Load()
	if err != nil {
		return config.Profile{}, "", err
	}
	if !found || (name == "" && cfg.DefaultProfile == "") {
		if name != "" {
			return config.Profile{}, "", fmt.Errorf("profile %q does not exist", name)
		}
		return config.Profile{}, "", nil
	}
	return cfg.Profile(name)
}

func resolveSwitchPolicy(options LoginOptions, profileSwitch config.SwitchPolicy) ipgw.SwitchPolicy {
	switch options.SwitchPolicy {
	case SwitchForceRefuse:
		return ipgw.SwitchRefuse
	case SwitchForceLogout:
		return ipgw.SwitchLogoutExisting
	default:
		if options.Switch || profileSwitch == config.SwitchLogoutCurrent {
			return ipgw.SwitchLogoutExisting
		}
		return ipgw.SwitchRefuse
	}
}

func resolveBindIP(options RequestOptions, profileBind string) (string, error) {
	override := strings.TrimSpace(options.BindIP)
	switch options.BindPolicy {
	case BindDefaultRoute:
		if override != "" {
			return "", fmt.Errorf("default route bind policy cannot be combined with explicit bind IP %q", override)
		}
		return "", nil
	case BindExplicitIP:
		if override == "" {
			return "", fmt.Errorf("explicit bind IP policy requires a non-empty IPv4 address")
		}
		return override, nil
	case BindInherit:
		if override != "" {
			return override, nil
		}
		return strings.TrimSpace(profileBind), nil
	default:
		return "", fmt.Errorf("unsupported bind policy %d", options.BindPolicy)
	}
}

func (s *Service) lockExit(ctx context.Context, exitKey string) (func(), error) {
	s.exitMu.Lock()
	if s.exitLocks == nil {
		s.exitLocks = make(map[string]chan struct{})
	}
	sem, ok := s.exitLocks[exitKey]
	if !ok {
		sem = make(chan struct{}, 1)
		sem <- struct{}{}
		s.exitLocks[exitKey] = sem
	}
	s.exitMu.Unlock()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-sem:
		return func() { sem <- struct{}{} }, nil
	}
}

func (s *Service) client(bindOverride, profileBind string) (*ipgw.Client, error) {
	c, _, err := s.clientForOptions(RequestOptions{BindIP: bindOverride, BindPolicy: BindInherit}, profileBind)
	return c, err
}

func (s *Service) clientForOptions(options RequestOptions, profileBind string) (*ipgw.Client, string, error) {
	bind, err := resolveBindIP(options, profileBind)
	if err != nil {
		return nil, "", err
	}
	var clientOpts []ipgw.Option
	var resolved netip.Addr
	exitKey := ""
	if bind != "" {
		ip, err := netip.ParseAddr(bind)
		if err != nil || !ip.Is4() {
			return nil, "", fmt.Errorf("bind IP %q is not a valid IPv4 address", bind)
		}
		clientOpts = append(clientOpts, ipgw.WithBindIP(ip))
		resolved = ip
		exitKey = ip.String()
	}
	if s.decorate != nil {
		clientOpts = append(clientOpts, ipgw.WithRoundTripper(s.decorate(transport.Default(resolved))))
	}
	client, err := ipgw.NewClient(clientOpts...)
	if err != nil {
		return nil, "", err
	}
	return client, exitKey, nil
}

func configError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*ipgw.Error); ok {
		return err
	}
	return &ipgw.Error{Code: ipgw.CodeConfig, Message: err.Error(), Retryable: false, Cause: err}
}
