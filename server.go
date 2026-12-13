package main

import (
	"database/sql"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/CINR-IO/cinr/internal/auth"
	"github.com/CINR-IO/cinr/internal/secrets"
)

const secretKeyFile = "/config/secret.key"

func token() string          { return auth.Secret() }
func digest(s string) string { return auth.Digest(s) }

func main() {
	configLock, lockErr := lockConfigAt("/config")
	if lockErr != nil {
		log.Fatal(lockErr)
	}
	defer configLock.Close()
	if restoreRequested() {
		return
	}
	root := os.Getenv("CINR_MEDIA_ROOT")
	if root == "" {
		root = "/data"
	}
	root, e := filepath.Abs(root)
	if e != nil {
		log.Fatal(e)
	}
	db, e := openDatabase("/config/cinr.db")
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	box, e := secrets.Load(os.Getenv("CINR_SECRET_KEY"), secretKeyFile)
	if e != nil {
		log.Fatal(e)
	}
	handler, e := newServer(db, serverConfig{
		root:         root,
		password:     os.Getenv("CINR_PASSWORD"),
		publicURL:    os.Getenv("CINR_PUBLIC_URL"),
		secureCookie: os.Getenv("CINR_SECURE_COOKIE") == "true",
		detectHTTPS:  os.Getenv("CINR_SECURE_COOKIE") == "",
		box:          box,
	})
	if e != nil {
		log.Fatal(e)
	}
	log.Fatal((&http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}

func openDatabase(path string) (*sql.DB, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY,value TEXT NOT NULL)",
		"CREATE TABLE IF NOT EXISTS jobs (id INTEGER PRIMARY KEY,state TEXT NOT NULL,report TEXT NOT NULL DEFAULT '',created INTEGER NOT NULL)",
		"CREATE TABLE IF NOT EXISTS audit (id INTEGER PRIMARY KEY, action TEXT NOT NULL, created INTEGER NOT NULL)",
		"UPDATE jobs SET state='interrupted' WHERE state='running'",
	} {
		if _, e = db.Exec(q); e != nil {
			db.Close()
			return nil, e
		}
	}
	return db, nil
}
