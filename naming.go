package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

type namingSettings struct {
	MovieFolder  string `json:"movie_folder"`
	MovieFile    string `json:"movie_file"`
	SeriesFolder string `json:"series_folder"`
	SeasonFolder string `json:"season_folder"`
	EpisodeFile  string `json:"episode_file"`
	ImportMode   string `json:"import_mode"`
}

func defaultNaming() namingSettings {
	return namingSettings{MovieFolder: "{Title} ({Year}) [tmdb-{TMDB}]", MovieFile: "{Title} ({Year}) - {Quality}", SeriesFolder: "{Title} [tmdb-{TMDB}]", SeasonFolder: "Season {Season:00}", EpisodeFile: "{Title} - S{Season:00}E{Episode:00} - {Quality}", ImportMode: "copy"}
}
func loadNaming(db *sql.DB) namingSettings {
	n := defaultNaming()
	var raw string
	if db.QueryRow("SELECT value FROM settings WHERE key='naming'").Scan(&raw) == nil {
		json.Unmarshal([]byte(raw), &n)
	}
	return n
}
func renderName(template string, t Title, season, episode int, q string) (string, error) {
	if len(template) > 300 {
		return "", errors.New("naming template too long")
	}
	s := strings.NewReplacer("{Title}", safeName(t.Name), "{EpisodeTitle}", safeName(t.EpisodeName), "{Year}", safeName(t.Year), "{TMDB}", fmt.Sprint(t.TMDB), "{Season:00}", fmt.Sprintf("%02d", season), "{Episode:00}", fmt.Sprintf("%02d", episode), "{Quality}", safeName(q)).Replace(template)
	if strings.ContainsAny(s, "{}") || strings.ContainsAny(s, "/\\") || s == "" || s == "." || s == ".." {
		return "", errors.New("invalid naming template or unknown token")
	}
	return safeName(s), nil
}
func mediaDestination(n namingSettings, t Title, season, episode int, q, ext string) (string, error) {
	folderTemplate, fileTemplate := n.MovieFolder, n.MovieFile
	if t.Kind == "tv" {
		folderTemplate, fileTemplate = n.SeriesFolder, n.EpisodeFile
	}
	folder, e := renderName(folderTemplate, t, season, episode, q)
	if e != nil {
		return "", e
	}
	file, e := renderName(fileTemplate, t, season, episode, q)
	if e != nil {
		return "", e
	}
	dir := filepath.Join(t.Path, folder)
	if t.Kind == "tv" {
		s, e := renderName(n.SeasonFolder, t, season, episode, q)
		if e != nil {
			return "", e
		}
		dir = filepath.Join(dir, s)
	}
	return filepath.Join(dir, file+ext), nil
}
func registerNaming(m *http.ServeMux, db *sql.DB, audit func(string)) {
	m.HandleFunc("GET /api/naming", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, loadNaming(db)) })
	m.HandleFunc("POST /api/naming", func(w http.ResponseWriter, r *http.Request) {
		var n namingSettings
		if !readJSON(w, r, &n) {
			return
		}
		if n.ImportMode != "copy" && n.ImportMode != "hardlink" {
			http.Error(w, "Choose copy or hardlink", 400)
			return
		}
		for _, kind := range []string{"movie", "tv"} {
			if _, e := mediaDestination(n, Title{Kind: kind, Name: "Example", Year: "2025", TMDB: 1, Path: "/data"}, 1, 1, "WEB-DL 1080p", ".mkv"); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
		}
		if _, e := db.Exec("INSERT INTO settings VALUES('naming',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", encode(n)); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("naming settings updated")
		w.WriteHeader(204)
	})
}
