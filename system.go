package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/CINR-IO/cinr/internal/connections"
	"github.com/CINR-IO/cinr/internal/modules"
	"github.com/CINR-IO/cinr/internal/secrets"
)

// registerLibrary adds CINR's own series and film manager.
func registerLibrary(secure *http.ServeMux, db *sql.DB, root string, switches *modules.Registry, conns *connections.Store, box *secrets.Box, audit func(string)) {
	var mu sync.Mutex
	running := false
	var report Report
	var raw string
	if db.QueryRow("SELECT report FROM jobs WHERE state='complete' ORDER BY id DESC LIMIT 1").Scan(&raw) == nil {
		json.Unmarshal([]byte(raw), &report)
	}
	send := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	secure.HandleFunc("GET /api/report", func(w http.ResponseWriter, r *http.Request) { mu.Lock(); defer mu.Unlock(); send(w, report) })
	secure.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var v string
		db.QueryRow("SELECT value FROM settings WHERE key='library'").Scan(&v)
		send(w, map[string]string{"library": v, "root": root})
	})
	secure.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var v struct{ Library string }
		if json.NewDecoder(r.Body).Decode(&v) != nil || strings.TrimSpace(v.Library) == "" || len(v.Library) > 100 {
			http.Error(w, "Invalid library name", 400)
			return
		}
		if _, e := db.Exec("INSERT INTO settings VALUES ('library',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", v.Library); e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		audit("library settings updated")
		send(w, v)
	})
	secure.HandleFunc("GET /api/libraries", func(w http.ResponseWriter, r *http.Request) { send(w, loadLibraries(db, root)) })
	secure.HandleFunc("POST /api/libraries", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		var ls []Library
		if json.NewDecoder(r.Body).Decode(&ls) != nil {
			http.Error(w, "Invalid JSON", 400)
			return
		}
		if e := validateLibraries(root, ls); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if _, e := db.Exec("INSERT INTO settings VALUES ('libraries',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", encode(ls)); e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		audit("libraries updated")
		send(w, ls)
	})
	secure.HandleFunc("GET /api/catalogue", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		out := []Media{}
		for _, f := range report.Catalogue {
			m := identify(f.Path)
			if m.Kind != "file" {
				out = append(out, m)
			}
		}
		send(w, out)
	})
	registerMetadata(secure)
	registerTMDBKey(secure, db, box, audit)
	registerFolders(secure, root, audit)
	registerProviders(secure)
	registerMigration(secure, db, root, conns, audit)
	enabled := func(kind string) bool { return builtin(switches, kind) && switches.Enabled(modules.Downloads) }
	var acquisitions *acquisition
	registerMedia(secure, db, root, func(ctx context.Context, id int64, monitor string, search bool) {
		acquisitions.afterAdd(ctx, id, monitor, search)
	})
	acquisitions = registerAcquisition(secure, db, root, box, conns, enabled, audit)
	acquisitions.builtin = func(kind string) bool { return builtin(switches, kind) }
	registerManage(secure, acquisitions)
	registerCatalogue(secure, db, root, audit)
	registerSearchAutomation(secure, acquisitions)
	registerNaming(secure, db, audit)
	registerQualityDefinitions(secure, db, audit)
	registerManualImport(secure, db, root, audit)
	registerTags(secure, db, audit)
	registerQueueControls(secure, db, audit)
	registerCollections(secure, db, audit)
	registerReconciliation(secure, db)
	registerBackup(secure, db, audit)
	startScan := func() bool {
		mu.Lock()
		if running {
			mu.Unlock()
			return false
		}
		j, e := db.Exec("INSERT INTO jobs(state,created) VALUES('running',?)", time.Now().Unix())
		if e != nil {
			mu.Unlock()
			log.Print(e)
			return false
		}
		id, _ := j.LastInsertId()
		running = true
		report.Running = true
		mu.Unlock()
		go func() {
			result := scanLibraries(loadLibraries(db, root))
			_, e := db.Exec("UPDATE jobs SET state='complete',report=? WHERE id=?", encode(result), id)
			mu.Lock()
			defer mu.Unlock()
			running = false
			if e != nil {
				result.Errors = append(result.Errors, "Persistence failed")
				log.Print(e)
			}
			report = result
		}()
		audit("scan started")
		return true
	}
	secure.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		if !startScan() {
			http.Error(w, "Scan unavailable", 409)
			return
		}
		w.WriteHeader(202)
	})
	var interrupted int
	if db.QueryRow("SELECT count(*) FROM jobs WHERE state='interrupted'").Scan(&interrupted) == nil && interrupted > 0 {
		if startScan() {
			db.Exec("UPDATE jobs SET state='restarted' WHERE state='interrupted'")
		}
	}
	secure.HandleFunc("GET /api/audit", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT action,created FROM audit ORDER BY id DESC LIMIT 200")
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var a string
			var t int64
			if rows.Scan(&a, &t) == nil {
				out = append(out, map[string]any{"action": a, "created": t})
			}
		}
		send(w, out)
	})
}
