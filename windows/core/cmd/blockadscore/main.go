package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/ltseverydayyou/blockads-windows-core"
)

type server struct {
	m          *core.Manager
	token      string
	shutdown   func() error
	onShutdown func()
}
type apiError struct {
	Error string `json:"error"`
}
type enabledPayload struct {
	Enabled bool `json:"enabled"`
}
type customFilterPayload struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
type rulePayload struct {
	Rule string `json:"rule"`
}
type startPayload struct {
	SystemDNS bool `json:"systemDns"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func fail(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	s.webRoutes(mux)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": s.m.Status().Version})
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.Status()) })
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.Settings()) })
	mux.HandleFunc("PUT /settings", func(w http.ResponseWriter, r *http.Request) {
		var p core.Settings
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		if err := s.m.ApplySettings(p); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Settings())
	})
	mux.HandleFunc("POST /protection/start", func(w http.ResponseWriter, r *http.Request) {
		p := startPayload{SystemDNS: true}
		if r.ContentLength > 0 {
			if err := decode(r, &p); err != nil {
				fail(w, err)
				return
			}
		}
		if err := s.m.Start(p.SystemDNS); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Status())
	})
	mux.HandleFunc("POST /protection/stop", func(w http.ResponseWriter, r *http.Request) {
		if err := s.m.Stop(true); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Status())
	})
	mux.HandleFunc("GET /filters", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.Filters()) })
	mux.HandleFunc("POST /filters/update", func(w http.ResponseWriter, r *http.Request) {
		n, err := s.m.UpdateFilters()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"rules": n, "filters": s.m.Filters()})
	})
	mux.HandleFunc("POST /filters/custom", func(w http.ResponseWriter, r *http.Request) {
		var p customFilterPayload
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		f, err := s.m.AddCustomFilter(p.Name, p.URL)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, f)
	})
	mux.HandleFunc("PUT /filters/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p enabledPayload
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		if err := s.m.SetFilterEnabled(r.PathValue("id"), p.Enabled); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Filters())
	})
	mux.HandleFunc("DELETE /filters/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.m.RemoveCustomFilter(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Filters())
	})
	mux.HandleFunc("GET /profiles", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.Profiles()) })
	mux.HandleFunc("POST /profiles/{id}/activate", func(w http.ResponseWriter, r *http.Request) {
		if err := s.m.ActivateProfile(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"settings": s.m.Settings(), "filters": s.m.Filters()})
	})
	mux.HandleFunc("GET /rules", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.Rules()) })
	mux.HandleFunc("POST /rules", func(w http.ResponseWriter, r *http.Request) {
		var p rulePayload
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		x, err := s.m.AddRule(p.Rule)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, x)
	})
	mux.HandleFunc("PUT /rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			fail(w, err)
			return
		}
		var p enabledPayload
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		if err := s.m.SetRuleEnabled(id, p.Enabled); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Rules())
	})
	mux.HandleFunc("DELETE /rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			fail(w, err)
			return
		}
		if err := s.m.DeleteRule(id); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.Rules())
	})
	mux.HandleFunc("GET /logs", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.Logs()) })
	mux.HandleFunc("DELETE /logs", func(w http.ResponseWriter, r *http.Request) {
		if err := s.m.ClearLogs(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, []core.LogEntry{})
	})
	mux.HandleFunc("GET /data-dir", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"path": s.m.DataDir()})
	})
	mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
		shutdown := s.shutdown
		if shutdown == nil {
			shutdown = func() error { return s.m.Shutdown(true) }
		}
		if err := shutdown(); err != nil {
			log.Printf("shutdown refused: %v", err)
			writeJSON(w, http.StatusServiceUnavailable, apiError{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if s.onShutdown != nil {
			s.onShutdown()
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") && !strings.HasPrefix(r.RemoteAddr, "[::1]:") {
			http.Error(w, "loopback only", 403)
			return
		}
		if r.Header.Get("Origin") != "" {
			http.Error(w, "browser origin denied", 403)
			return
		}
		if r.Host != "127.0.0.1:8754" && r.Host != "localhost:8754" {
			http.Error(w, "invalid API host", 403)
			return
		}
		if r.URL.Path != "/health" && (s.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1) {
			http.Error(w, "authentication required", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
		mux.ServeHTTP(w, r)
	})
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--recover-proxy" {
		if err := core.RecoverStaleProxy(); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--cleanup-owner" {
		if err := core.CleanupOwnedState(os.Args[2]); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if !ensureElevated() {
		return
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:8754")
	if err != nil {
		return
	}
	defer listener.Close()
	logDir := os.Getenv("LOCALAPPDATA") + "\\BlockAdsData\\runtime"
	_ = os.MkdirAll(logDir, 0700)
	if file, err := os.OpenFile(logDir+"\\core.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
		log.SetOutput(file)
		os.Stderr = file
	}
	startDNSCleanupWatchdog()
	m, err := core.NewManager()
	if err != nil {
		log.Fatal(err)
	}
	startShutdownListener(m)
	if m.Settings().ProtectionEnabled {
		go func() {
			if err := m.Start(true); err != nil {
				log.Printf("restore protection state: %v", err)
			}
		}()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.RunMonitor(ctx)
	token, err := newAPIToken(m.DataDir())
	if err != nil {
		log.Fatal(err)
	}
	s := &server{m: m, token: token}
	srv := &http.Server{Addr: "127.0.0.1:8754", Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second}
	done := make(chan struct{})
	var once sync.Once
	s.onShutdown = func() {
		once.Do(func() {
			cancel()
			go func() {
				defer close(done)
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_ = srv.Shutdown(ctx)
			}()
		})
	}
	fmt.Println("BlockAds Windows core listening on http://127.0.0.1:8754")
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
}
