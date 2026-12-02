package main

import (
	"database/sql"
	"encoding/json"
	"github.com/CINR-IO/cinr/internal/indexer"
	"github.com/CINR-IO/cinr/internal/quality"
	"strconv"
)

func downloadScope(title int64, name string) string {
	r := quality.Parse(name)
	scope := strconv.FormatInt(title, 10)
	if len(r.Episodes) == 1 {
		scope += ":" + episodeKey(r.Season, r.Episodes[0])
	}
	return scope
}
func queueScopeSchema(db *sql.DB) error {
	rows, e := db.Query("PRAGMA table_info(download_queue)")
	if e != nil {
		return e
	}
	hasScope := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var def any
		if e = rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); e != nil {
			rows.Close()
			return e
		}
		if name == "scope_key" {
			hasScope = true
		}
	}
	rows.Close()
	if !hasScope {
		if _, e = db.Exec("ALTER TABLE download_queue ADD COLUMN scope_key TEXT NOT NULL DEFAULT ''"); e != nil {
			return e
		}
	}
	if _, e = db.Exec("DROP INDEX IF EXISTS one_active_download_per_title"); e != nil {
		return e
	}
	rows, e = db.Query("SELECT id,title_id,data FROM download_queue WHERE scope_key=''")
	if e != nil {
		return e
	}
	type old struct {
		id, title int64
		raw       string
	}
	var entries []old
	for rows.Next() {
		var v old
		if e = rows.Scan(&v.id, &v.title, &v.raw); e != nil {
			rows.Close()
			return e
		}
		entries = append(entries, v)
	}
	rows.Close()
	for _, v := range entries {
		var r indexer.Release
		if e = json.Unmarshal([]byte(v.raw), &r); e != nil {
			return e
		}
		if _, e = db.Exec("UPDATE download_queue SET scope_key=? WHERE id=?", downloadScope(v.title, r.Title), v.id); e != nil {
			return e
		}
	}
	_, e = db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS one_active_download_per_scope ON download_queue(scope_key) WHERE state NOT IN ('failed','imported')")
	return e
}
