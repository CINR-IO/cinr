package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func discoverSonarrEpisodes(ctx context.Context, client *http.Client, base *url.URL, key string, data map[string]json.RawMessage) error {
	var series []struct{ ID int }
	if e := json.Unmarshal(data["series"], &series); e != nil {
		return e
	}
	episodes, files := []json.RawMessage{}, []json.RawMessage{}
	for _, s := range series {
		for _, resource := range []string{"episode", "episodefile"} {
			target := *base
			target.Path = strings.TrimRight(base.Path, "/") + "/api/v3/" + resource
			target.RawQuery = url.Values{"seriesId": {strconv.Itoa(s.ID)}}.Encode()
			req, e := http.NewRequestWithContext(ctx, "GET", target.String(), nil)
			if e != nil {
				return e
			}
			req.Header.Set("X-Api-Key", key)
			res, e := client.Do(req)
			if e != nil {
				return errors.New("source episode discovery failed")
			}
			raw, e := io.ReadAll(io.LimitReader(res.Body, 32<<20+1))
			res.Body.Close()
			var records []json.RawMessage
			if e != nil || len(raw) > 32<<20 || res.StatusCode != 200 || json.Unmarshal(raw, &records) != nil {
				return errors.New("source episode endpoint failed")
			}
			if resource == "episode" {
				episodes = append(episodes, records...)
			} else {
				files = append(files, records...)
			}
		}
	}
	data["episode"] = json.RawMessage(encode(episodes))
	data["episodefile"] = json.RawMessage(encode(files))
	return nil
}
func mappedMediaPath(mappings map[string]string, source string) (string, bool) {
	best := ""
	mapped := ""
	for old, root := range mappings {
		rel, e := filepath.Rel(old, source)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && len(old) > len(best) {
			best = old
			mapped = filepath.Join(root, rel)
		}
	}
	if mapped == "" {
		return "", false
	}
	resolved, e := filepath.EvalSymlinks(mapped)
	if e != nil || resolved != filepath.Clean(mapped) {
		return "", false
	}
	info, e := os.Stat(mapped)
	return mapped, e == nil && info.Mode().IsRegular() && info.Size() > 0
}
func importSourceEpisodes(tx *sql.Tx, s migrationSnapshot, t migrationTitle, id int64) error {
	if s.Source != "sonarr" {
		return importSourceMovieFile(tx, s, t, id)
	}
	var episodes []struct {
		SeriesID  int
		Season    int `json:"seasonNumber"`
		Number    int `json:"episodeNumber"`
		Title     string
		Overview  string
		AirDate   string
		Monitored bool
		FileID    int `json:"episodeFileId"`
	}
	if len(s.Data["episode"]) > 0 {
		if e := json.Unmarshal(s.Data["episode"], &episodes); e != nil {
			return e
		}
	}
	var files []struct {
		ID      int
		Path    string
		Size    int64
		Quality struct{ Quality struct{ Name string } }
	}
	if len(s.Data["episodefile"]) > 0 {
		if e := json.Unmarshal(s.Data["episodefile"], &files); e != nil {
			return e
		}
	}
	for _, ep := range episodes {
		if ep.SeriesID != t.ID {
			continue
		}
		if _, e := tx.Exec("INSERT INTO episodes VALUES(?,?,?,?,?,?,?) ON CONFLICT(title_id,season,number) DO NOTHING", id, ep.Season, ep.Number, ep.Title, ep.Overview, ep.AirDate, ep.Monitored); e != nil {
			return e
		}
		for _, file := range files {
			if file.ID != ep.FileID || ep.FileID == 0 {
				continue
			}
			if path, exists := mappedMediaPath(s.Mappings, file.Path); exists {
				info, e := os.Stat(path)
				if e != nil {
					return e
				}
				if _, e = tx.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(?,?,?,?,?,?) ON CONFLICT DO NOTHING", id, ep.Season, ep.Number, path, arrQuality(file.Quality.Quality.Name), info.Size()); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
func importSourceMovieFile(tx *sql.Tx, s migrationSnapshot, t migrationTitle, id int64) error {
	var movies []struct {
		ID   int
		Path string
		File struct {
			Path         string
			RelativePath string
			Quality      struct{ Quality struct{ Name string } }
		} `json:"movieFile"`
	}
	if e := json.Unmarshal(s.Data["movie"], &movies); e != nil {
		return e
	}
	for _, movie := range movies {
		if movie.ID != t.ID {
			continue
		}
		source := movie.File.Path
		if source == "" && movie.File.RelativePath != "" {
			source = filepath.Join(movie.Path, movie.File.RelativePath)
		}
		if source == "" {
			continue
		}
		if path, exists := mappedMediaPath(s.Mappings, source); exists {
			info, e := os.Stat(path)
			if e != nil {
				return e
			}
			if _, e = tx.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(?,0,0,?,?,?) ON CONFLICT DO NOTHING", id, path, arrQuality(movie.File.Quality.Quality.Name), info.Size()); e != nil {
				return e
			}
		}
	}
	return nil
}
