package webui

import (
	"errors"
	"fmt"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// WebConfig stores non-secret ipgw-web server configuration persisted in
// ipgw-web.yaml alongside config.yaml. Admin Token MUST NEVER be stored here.
type WebConfig struct {
	Listen                 string   `yaml:"listen,omitempty" json:"listen,omitempty"`
	TrustProxy             bool     `yaml:"trust_proxy" json:"trust_proxy"`
	TrustedProxies         []string `yaml:"trusted_proxies,omitempty" json:"trusted_proxies"`
	AllowedOrigins         []string `yaml:"allowed_origins,omitempty" json:"allowed_origins"`
	ClickjackingProtection *bool    `yaml:"clickjacking_protection,omitempty" json:"clickjacking_protection"`
}

// WebConfigLocks reports which fields are overridden by CLI flags or environment
// variables at startup so the WebUI can show read-only hints where applicable.
type WebConfigLocks struct {
	TrustProxy             bool `json:"trust_proxy"`
	TrustedProxies         bool `json:"trusted_proxies"`
	AllowedOrigins         bool `json:"allowed_origins"`
	ClickjackingProtection bool `json:"clickjacking_protection"`
}

func DefaultWebConfig() WebConfig {
	return WebConfig{
		Listen:                 "127.0.0.1:19234",
		TrustProxy:             false,
		TrustedProxies:         []string{},
		AllowedOrigins:         []string{},
		ClickjackingProtection: boolPtr(true),
	}
}

func (c WebConfig) ClickjackingEnabled() bool {
	if c.ClickjackingProtection == nil {
		return true
	}
	return *c.ClickjackingProtection
}

func (c WebConfig) Normalized() WebConfig {
	out := c
	out.Listen = strings.TrimSpace(out.Listen)
	if out.Listen == "" {
		out.Listen = "127.0.0.1:19234"
	}
	out.TrustedProxies = cleanStringList(out.TrustedProxies)
	out.AllowedOrigins = cleanStringList(out.AllowedOrigins)
	if out.ClickjackingProtection == nil {
		out.ClickjackingProtection = boolPtr(true)
	}
	return out
}

func cleanStringList(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, raw := range items {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		key := strings.ToLower(v)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, v)
	}
	return out
}

// ParseCSVList splits a comma- or newline-separated list into trimmed unique entries.
func ParseCSVList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ';'
	})
	return cleanStringList(parts)
}

// ValidateWebConfig checks that trusted_proxies entries are valid IPs or CIDRs
// and allowed_origins entries are syntactically valid origin/host patterns.
func ValidateWebConfig(cfg WebConfig) error {
	for _, entry := range cfg.TrustedProxies {
		if _, err := parseIPOrPrefix(entry); err != nil {
			return fmt.Errorf("invalid trusted_proxies entry %q: %w", entry, err)
		}
	}
	for _, entry := range cfg.AllowedOrigins {
		if err := validateOriginPattern(entry); err != nil {
			return fmt.Errorf("invalid allowed_origins entry %q: %w", entry, err)
		}
	}
	return nil
}

func parseIPOrPrefix(raw string) (netip.Prefix, error) {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, errors.New("expected valid CIDR (e.g. 172.16.0.0/12)")
		}
		return p.Masked(), nil
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, errors.New("expected valid IP address or CIDR (e.g. 127.0.0.1 or 192.168.0.0/16)")
	}
	return netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()), nil
}

func validateOriginPattern(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return errors.New("empty pattern")
	}
	if s == "*" {
		return errors.New("wildcard '*' is too broad; specify a domain such as https://*.zspace.cn or *.example.com")
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return errors.New("must not contain whitespace")
	}
	// Accept scheme://host[:port] (including wildcard host like https://*.zspace.cn) or bare host[:port] / *.domain
	if strings.Contains(s, "://") {
		idx := strings.Index(s, "://")
		scheme := strings.ToLower(s[:idx])
		if scheme != "http" && scheme != "https" {
			return errors.New("scheme must be http or https")
		}
		rest := strings.TrimRight(s[idx+3:], "/")
		if rest == "" || strings.Contains(rest, "/") {
			return errors.New("must not include a URL path")
		}
		return validateHostPattern(rest)
	}
	if strings.Contains(s, "/") {
		return errors.New("must not include a URL path")
	}
	return validateHostPattern(s)
}

func validateHostPattern(hostPort string) error {
	host := hostPort
	if h, _, err := net.SplitHostPort(hostPort); err == nil {
		host = h
	}
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" {
		return errors.New("missing host")
	}
	if strings.HasPrefix(host, "*.") {
		suffix := host[2:]
		if suffix == "" || strings.Contains(suffix, "*") {
			return errors.New("invalid wildcard host (use e.g. *.zspace.cn)")
		}
		return nil
	}
	if strings.Contains(host, "*") {
		return errors.New("wildcard '*' is only allowed as a leading subdomain prefix (e.g. *.zspace.cn)")
	}
	return nil
}

const webConfigHeader = `# IPGW-Meta WebUI 服务端配置文件（非秘密项；Admin Token 仍仅通过环境变量或 --token-file 注入）
# 优先级：命令行参数 > 环境变量 (IPGW_WEB_*) > 本文件 > 默认值
# 修改后可通过 WebUI「设置与安全」热生效，或重启 ipgw-web 容器生效。

`

// DefaultWebConfigPath returns <baseDir>/ipgw-web.yaml.
func DefaultWebConfigPath(baseDir string) string {
	if strings.TrimSpace(baseDir) == "" {
		return ""
	}
	return filepath.Join(baseDir, "ipgw-web.yaml")
}

// LoadWebConfig loads ipgw-web.yaml. If the file does not exist and createDefault
// is true, it writes a commented default template to disk (best effort).
func LoadWebConfig(path string, createDefault bool) (WebConfig, error) {
	cfg := DefaultWebConfig()
	if strings.TrimSpace(path) == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if createDefault {
				_ = SaveWebConfig(path, cfg)
			}
			return cfg, nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return DefaultWebConfig(), fmt.Errorf("parse %s: %w", path, err)
	}
	cfg = cfg.Normalized()
	if err := ValidateWebConfig(cfg); err != nil {
		return DefaultWebConfig(), fmt.Errorf("validate %s: %w", path, err)
	}
	return cfg, nil
}

// SaveWebConfig atomically persists WebConfig to path with helpful comments.
func SaveWebConfig(path string, cfg WebConfig) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("web config path is empty")
	}
	cfg = cfg.Normalized()
	if err := ValidateWebConfig(cfg); err != nil {
		return err
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := config.EnsurePrivateDirectory(dir); err != nil {
		return err
	}
	return config.WritePrivateFile(path, append([]byte(webConfigHeader), raw...))
}

// SecurityPolicy holds the live, concurrency-safe reverse-proxy, origin-allowlist,
// and clickjacking protection policy evaluated on every HTTP request.
type SecurityPolicy struct {
	mu                     sync.RWMutex
	trustProxy             bool
	trustedProxiesRaw      []string
	trustedProxyPrefixes   []netip.Prefix
	allowedOriginsRaw      []string
	clickjackingProtection bool
}

func NewSecurityPolicy(cfg WebConfig) (*SecurityPolicy, error) {
	p := &SecurityPolicy{}
	if err := p.Update(cfg); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *SecurityPolicy) Update(cfg WebConfig) error {
	norm := cfg.Normalized()
	if err := ValidateWebConfig(norm); err != nil {
		return err
	}
	prefixes := make([]netip.Prefix, 0, len(norm.TrustedProxies))
	for _, entry := range norm.TrustedProxies {
		pref, err := parseIPOrPrefix(entry)
		if err != nil {
			return err
		}
		prefixes = append(prefixes, pref)
	}
	p.mu.Lock()
	p.trustProxy = norm.TrustProxy
	p.trustedProxiesRaw = append([]string(nil), norm.TrustedProxies...)
	p.trustedProxyPrefixes = prefixes
	p.allowedOriginsRaw = append([]string(nil), norm.AllowedOrigins...)
	p.clickjackingProtection = norm.ClickjackingEnabled()
	p.mu.Unlock()
	return nil
}

func (p *SecurityPolicy) Snapshot() WebConfig {
	p.mu.RLock()
	defer p.mu.RUnlock()
	cj := p.clickjackingProtection
	return WebConfig{
		TrustProxy:             p.trustProxy,
		TrustedProxies:         append([]string(nil), p.trustedProxiesRaw...),
		AllowedOrigins:         append([]string(nil), p.allowedOriginsRaw...),
		ClickjackingProtection: &cj,
	}
}

func (p *SecurityPolicy) ClickjackingEnabled() bool {
	if p == nil {
		return true
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.clickjackingProtection
}

func (p *SecurityPolicy) isTrustedProxyRequest(r *http.Request) bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	trust := p.trustProxy
	prefixes := p.trustedProxyPrefixes
	p.mu.RUnlock()
	if !trust {
		return false
	}
	if len(prefixes) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, pref := range prefixes {
		if pref.Contains(addr) {
			return true
		}
	}
	return false
}

func (p *SecurityPolicy) originAllowed(originURL *url.URL) bool {
	if p == nil || originURL == nil {
		return false
	}
	p.mu.RLock()
	patterns := p.allowedOriginsRaw
	p.mu.RUnlock()
	for _, pat := range patterns {
		if matchOriginPattern(originURL, pat) {
			return true
		}
	}
	return false
}

func matchOriginPattern(originURL *url.URL, pattern string) bool {
	pat := strings.TrimSpace(pattern)
	if pat == "" {
		return false
	}
	wantScheme := ""
	hostPat := pat
	if idx := strings.Index(pat, "://"); idx >= 0 {
		wantScheme = strings.ToLower(pat[:idx])
		hostPat = strings.TrimRight(pat[idx+3:], "/")
	}
	if wantScheme != "" && !strings.EqualFold(originURL.Scheme, wantScheme) {
		return false
	}

	// If pattern specifies an explicit port, match Host (host:port); otherwise match Hostname().
	if patHost, patPort, err := net.SplitHostPort(hostPat); err == nil {
		origPort := originURL.Port()
		if origPort == "" {
			if strings.EqualFold(originURL.Scheme, "https") {
				origPort = "443"
			} else if strings.EqualFold(originURL.Scheme, "http") {
				origPort = "80"
			}
		}
		if patPort != origPort {
			return false
		}
		return matchHostWildcard(originURL.Hostname(), patHost)
	}
	return matchHostWildcard(originURL.Hostname(), strings.Trim(hostPat, "[]"))
}

func matchHostWildcard(actualHost, patternHost string) bool {
	a := strings.ToLower(strings.TrimSpace(actualHost))
	p := strings.ToLower(strings.TrimSpace(patternHost))
	if a == "" || p == "" {
		return false
	}
	if strings.HasPrefix(p, "*.") {
		suffix := p[1:] // ".zspace.cn"
		return len(a) > len(suffix) && strings.HasSuffix(a, suffix)
	}
	return a == p
}

// extractForwardedProto extracts the client-to-proxy protocol from standard
// reverse-proxy headers: X-Forwarded-Proto (first hop), X-Forwarded-Scheme, or RFC 7239 Forwarded.
func extractForwardedProto(r *http.Request) string {
	if v := firstCSVToken(r.Header.Get("X-Forwarded-Proto")); v != "" {
		return strings.ToLower(v)
	}
	if v := firstCSVToken(r.Header.Get("X-Forwarded-Scheme")); v != "" {
		return strings.ToLower(v)
	}
	if fwd := firstCSVToken(r.Header.Get("Forwarded")); fwd != "" {
		for _, part := range strings.Split(fwd, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "proto") {
				return strings.ToLower(strings.Trim(strings.TrimSpace(kv[1]), "\""))
			}
		}
	}
	return ""
}

// extractForwardedHost extracts the original Host from X-Forwarded-Host (first hop)
// or RFC 7239 Forwarded: host=...
func extractForwardedHost(r *http.Request) string {
	if v := firstCSVToken(r.Header.Get("X-Forwarded-Host")); v != "" {
		return v
	}
	if fwd := firstCSVToken(r.Header.Get("Forwarded")); fwd != "" {
		for _, part := range strings.Split(fwd, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "host") {
				return strings.Trim(strings.TrimSpace(kv[1]), "\"")
			}
		}
	}
	return ""
}

func firstCSVToken(raw string) string {
	if idx := strings.IndexByte(raw, ','); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}
