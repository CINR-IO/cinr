package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/CINR-IO/cinr/internal/quality"
	"net/http"
	"regexp"
)

type qualityDefinition struct {
	Name           string  `json:"name"`
	MinMBPerMinute float64 `json:"min_mb_per_minute"`
	MaxMBPerMinute float64 `json:"max_mb_per_minute"`
}

func validateProfile(p QualityProfile) error {
	if len(p.Qualities) > 100 || len(p.Groups) > 100 || len(p.Formats) > 100 {
		return errors.New("profile limit exceeded")
	}
	seen := map[string]bool{}
	for _, q := range p.Qualities {
		if q == "" || len(q) > 100 || seen[q] {
			return errors.New("qualities must be unique and non-empty")
		}
		seen[q] = true
	}
	grouped := map[string]bool{}
	for _, g := range p.Groups {
		if len(g) == 0 {
			return errors.New("empty quality group")
		}
		for _, q := range g {
			if !seen[q] || grouped[q] {
				return errors.New("quality groups must contain unique allowed qualities")
			}
			grouped[q] = true
		}
	}
	if len(p.Groups) > 0 && len(grouped) != len(seen) {
		return errors.New("groups must include all allowed qualities")
	}
	for _, f := range p.Formats {
		if f.Name == "" || len(f.Pattern) > 1000 {
			return errors.New("invalid custom format")
		}
		if _, e := regexp.Compile(f.Pattern); e != nil {
			return errors.New("invalid custom format expression")
		}
	}
	return nil
}
func (a *acquisition) sizeDecision(t Title, r quality.Release, size int64) string {
	var raw string
	var defs []qualityDefinition
	if a.db.QueryRow("SELECT value FROM settings WHERE key=?", "quality_definitions:"+t.Kind).Scan(&raw) != nil || json.Unmarshal([]byte(raw), &defs) != nil {
		return ""
	}
	var meta struct {
		Runtime        int
		EpisodeRuntime []int `json:"episode_run_time"`
	}
	if a.db.QueryRow("SELECT data FROM metadata_cache WHERE title_id=?", t.ID).Scan(&raw) == nil {
		json.Unmarshal([]byte(raw), &meta)
	}
	duration := meta.Runtime
	if t.Kind == "tv" {
		duration = 0
		if len(meta.EpisodeRuntime) > 0 {
			duration = meta.EpisodeRuntime[0]
		}
		if len(r.Episodes) > 1 {
			duration *= len(r.Episodes)
		}
	}
	for _, d := range defs {
		if d.Name != r.Quality {
			continue
		}
		if duration <= 0 {
			return "Runtime unavailable for configured quality size definition"
		}
		mb := float64(size) / 1024 / 1024 / float64(duration)
		if mb < d.MinMBPerMinute || d.MaxMBPerMinute > 0 && mb > d.MaxMBPerMinute {
			return "Release violates quality size definition"
		}
	}
	return ""
}
func registerQualityDefinitions(m *http.ServeMux, db *sql.DB, audit func(string)) {
	m.HandleFunc("GET /api/quality-definitions", func(w http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		if !mediaKind(kind) {
			http.Error(w, "Invalid kind", 400)
			return
		}
		var raw string
		out := []qualityDefinition{}
		if db.QueryRow("SELECT value FROM settings WHERE key=?", "quality_definitions:"+kind).Scan(&raw) == nil {
			json.Unmarshal([]byte(raw), &out)
		}
		jsonResponse(w, out)
	})
	m.HandleFunc("POST /api/quality-definitions", func(w http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		var defs []qualityDefinition
		if !readJSON(w, r, &defs) {
			return
		}
		if !mediaKind(kind) || len(defs) > 100 {
			http.Error(w, "Invalid definitions", 400)
			return
		}
		seen := map[string]bool{}
		for _, d := range defs {
			if d.Name == "" || seen[d.Name] || d.MinMBPerMinute < 0 || d.MaxMBPerMinute < 0 || d.MaxMBPerMinute > 0 && d.MaxMBPerMinute < d.MinMBPerMinute {
				http.Error(w, "Invalid size definition", 400)
				return
			}
			seen[d.Name] = true
		}
		if _, e := db.Exec("INSERT INTO settings VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "quality_definitions:"+kind, encode(defs)); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("quality definitions updated")
		w.WriteHeader(204)
	})
}
