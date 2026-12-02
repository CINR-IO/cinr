package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"io/fs"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func token() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func main() {
	configLock, lockErr := lockConfigAt("/config")
	if lockErr != nil {
		log.Fatal(lockErr)
	}
	defer configLock.Close()
	if restoreRequested() {
		return
	}
	password := os.Getenv("CINR_PASSWORD")
	root := os.Getenv("CINR_MEDIA_ROOT")
	if root == "" {
		root = "/data"
	}
	root, e := filepath.Abs(root)
	if e != nil {
		log.Fatal(e)
	}
	db, e := sql.Open("sqlite", "/config/cinr.db")
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000", "CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY,value TEXT NOT NULL)", "CREATE TABLE IF NOT EXISTS sessions (token TEXT PRIMARY KEY, expires INTEGER NOT NULL)", "CREATE TABLE IF NOT EXISTS jobs (id INTEGER PRIMARY KEY,state TEXT NOT NULL,report TEXT NOT NULL DEFAULT '',created INTEGER NOT NULL)", "UPDATE jobs SET state='interrupted' WHERE state='running'", "DELETE FROM sessions WHERE expires < unixepoch()"} {
		if _, e = db.Exec(q); e != nil {
			log.Fatal(e)
		}
	}
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS users (name TEXT PRIMARY KEY, hash BLOB NOT NULL)"); e != nil {
		log.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS audit (id INTEGER PRIMARY KEY, action TEXT NOT NULL, created INTEGER NOT NULL)"); e != nil {
		log.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS accounts (name TEXT PRIMARY KEY, hash BLOB NOT NULL, role TEXT NOT NULL CHECK(role IN ('admin','viewer')))"); e != nil {
		log.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS account_sessions (token TEXT PRIMARY KEY, name TEXT NOT NULL, expires INTEGER NOT NULL)"); e != nil {
		log.Fatal(e)
	}
	var hash []byte
	e = db.QueryRow("SELECT hash FROM users WHERE name='admin'").Scan(&hash)
	if e == sql.ErrNoRows {
		if len(password) < 16 || len(password) > 72 || password == "replace-with-a-long-random-password" {
			log.Fatal("Set unique CINR_PASSWORD (16–72 bytes)")
		}
		hash, e = bcrypt.GenerateFromPassword([]byte(password), 12)
		if e != nil {
			log.Fatal(e)
		}
		if _, e = db.Exec("INSERT INTO users VALUES('admin',?)", hash); e != nil {
			log.Fatal(e)
		}
	} else if e != nil {
		log.Fatal(e)
	}
	if _, e = db.Exec("INSERT OR IGNORE INTO accounts VALUES('admin',?,'admin')", hash); e != nil {
		log.Fatal(e)
	}
	audit := func(action string) {
		if _, e := db.Exec("INSERT INTO audit(action,created) VALUES(?,?)", action, time.Now().Unix()); e != nil {
			log.Print(e)
		}
	}
	var mu sync.Mutex
	running := false
	var report Report
	var raw string
	if db.QueryRow("SELECT report FROM jobs WHERE state='complete' ORDER BY id DESC LIMIT 1").Scan(&raw) == nil {
		json.Unmarshal([]byte(raw), &report)
	}
	var lastLogin time.Time
	var loginMu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if e := db.PingContext(r.Context()); e != nil {
			http.Error(w, "Database unavailable", 503)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><meta name="viewport" content="width=device-width"><title>CINR login</title><h1>cinr.</h1><form method="post"><label>Username <input name="username" value="admin" required></label><label>Password <input type="password" name="password" required></label><button>Sign in</button></form>`))
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		loginMu.Lock()
		if time.Since(lastLogin) < time.Second {
			loginMu.Unlock()
			http.Error(w, "Retry shortly", 429)
			return
		}
		lastLogin = time.Now()
		loginMu.Unlock()
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil || !checkAccount(db, r.Form.Get("username"), r.Form.Get("password")) {
			http.Error(w, "Invalid login", 401)
			return
		}
		t := token()
		if _, e := db.Exec("INSERT INTO account_sessions VALUES (?,?,?)", digest(t), r.Form.Get("username"), time.Now().Add(24*time.Hour).Unix()); e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "cinr_session", Value: t, Path: "/", HttpOnly: true, Secure: os.Getenv("CINR_SECURE_COOKIE") == "true", SameSite: http.SameSiteStrictMode, MaxAge: 86400})
		audit("login")
		http.Redirect(w, r, "/", 303)
	})
	secure := http.NewServeMux()
	sub, _ := fs.Sub(assets, "web")
	secure.Handle("/", http.FileServer(http.FS(sub)))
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
	secure.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("cinr_session")
		db.Exec("DELETE FROM account_sessions WHERE token=?", digest(c.Value))
		http.SetCookie(w, &http.Cookie{Name: "cinr_session", Path: "/", MaxAge: -1, HttpOnly: true})
		audit("logout")
		w.WriteHeader(204)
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
	registerAccounts(secure, db, audit)
	registerMetadata(secure)
	registerProviders(secure)
	registerMigration(secure, db, root, audit)
	registerMedia(secure, db, root)
	registerAcquisition(secure, db, root, audit)
	registerCatalogue(secure, db, root, audit)
	registerSearchAutomation(secure, db, root, audit)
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
	mux.Handle("/", authenticated(db, secure))

	log.Fatal((&http.Server{Addr: ":8080", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https://image.tmdb.org; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
