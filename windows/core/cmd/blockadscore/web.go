package main

import (
	core "github.com/ltseverydayyou/blockads-windows-core"
	"net/http"
)

func (s *server) webRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /web/certificate", func(w http.ResponseWriter, r *http.Request) {
		info, err := s.m.Certificate()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, info)
	})
	mux.HandleFunc("PUT /web/certificate", func(w http.ResponseWriter, r *http.Request) {
		var p enabledPayload
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		info, err := s.m.TrustCertificate(p.Enabled)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, info)
	})
	mux.HandleFunc("GET /apps", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.m.AppRules()) })
	mux.HandleFunc("PUT /apps", func(w http.ResponseWriter, r *http.Request) {
		var p core.AppRule
		if err := decode(r, &p); err != nil {
			fail(w, err)
			return
		}
		if err := s.m.SetAppRule(p.Path, p.Blocked, p.BypassWeb); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.AppRules())
	})
	mux.HandleFunc("DELETE /apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.m.DeleteAppRule(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, s.m.AppRules())
	})
}
