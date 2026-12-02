package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	dl "github.com/CINR-IO/cinr/internal/download"
	"github.com/CINR-IO/cinr/internal/indexer"
	"github.com/CINR-IO/cinr/internal/mediafs"
	"github.com/CINR-IO/cinr/internal/quality"
)

type acquisition struct {
	db           *sql.DB
	root         string
	downloadRoot string
	audit        func(string)
	mu           sync.Mutex
}
type candidate struct {
	ID       string           `json:"id"`
	Release  indexer.Release  `json:"release"`
	Decision quality.Decision `json:"decision"`
}
type queueEntry struct {
	ID       int64   `json:"id"`
	TitleID  int64   `json:"title_id"`
	Client   int64   `json:"client"`
	Name     string  `json:"name"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
	Error    string  `json:"error"`
	Created  int64   `json:"created"`
}

func acquisitionSchema(db *sql.DB) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS indexers(id INTEGER PRIMARY KEY,data TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS download_clients(id INTEGER PRIMARY KEY,data TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS release_candidates(id TEXT PRIMARY KEY,title_id INTEGER NOT NULL,data TEXT NOT NULL,created INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS download_queue(id INTEGER PRIMARY KEY,title_id INTEGER NOT NULL,client INTEGER NOT NULL,release_key TEXT UNIQUE NOT NULL,data TEXT NOT NULL,remote_id TEXT NOT NULL DEFAULT '',dispatch_name TEXT NOT NULL,state TEXT NOT NULL,progress REAL NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',created INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS media_files(id INTEGER PRIMARY KEY,title_id INTEGER NOT NULL,season INTEGER NOT NULL DEFAULT 0,episode INTEGER NOT NULL DEFAULT 0,path TEXT NOT NULL UNIQUE,quality TEXT NOT NULL,score INTEGER NOT NULL DEFAULT 0,size INTEGER NOT NULL,UNIQUE(title_id,season,episode))`,
		`CREATE TABLE IF NOT EXISTS release_blocklist(release_key TEXT PRIMARY KEY,reason TEXT NOT NULL,created INTEGER NOT NULL)`,
	} {
		if _, e := db.Exec(q); e != nil {
			return e
		}
	}
	if e := queueScopeSchema(db); e != nil {
		return e
	}
	return importJournalSchema(db)
}
func configs[T any](db *sql.DB, table string) ([]T, error) {
	rows, e := db.Query("SELECT id,data FROM " + table + " ORDER BY id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var id int64
		var raw string
		if e = rows.Scan(&id, &raw); e != nil {
			return nil, e
		}
		var obj map[string]any
		if e = json.Unmarshal([]byte(raw), &obj); e != nil {
			return nil, e
		}
		obj["id"] = id
		var c T
		if e = json.Unmarshal([]byte(encode(obj)), &c); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func saveConfig(db *sql.DB, table string, id int64, v any) error {
	if id == 0 {
		_, e := db.Exec("INSERT INTO "+table+"(data) VALUES(?)", encode(v))
		return e
	}
	res, e := db.Exec("UPDATE "+table+" SET data=? WHERE id=?", encode(v), id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return errors.New("configuration not found")
	}
	return nil
}
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	if e := d.Decode(v); e != nil {
		http.Error(w, "Invalid JSON", 400)
		return false
	}
	return true
}
func jsonResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func (a *acquisition) title(id int64) (Title, quality.Profile, error) {
	var t Title
	var raw string
	var p quality.Profile
	e := a.db.QueryRow("SELECT id,kind,tmdb,name,overview,poster,year,path,profile,monitored FROM titles WHERE id=?", id).Scan(&t.ID, &t.Kind, &t.TMDB, &t.Name, &t.Overview, &t.Poster, &t.Year, &t.Path, &t.Profile, &t.Monitored)
	if e != nil {
		return t, p, e
	}
	e = a.db.QueryRow("SELECT data FROM quality_profiles WHERE id=? AND kind=?", t.Profile, t.Kind).Scan(&raw)
	if e == nil {
		e = json.Unmarshal([]byte(raw), &p)
	}
	return t, p, e
}
func releaseKey(r indexer.Release) string { return digest(fmt.Sprintf("%d:%s", r.Indexer, r.GUID)) }
func canonical(s string) string {
	return strings.ToLower(regexp.MustCompile(`[^\pL\pN]+`).ReplaceAllString(s, ""))
}
func (a *acquisition) decision(t Title, p quality.Profile, r indexer.Release) quality.Decision {
	parsed := quality.Parse(r.Title)
	var current string
	var score int
	unknownExisting := false
	if t.Kind == "movie" {
		if a.db.QueryRow("SELECT quality,score FROM media_files WHERE title_id=? AND season=0 AND episode=0", t.ID).Scan(&current, &score) == nil && current == "" {
			unknownExisting = true
		}
	} else {
		for _, ep := range parsed.Episodes {
			var q string
			var s int
			if a.db.QueryRow("SELECT quality,score FROM media_files WHERE title_id=? AND season=? AND episode=?", t.ID, parsed.Season, ep).Scan(&q, &s) == nil {
				if q == "" {
					unknownExisting = true
				}
				if current == "" || p.Rank(q) > p.Rank(current) {
					current = q
					score = s
				}
			}
		}
	}
	d := quality.Evaluate(p, r.Title, r.Size, current, score)
	if unknownExisting {
		d.Reasons = append(d.Reasons, "Existing media quality is unknown; review before upgrading")
	}
	if reason := a.sizeDecision(t, parsed, r.Size); reason != "" {
		d.Reasons = append(d.Reasons, reason)
	}
	if canonical(parsed.Title) != canonical(t.Name) {
		d.Reasons = append(d.Reasons, "Release title does not match catalogue title")
	}
	if t.Kind == "tv" && len(parsed.Episodes) != 1 {
		d.Reasons = append(d.Reasons, "Season packs and multi-episode releases require explicit file mapping")
	}
	if t.Kind == "tv" && parsed.Year != "" && t.Year != "" && parsed.Year != t.Year {
		d.Reasons = append(d.Reasons, "Series year does not match")
	}
	if t.Kind == "movie" && (len(parsed.Episodes) > 0 || (t.Year != "" && parsed.Year != t.Year)) {
		d.Reasons = append(d.Reasons, "Movie year/type does not match")
	}
	var n int
	a.db.QueryRow("SELECT count(*) FROM release_blocklist WHERE release_key=?", releaseKey(r)).Scan(&n)
	if n > 0 {
		d.Reasons = append(d.Reasons, "Release is blocklisted")
	}
	a.db.QueryRow("SELECT count(*) FROM download_queue WHERE scope_key=? AND state NOT IN ('failed','imported')", downloadScope(t.ID, r.Title)).Scan(&n)
	if n > 0 {
		d.Reasons = append(d.Reasons, "Media already has an active download")
	}
	d.Accepted = len(d.Reasons) == 0
	return d
}
func (a *acquisition) search(ctx context.Context, id int64) ([]candidate, error) {
	t, p, e := a.title(id)
	if e != nil {
		return nil, e
	}
	cs, e := configs[indexer.Config](a.db, "indexers")
	if e != nil {
		return nil, e
	}
	out := []candidate{}
	for _, c := range cs {
		if !c.Enabled {
			continue
		}
		rs, e := indexer.Search(ctx, c, t.Name)
		if e != nil {
			return nil, fmt.Errorf("indexer %s search failed: %w", c.Name, e)
		}
		for _, r := range rs {
			key := token()
			d := a.decision(t, p, r)
			if _, e = a.db.Exec("INSERT INTO release_candidates VALUES(?,?,?,?)", key, t.ID, encode(r), time.Now().Unix()); e != nil {
				return nil, e
			}
			out = append(out, candidate{key, r, d})
		}
	}
	a.db.Exec("DELETE FROM release_candidates WHERE created<?", time.Now().Add(-time.Hour).Unix())
	return out, nil
}
func (a *acquisition) submit(ctx context.Context, key string, clientID int64) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var id int64
	var raw string
	if e := a.db.QueryRow("SELECT title_id,data FROM release_candidates WHERE id=? AND created>?", key, time.Now().Add(-time.Hour).Unix()).Scan(&id, &raw); e != nil {
		return 0, errors.New("release search expired")
	}
	var release indexer.Release
	if e := json.Unmarshal([]byte(raw), &release); e != nil {
		return 0, e
	}
	t, p, e := a.title(id)
	if e != nil {
		return 0, e
	}
	d := a.decision(t, p, release)
	if !d.Accepted {
		return 0, errors.New(strings.Join(d.Reasons, "; "))
	}
	cs, e := configs[dl.Config](a.db, "download_clients")
	if e != nil {
		return 0, e
	}
	var selected dl.Config
	for _, c := range cs {
		if c.ID == clientID {
			selected = c
		}
	}
	if selected.ID == 0 || (release.Protocol == "usenet" && selected.Kind != "sabnzbd") || (release.Protocol == "torrent" && selected.Kind != "qbittorrent") {
		return 0, errors.New("select a compatible download client")
	}
	c, e := dl.New(selected)
	if e != nil {
		return 0, e
	}
	dispatch := "CINR-" + token()
	res, e := a.db.Exec("INSERT INTO download_queue(title_id,client,release_key,data,dispatch_name,state,created,scope_key) VALUES(?,?,?,?,?,'dispatching',?,?)", id, clientID, releaseKey(release), encode(release), dispatch, time.Now().Unix(), downloadScope(id, release.Title))
	if e != nil {
		return 0, errors.New("release already submitted")
	}
	qid, _ := res.LastInsertId()
	remote, e := c.Submit(ctx, release.URL, dispatch)
	if e != nil {
		a.db.Exec("UPDATE download_queue SET state='uncertain',error='Submission outcome uncertain; inspect client before retrying' WHERE id=?", qid)
		return qid, e
	}
	if _, e = a.db.Exec("UPDATE download_queue SET state='downloading',remote_id=? WHERE id=?", remote, qid); e != nil {
		return qid, e
	}
	a.audit("release submitted: " + release.Title)
	return qid, nil
}
func (a *acquisition) queue() ([]queueEntry, error) {
	rows, e := a.db.Query("SELECT id,title_id,client,json_extract(data,'$.title'),state,progress,error,created FROM download_queue ORDER BY id DESC LIMIT 500")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []queueEntry{}
	for rows.Next() {
		var q queueEntry
		if e = rows.Scan(&q.ID, &q.TitleID, &q.Client, &q.Name, &q.State, &q.Progress, &q.Error, &q.Created); e != nil {
			return nil, e
		}
		out = append(out, q)
	}
	return out, rows.Err()
}
func mapDownload(c dl.Config, p string, root string) (string, error) {
	if c.RemotePath != "" {
		rel, e := filepath.Rel(c.RemotePath, p)
		if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errors.New("download path outside remote mapping")
		}
		p = filepath.Join(c.LocalPath, rel)
	}
	return mediafs.Within(root, p)
}
func safeName(s string) string {
	s = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`).ReplaceAllString(s, "_")
	s = strings.Trim(s, " .")
	if len(s) > 150 {
		s = s[:150]
	}
	if s == "" {
		s = "Untitled"
	}
	return s
}
func (a *acquisition) importPath(ctx context.Context, titleID int64, path string, p quality.Profile, release indexer.Release) error {
	t, _, e := a.title(titleID)
	if e != nil {
		return e
	}
	var paths []string
	e = filepath.WalkDir(path, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("download contains symlinks")
		}
		if d.IsDir() {
			return nil
		}
		if d.Type().IsRegular() {
			switch strings.ToLower(filepath.Ext(path)) {
			case ".mkv", ".mp4", ".avi", ".m4v", ".mov":
				paths = append(paths, path)
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	if len(paths) == 0 {
		return errors.New("no supported media files found")
	}
	if t.Kind == "movie" && len(paths) != 1 {
		return errors.New("multiple movie files require manual selection")
	}
	for _, src := range paths {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		parsed := quality.Parse(filepath.Base(src))
		season, ep := 0, 0
		if t.Kind == "tv" {
			if len(parsed.Episodes) != 1 {
				return errors.New("multi-episode files require manual selection")
			}
			if canonical(parsed.Title) != canonical(t.Name) {
				return errors.New("download file title does not match catalogue")
			}
			expected := quality.Parse(release.Title)
			matches := false
			for _, n := range expected.Episodes {
				if parsed.Season == expected.Season && parsed.Episodes[0] == n {
					matches = true
				}
			}
			if !matches {
				return errors.New("download episode does not match selected release")
			}
			season = parsed.Season
			ep = parsed.Episodes[0]
		}
		if e = a.publishMedia(ctx, t, p, src, season, ep, release.Title, release.Size); e != nil {
			return e
		}
	}
	return nil
}
func (a *acquisition) poll(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, e := configs[dl.Config](a.db, "download_clients")
	if e != nil {
		return e
	}
	qs, e := a.queue()
	if e != nil {
		return e
	}
	var failures []error
	for _, cfg := range cs {
		c, e := dl.New(cfg)
		if e != nil {
			failures = append(failures, e)
			continue
		}
		items, e := c.Items(ctx)
		if e != nil {
			failures = append(failures, e)
			continue
		}
		for _, q := range qs {
			if q.Client != cfg.ID || q.State == "imported" || q.State == "failed" {
				continue
			}
			var remote, dispatch, raw, key string
			if e = a.db.QueryRow("SELECT remote_id,dispatch_name,data,release_key FROM download_queue WHERE id=?", q.ID).Scan(&remote, &dispatch, &raw, &key); e != nil {
				return e
			}
			for _, item := range items {
				if item.Category != cfg.Category || !((remote != "" && remote == item.ID) || (remote == "" && dispatch == item.Name)) {
					continue
				}
				if item.State == "failed" {
					tx, e := a.db.Begin()
					if e != nil {
						return e
					}
					_, e = tx.Exec("UPDATE download_queue SET state='failed',error=? WHERE id=?", item.Error, q.ID)
					if e == nil {
						_, e = tx.Exec("INSERT OR IGNORE INTO release_blocklist VALUES(?,?,?)", key, item.Error, time.Now().Unix())
					}
					if e != nil {
						tx.Rollback()
						return e
					}
					if e = tx.Commit(); e != nil {
						return e
					}
					a.audit("download failed and release blocklisted")
					continue
				}
				if item.State != "completed" {
					a.db.Exec("UPDATE download_queue SET remote_id=?,progress=?,state='downloading' WHERE id=?", item.ID, item.Progress, q.ID)
					continue
				}
				a.db.Exec("UPDATE download_queue SET state='importing',progress=1,remote_id=? WHERE id=?", item.ID, q.ID)
				path, e := mapDownload(cfg, item.Path, a.downloadRoot)
				if e == nil {
					_, p, te := a.title(q.TitleID)
					e = te
					if e == nil {
						var r indexer.Release
						e = json.Unmarshal([]byte(raw), &r)
						if e == nil {
							e = a.importPath(ctx, q.TitleID, path, p, r)
						}
					}
				}
				if e != nil {
					a.db.Exec("UPDATE download_queue SET state='import_failed',error=? WHERE id=?", e.Error(), q.ID)
					continue
				}
				a.db.Exec("UPDATE download_queue SET state='imported',error='' WHERE id=?", q.ID)
				if os.Getenv("EMBY_URL") != "" {
					if e = embyRequest(ctx, "POST", "/Library/Refresh", nil, nil); e != nil {
						a.audit("Emby refresh failed after import")
					}
				}
			}
		}
	}
	return errors.Join(failures...)
}
func registerAcquisition(m *http.ServeMux, db *sql.DB, root string, audit func(string)) {
	if e := acquisitionSchema(db); e != nil {
		panic(e)
	}
	dr := os.Getenv("CINR_DOWNLOAD_ROOT")
	if dr == "" {
		dr = "/downloads"
	}
	a := &acquisition{db: db, root: root, downloadRoot: dr, audit: audit}
	m.HandleFunc("GET /api/indexers", func(w http.ResponseWriter, r *http.Request) {
		cs, e := configs[indexer.Config](db, "indexers")
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		for i := range cs {
			cs[i].APIKey = ""
		}
		jsonResponse(w, cs)
	})
	m.HandleFunc("POST /api/indexers", func(w http.ResponseWriter, r *http.Request) {
		var c indexer.Config
		if !readJSON(w, r, &c) {
			return
		}
		if strings.TrimSpace(c.Name) == "" || len(c.Name) > 100 {
			http.Error(w, "Name required", 400)
			return
		}
		if c.APIKey == "" && c.ID > 0 {
			cs, _ := configs[indexer.Config](db, "indexers")
			for _, old := range cs {
				if old.ID == c.ID {
					c.APIKey = old.APIKey
				}
			}
		}
		if _, e := indexer.Endpoint(c, make(map[string][]string)); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if e := saveConfig(db, "indexers", c.ID, c); e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		audit("indexer configuration updated")
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/indexers/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		cs, _ := configs[indexer.Config](db, "indexers")
		for _, c := range cs {
			if strconv.FormatInt(c.ID, 10) == r.PathValue("id") {
				if e := indexer.Test(r.Context(), c); e != nil {
					http.Error(w, e.Error(), 502)
					return
				}
				w.WriteHeader(204)
				return
			}
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("GET /api/download-clients", func(w http.ResponseWriter, r *http.Request) {
		cs, e := configs[dl.Config](db, "download_clients")
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		for i := range cs {
			cs[i].APIKey = ""
			cs[i].Password = ""
			cs[i].Username = ""
		}
		jsonResponse(w, cs)
	})
	m.HandleFunc("POST /api/download-clients", func(w http.ResponseWriter, r *http.Request) {
		var c dl.Config
		if !readJSON(w, r, &c) {
			return
		}
		if strings.TrimSpace(c.Name) == "" || c.Category == "" {
			http.Error(w, "Name and dedicated category required", 400)
			return
		}
		if c.ID > 0 {
			cs, _ := configs[dl.Config](db, "download_clients")
			for _, old := range cs {
				if old.ID == c.ID {
					if c.APIKey == "" {
						c.APIKey = old.APIKey
					}
					if c.Username == "" {
						c.Username = old.Username
					}
					if c.Password == "" {
						c.Password = old.Password
					}
				}
			}
		}
		if _, e := dl.New(c); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if c.RemotePath != "" {
			if !filepath.IsAbs(c.RemotePath) || !filepath.IsAbs(c.LocalPath) {
				http.Error(w, "Absolute mapping paths required", 400)
				return
			}
			if _, e := mediafs.Within(dr, c.LocalPath); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
		}
		if e := saveConfig(db, "download_clients", c.ID, c); e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		audit("download client configuration updated")
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/download-clients/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		cs, _ := configs[dl.Config](db, "download_clients")
		for _, c := range cs {
			if strconv.FormatInt(c.ID, 10) == r.PathValue("id") {
				client, e := dl.New(c)
				if e == nil {
					e = client.Test(r.Context())
				}
				if e != nil {
					http.Error(w, e.Error(), 502)
					return
				}
				w.WriteHeader(204)
				return
			}
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("POST /api/media/{id}/search", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		cs, e := a.search(r.Context(), id)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		jsonResponse(w, cs)
	})
	m.HandleFunc("POST /api/downloads", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Candidate string `json:"candidate"`
			Client    int64  `json:"client"`
		}
		if !readJSON(w, r, &v) {
			return
		}
		id, e := a.submit(r.Context(), v.Candidate, v.Client)
		if e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		jsonResponse(w, map[string]int64{"id": id})
	})
	m.HandleFunc("GET /api/downloads", func(w http.ResponseWriter, r *http.Request) {
		qs, e := a.queue()
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		jsonResponse(w, qs)
	})
	m.HandleFunc("POST /api/downloads/poll", func(w http.ResponseWriter, r *http.Request) {
		if e := a.poll(r.Context()); e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /api/blocklist", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT release_key,reason,created FROM release_blocklist ORDER BY created DESC")
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var key, reason string
			var created int64
			if rows.Scan(&key, &reason, &created) == nil {
				out = append(out, map[string]any{"key": key, "reason": reason, "created": created})
			}
		}
		jsonResponse(w, out)
	})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			if e := a.poll(ctx); e != nil {
				audit("download polling failed: " + e.Error())
			}
			cancel()
		}
	}()
}
