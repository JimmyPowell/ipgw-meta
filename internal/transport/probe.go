package transport

import (
	"context"
	"crypto/tls"
	"net"
	"net/http/httptrace"
	"net/netip"
	"sync"
)

// A successful step also advances the trace. Late callbacks from an earlier
// step cannot replace stronger evidence from this one-request probe.
type probeStage uint8

const (
	probeUnknown probeStage = iota
	probeDNS
	probeDNSDone
	probeTCP
	probeTCPDone
	probeTLS
	probeTLSDone
	probeHTTP
	probeParse
)

// Probe keeps only the stage reached and a possible synthetic DNS signal.
// Trace hooks may run concurrently and even after RoundTrip returns.
type Probe struct {
	mu        sync.Mutex
	stage     probeStage
	synthetic bool
}
type probeKey struct{}

func WithProbe(ctx context.Context) (context.Context, *Probe) {
	p := &Probe{}
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { p.advance(probeDNS, false) },
		DNSDone: func(i httptrace.DNSDoneInfo) {
			if i.Err == nil {
				p.advance(probeDNSDone, false)
			}
		},
		ConnectStart: func(_, address string) {
			host, _, _ := net.SplitHostPort(address)
			ip, _ := netip.ParseAddr(host)
			p.advance(probeTCP, netip.MustParsePrefix("198.18.0.0/15").Contains(ip.Unmap()))
		},
		ConnectDone: func(_, _ string, err error) {
			if err == nil {
				p.advance(probeTCPDone, false)
			}
		},
		TLSHandshakeStart: func() { p.advance(probeTLS, false) },
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil {
				p.advance(probeTLSDone, false)
			}
		},
		GotConn:              func(httptrace.GotConnInfo) { p.advance(probeHTTP, false) },
		GotFirstResponseByte: func() { p.advance(probeHTTP, false) },
	}
	return httptrace.WithClientTrace(context.WithValue(ctx, probeKey{}, p), trace), p
}
func (p *Probe) advance(stage probeStage, synthetic bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if stage > p.stage {
		p.stage, p.synthetic = stage, synthetic
	} else if stage == probeTCP && p.stage == probeTCP {
		// Multiple attempts may target different addresses. Keep any
		// synthetic signal only for the duration of the TCP stage.
		p.synthetic = p.synthetic || synthetic
	}
}

// MarkResponse records failures after HTTP headers, including on custom transports.
func MarkResponse(ctx context.Context, parse bool) {
	if p, _ := ctx.Value(probeKey{}).(*Probe); p != nil {
		if parse {
			p.advance(probeParse, false)
		} else {
			p.advance(probeHTTP, false)
		}
	}
}

func (p *Probe) Failure() (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch p.stage {
	case probeDNS:
		return "dns", false
	case probeTCP:
		return "tcp", p.synthetic
	case probeTLS:
		return "tls", false
	case probeHTTP:
		return "http", false
	case probeParse:
		return "gateway_parse", false
	default:
		return "unknown", false
	}
}
