package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

func catalogueCollectionItems(db *sql.DB) ([]embyItem, error) {
	rows, e := db.Query("SELECT id,name,kind,tmdb FROM titles ORDER BY id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []embyItem{}
	for rows.Next() {
		var id int64
		var name, kind string
		var tmdb int
		if e = rows.Scan(&id, &name, &kind, &tmdb); e != nil {
			return nil, e
		}
		typ := "Movie"
		if kind == "tv" {
			typ = "Series"
		}
		out = append(out, embyItem{ID: strconv.FormatInt(id, 10), Name: name, Type: typ, ProviderIDs: map[string]string{"Tmdb": strconv.Itoa(tmdb)}})
	}
	return out, rows.Err()
}

type collectionPlan struct {
	Collection Collection         `json:"collection"`
	Add        []embyItem         `json:"add"`
	Remove     []embyItem         `json:"remove"`
	Unmatched  []CollectionMember `json:"unmatched"`
	Desired    []string           `json:"desired"`
	Current    []string           `json:"current"`
	Token      string             `json:"token"`
}

func planCollection(ctx context.Context, db *sql.DB, id int64) (collectionPlan, error) {
	p := collectionPlan{Add: []embyItem{}, Remove: []embyItem{}, Unmatched: []CollectionMember{}, Desired: []string{}, Current: []string{}}
	cs, e := loadCollections(db)
	if e != nil {
		return p, e
	}
	for _, c := range cs {
		if c.ID == id {
			p.Collection = c
		}
	}
	if p.Collection.ID == 0 || p.Collection.Updated == 0 || time.Since(time.Unix(p.Collection.Updated, 0)) > 48*time.Hour {
		return p, errors.New("refresh collection membership first")
	}
	items, e := embyLibrary(ctx)
	if e != nil {
		return p, e
	}
	byKey := map[string]embyItem{}
	for _, i := range items {
		tmdbID := i.ProviderIDs["Tmdb"]
		if tmdbID == "" {
			tmdbID = i.ProviderIDs["TMDB"]
		}
		byKey[i.Type+":"+tmdbID] = i
	}
	current := map[string]embyItem{}
	if p.Collection.EmbyID != "" {
		var owned embyItem
		if e = embyRequest(ctx, "GET", "/Items/"+url.PathEscape(p.Collection.EmbyID), nil, &owned); e != nil {
			return p, e
		}
		if owned.Name != "CINR · "+p.Collection.Name || owned.Type != "BoxSet" {
			return p, errors.New("Emby collection ownership validation failed")
		}
		for start := 0; start < 100000; {
			var page embyPage
			if e = embyRequest(ctx, "GET", "/Items", url.Values{"ParentId": {p.Collection.EmbyID}, "StartIndex": {strconv.Itoa(start)}, "Limit": {"200"}, "Fields": {"ProviderIds"}}, &page); e != nil {
				return p, e
			}
			for _, i := range page.Items {
				current[i.ID] = i
				p.Current = append(p.Current, i.ID)
			}
			start += len(page.Items)
			if start >= page.TotalRecordCount {
				break
			}
			if len(page.Items) == 0 {
				return p, errors.New("incomplete collection membership response")
			}
		}
	}
	desired := map[string]bool{}
	for _, m := range p.Collection.Members {
		typ := "Movie"
		if m.Kind == "tv" {
			typ = "Series"
		}
		i, ok := byKey[typ+":"+m.TMDB]
		if !ok {
			p.Unmatched = append(p.Unmatched, m)
			continue
		}
		if desired[i.ID] {
			continue
		}
		desired[i.ID] = true
		p.Desired = append(p.Desired, i.ID)
		if _, ok = current[i.ID]; !ok {
			p.Add = append(p.Add, i)
		}
	}
	for id, i := range current {
		if !desired[id] {
			p.Remove = append(p.Remove, i)
		}
	}
	return p, nil
}
func registerCollectionPublishing(m *http.ServeMux, db *sql.DB, mu *sync.Mutex, audit func(string)) {
	if _, e := db.Exec("CREATE TABLE IF NOT EXISTS collection_previews(token TEXT PRIMARY KEY,collection_id INTEGER,data TEXT,created INTEGER)"); e != nil {
		panic(e)
	}
	m.HandleFunc("POST /api/collections/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		if !mu.TryLock() {
			http.Error(w, "Collection operation running", 409)
			return
		}
		defer mu.Unlock()
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		plan, e := planCollection(r.Context(), db, id)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		plan.Token = token()
		if _, e = db.Exec("INSERT INTO collection_previews VALUES(?,?,?,?)", plan.Token, id, encode(plan), time.Now().Unix()); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		jsonResponse(w, plan)
	})
	m.HandleFunc("POST /api/collections/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
		if !mu.TryLock() {
			http.Error(w, "Collection operation running", 409)
			return
		}
		defer mu.Unlock()
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		var v struct {
			Token string `json:"token"`
		}
		if !readJSON(w, r, &v) {
			return
		}
		var raw string
		if db.QueryRow("SELECT data FROM collection_previews WHERE token=? AND collection_id=? AND created>?", v.Token, id, time.Now().Add(-15*time.Minute).Unix()).Scan(&raw) != nil {
			http.Error(w, "Preview expired; preview again", 409)
			return
		}
		var previous collectionPlan
		if json.Unmarshal([]byte(raw), &previous) != nil {
			http.Error(w, "Invalid preview", 500)
			return
		}
		p, e := planCollection(r.Context(), db, id)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		if encode(p.Collection) != encode(previous.Collection) || !sameIDs(p.Desired, previous.Desired) || !sameIDs(p.Current, previous.Current) {
			http.Error(w, "Collection changed; preview again", 409)
			return
		}
		db.Exec("DELETE FROM collection_previews WHERE token=?", v.Token)
		if p.Collection.EmbyID == "" {
			if len(p.Desired) == 0 {
				http.Error(w, "No matching Emby titles", 409)
				return
			}
			var result struct {
				ID string `json:"Id"`
			}
			e = embyRequest(r.Context(), "POST", "/Collections", url.Values{"Name": {"CINR · " + p.Collection.Name}, "Ids": {p.Desired[0]}}, &result)
			if e != nil || result.ID == "" {
				http.Error(w, "Creation outcome uncertain; inspect Emby before retrying", 502)
				return
			}
			p.Collection.EmbyID = result.ID
			if _, e = db.Exec("UPDATE collections SET emby_id=? WHERE id=?", result.ID, id); e != nil {
				http.Error(w, "Created collection but could not persist ownership; inspect Emby", 500)
				return
			}
		}
		for _, op := range []struct {
			Method string
			Items  []embyItem
		}{{"POST", p.Add}, {"DELETE", p.Remove}} {
			for start := 0; start < len(op.Items); start += 100 {
				end := start + 100
				if end > len(op.Items) {
					end = len(op.Items)
				}
				ids := []string{}
				for _, i := range op.Items[start:end] {
					ids = append(ids, i.ID)
				}
				if e = embyRequest(r.Context(), op.Method, "/Collections/"+url.PathEscape(p.Collection.EmbyID)+"/Items", url.Values{"Ids": {strings.Join(ids, ",")}}, nil); e != nil {
					http.Error(w, "Publishing incomplete; preview again", 502)
					return
				}
			}
		}
		audit("CINR-owned collection published: " + p.Collection.Name)
		jsonResponse(w, map[string]int{"added": len(p.Add), "removed": len(p.Remove)})
	})
}
func sameIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, id := range a {
		seen[id]++
	}
	for _, id := range b {
		seen[id]--
		if seen[id] < 0 {
			return false
		}
	}
	return true
}
