package webui

import (
	"context"
	"net"
	"sort"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
)

const (
	defaultNetWatchPollInterval = 3 * time.Second
	defaultNetWatchDebounce     = 1500 * time.Millisecond

	LocalNetworkAvailable = "available"
	LocalNetworkNone      = "none"
)

// StatusPayload extends ipgw.Status for WebUI / Desktop SSE consumers without
// altering the public SDK ipgw.Status contract.
type StatusPayload struct {
	ipgw.Status
	LocalNetwork string `json:"local_network,omitempty"`
	ProbeWindow  uint32 `json:"probe_window,omitempty"`
}

// ExtractStatusPayload normalizes either ipgw.Status or StatusPayload from an
// EventStatus broker event.
func ExtractStatusPayload(data any) (StatusPayload, bool) {
	switch v := data.(type) {
	case StatusPayload:
		return v, true
	case *StatusPayload:
		if v == nil {
			return StatusPayload{}, false
		}
		return *v, true
	case ipgw.Status:
		return StatusPayload{Status: v}, true
	case *ipgw.Status:
		if v == nil {
			return StatusPayload{}, false
		}
		return StatusPayload{Status: *v}, true
	default:
		return StatusPayload{}, false
	}
}

// activeLocalIPv4Lister is overridden in unit tests to simulate offline hosts.
var activeLocalIPv4Lister = listActiveLocalIPv4Addrs

// HasActiveLocalIPv4 reports whether the host currently has at least one UP,
// non-loopback, non-link-local IPv4 interface address.
func HasActiveLocalIPv4() bool {
	fn := activeLocalIPv4Lister
	if fn == nil {
		fn = listActiveLocalIPv4Addrs
	}
	addrs, err := fn()
	if err != nil {
		// If OS interface inspection fails, don't falsely claim no network.
		return true
	}
	return len(addrs) > 0
}

// LocalNetworkState returns LocalNetworkNone when no active local IPv4 address
// exists, and LocalNetworkAvailable otherwise.
func LocalNetworkState() string {
	if !HasActiveLocalIPv4() {
		return LocalNetworkNone
	}
	return LocalNetworkAvailable
}

// NetworkWatcher observes local active non-loopback IPv4 interface changes
// using purely local OS syscalls (zero network packets, zero CGO) and invokes
// onChange after a debounce window whenever the interface IPv4 snapshot changes.
type NetworkWatcher struct {
	pollInterval time.Duration
	debounce     time.Duration
	listAddrs    func() ([]string, error)
	onChange     func(ctx context.Context)
}

func NewNetworkWatcher(onChange func(ctx context.Context)) *NetworkWatcher {
	return &NetworkWatcher{
		pollInterval: defaultNetWatchPollInterval,
		debounce:     defaultNetWatchDebounce,
		listAddrs:    listActiveLocalIPv4Addrs,
		onChange:     onChange,
	}
}

func listActiveLocalIPv4Addrs() ([]string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	addrs := make([]string, 0, len(ifaces))
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		ifAddrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range ifAddrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsUnspecified() || ip4.IsLinkLocalUnicast() {
				continue
			}
			key := iface.Name + "=" + ip4.String()
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			addrs = append(addrs, key)
		}
	}
	sort.Strings(addrs)
	return addrs, nil
}

func snapshotString(addrs []string) string {
	if len(addrs) == 0 {
		return ""
	}
	cp := append([]string(nil), addrs...)
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

// Run blocks until ctx is canceled.
func (w *NetworkWatcher) Run(ctx context.Context) {
	if w == nil || w.onChange == nil {
		return
	}
	listFn := w.listAddrs
	if listFn == nil {
		listFn = listActiveLocalIPv4Addrs
	}
	poll := w.pollInterval
	if poll <= 0 {
		poll = defaultNetWatchPollInterval
	}
	debounce := w.debounce
	if debounce <= 0 {
		debounce = defaultNetWatchDebounce
	}

	initial, _ := listFn()
	last := snapshotString(initial)

	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	var debounceTimer *time.Timer
	var debounceCh <-chan time.Time
	stopDebounce := func() {
		if debounceTimer != nil {
			if !debounceTimer.Stop() {
				select {
				case <-debounceTimer.C:
				default:
				}
			}
			debounceTimer = nil
			debounceCh = nil
		}
	}
	defer stopDebounce()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			curAddrs, err := listFn()
			if err != nil {
				continue
			}
			cur := snapshotString(curAddrs)
			if cur == last {
				continue
			}
			last = cur
			if debounceTimer == nil {
				debounceTimer = time.NewTimer(debounce)
				debounceCh = debounceTimer.C
			} else {
				if !debounceTimer.Stop() {
					select {
					case <-debounceTimer.C:
					default:
					}
				}
				debounceTimer.Reset(debounce)
			}
		case <-debounceCh:
			debounceTimer = nil
			debounceCh = nil
			w.onChange(ctx)
		}
	}
}
