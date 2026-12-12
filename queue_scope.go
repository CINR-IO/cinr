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
	} else if r.Pack {
		scope = packScope(title, r.Season)
	}
	return scope
}
func packScope(title int64, season int) string {
	return strconv.FormatInt(title, 10) + ":" + strconv.Itoa(season) + ":pack"
}

// activeDownloads counts unfinished downloads covering the same media as a
// release. A season pack and its episodes cover each other.
func activeDownloads(db *sql.DB, title int64, name string) int {
	r := quality.Parse(name)
	where, args := "scope_key=?", []any{downloadScope(title, name)}
	switch {
	case r.Pack:
		where, args = "scope_key LIKE ?", []any{strconv.FormatInt(title, 10) + ":" + strconv.Itoa(r.Season) + ":%"}
	case len(r.Episodes) == 1:
		where, args = "scope_key IN (?,?)", []any{downloadScope(title, name), packScope(title, r.Season)}
	}
	var n int
	db.QueryRow("SELECT count(*) FROM download_queue WHERE "+where+" AND state NOT IN ('failed','imported')", args...).Scan(&n)
	return n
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
