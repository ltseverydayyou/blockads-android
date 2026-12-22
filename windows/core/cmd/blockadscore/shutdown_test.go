package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShutdownConfirmsCleanupBeforeExit(t *testing.T) {
	for _, fail := range []bool{false, true} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8754/shutdown", nil)
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("Authorization", "Bearer session")
		cleaned, exited := false, false
		s := &server{
			token: "session",
			shutdown: func() error {
				if w.Body.Len() != 0 {
					t.Fatal("response sent before cleanup")
				}
				if fail {
					return errors.New("DNS redirect still active")
				}
				cleaned = true
				return nil
			},
			onShutdown: func() {
				if !cleaned || !w.Flushed {
					t.Fatal("process shutdown before cleanup or response")
				}
				exited = true
			},
		}
		s.routes().ServeHTTP(w, r)
		if fail {
			if w.Code != http.StatusServiceUnavailable || exited || !strings.Contains(w.Body.String(), "DNS redirect still active") {
				t.Fatalf("bad failure response: %d %q exit=%v", w.Code, w.Body.String(), exited)
			}
		} else if w.Code != http.StatusOK || !exited || !strings.Contains(w.Body.String(), "\"ok\":true") {
			t.Fatalf("bad success response: %d %q exit=%v", w.Code, w.Body.String(), exited)
		}
	}
}
