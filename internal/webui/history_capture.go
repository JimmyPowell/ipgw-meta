package webui

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type captureResult struct {
	Reading historyRow `json:"reading"`
	Saved   bool       `json:"saved"`
}

var (
	errOfflineReading   = errors.New("no online session")
	errNoGatewayReading = errors.New("online without gateway usage")
	errNoReading        = errors.New("no usage reading")
	errOtherAccount     = errors.New("unexpected account")
	errCaptureFailed    = errors.New("read failed")
)

func (s *Server) historyDashboard(ctx context.Context, x historyAccount, req historyRequest, src config.Profile, check func() error) (app.DashboardSession, error) {
	opts := app.DashboardOptions{RequestOptions: app.RequestOptions{Profile: req.Profile, BindIP: src.Network.BindIP}, ExpectedUsername: x.User, Method: ipgw.AuthMethodPassword}
	if req.Password != "" {
		pw := req.Password
		opts.Credentials = ipgw.CredentialProviderFunc(func(context.Context, ipgw.CredentialRequest) (ipgw.Credential, error) {
			return ipgw.Credential{Password: pw}, nil
		})
		return s.opts.Gateway.OpenDashboard(ctx, opts)
	}
	snap, err := s.bg.snapshot(req.Profile, src)
	if err != nil || snap.Purpose == "key" {
		return nil, errAuthorizationChanged
	}
	verify := func() error {
		if check != nil {
			if err := check(); err != nil {
				return err
			}
		} else {
			cfg, _, err := s.opts.Store.Load()
			if err != nil || sourceBinding(req.Profile, cfg.Profiles[req.Profile]) != sourceBinding(req.Profile, src) {
				return errAuthorizationChanged
			}
		}
		now, err := s.bg.snapshot(req.Profile, src)
		if err != nil || now.Binding != snap.Binding {
			return errAuthorizationChanged
		}
		return ctx.Err()
	}
	opts.Credentials = s.bg.legacyCredentials(req.Profile, src, verify)
	dash, err := s.opts.Gateway.OpenDashboard(ctx, opts)
	err = credentialFailure(opts.Credentials, err)
	s.bg.recordFailure(req.Profile, src, err, snap.Binding)
	return dash, err
}

// Capture is deliberately separate from the global status event stream. A
// manual reading never changes the homepage target or starts a gateway login.
func (s *Server) captureHistory(r *http.Request, x historyAccount, req historyRequest, win string) (captureResult, error) {
	var result captureResult
	if win == "" || x.Policy.Archived || req.Revision != x.Policy.Revision || req.Profile == "" {
		return result, errHistoryChanged
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return result, errHistoryChanged
	}
	src, ok := cfg.Profiles[req.Profile]
	if !ok || src.Username != x.User {
		return result, errHistoryChanged
	}
	binding := sourceBinding(req.Profile, src)
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	switch req.Source {
	case "gateway":
		if req.Password != "" {
			return result, errParams
		}
		opts := app.RequestOptions{Profile: req.Profile, BindIP: src.Network.BindIP}
		if opts.BindIP != "" {
			opts.BindPolicy = app.BindExplicitIP
		} else {
			opts.BindPolicy = app.BindDefaultRoute
		}
		st, e := s.opts.Gateway.Status(ctx, opts)
		if e != nil {
			return result, errCaptureFailed
		}
		if st.Session != ipgw.SessionOnline {
			return result, errOfflineReading
		}
		if st.Username != x.User {
			return result, errOtherAccount
		}
		v, ok := st.TrafficSnapshot()
		if !ok || v.Account != x.ID {
			return result, errNoGatewayReading
		}
		result.Reading = historyRow{Kind: "snapshots", Source: "gateway", At: stamp(v.ObservedAt), Date: localDay(v.ObservedAt), Value: v.Bytes, Observed: v.ObservedAt.UnixMilli()}
		result.Reading.Key = result.Reading.identity()
	case "package":
		if !req.Consent || req.Password != "" && !s.isSecureTransport(r) || src.Credential.Provider == config.ProviderPrompt && req.Password == "" {
			return result, errParams
		}
		dash, e := s.historyDashboard(ctx, x, req, src, nil)
		if e != nil {
			return result, errCaptureFailed
		}
		defer dash.Close()
		summary, e := dash.AccountSummary(ctx)
		if e != nil {
			return result, errCaptureFailed
		}
		if summary.Identity.Username != x.User {
			return result, errOtherAccount
		}
		if summary.ObservedAt.IsZero() {
			return result, errNoReading
		}
		result.Reading = packageRow(ctx, dash, summary)
	default:
		return result, errParams
	}
	if !result.Reading.validate() {
		return result, errNoReading
	}
	cfg, _, err = s.opts.Store.Load()
	if err != nil || ctx.Err() != nil || sourceBinding(req.Profile, cfg.Profiles[req.Profile]) != binding {
		return result, errHistoryChanged
	}
	err = s.writeHistory(ctx, x.ID, req.Revision, win, []historyRow{result.Reading}, false, &result.Saved, "", x.generation)
	return result, err
}

// Pick the newest adjacent, comparable readings. Even equal readings are
// useful. Do not cross an intervening reset, month boundary or source.
func recentPair(tx *sql.Tx, a, win string, f historyFilter) (any, error) {
	if f.Kind != "snapshots" || f.Source != "package" && f.Source != "gateway" {
		return nil, errParams
	}
	q, args := queryRows(a, win, f)
	rs, err := tx.Query("SELECT data"+q+" ORDER BY stamp DESC", args...)
	if err != nil {
		return nil, err
	}
	pair := []historyRow{}
	var newer historyRow
	found := errors.New("found pair")
	err = scanRecordRows(rs, func(r historyRow) error {
		if newer.Key != "" {
			if _, e := ipgw.CompareTrafficSnapshots(r.reading(a), newer.reading(a)); e == nil {
				pair = []historyRow{r, newer}
				return found
			}
		}
		newer = r
		return nil
	})
	if err == found {
		err = nil
	}
	return pair, err
}
