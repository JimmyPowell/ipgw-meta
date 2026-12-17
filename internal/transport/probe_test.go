package transport

import (
	"context"
	"crypto/tls"
	"net/http/httptrace"
	"testing"
)

func TestProbeOutOfOrderCallbacks(t *testing.T) {
	ctx, probe := WithProbe(t.Context())
	trace := httptrace.ContextClientTrace(ctx)
	check := func(want string, fake bool) {
		t.Helper()
		if stage, synthetic := probe.Failure(); stage != want || synthetic != fake {
			t.Fatalf("got (%s,%t), want (%s,%t)", stage, synthetic, want, fake)
		}
	}
	const address = "198.18.0.2:443"
	trace.DNSStart(httptrace.DNSStartInfo{})
	check("dns", false)
	trace.ConnectStart("tcp4", address)
	trace.DNSDone(httptrace.DNSDoneInfo{})
	check("tcp", true)
	trace.TLSHandshakeStart()
	trace.ConnectDone("tcp4", address, nil)
	trace.ConnectStart("tcp4", address)
	check("tls", false)
	trace.GotConn(httptrace.GotConnInfo{})
	trace.TLSHandshakeDone(tls.ConnectionState{}, nil)
	trace.DNSStart(httptrace.DNSStartInfo{})
	check("http", false)
	MarkResponse(ctx, true)
	trace.GotFirstResponseByte()
	trace.ConnectStart("tcp4", address)
	MarkResponse(ctx, false)
	check("gateway_parse", false)
}

func TestProbeCompletedStageIsNotAFailure(t *testing.T) {
	ctx, probe := WithProbe(t.Context())
	trace := httptrace.ContextClientTrace(ctx)
	trace.ConnectDone("tcp4", "198.18.0.2:443", nil)
	trace.ConnectStart("tcp4", "198.18.0.2:443")
	if stage, fake := probe.Failure(); stage != "unknown" || fake {
		t.Fatal(stage, fake)
	}
}

func TestProbeTCPPreservesSyntheticSignalAcrossAddresses(t *testing.T) {
	const synthetic, ordinary = "198.18.0.2:443", "192.0.2.8:443"
	for _, attempts := range [][2]string{{ordinary, synthetic}, {synthetic, ordinary}} {
		ctx, probe := WithProbe(t.Context())
		trace := httptrace.ContextClientTrace(ctx)
		for _, addr := range attempts {
			trace.ConnectStart("tcp4", addr)
			trace.ConnectDone("tcp4", addr, context.DeadlineExceeded)
		}
		if stage, fake := probe.Failure(); stage != "tcp" || !fake {
			t.Fatal(stage, fake)
		}
		trace.TLSHandshakeStart()
		trace.ConnectStart("tcp4", synthetic)
		if stage, fake := probe.Failure(); stage != "tls" || fake {
			t.Fatal(stage, fake)
		}
	}
}
