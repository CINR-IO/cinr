package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func snapshot(db *sql.DB) (string, error) {
	dir := "/config/backups"
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	p := filepath.Join(dir, "cinr-"+time.Now().UTC().Format("20060102T150405.000000000")+".db")
	_, e := db.Exec("VACUUM INTO ?", p)
	if e != nil {
		os.Remove(p)
		return "", e
	}
	if e = os.Chmod(p, 0600); e != nil {
		os.Remove(p)
		return "", e
	}
	entries, _ := os.ReadDir(dir)
	names := []string{}
	for _, a := range entries {
		if !a.IsDir() && strings.HasPrefix(a.Name(), "cinr-") && strings.HasSuffix(a.Name(), ".db") {
			names = append(names, a.Name())
		}
	}
	sort.Strings(names)
	for len(names) > 14 {
		os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
	return p, nil
}
func registerBackup(m *http.ServeMux, db *sql.DB, audit func(string)) {
	m.HandleFunc("POST /api/backup", func(w http.ResponseWriter, r *http.Request) {
		p, e := snapshot(db)
		if e != nil {
			http.Error(w, "Backup failed", 500)
			return
		}
		audit("database backup created")
		w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(p))
		http.ServeFile(w, r, p)
	})
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			if _, e := snapshot(db); e != nil {
				log.Print("backup failed: ", e)
			} else {
				audit("scheduled backup created")
			}
		}
	}()
}
