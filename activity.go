package main

import (
	"database/sql"
	"net/http"

	"github.com/CINR-IO/cinr/internal/web"
)

// registerActivity lists what changed, newest first. Only administrators may
// read it, which the auth layer enforces.
func registerActivity(m *http.ServeMux, db *sql.DB) {
	m.HandleFunc("GET /api/audit", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		rows, e := db.Query("SELECT action,created FROM audit ORDER BY id DESC LIMIT 200")
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		type entry struct {
			Action  string `json:"action"`
			Created int64  `json:"created"`
		}
		out := []entry{}
		for rows.Next() {
			var v entry
			if e := rows.Scan(&v.Action, &v.Created); e != nil {
				return nil, e
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}))
}
