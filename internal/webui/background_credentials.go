package webui

import (
	"context"
	"errors"
	"os"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	keyring "github.com/zalando/go-keyring"
)

var (
	errTemporaryKeyring      = errors.New("系统钥匙串暂不可用")
	errMissingKeyring        = errors.New("钥匙串记录不存在，请编辑配置")
	errDeniedKeyring         = errors.New("系统拒绝访问钥匙串，请检查权限")
	errUnavailableCredential = errors.New("此配置无法在后台读取凭据")
)

func credentialReason(err error) string {
	switch {
	case errors.Is(err, errTemporaryKeyring):
		return "keyring_temporary"
	case errors.Is(err, errMissingKeyring):
		return "keyring_missing"
	case errors.Is(err, errDeniedKeyring):
		return "keyring_denied"
	case errors.Is(err, errUnavailableCredential), errors.Is(err, errAuthState):
		return "credential_unavailable"
	case errors.Is(err, errAuthorizationChanged):
		return "authorization_changed"
	case errors.Is(err, errCredentialsRejected), ipgw.BusinessHelpIDOf(err) == ipgw.HelpIDCASCredentials:
		return "credentials_rejected"
	}
	return ""
}

// One per login attempt. The public SDK intentionally discards arbitrary
// provider errors. Only the local, sanitized classification is kept here.
type backgroundProvider struct {
	b          *backgroundAuth
	name       string
	src        config.Profile
	check      func() error
	legacy     bool
	failure    error
	prefetched *ipgw.Credential
}

func credentialFailure(provider ipgw.CredentialProvider, err error) error {
	if p, ok := provider.(*backgroundProvider); ok && p != nil && err != nil && p.failure != nil {
		return p.failure
	}
	return err
}
func (b *backgroundAuth) credentials(name string, src config.Profile, check func() error) *backgroundProvider {
	return &backgroundProvider{b: b, name: name, src: src, check: check}
}
func (b *backgroundAuth) legacyCredentials(name string, src config.Profile, check func() error) *backgroundProvider {
	return &backgroundProvider{b: b, name: name, src: src, check: check, legacy: true}
}

func (p *backgroundProvider) Credential(ctx context.Context, req ipgw.CredentialRequest) (c ipgw.Credential, err error) {
	defer func() { p.failure = err }()
	if err = ctx.Err(); err != nil {
		return
	}
	if req.Purpose == ipgw.CredentialPurposeGatewayKey || req.Username != "" && req.Username != p.src.Username {
		return c, errAuthorizationChanged
	}
	if p.check != nil {
		if err = p.check(); err != nil {
			return
		}
	}
	if p.prefetched != nil {
		if req.Username != p.src.Username || req.Purpose != ipgw.CredentialPurposeLogin {
			return c, errAuthorizationChanged
		}
		if err = ctx.Err(); err != nil {
			return
		}
		return *p.prefetched, nil
	}
	if p.src.Credential.Provider == config.ProviderPrompt {
		return c, errUnavailableCredential
	}
	if p.src.Credential.Provider == config.ProviderKeyring && !p.b.desktopKeyring && !p.legacy {
		return c, errUnavailableCredential
	}
	provider, e := config.NewPasswordProvider(p.src.Credential, config.ProviderOptions{BaseDir: p.b.base, Keyring: p.b.keyring})
	if e != nil {
		return c, errUnavailableCredential
	}
	var password string
	if p.src.Credential.Provider == config.ProviderKeyring {
		password, err = p.b.readKeyring(ctx, provider, p.src.Username, p.legacy)
	} else {
		password, err = provider.Password(ctx, p.src.Username)
		if err != nil {
			err = errUnavailableCredential
		}
	}
	if ctx.Err() != nil {
		return c, ctx.Err()
	}
	if err != nil {
		return
	}
	if p.check != nil {
		if err = p.check(); err != nil {
			return
		}
	}
	if ctx.Err() != nil {
		return c, ctx.Err()
	}
	c.Password = password
	return c, nil
}

func (b *backgroundAuth) readKeyring(ctx context.Context, provider config.PasswordProvider, user string, legacy bool) (string, error) {
	duration := b.readTimeout
	if duration <= 0 {
		duration = 5 * time.Second
	}
	timeoutErr := errTemporaryKeyring
	if legacy {
		timeoutErr = errUnavailableCredential
		duration = 25 * time.Second
	}
	// Only the native read budget indicates a temporary keyring failure.
	// The outer operation may have run out of time while waiting for another reader.
	expired := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return timeoutErr
	}
	deadline, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	select {
	case b.readSlot <- struct{}{}:
	case <-deadline.Done():
		return "", expired()
	}
	type result struct {
		value  string
		reason error
	}
	// Unbuffered: a late native call cannot leave a secret waiting for an
	// abandoned receiver. It retains its slot until the call actually ends.
	done := make(chan result)
	go func() {
		defer func() { <-b.readSlot }()
		if deadline.Err() != nil {
			return
		}
		v, err := provider.Password(deadline, user)
		var reason error
		switch {
		case errors.Is(err, keyring.ErrNotFound), errors.Is(err, os.ErrNotExist), errors.Is(err, config.ErrEmptyKeyring):
			reason = errMissingKeyring
		case errors.Is(err, os.ErrPermission):
			reason = errDeniedKeyring
		case err != nil:
			reason = timeoutErr
		case v == "":
			reason = errMissingKeyring
		}
		select {
		case done <- result{v, reason}:
		case <-deadline.Done():
		}
	}()
	select {
	case r := <-done:
		if deadline.Err() == nil {
			return r.value, r.reason
		}
	case <-deadline.Done():
	}
	return "", expired()
}
