package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/CINR-IO/cinr/internal/quality"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Episode struct {
	Season    int    `json:"season"`
	Number    int    `json:"number"`
	Name      string `json:"name"`
	Overview  string `json:"overview"`
	AirDate   string `json:"air_date"`
	Monitored bool   `json:"monitored"`
	Path      string `json:"path"`
	Missing   bool   `json:"missing"`
}

func catalogueSchema(db *sql.DB) error {
	for _, q := range []string{`CREATE TABLE IF NOT EXISTS metadata_cache(title_id INTEGER PRIMARY KEY,data TEXT NOT NULL,updated INTEGER NOT NULL)`, `CREATE TABLE IF NOT EXISTS episodes(title_id INTEGER NOT NULL,season INTEGER NOT NULL,number INTEGER NOT NULL,name TEXT NOT NULL,overview TEXT NOT NULL,air_date TEXT NOT NULL,monitored INTEGER NOT NULL DEFAULT 1,PRIMARY KEY(title_id,season,number))`} {
		if _, e := db.Exec(q); e != nil {
			return e
		}
	}
	return nil
}
func refreshTitle(ctx context.Context, db *sql.DB, id int64) error {
	var kind string
	var tmdbID int
	var monitored bool
	if e := db.QueryRow("SELECT kind,tmdb,monitored FROM titles WHERE id=?", id).Scan(&kind, &tmdbID, &monitored); e != nil {
		return e
	}
	var d struct {
		Name     string
		Title    string
		Overview string
		Poster   string `json:"poster_path"`
		Release  string `json:"release_date"`
		First    string `json:"first_air_date"`
		Seasons  []struct {
			Number int `json:"season_number"`
		}
	}
	var raw json.RawMessage
	if e := tmdb(ctx, "/"+kind+"/"+strconv.Itoa(tmdbID), url.Values{"append_to_response": {"credits,images"}}, &raw); e != nil {
		return e
	}
	if e := json.Unmarshal(raw, &d); e != nil {
		return e
	}
	var source migrationTitle
	var sourceRaw string
	if db.QueryRow("SELECT value FROM settings WHERE key=?", fmt.Sprintf("migration:sonarr:title:%d", id)).Scan(&sourceRaw) == nil {
		json.Unmarshal([]byte(sourceRaw), &source)
	}
	seasonMonitoring := map[int]bool{}
	for _, s := range source.Seasons {
		seasonMonitoring[s.Number] = s.Monitored
	}
	eps := []Episode{}
	if kind == "tv" {
		if len(d.Seasons) > 200 {
			return errors.New("season limit exceeded")
		}
		for _, s := range d.Seasons {
			var season struct {
				Episodes []struct {
					Number   int `json:"episode_number"`
					Name     string
					Overview string
					AirDate  string `json:"air_date"`
				}
			}
			if e := tmdb(ctx, fmt.Sprintf("/tv/%d/season/%d", tmdbID, s.Number), nil, &season); e != nil {
				return e
			}
			for _, ep := range season.Episodes {
				epMonitored := monitored && s.Number > 0
				if pref, ok := seasonMonitoring[s.Number]; ok {
					epMonitored = pref
				}
				eps = append(eps, Episode{Season: s.Number, Number: ep.Number, Name: ep.Name, Overview: ep.Overview, AirDate: ep.AirDate, Monitored: epMonitored})
			}
		}
	}
	name, date := d.Title, d.Release
	if kind == "tv" {
		name, date = d.Name, d.First
	}
	if len(date) > 4 {
		date = date[:4]
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("UPDATE titles SET name=?,overview=?,poster=?,year=? WHERE id=?", name, d.Overview, d.Poster, date, id); e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT INTO metadata_cache VALUES(?,?,?) ON CONFLICT(title_id) DO UPDATE SET data=excluded.data,updated=excluded.updated", id, string(raw), time.Now().Unix()); e != nil {
		return e
	}
	for _, ep := range eps {
		if _, e = tx.Exec("INSERT INTO episodes VALUES(?,?,?,?,?,?,?) ON CONFLICT(title_id,season,number) DO UPDATE SET name=excluded.name,overview=excluded.overview,air_date=excluded.air_date", id, ep.Season, ep.Number, ep.Name, ep.Overview, ep.AirDate, ep.Monitored); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func catalogueEpisodes(db *sql.DB, id int64) ([]Episode, error) {
	rows, e := db.Query("SELECT e.season,e.number,e.name,e.overview,e.air_date,e.monitored,COALESCE(f.path,'') FROM episodes e LEFT JOIN media_files f ON f.title_id=e.title_id AND f.season=e.season AND f.episode=e.number WHERE e.title_id=? ORDER BY e.season,e.number", id)
	if e != nil {
		return nil, e
	}
	out := []Episode{}
	for rows.Next() {
		var ep Episode
		if e = rows.Scan(&ep.Season, &ep.Number, &ep.Name, &ep.Overview, &ep.AirDate, &ep.Monitored, &ep.Path); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, ep)
	}
	e = rows.Err()
	rows.Close()
	for i := range out {
		ep := &out[i]
		exists := false
		if ep.Path != "" {
			info, e := os.Stat(ep.Path)
			exists = e == nil && info.Mode().IsRegular()
		}
		ep.Missing = ep.Monitored && ep.AirDate != "" && ep.AirDate <= time.Now().Format("2006-01-02") && !exists
	}
	return out, e
}
func registerCatalogue(m *http.ServeMux, db *sql.DB, root string, audit func(string)) {
	if e := catalogueSchema(db); e != nil {
		panic(e)
	}
	m.HandleFunc("POST /api/media/{id}/refresh", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if e := refreshTitle(r.Context(), db, id); e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		audit("title metadata refreshed")
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /api/media/{id}/episodes", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		eps, e := catalogueEpisodes(db, id)
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		jsonResponse(w, eps)
	})
	m.HandleFunc("POST /api/media/{id}/monitoring", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		var v struct {
			Monitored *bool `json:"monitored"`
			Season    *int  `json:"season"`
			Episode   *int  `json:"episode"`
			Profile   int64 `json:"profile"`
		}
		if !readJSON(w, r, &v) {
			return
		}
		tx, e := db.Begin()
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		defer tx.Rollback()
		if v.Monitored != nil {
			if v.Season != nil {
				if v.Episode != nil {
					_, e = tx.Exec("UPDATE episodes SET monitored=? WHERE title_id=? AND season=? AND number=?", *v.Monitored, id, *v.Season, *v.Episode)
				} else {
					_, e = tx.Exec("UPDATE episodes SET monitored=? WHERE title_id=? AND season=?", *v.Monitored, id, *v.Season)
				}
			} else {
				_, e = tx.Exec("UPDATE titles SET monitored=? WHERE id=?", *v.Monitored, id)
				if e == nil {
					_, e = tx.Exec("UPDATE episodes SET monitored=? WHERE title_id=?", *v.Monitored, id)
				}
			}
		}
		if e == nil && v.Profile > 0 {
			var n int
			e = tx.QueryRow("SELECT count(*) FROM quality_profiles p JOIN titles t ON t.kind=p.kind WHERE t.id=? AND p.id=?", id, v.Profile).Scan(&n)
			if n != 1 {
				e = errors.New("profile does not match title kind")
			}
			if e == nil {
				_, e = tx.Exec("UPDATE titles SET profile=? WHERE id=?", v.Profile, id)
			}
		}
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if e = tx.Commit(); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("monitoring updated")
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /api/calendar", func(w http.ResponseWriter, r *http.Request) {
		start, end := r.URL.Query().Get("start"), r.URL.Query().Get("end")
		if start == "" {
			start = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
		}
		if end == "" {
			end = time.Now().AddDate(0, 0, 30).Format("2006-01-02")
		}
		if _, e := time.Parse("2006-01-02", start); e != nil {
			http.Error(w, "Invalid start date", 400)
			return
		}
		if _, e := time.Parse("2006-01-02", end); e != nil {
			http.Error(w, "Invalid end date", 400)
			return
		}
		rows, e := db.Query("SELECT t.id,t.name,t.poster,e.season,e.number,e.name,e.air_date,e.monitored FROM episodes e JOIN titles t ON t.id=e.title_id WHERE e.air_date>=? AND e.air_date<=? ORDER BY e.air_date,t.name,e.number LIMIT 2000", start, end)
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var name, poster, episode, date string
			var season, num int
			var monitored bool
			if rows.Scan(&id, &name, &poster, &season, &num, &episode, &date, &monitored) == nil {
				out = append(out, map[string]any{"id": id, "name": name, "poster": poster, "season": season, "episode": num, "episode_name": episode, "date": date, "monitored": monitored})
			}
		}
		jsonResponse(w, out)
	})
	m.HandleFunc("POST /api/library/identify", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Path    string `json:"path"`
			Kind    string `json:"kind"`
			Profile int64  `json:"profile"`
		}
		if !readJSON(w, r, &v) {
			return
		}
		valid := false
		for _, l := range loadLibraries(db, root) {
			if l.Path == v.Path && (l.Kind == "mixed" || v.Kind == "tv" && l.Kind == "television" || v.Kind == "movie" && l.Kind == "movies") {
				valid = true
			}
		}
		if !valid || !mediaKind(v.Kind) {
			http.Error(w, "Choose configured root and media type", 400)
			return
		}
		var n int
		if db.QueryRow("SELECT count(*) FROM quality_profiles WHERE id=? AND kind=?", v.Profile, v.Kind).Scan(&n) != nil || n != 1 {
			http.Error(w, "Choose a matching profile", 400)
			return
		}
		report := inventory(v.Path)
		if len(report.Errors) > 0 {
			http.Error(w, "Library scan encountered errors; nothing identified", 409)
			return
		}
		out := []map[string]any{}
		cache := map[string]int{}
		for _, file := range report.Catalogue {
			parsed := identify(file.Path)
			if parsed.Kind != "movie" && parsed.Kind != "episode" {
				continue
			}
			if (v.Kind == "tv") != (parsed.Kind == "episode") {
				continue
			}
			key := canonical(parsed.Title) + ":" + parsed.Year
			id, seen := cache[key]
			if !seen {
				var results struct {
					Results []struct {
						ID      int
						Name    string
						Title   string
						Release string `json:"release_date"`
						First   string `json:"first_air_date"`
					}
				}
				query := url.Values{"query": {parsed.Title}, "include_adult": {"false"}}
				if e := tmdb(r.Context(), "/search/"+v.Kind, query, &results); e != nil {
					out = append(out, map[string]any{"path": file.Path, "status": "metadata unavailable"})
					continue
				}
				matches := []int{}
				for _, h := range results.Results {
					name, date := h.Title, h.Release
					if v.Kind == "tv" {
						name, date = h.Name, h.First
					}
					if canonical(name) == canonical(parsed.Title) && (parsed.Year == "" || strings.HasPrefix(date, parsed.Year)) {
						matches = append(matches, h.ID)
					}
				}
				if len(matches) == 1 {
					id = matches[0]
				}
				cache[key] = id
			}
			if id == 0 {
				out = append(out, map[string]any{"path": file.Path, "status": "ambiguous; manual identification required"})
				continue
			}
			var titleID int64
			e := db.QueryRow("SELECT id FROM titles WHERE kind=? AND tmdb=?", v.Kind, id).Scan(&titleID)
			if e == sql.ErrNoRows {
				res, err := db.Exec("INSERT INTO titles(kind,tmdb,name,overview,poster,year,path,profile,monitored) VALUES(?,?,?,'','',?,?,?,1)", v.Kind, id, parsed.Title, parsed.Year, v.Path, v.Profile)
				if err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				titleID, _ = res.LastInsertId()
				if err = refreshTitle(r.Context(), db, titleID); err != nil {
					audit("metadata refresh pending for identified title")
				}
			} else if e != nil {
				http.Error(w, e.Error(), 500)
				return
			}
			release := quality.Parse(filepath.Base(file.Path))
			season, ep := 0, 0
			if v.Kind == "tv" {
				if len(release.Episodes) != 1 {
					out = append(out, map[string]any{"path": file.Path, "status": "multi-episode file requires manual identification"})
					continue
				}
				season, ep = release.Season, release.Episodes[0]
			}
			_, e = db.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(?,?,?,?,?,?) ON CONFLICT DO NOTHING", titleID, season, ep, file.Path, release.Quality, file.Size)
			if e != nil {
				http.Error(w, e.Error(), 500)
				return
			}
			out = append(out, map[string]any{"path": file.Path, "title_id": titleID, "status": "identified"})
		}
		audit("existing library identification completed")
		jsonResponse(w, out)
	})
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			rows, e := db.Query("SELECT t.id FROM titles t LEFT JOIN metadata_cache c ON c.title_id=t.id WHERE c.updated IS NULL OR c.updated<? LIMIT 100", time.Now().Add(-24*time.Hour).Unix())
			if e != nil {
				<-ticker.C
				continue
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			for _, id := range ids {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				if e = refreshTitle(ctx, db, id); e != nil {
					audit("automatic metadata refresh failed")
				}
				cancel()
			}
			<-ticker.C
		}
	}()
}

// inventory avoids hashing full media payloads during metadata identification.
func inventory(root string) Report {
	r := Report{Catalogue: []File{}, Errors: []string{}}
	e := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.Type().IsRegular() {
			return nil
		}
		i, e := d.Info()
		if e != nil {
			return e
		}
		r.Catalogue = append(r.Catalogue, File{Path: p, Size: i.Size()})
		r.Files++
		r.Bytes += i.Size()
		return nil
	})
	if e != nil {
		r.Errors = append(r.Errors, e.Error())
	}
	return r
}
func titleAvailability(db *sql.DB, t Title) (int, int) {
	if t.Kind == "tv" {
		eps, e := catalogueEpisodes(db, t.ID)
		if e != nil {
			return 0, 0
		}
		files, missing := 0, 0
		for _, ep := range eps {
			if ep.Missing {
				missing++
			}
			if ep.Path != "" {
				if i, e := os.Stat(ep.Path); e == nil && i.Mode().IsRegular() {
					files++
				}
			}
		}
		return files, missing
	}
	var path string
	if db.QueryRow("SELECT path FROM media_files WHERE title_id=? AND season=0 AND episode=0", t.ID).Scan(&path) == nil {
		if i, e := os.Stat(path); e == nil && i.Mode().IsRegular() {
			return 1, 0
		}
	}
	if t.Monitored && t.Year != "" && t.Year <= time.Now().Format("2006") {
		return 0, 1
	}
	return 0, 0
}
