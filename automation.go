package main

import (
	"context"
	"database/sql"
	"encoding/json"
	dl "github.com/CINR-IO/cinr/internal/download"
	"github.com/CINR-IO/cinr/internal/quality"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"
)

type searchAutomation struct {
	Enabled       bool  `json:"enabled"`
	UsenetClient  int64 `json:"usenet_client"`
	TorrentClient int64 `json:"torrent_client"`
}

func registerSearchAutomation(m *http.ServeMux, db *sql.DB, root string, audit func(string)) {
	var mu sync.Mutex
	run := func(ctx context.Context) error {
		if !mu.TryLock() {
			return nil
		}
		defer mu.Unlock()
		var raw string
		var settings searchAutomation
		if db.QueryRow("SELECT value FROM settings WHERE key='search_automation'").Scan(&raw) != nil || json.Unmarshal([]byte(raw), &settings) != nil || !settings.Enabled {
			return nil
		}
		var paths []int64
		rows, e := db.Query("SELECT t.id FROM titles t WHERE t.monitored=1 ORDER BY t.id LIMIT 1000")
		if e != nil {
			return e
		}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				paths = append(paths, id)
			}
		}
		rows.Close()
		dr := "/downloads"
		a := &acquisition{db: db, root: root, downloadRoot: dr, audit: audit}
		for _, id := range paths {
			t, p, e := a.title(id)
			if e != nil {
				continue
			}
			missing := map[string]bool{}
			if t.Kind == "tv" {
				eps, e := catalogueEpisodes(db, id)
				if e != nil {
					continue
				}
				for _, ep := range eps {
					if ep.Missing {
						missing[episodeKey(ep.Season, ep.Number)] = true
					}
				}
				if len(missing) == 0 {
					continue
				}
			} else {
				var n int
				db.QueryRow("SELECT count(*) FROM media_files WHERE title_id=?", id).Scan(&n)
				if n > 0 {
					continue
				}
			}
			candidates, e := a.search(ctx, id)
			if e != nil {
				audit("automatic search failed")
				continue
			}
			sort.SliceStable(candidates, func(i, j int) bool {
				ri, rj := p.Rank(candidates[i].Decision.Quality), p.Rank(candidates[j].Decision.Quality)
				if ri != rj {
					return ri > rj
				}
				return candidates[i].Decision.Score > candidates[j].Decision.Score
			})
			for _, c := range candidates {
				if !c.Decision.Accepted {
					continue
				}
				if t.Kind == "tv" {
					r := quality.Parse(c.Release.Title)
					allMissing := len(r.Episodes) > 0
					for _, ep := range r.Episodes {
						if !missing[episodeKey(r.Season, ep)] {
							allMissing = false
						}
					}
					if !allMissing {
						continue
					}
				}
				client := settings.UsenetClient
				if c.Release.Protocol == "torrent" {
					client = settings.TorrentClient
				}
				if client == 0 {
					continue
				}
				if _, e = a.submit(ctx, c.ID, client); e != nil {
					audit("automatic dispatch failed")
				}
				break
			}
		}
		return nil
	}
	m.HandleFunc("GET /api/search-automation", func(w http.ResponseWriter, r *http.Request) {
		var raw string
		var s searchAutomation
		if db.QueryRow("SELECT value FROM settings WHERE key='search_automation'").Scan(&raw) == nil {
			json.Unmarshal([]byte(raw), &s)
		}
		jsonResponse(w, s)
	})
	m.HandleFunc("POST /api/search-automation", func(w http.ResponseWriter, r *http.Request) {
		var s searchAutomation
		if !readJSON(w, r, &s) {
			return
		}
		clients, e := configs[dl.Config](db, "download_clients")
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		for _, pair := range []struct {
			id   int64
			kind string
		}{{s.UsenetClient, "sabnzbd"}, {s.TorrentClient, "qbittorrent"}} {
			if pair.id == 0 {
				continue
			}
			found := false
			for _, c := range clients {
				if c.ID == pair.id && c.Kind == pair.kind {
					found = true
				}
			}
			if !found {
				http.Error(w, "Invalid client selection", 400)
				return
			}
		}
		if s.Enabled && s.UsenetClient == 0 && s.TorrentClient == 0 {
			http.Error(w, "Select at least one download client", 400)
			return
		}
		if _, e = db.Exec("INSERT INTO settings VALUES('search_automation',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", encode(s)); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("automatic search settings updated")
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/search-automation/run", func(w http.ResponseWriter, r *http.Request) {
		if e := run(r.Context()); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		w.WriteHeader(204)
	})
	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			if e := run(ctx); e != nil {
				audit("automatic search cycle failed")
			}
			cancel()
		}
	}()
}
func episodeKey(season, number int) string { return strconv.Itoa(season) + ":" + strconv.Itoa(number) }
