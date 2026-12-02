package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/CINR-IO/cinr/internal/quality"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Title struct {
	Missing     int    `json:"missing"`
	FileCount   int    `json:"file_count"`
	EpisodeName string `json:"-"`
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	TMDB        int    `json:"tmdb"`
	Name        string `json:"name"`
	Overview    string `json:"overview"`
	Poster      string `json:"poster"`
	Year        string `json:"year"`
	Path        string `json:"path"`
	Profile     int64  `json:"profile"`
	Monitored   bool   `json:"monitored"`
}
type QualityProfile struct {
	ReviewRequired bool             `json:"review_required"`
	Groups         [][]string       `json:"groups"`
	Formats        []quality.Format `json:"formats"`
	MinimumScore   int              `json:"minimum_score"`
	ID             int64            `json:"id"`
	Kind           string           `json:"kind"`
	Name           string           `json:"name"`
	Qualities      []string         `json:"qualities"`
	Upgrade        bool             `json:"upgrade"`
	Cutoff         string           `json:"cutoff"`
	MinMB          int              `json:"min_mb"`
	MaxMB          int              `json:"max_mb"`
}

func mediaKind(k string) bool { return k == "tv" || k == "movie" }
func tmdb(ctx context.Context, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("api_key", os.Getenv("TMDB_API_KEY"))
	return collectionRequest(ctx, "GET", "https://api.themoviedb.org/3", path, "", q, out)
}
func registerMedia(m *http.ServeMux, db *sql.DB, root string) {
	for _, q := range []string{"CREATE TABLE IF NOT EXISTS titles(id INTEGER PRIMARY KEY,kind TEXT,tmdb INTEGER,name TEXT,overview TEXT,poster TEXT,year TEXT,path TEXT,profile INTEGER,monitored INTEGER,UNIQUE(kind,tmdb))", "CREATE TABLE IF NOT EXISTS quality_profiles(id INTEGER PRIMARY KEY,kind TEXT,name TEXT,data TEXT,UNIQUE(kind,name))"} {
		if _, e := db.Exec(q); e != nil {
			log.Fatal(e)
		}
	}
	send := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	m.HandleFunc("GET /api/media/search", func(w http.ResponseWriter, r *http.Request) {
		k, q := r.URL.Query().Get("kind"), r.URL.Query().Get("q")
		if !mediaKind(k) || strings.TrimSpace(q) == "" || len(q) > 200 {
			http.Error(w, "Invalid search", 400)
			return
		}
		var data json.RawMessage
		if e := tmdb(r.Context(), "/search/"+k, url.Values{"query": {q}, "include_adult": {"false"}}, &data); e != nil {
			http.Error(w, "Metadata lookup failed", 502)
			return
		}
		send(w, data)
	})
	m.HandleFunc("GET /api/media", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT id,kind,tmdb,name,overview,poster,year,path,profile,monitored FROM titles WHERE kind=? ORDER BY name", r.URL.Query().Get("kind"))
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer rows.Close()
		out := []Title{}
		for rows.Next() {
			var t Title
			if e = rows.Scan(&t.ID, &t.Kind, &t.TMDB, &t.Name, &t.Overview, &t.Poster, &t.Year, &t.Path, &t.Profile, &t.Monitored); e != nil {
				http.Error(w, "Database error", 500)
				return
			}
			out = append(out, t)
		}
		rows.Close()
		for i := range out {
			out[i].FileCount, out[i].Missing = titleAvailability(db, out[i])
		}
		send(w, out)
	})
	m.HandleFunc("POST /api/media", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var t Title
		if json.NewDecoder(r.Body).Decode(&t) != nil || !mediaKind(t.Kind) || t.TMDB < 1 {
			http.Error(w, "Invalid title", 400)
			return
		}
		valid := false
		for _, l := range loadLibraries(db, root) {
			if l.Path == t.Path && (l.Kind == "mixed" || (t.Kind == "tv" && l.Kind == "television") || (t.Kind == "movie" && l.Kind == "movies")) {
				valid = true
			}
		}
		if !valid {
			http.Error(w, "Choose a configured root folder", 400)
			return
		}
		var n int
		if db.QueryRow("SELECT count(*) FROM quality_profiles WHERE id=? AND kind=?", t.Profile, t.Kind).Scan(&n) != nil || n != 1 {
			http.Error(w, "Choose a quality profile", 400)
			return
		}
		var d struct {
			Name     string
			Title    string
			Overview string
			Poster   string `json:"poster_path"`
			Release  string `json:"release_date"`
			First    string `json:"first_air_date"`
		}
		if e := tmdb(r.Context(), "/"+t.Kind+"/"+strconv.Itoa(t.TMDB), nil, &d); e != nil {
			http.Error(w, "Metadata lookup failed", 502)
			return
		}
		t.Name = d.Title
		t.Year = d.Release
		if t.Kind == "tv" {
			t.Name = d.Name
			t.Year = d.First
		}
		if len(t.Year) >= 4 {
			t.Year = t.Year[:4]
		}
		t.Poster = d.Poster
		t.Overview = d.Overview
		if _, e := db.Exec("INSERT INTO titles(kind,tmdb,name,overview,poster,year,path,profile,monitored) VALUES(?,?,?,?,?,?,?,?,?)", t.Kind, t.TMDB, t.Name, t.Overview, t.Poster, t.Year, filepath.Clean(t.Path), t.Profile, t.Monitored); e != nil {
			http.Error(w, "Title already exists or database error", 409)
			return
		}
		var titleID int64
		if db.QueryRow("SELECT id FROM titles WHERE kind=? AND tmdb=?", t.Kind, t.TMDB).Scan(&titleID) == nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				if e := refreshTitle(ctx, db, titleID); e != nil {
					log.Print("initial metadata refresh failed: ", e)
				}
			}()
		}
		w.WriteHeader(201)
	})
	m.HandleFunc("GET /api/media/{id}/details", func(w http.ResponseWriter, r *http.Request) {
		var k string
		var id int
		if db.QueryRow("SELECT kind,tmdb FROM titles WHERE id=?", r.PathValue("id")).Scan(&k, &id) != nil {
			http.NotFound(w, r)
			return
		}
		var cached string
		if db.QueryRow("SELECT data FROM metadata_cache WHERE title_id=?", r.PathValue("id")).Scan(&cached) == nil {
			send(w, json.RawMessage(cached))
			return
		}
		var d json.RawMessage
		if e := tmdb(r.Context(), "/"+k+"/"+strconv.Itoa(id), url.Values{"append_to_response": {"credits"}}, &d); e != nil {
			http.Error(w, "Metadata unavailable", 502)
			return
		}
		send(w, d)
	})
	m.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT id,data FROM quality_profiles WHERE kind=? ORDER BY name", r.URL.Query().Get("kind"))
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer rows.Close()
		out := []QualityProfile{}
		for rows.Next() {
			var p QualityProfile
			var id int64
			var raw string
			if rows.Scan(&id, &raw) != nil || json.Unmarshal([]byte(raw), &p) != nil {
				http.Error(w, "Invalid stored profile", 500)
				return
			}
			p.ID = id
			out = append(out, p)
		}
		send(w, out)
	})
	m.HandleFunc("POST /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		var p QualityProfile
		if json.NewDecoder(r.Body).Decode(&p) != nil || !mediaKind(p.Kind) || strings.TrimSpace(p.Name) == "" || len(p.Name) > 80 || len(p.Qualities) == 0 || p.MinMB < 0 || (p.MaxMB > 0 && p.MaxMB < p.MinMB) {
			http.Error(w, "Invalid profile", 400)
			return
		}
		if e := validateProfile(p); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		valid := false
		for _, q := range p.Qualities {
			if q == p.Cutoff {
				valid = true
			}
		}
		if p.Upgrade && !valid {
			http.Error(w, "Cutoff must be allowed", 400)
			return
		}
		var e error
		if p.ID == 0 {
			_, e = db.Exec("INSERT INTO quality_profiles(kind,name,data) VALUES(?,?,?)", p.Kind, p.Name, encode(p))
		} else {
			_, e = db.Exec("UPDATE quality_profiles SET name=?,data=? WHERE id=? AND kind=?", p.Name, encode(p), p.ID, p.Kind)
		}
		if e != nil {
			http.Error(w, "Profile save failed", 409)
			return
		}
		w.WriteHeader(204)
	})
}
