package server

import (
	"net"
	"strings"
	"testing"
)

func TestParseLifecycle(t *testing.T) {
	cases := []struct {
		in      string
		expects Lifecycle
		ok      bool
	}{
		{in: "idle", expects: LifecycleIdle, ok: true},
		{in: "once", expects: LifecycleOnce, ok: true},
		{in: "manual", expects: LifecycleManual, ok: true},
		{in: "", ok: false},
		{in: "forever", ok: false},
	}

	for _, tc := range cases {
		got, err := ParseLifecycle(tc.in)
		if tc.ok && err != nil {
			t.Fatalf("ParseLifecycle(%q) unexpected error: %v", tc.in, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("ParseLifecycle(%q) expected error", tc.in)
		}
		if tc.ok && got != tc.expects {
			t.Fatalf("ParseLifecycle(%q) = %q, want %q", tc.in, got, tc.expects)
		}
	}
}

func TestListenerURL(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{addr: "127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{addr: "[::1]:1234", want: "http://[::1]:1234"},
		{addr: "[::]:9000", want: "http://127.0.0.1:9000"},
	}

	for _, tt := range tests {
		got := listenerURL(&net.TCPAddr{IP: mustIP(t, tt.addr), Port: mustPort(t, tt.addr)})
		if got != tt.want {
			t.Fatalf("listenerURL(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}

func TestInjectLiveReload(t *testing.T) {
	input := []byte("<html><body><h1>hello</h1></body></html>")
	out := injectLiveReload(input)
	s := string(out)
	if !strings.Contains(s, "EventSource('/events')") {
		t.Fatalf("expected live reload script in output, got %q", s)
	}
	if !strings.Contains(s, "</body>") {
		t.Fatalf("expected closing body tag in output, got %q", s)
	}
}

func TestInjectLiveReloadIdempotent(t *testing.T) {
	input := []byte("<html><body><h1>hello</h1></body></html>")
	first := injectLiveReload(input)
	second := injectLiveReload(first)
	if strings.Count(string(second), liveReloadMarker) != 1 {
		t.Fatalf("expected single live reload marker, got %q", string(second))
	}
}

func mustIP(t *testing.T, addr string) net.IP {
	t.Helper()
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", addr, err)
	}
	if host == "" {
		return nil
	}
	if host[0] == '[' && host[len(host)-1] == ']' {
		host = host[1 : len(host)-1]
	}
	ip := net.ParseIP(host)
	if ip == nil {
		t.Fatalf("ParseIP(%q) failed", host)
	}
	return ip
}

func mustPort(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", addr, err)
	}
	port, err := net.LookupPort("tcp", p)
	if err != nil {
		t.Fatalf("LookupPort(%q): %v", p, err)
	}
	return port
}
