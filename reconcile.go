package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
)

func missingFiles(old, current Report) []File {
	out := []File{}
	if len(old.Errors) > 0 || len(current.Errors) > 0 {
		return out
	}
	seen := map[string]bool{}
	for _, f := range current.Catalogue {
		seen[f.Path] = true
	}
	for _, f := range old.Catalogue {
		if !seen[f.Path] {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func registerReconciliation(m *http.ServeMux, db *sql.DB) {
	m.HandleFunc("GET /api/reconcile", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT report FROM jobs WHERE state='complete' ORDER BY id DESC LIMIT 2")
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer rows.Close()
		reports := []Report{}
		for rows.Next() {
			var raw string
			var a Report
			if rows.Scan(&raw) != nil || json.Unmarshal([]byte(raw), &a) != nil {
				http.Error(w, "Invalid report", 500)
				return
			}
			reports = append(reports, a)
		}
		out := []File{}
		valid := len(reports) == 2 && len(reports[0].Errors) == 0 && len(reports[1].Errors) == 0
		if valid {
			out = missingFiles(reports[1], reports[0])
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"comparable": valid, "missing_candidates": out, "warning": "Review only: changed library configuration or unavailable mounts may explain missing paths."})
	})
}
