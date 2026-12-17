package webui

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type authRecovery struct {
	State    string `json:"state"`
	Revision string `json:"revision,omitempty"`
}

func emptyLedger() authLedger {
	return authLedger{Version: 1, Sources: make(map[string]sourceDeclaration), Rules: make(map[string]ruleConsent)}
}

func parseLedger(data []byte) (authLedger, bool) {
	var state authLedger
	if json.Unmarshal(data, &state) != nil || state.Version != 1 || state.Sources == nil || state.Rules == nil {
		return state, false
	}
	for _, src := range state.Sources {
		if !validPurpose(src.Purpose) || src.Source == "" || src.Generation == "" && (src.Purpose != "unknown" || src.Rejected == 0) {
			return state, false
		}
	}
	return state, true
}

// Inspect under the same private-file lock as reset. A missing installation
// marker, an inaccessible file or a newer schema is never permission to reset.
func (b *backgroundAuth) inspectLedger(data []byte) authRecovery {
	blocked := authRecovery{State: "unavailable"}
	marker, err := os.Lstat(b.path + ".installed")
	if err != nil || !marker.Mode().IsRegular() {
		return blocked
	}
	status := "corrupt"
	info, err := os.Lstat(b.path)
	switch {
	case errors.Is(err, os.ErrNotExist) && len(data) == 0:
		status = "missing"
	case err != nil || !info.Mode().IsRegular():
		return blocked
	default:
		var header struct {
			Version int `json:"version"`
		}
		if json.Unmarshal(data, &header) == nil && header.Version > 1 {
			return blocked
		}
		if _, valid := parseLedger(data); valid {
			return authRecovery{}
		}
	}
	// Scope stale confirmations to this installation, file and exact damage.
	return authRecovery{State: status, Revision: digest("reset-v1", b.path, strconv.FormatInt(marker.ModTime().UnixNano(), 10), status, string(data))}
}

// An empty revision requests a preview only. No account, credential, or
// history data is read or replaced by this transaction.
func (b *backgroundAuth) recoverLedger(revision string) (authRecovery, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	unavailable := authRecovery{State: "unavailable"}
	if b.path == "" {
		return unavailable, errAuthState
	}
	var status authRecovery
	err := config.UpdatePrivateCache(b.path, func(data []byte) ([]byte, error) {
		status = b.inspectLedger(data)
		if revision == "" {
			return nil, nil
		}
		if status.Revision != revision {
			return nil, errAuthorizationChanged
		}
		state := emptyLedger()
		// Even an undeclared, migrated source must acquire a new binding.
		state.Epoch = rand.Text()
		return json.Marshal(state)
	})
	if err != nil {
		return unavailable, err
	}
	return status, nil
}

func (s *Server) handlePurposeReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Revision string `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}
	if decodeJSONBody(r, &req) != nil || !req.Confirm || req.Revision == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "请先核对本机记录并确认重置", false)
		return
	}
	if _, err := s.bg.recoverLedger(req.Revision); err != nil {
		if errors.Is(err, errAuthorizationChanged) {
			writeErrorJSON(w, http.StatusConflict, "config", "本机用途记录已变化，请刷新后核对", false)
		} else {
			writeErrorJSON(w, http.StatusServiceUnavailable, "state_error", "无法重置本机用途记录，请检查权限后刷新", true)
		}
		return
	}
	s.keepAlive.refreshAuth()
	s.refreshHistoryAuth()
	s.broker.Publish("history_changed", map[string]bool{"profiles": true})
	writeOKJSON(w, http.StatusOK, map[string]bool{"reset": true})
}
