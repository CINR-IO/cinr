package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/CINR-IO/cinr/internal/apps/downloads"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type searchAutomation struct {
	Enabled       bool  `json:"enabled"`
	UsenetClient  int64 `json:"usenet_client"`
	TorrentClient int64 `json:"torrent_client"`
}

func registerSearchAutomation(m *http.ServeMux, a *acquisition) {
	db, audit := a.db, a.audit
	var mu sync.Mutex
	// run searches what is wanted. Scheduled runs leave a title alone for a few
	// hours after searching it, so indexers are not asked the same thing all day.
	run := func(ctx context.Context, now bool) error {
		if !mu.TryLock() {
			return nil
		}
		defer mu.Unlock()
		var raw string
		var settings searchAutomation
		if db.QueryRow("SELECT value FROM settings WHERE key='search_automation'").Scan(&raw) != nil || json.Unmarshal([]byte(raw), &settings) != nil || !settings.Enabled {
			return nil
		}
		ids, e := monitoredTitles(db, "")
		if e != nil {
			return e
		}
		for _, id := range ids {
			t, _, e := a.title(id)
			if e != nil || !a.enabled(t.Kind) {
				continue
			}
			items, e := wanted(db, id)
			if e != nil || len(items) == 0 {
				continue
			}
			var last int64
			db.QueryRow("SELECT searched FROM search_history WHERE title_id=?", id).Scan(&last)
			if !now && time.Since(time.Unix(last, 0)) < searchInterval {
				continue
			}
			if e = a.searchWanted(ctx, id, items); e != nil {
				audit("automatic search failed: " + e.Error())
			}
			if ctx.Err() != nil {
				return ctx.Err()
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
		clients, e := a.conns.List()
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		for _, pair := range []struct {
			id       int64
			protocol string
		}{{s.UsenetClient, "usenet"}, {s.TorrentClient, "torrent"}} {
			if pair.id == 0 {
				continue
			}
			found := false
			for _, c := range clients {
				if c.ID == pair.id && downloads.Protocol(c.App) == pair.protocol {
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
		if e := run(r.Context(), true); e != nil {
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
			if e := run(ctx, false); e != nil {
				audit("automatic search cycle failed")
			}
			cancel()
		}
	}()
}

const searchInterval = 6 * time.Hour

// searchWanted grabs what a title needs: a season at a time when several
// episodes of it are wanted, otherwise one episode.
func (a *acquisition) searchWanted(ctx context.Context, id int64, items []wantedItem) error {
	if _, e := a.db.Exec("INSERT INTO search_history VALUES(?,?) ON CONFLICT(title_id) DO UPDATE SET searched=excluded.searched", id, time.Now().Unix()); e != nil {
		return e
	}
	seasons := map[int]map[string]bool{}
	order := []int{}
	for _, item := range items {
		if seasons[item.Season] == nil {
			seasons[item.Season] = map[string]bool{}
			order = append(order, item.Season)
		}
		seasons[item.Season][episodeKey(item.Season, item.Episode)] = true
	}
	var failures []error
	for _, season := range order {
		keys := seasons[season]
		want := wholeTitle
		if items[0].Kind == "tv" {
			want = target{Season: season}
			if len(keys) == 1 {
				for k := range keys {
					_, want.Episode = splitEpisodeKey(k)
				}
			}
		}
		if _, e := a.grab(ctx, id, want, keys); e != nil {
			failures = append(failures, e)
		}
	}
	return errors.Join(failures...)
}
func splitEpisodeKey(key string) (int, int) {
	season, number, _ := strings.Cut(key, ":")
	s, _ := strconv.Atoi(season)
	n, _ := strconv.Atoi(number)
	return s, n
}
func episodeKey(season, number int) string { return strconv.Itoa(season) + ":" + strconv.Itoa(number) }
