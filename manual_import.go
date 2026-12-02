package main

import (
	"database/sql"
	"encoding/json"
	"github.com/CINR-IO/cinr/internal/mediafs"
	"github.com/CINR-IO/cinr/internal/quality"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type manualPreview struct {
	Title int64        `json:"title"`
	Path  string       `json:"path"`
	Files []manualFile `json:"files"`
	Token string       `json:"token"`
}
type manualFile struct {
	Path     string           `json:"path"`
	Size     int64            `json:"size"`
	Modified int64            `json:"modified"`
	Name     string           `json:"release_name"`
	Season   int              `json:"season"`
	Episode  int              `json:"episode"`
	Decision quality.Decision `json:"decision"`
}

func registerManualImport(m *http.ServeMux, db *sql.DB, root string, audit func(string)) {
	if _, e := db.Exec("CREATE TABLE IF NOT EXISTS manual_import_previews(token TEXT PRIMARY KEY,data TEXT,created INTEGER)"); e != nil {
		panic(e)
	}
	dr := os.Getenv("CINR_DOWNLOAD_ROOT")
	if dr == "" {
		dr = "/downloads"
	}
	a := &acquisition{db: db, root: root, downloadRoot: dr, audit: audit}
	m.HandleFunc("POST /api/import/preview", func(w http.ResponseWriter, r *http.Request) {
		var v manualPreview
		if !readJSON(w, r, &v) {
			return
		}
		if _, e := mediafs.Within(dr, v.Path); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		title, p, e := a.title(v.Title)
		if e != nil {
			http.Error(w, "Choose an existing title and quality profile", 400)
			return
		}
		files := inventory(v.Path)
		if len(files.Errors) > 0 {
			http.Error(w, "Download path unavailable", 400)
			return
		}
		v.Files = []manualFile{}
		for _, file := range files.Catalogue {
			identified := identify(file.Path)
			if identified.Kind != "movie" && identified.Kind != "episode" {
				continue
			}
			parsed := quality.Parse(filepath.Base(file.Path))
			d := quality.Evaluate(p, filepath.Base(file.Path), file.Size, "", 0)
			if canonical(parsed.Title) != canonical(title.Name) {
				d.Reasons = append(d.Reasons, "File title differs from selected catalogue title")
			}
			season, ep := 0, 0
			if title.Kind == "tv" {
				if len(parsed.Episodes) != 1 {
					d.Reasons = append(d.Reasons, "Select individual episode files")
				} else {
					season, ep = parsed.Season, parsed.Episodes[0]
				}
			} else if len(parsed.Episodes) > 0 {
				d.Reasons = append(d.Reasons, "Episode file is not a movie")
			}
			if info, e := os.Lstat(file.Path); e == nil && info.Mode().IsRegular() {
				d.Accepted = len(d.Reasons) == 0
				v.Files = append(v.Files, manualFile{file.Path, file.Size, info.ModTime().UnixNano(), filepath.Base(file.Path), season, ep, d})
			}
		}
		if title.Kind == "movie" && len(v.Files) > 1 {
			for i := range v.Files {
				v.Files[i].Decision.Accepted = false
				v.Files[i].Decision.Reasons = append(v.Files[i].Decision.Reasons, "Select one movie file path rather than a multi-file folder")
			}
		}
		v.Token = token()
		if _, e = db.Exec("INSERT INTO manual_import_previews VALUES(?,?,?)", v.Token, encode(v), time.Now().Unix()); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		jsonResponse(w, v)
	})
	m.HandleFunc("POST /api/import/apply", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Token string `json:"token"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		var raw string
		if db.QueryRow("SELECT data FROM manual_import_previews WHERE token=? AND created>?", input.Token, time.Now().Add(-15*time.Minute).Unix()).Scan(&raw) != nil {
			http.Error(w, "Preview expired", 409)
			return
		}
		var v manualPreview
		if json.Unmarshal([]byte(raw), &v) != nil || len(v.Files) == 0 {
			http.Error(w, "No files to import", 409)
			return
		}
		t, p, e := a.title(v.Title)
		if e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		for _, f := range v.Files {
			info, e := os.Lstat(f.Path)
			if !f.Decision.Accepted || e != nil || !info.Mode().IsRegular() || info.Size() != f.Size || info.ModTime().UnixNano() != f.Modified {
				http.Error(w, "Files changed or preview contains rejected files", 409)
				return
			}
		}
		for _, f := range v.Files {
			if e = a.publishMedia(r.Context(), t, p, f.Path, f.Season, f.Episode, f.Name, f.Size); e != nil {
				http.Error(w, e.Error(), 409)
				return
			}
		}
		db.Exec("DELETE FROM manual_import_previews WHERE token=?", input.Token)
		audit("manual import completed")
		if os.Getenv("EMBY_URL") != "" {
			if e = embyRequest(r.Context(), "POST", "/Library/Refresh", nil, nil); e != nil {
				audit("Emby refresh failed after manual import")
			}
		}
		w.WriteHeader(204)
	})
}
