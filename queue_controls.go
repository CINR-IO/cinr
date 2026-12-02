package main

import (
	"database/sql"
	"net/http"
	"time"
)

func registerQueueControls(m *http.ServeMux, db *sql.DB, audit func(string)) {
	m.HandleFunc("POST /api/downloads/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		tx, e := db.Begin()
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		defer tx.Rollback()
		var key, state string
		if tx.QueryRow("SELECT release_key,state FROM download_queue WHERE id=?", r.PathValue("id")).Scan(&key, &state) != nil {
			http.NotFound(w, r)
			return
		}
		if state == "imported" {
			http.Error(w, "Completed import remains in history", 409)
			return
		}
		if _, e = tx.Exec("UPDATE download_queue SET state='failed',error='Tracking stopped by administrator' WHERE id=?", r.PathValue("id")); e == nil {
			_, e = tx.Exec("INSERT OR IGNORE INTO release_blocklist VALUES(?,?,?)", key, "Tracking stopped by administrator", time.Now().Unix())
		}
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		if e = tx.Commit(); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("download tracking stopped; external job retained")
		w.WriteHeader(204)
	})
}
