package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

var regionPattern = regexp.MustCompile("^[A-Z]{2}$")

func providerQuery(kind, region, provider, page string) (string, url.Values, bool) {
	v := url.Values{"watch_region": {region}, "language": {"en-GB"}}
	if !regionPattern.MatchString(region) || (kind != "movie" && kind != "tv") {
		return "", nil, false
	}
	if provider == "" {
		return "/watch/providers/" + kind, v, true
	}
	id, e := strconv.Atoi(provider)
	p, pe := strconv.Atoi(page)
	if e != nil || id < 1 || pe != nil || p < 1 || p > 500 {
		return "", nil, false
	}
	v.Set("with_watch_providers", strconv.Itoa(id))
	v.Set("with_watch_monetization_types", "flatrate")
	v.Set("include_adult", "false")
	v.Set("sort_by", "popularity.desc")
	v.Set("page", strconv.Itoa(p))
	return "/discover/" + kind, v, true
}
func registerProviders(m *http.ServeMux) {
	m.HandleFunc("GET /api/providers", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		path, v, ok := providerQuery(q.Get("kind"), q.Get("region"), q.Get("provider"), q.Get("page"))
		if !ok {
			http.Error(w, "Invalid provider query", 400)
			return
		}
		key := os.Getenv("TMDB_API_KEY")
		if key == "" {
			http.Error(w, "Configure TMDB_API_KEY in .env and restart CINR", 503)
			return
		}
		v.Set("api_key", key)
		req, e := http.NewRequestWithContext(r.Context(), "GET", "https://api.themoviedb.org/3"+path+"?"+v.Encode(), nil)
		if e != nil {
			http.Error(w, "Request failed", 500)
			return
		}
		client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, e := client.Do(req)
		if e != nil {
			http.Error(w, "Provider unavailable", 502)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			http.Error(w, "Provider request failed", 502)
			return
		}
		var data json.RawMessage
		if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&data) != nil {
			http.Error(w, "Invalid provider response", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
}
