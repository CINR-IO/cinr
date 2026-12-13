package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The packaged TV app may read its own routes, and nothing else.
func TestTVAppOrigin(t *testing.T) {
	for _, c := range []struct {
		origin, method, path string
		allowed, answered    bool
	}{
		{"null", "OPTIONS", "/api/tv/config", true, true},
		{"file://", "GET", "/api/tv/playlists/1/channels", true, false},
		{"null", "GET", "/healthz", true, false},
		{"null", "OPTIONS", "/api/users", false, false},
		{"null", "GET", "/api/playlists", false, false},
		{"https://elsewhere.example", "OPTIONS", "/api/tv/pair/start", false, false},
		{"", "GET", "/api/tv/config", false, false},
	} {
		r := httptest.NewRequest(c.method, c.path, nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		answered := tvApp(w, r)
		allowed := w.Header().Get("Access-Control-Allow-Origin") != ""
		if answered != c.answered || allowed != c.allowed || (answered && w.Code != http.StatusNoContent) {
			t.Errorf("%s %s from %q: allowed=%v answered=%v", c.method, c.path, c.origin, allowed, answered)
		}
	}
}
