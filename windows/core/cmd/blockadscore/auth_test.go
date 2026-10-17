package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	core "github.com/ltseverydayyou/blockads-windows-core"
)

func TestAPIRequiresLocalAuthenticatedRequests(t *testing.T) {
	s := &server{m: &core.Manager{}, token: "session-token"}
	for _, c := range []struct {
		name, method, path, host, addr, token, origin string
		want                                          int
	}{
		{"health", "GET", "/health", "127.0.0.1:8754", "127.0.0.1:50000", "", "", 200},
		{"anonymous", "GET", "/settings", "127.0.0.1:8754", "127.0.0.1:50000", "", "", 403},
		{"wrong token", "PUT", "/settings", "127.0.0.1:8754", "127.0.0.1:50000", "wrong", "", 403},
		{"valid session", "GET", "/settings", "127.0.0.1:8754", "127.0.0.1:50000", "session-token", "", 200},
		{"browser origin", "GET", "/settings", "127.0.0.1:8754", "127.0.0.1:50000", "session-token", "https://example.com", 403},
		{"rebound host", "GET", "/settings", "untrusted.example", "127.0.0.1:50000", "session-token", "", 403},
		{"remote client", "GET", "/settings", "127.0.0.1:8754", "192.0.2.1:50000", "session-token", "", 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "http://127.0.0.1:8754"+c.path, strings.NewReader("invalid"))
			r.Host = c.host
			r.RemoteAddr = c.addr
			if c.token != "" {
				r.Header.Set("Authorization", "Bearer "+c.token)
			}
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			w := httptest.NewRecorder()
			s.routes().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("HTTP %d, want %d: %s", w.Code, c.want, w.Body.String())
			}
		})
	}
}

func TestAPITokenIsCreatedAndRotated(t *testing.T) {
	dir := t.TempDir()
	a, err := newAPIToken(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := newAPIToken(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) < 40 || a == b {
		t.Fatal("API token is missing entropy or did not rotate")
	}
}
