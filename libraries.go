package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Library struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Kind string `json:"kind"`
}
type Media struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Episode string `json:"episode,omitempty"`
	Year    string `json:"year,omitempty"`
}

var episodePattern = regexp.MustCompile("(?i)S[0-9]{1,3}E[0-9]{1,4}")
var yearPattern = regexp.MustCompile("(19[0-9]{2}|20[0-9]{2})")

func identify(p string) Media {
	m := Media{Path: p, Kind: "file"}
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".mkv", ".mp4", ".avi", ".m4v", ".mov":
		m.Kind = "movie"
	case ".mp3", ".flac", ".m4a":
		m.Kind = "music"
	default:
		return m
	}
	n := strings.TrimSuffix(filepath.Base(p), ext)
	if e := episodePattern.FindStringIndex(n); e != nil {
		m.Kind = "episode"
		m.Episode = strings.ToUpper(n[e[0]:e[1]])
		n = n[:e[0]]
		if y := yearPattern.FindStringIndex(n); y != nil {
			m.Year = n[y[0]:y[1]]
			n = n[:y[0]]
		}
	} else if m.Kind == "movie" {
		if y := yearPattern.FindStringIndex(n); y != nil {
			m.Year = n[y[0]:y[1]]
			n = n[:y[0]]
		}
	}
	m.Title = strings.Trim(strings.NewReplacer(".", " ", "_", " ").Replace(n), " -()[]")
	return m
}
func validateLibraries(root string, ls []Library) error {
	if len(ls) == 0 || len(ls) > 32 {
		return errors.New("Choose 1–32 libraries")
	}
	base, e := filepath.EvalSymlinks(root)
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, l := range ls {
		if strings.TrimSpace(l.Name) == "" || len(l.Name) > 100 || !filepath.IsAbs(l.Path) {
			return errors.New("Invalid library")
		}
		switch l.Kind {
		case "movies", "television", "music", "mixed":
		default:
			return errors.New("Invalid library type")
		}
		p, e := filepath.EvalSymlinks(l.Path)
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(base, p)
		if e != nil || rel == ".." || strings.HasPrefix(rel, "../") || filepath.Clean(l.Path) != p {
			return errors.New("Library must be inside mounted root without symlinks")
		}
		i, e := os.Stat(p)
		if e != nil || !i.IsDir() {
			return errors.New("Library must be an accessible directory")
		}
		for prev := range seen {
			if p == prev || strings.HasPrefix(p, prev+"/") || strings.HasPrefix(prev, p+"/") {
				return errors.New("Overlapping libraries")
			}
		}
		seen[p] = true
	}
	return nil
}
func loadLibraries(db *sql.DB, root string) []Library {
	var raw string
	var ls []Library
	if db.QueryRow("SELECT value FROM settings WHERE key='libraries'").Scan(&raw) == nil && json.Unmarshal([]byte(raw), &ls) == nil && len(ls) > 0 {
		return ls
	}
	return []Library{{"Test media", root, "mixed"}}
}
func scanLibraries(ls []Library) Report {
	r := Report{Duplicates: [][]File{}, Empty: []string{}, Errors: []string{}, Catalogue: []File{}}
	for _, l := range ls {
		a := scan(l.Path)
		r.Files += a.Files
		r.Bytes += a.Bytes
		r.Duplicates = append(r.Duplicates, a.Duplicates...)
		r.Empty = append(r.Empty, a.Empty...)
		r.Errors = append(r.Errors, a.Errors...)
		r.Catalogue = append(r.Catalogue, a.Catalogue...)
		r.Finished = a.Finished
	}
	return r
}
