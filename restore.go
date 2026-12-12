package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func restoreRequested() bool {
	if len(os.Args) < 2 || os.Args[1] != "restore" {
		return false
	}
	if len(os.Args) != 3 {
		log.Fatal("Usage: cinr restore cinr-TIMESTAMP.db (service must be stopped)")
	}
	name := os.Args[2]
	if filepath.Base(name) != name || !strings.HasPrefix(name, "cinr-") || !strings.HasSuffix(name, ".db") {
		log.Fatal("Invalid backup filename")
	}
	source := filepath.Join("/config/backups", name)
	info, e := os.Lstat(source)
	if e != nil || !info.Mode().IsRegular() {
		log.Fatal("Backup missing or not a regular file")
	}
	db, e := sql.Open("sqlite", "file:"+source+"?mode=ro")
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	var check string
	if e = db.QueryRow("PRAGMA integrity_check").Scan(&check); e != nil || check != "ok" {
		log.Fatal("Backup integrity check failed")
	}
	for _, table := range []string{"accounts", "settings", "jobs", "account_sessions"} {
		var n int
		if e = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n); e != nil || n != 1 {
			log.Fatal("Invalid CINR backup schema")
		}
	}
	tmp := "/config/restore-pending.db"
	if _, e = os.Stat(tmp); !os.IsNotExist(e) {
		log.Fatal("Pending restore exists; inspect manually")
	}
	if _, e = db.Exec("VACUUM INTO ?", tmp); e != nil {
		log.Fatal(e)
	}
	restored, e := sql.Open("sqlite", tmp)
	if e != nil {
		log.Fatal(e)
	}
	if e = signOutRestored(restored); e != nil {
		log.Fatal(e)
	}
	restored.Close()
	if e = os.Chmod(tmp, 0600); e != nil {
		log.Fatal(e)
	}
	original := "/config/cinr.db"
	if _, e = os.Stat(original); e == nil {
		old, e := sql.Open("sqlite", original)
		if e != nil {
			log.Fatal(e)
		}
		p, e := snapshot(old)
		old.Close()
		if e != nil {
			log.Fatal(e)
		}
		fmt.Println("Pre-restore snapshot:", p)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if e = os.Remove(original + suffix); e != nil && !os.IsNotExist(e) {
			log.Fatal(e)
		}
	}
	if e = os.Rename(tmp, original); e != nil {
		log.Fatal(e)
	}
	fmt.Println("Restore complete. Restart CINR.")
	return true
}

// signOutRestored ends every session, app token and TV pairing in a restored
// copy, because some may have been revoked after the backup was made. Older
// backups do not have every table.
func signOutRestored(db *sql.DB) error {
	for table, query := range map[string]string{
		"account_sessions": "DELETE FROM account_sessions",
		"api_tokens":       "DELETE FROM api_tokens",
		"devices":          "DELETE FROM devices",
	} {
		var n int
		if e := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n); e != nil {
			return e
		}
		if n == 0 {
			continue
		}
		if _, e := db.Exec(query); e != nil {
			return e
		}
	}
	return nil
}
