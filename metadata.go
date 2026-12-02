package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func registerMetadata(m *http.ServeMux) {
	m.HandleFunc("GET /api/metadata", func(w http.ResponseWriter, r *http.Request) {
		key := os.Getenv("TMDB_API_KEY")
		if key == "" {
			http.Error(w, "TMDB_API_KEY not configured", 503)
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		kind := r.URL.Query().Get("kind")
		if q == "" || len(q) > 200 || (kind != "movie" && kind != "tv") {
			http.Error(w, "Invalid search", 400)
			return
		}
		params := url.Values{"api_key": {key}, "query": {q}, "include_adult": {"false"}}
		req, e := http.NewRequestWithContext(r.Context(), "GET", "https://api.themoviedb.org/3/search/"+kind+"?"+params.Encode(), nil)
		if e != nil {
			http.Error(w, "Request failed", 500)
			return
		}
		client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, e := client.Do(req)
		if e != nil {
			http.Error(w, "Metadata unavailable", 502)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			http.Error(w, "Metadata provider error", 502)
			return
		}
		var data json.RawMessage
		if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&data) != nil {
			http.Error(w, "Invalid metadata response", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
}
