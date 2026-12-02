package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Collection struct {
	ID       int64              `json:"id"`
	Name     string             `json:"name"`
	Region   string             `json:"region"`
	Provider int                `json:"provider"`
	Members  []CollectionMember `json:"members"`
	Updated  int64              `json:"updated"`
	EmbyID   string             `json:"emby_id"`
}
type CollectionMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	TMDB string `json:"tmdb"`
}
type embyItem struct {
	ID          string            `json:"Id"`
	Name        string            `json:"Name"`
	Type        string            `json:"Type"`
	ProviderIDs map[string]string `json:"ProviderIds"`
}
type embyPage struct {
	Items            []embyItem
	TotalRecordCount int
}

var collectionClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func collectionRequest(ctx context.Context, method, base, path, key string, q url.Values, out any) error {
	u, e := url.Parse(base)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("Invalid service URL")
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawQuery = q.Encode()
	r, e := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if e != nil {
		return e
	}
	if key != "" {
		r.Header.Set("X-Emby-Token", key)
	}
	res, e := collectionClient.Do(r)
	if e != nil {
		return errors.New("Service connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Service returned HTTP %d", res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
	}
	return nil
}
func embyRequest(ctx context.Context, method, path string, q url.Values, out any) error {
	base, key := os.Getenv("EMBY_URL"), os.Getenv("EMBY_API_KEY")
	if base == "" || key == "" {
		return errors.New("Configure EMBY_URL and EMBY_API_KEY")
	}
	return collectionRequest(ctx, method, base, path, key, q, out)
}
func embyLibrary(ctx context.Context) ([]embyItem, error) {
	out := []embyItem{}
	for start := 0; start < 100000; {
		var p embyPage
		e := embyRequest(ctx, "GET", "/Items", url.Values{"Recursive": {"true"}, "IncludeItemTypes": {"Movie,Series"}, "Fields": {"ProviderIds"}, "StartIndex": {strconv.Itoa(start)}, "Limit": {"200"}}, &p)
		if e != nil {
			return nil, e
		}
		out = append(out, p.Items...)
		start += len(p.Items)
		if start >= p.TotalRecordCount {
			return out, nil
		}
		if len(p.Items) == 0 {
			return nil, errors.New("Incomplete Emby library response")
		}
	}
	return nil, errors.New("Library exceeds scan limit")
}
func providerMembership(ctx context.Context, kind, id, region string, provider int) (bool, error) {
	n, e := strconv.Atoi(id)
	if e != nil || n < 1 {
		return false, nil
	}
	key := os.Getenv("TMDB_API_KEY")
	if key == "" {
		return false, errors.New("Configure TMDB_API_KEY")
	}
	var data struct {
		Results map[string]struct {
			Flatrate []struct {
				ID int `json:"provider_id"`
			}
		}
	}
	e = collectionRequest(ctx, "GET", "https://api.themoviedb.org/3", "/"+kind+"/"+strconv.Itoa(n)+"/watch/providers", "", url.Values{"api_key": {key}}, &data)
	if e != nil {
		return false, e
	}
	for _, p := range data.Results[region].Flatrate {
		if p.ID == provider {
			return true, nil
		}
	}
	return false, nil
}
func loadCollections(db *sql.DB) ([]Collection, error) {
	rows, e := db.Query("SELECT id,name,region,provider,members,updated,emby_id FROM collections ORDER BY name")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		var raw string
		if e = rows.Scan(&c.ID, &c.Name, &c.Region, &c.Provider, &raw, &c.Updated, &c.EmbyID); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(raw), &c.Members); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func refreshCollection(ctx context.Context, db *sql.DB, c Collection, items []embyItem) error {
	members := []CollectionMember{}
	seen := map[string]bool{}
	for _, i := range items {
		kind := "movie"
		if i.Type == "Series" {
			kind = "tv"
		} else if i.Type != "Movie" {
			continue
		}
		id := i.ProviderIDs["Tmdb"]
		if id == "" {
			id = i.ProviderIDs["TMDB"]
		}
		if id == "" || seen[i.ID] {
			continue
		}
		ok, e := providerMembership(ctx, kind, id, c.Region, c.Provider)
		if e != nil {
			return e
		}
		if ok {
			members = append(members, CollectionMember{i.ID, i.Name, kind, id})
			seen[i.ID] = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	_, e := db.Exec("UPDATE collections SET members=?,updated=? WHERE id=?", encode(members), time.Now().Unix(), c.ID)
	return e
}
func registerCollections(m *http.ServeMux, db *sql.DB, audit func(string)) {
	if _, e := db.Exec("CREATE TABLE IF NOT EXISTS collections(id INTEGER PRIMARY KEY,name TEXT NOT NULL UNIQUE,region TEXT NOT NULL,provider INTEGER NOT NULL,members TEXT NOT NULL DEFAULT '[]',updated INTEGER NOT NULL DEFAULT 0,emby_id TEXT NOT NULL DEFAULT '')"); e != nil {
		log.Fatal(e)
	}
	var mu sync.Mutex
	send := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	m.HandleFunc("GET /api/collections", func(w http.ResponseWriter, r *http.Request) {
		a, e := loadCollections(db)
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		send(w, a)
	})
	m.HandleFunc("POST /api/collections", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var c Collection
		if json.NewDecoder(r.Body).Decode(&c) != nil || strings.TrimSpace(c.Name) == "" || len(c.Name) > 80 || !regionPattern.MatchString(c.Region) || c.Provider < 1 {
			http.Error(w, "Invalid collection", 400)
			return
		}
		if _, e := db.Exec("INSERT INTO collections(name,region,provider) VALUES(?,?,?)", c.Name, c.Region, c.Provider); e != nil {
			http.Error(w, "Unable to create collection", 409)
			return
		}
		audit("collection created: " + c.Name)
		w.WriteHeader(201)
	})
	m.HandleFunc("GET /api/collections/connection", func(w http.ResponseWriter, r *http.Request) {
		var info map[string]any
		if e := embyRequest(r.Context(), "GET", "/System/Info", nil, &info); e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		send(w, map[string]any{"name": info["ServerName"], "version": info["Version"]})
	})
	refresh := func() error {
		if !mu.TryLock() {
			return errors.New("Collection operation already running")
		}
		defer mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		cs, e := loadCollections(db)
		if e != nil {
			return e
		}
		if len(cs) == 0 {
			return nil
		}
		items, e := catalogueCollectionItems(db)
		if e != nil {
			return e
		}
		for _, c := range cs {
			if e = refreshCollection(ctx, db, c, items); e != nil {
				return e
			}
			audit("collection refreshed: " + c.Name)
		}
		return nil
	}
	m.HandleFunc("POST /api/collections/refresh", func(w http.ResponseWriter, r *http.Request) {
		go func() {
			if e := refresh(); e != nil {
				log.Print(e)
				audit("collection refresh failed: " + e.Error())
			}
		}()
		w.WriteHeader(202)
	})
	registerCollectionPublishing(m, db, &mu, audit)

	go func() {
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for range t.C {
			if e := refresh(); e != nil {
				log.Print(e)
			}
		}
	}()
}
