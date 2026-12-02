package main

import (
	"database/sql"
	"net/http"
	"strings"
)

func tagsSchema(db *sql.DB) error {
	_, e := db.Exec("CREATE TABLE IF NOT EXISTS media_tags(title_id INTEGER NOT NULL,label TEXT NOT NULL,PRIMARY KEY(title_id,label))")
	return e
}
func registerTags(m *http.ServeMux, db *sql.DB, audit func(string)) {
	if e := tagsSchema(db); e != nil {
		panic(e)
	}
	m.HandleFunc("GET /api/media/{id}/tags", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT label FROM media_tags WHERE title_id=? ORDER BY label", r.PathValue("id"))
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var label string
			if rows.Scan(&label) == nil {
				out = append(out, label)
			}
		}
		jsonResponse(w, out)
	})
	m.HandleFunc("POST /api/media/{id}/tags", func(w http.ResponseWriter, r *http.Request) {
		var labels []string
		if !readJSON(w, r, &labels) {
			return
		}
		if len(labels) > 100 {
			http.Error(w, "Too many tags", 400)
			return
		}
		for _, label := range labels {
			if strings.TrimSpace(label) == "" || len(label) > 100 {
				http.Error(w, "Invalid tag", 400)
				return
			}
		}
		tx, e := db.Begin()
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		defer tx.Rollback()
		var n int
		tx.QueryRow("SELECT count(*) FROM titles WHERE id=?", r.PathValue("id")).Scan(&n)
		if n != 1 {
			http.NotFound(w, r)
			return
		}
		if _, e = tx.Exec("DELETE FROM media_tags WHERE title_id=?", r.PathValue("id")); e == nil {
			for _, label := range labels {
				if _, e = tx.Exec("INSERT OR IGNORE INTO media_tags VALUES(?,?)", r.PathValue("id"), label); e != nil {
					break
				}
			}
		}
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		if e = tx.Commit(); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("title tags updated")
		w.WriteHeader(204)
	})
}
