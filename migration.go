package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/CINR-IO/cinr/internal/connections"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type migrationSnapshot struct {
	PreviewToken string                     `json:"-"`
	Source       string                     `json:"source"`
	Data         map[string]json.RawMessage `json:"data"`
	Mappings     map[string]string          `json:"mappings"`
	Issues       []string                   `json:"issues"`
	Titles       []migrationTitle           `json:"titles"`
	Profiles     []migrationProfile         `json:"profiles"`
	Libraries    []Library                  `json:"libraries"`
	Warnings     []string                   `json:"warnings"`
	Naming       *namingSettings            `json:"naming,omitempty"`
	Definitions  []qualityDefinition        `json:"definitions"`
}
type migrationTitle struct {
	ID        int    `json:"source_id"`
	TMDB      int    `json:"tmdb"`
	Name      string `json:"name"`
	Year      int    `json:"year"`
	Path      string `json:"path"`
	Profile   int    `json:"profile"`
	Monitored bool   `json:"monitored"`
	Tags      []int  `json:"tags"`
	Conflict  bool   `json:"conflict"`
	Seasons   []struct {
		Number    int  `json:"seasonNumber"`
		Monitored bool `json:"monitored"`
	} `json:"seasons"`
}
type migrationProfile struct {
	ID      int            `json:"source_id"`
	Name    string         `json:"name"`
	Profile QualityProfile `json:"profile"`
	Review  []string       `json:"review"`
}

// discoverArr reads Sonarr or Radarr. The environment names it, or else the
// connection saved under Connected apps.
func discoverArr(ctx context.Context, source string, conns ...*connections.Store) (map[string]json.RawMessage, error) {
	if source != "sonarr" && source != "radarr" {
		return nil, errors.New("unknown source")
	}
	prefix := strings.ToUpper(source)
	base, key := os.Getenv(prefix+"_URL"), os.Getenv(prefix+"_API_KEY")
	if key == "" && len(conns) > 0 {
		saved, e := conns[0].List()
		if e != nil {
			return nil, e
		}
		for _, c := range saved {
			if c.App == source {
				base, key = c.URL, c.APIKey
				break
			}
		}
	}
	u, e := url.Parse(base)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || key == "" {
		return nil, errors.New("connect it first under Settings, Connected apps")
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	media := "series"
	if source == "radarr" {
		media = "movie"
	}
	out := map[string]json.RawMessage{}
	for _, p := range []string{media, "rootfolder", "qualityprofile", "qualitydefinition", "customformat", "tag", "namingconfig"} {
		target := *u
		target.Path = strings.TrimRight(u.Path, "/") + "/api/v3/" + p
		req, e := http.NewRequestWithContext(ctx, "GET", target.String(), nil)
		if e != nil {
			return nil, e
		}
		req.Header.Set("X-Api-Key", key)
		res, e := client.Do(req)
		if e != nil {
			return nil, errors.New("source unavailable")
		}
		raw, e := io.ReadAll(io.LimitReader(res.Body, 32<<20+1))
		res.Body.Close()
		if e != nil || len(raw) > 32<<20 || res.StatusCode != 200 || !json.Valid(raw) {
			return nil, fmt.Errorf("source endpoint failed: %s", p)
		}
		out[p] = raw
	}
	if source == "sonarr" {
		if e = discoverSonarrEpisodes(ctx, &client, u, key, out); e != nil {
			return nil, e
		}
	}
	return out, nil
}
func normalizeMigration(db *sql.DB, source string, data map[string]json.RawMessage, mappings map[string]string, root string) (migrationSnapshot, error) {
	s := migrationSnapshot{Source: source, Data: data, Mappings: mappings, Issues: []string{}, Titles: []migrationTitle{}, Profiles: []migrationProfile{}, Libraries: []Library{}, Warnings: []string{}, Definitions: []qualityDefinition{}}
	kind, media, libraryKind := "tv", "series", "television"
	if source == "radarr" {
		kind, media, libraryKind = "movie", "movie", "movies"
	}
	var roots []struct{ Path string }
	if e := json.Unmarshal(data["rootfolder"], &roots); e != nil {
		return s, e
	}
	for _, r := range roots {
		p := mappings[r.Path]
		if p == "" {
			s.Issues = append(s.Issues, "Map root folder: "+r.Path)
			continue
		}
		s.Libraries = append(s.Libraries, Library{Name: source + " " + filepath.Base(p), Path: p, Kind: libraryKind})
	}
	if len(s.Libraries) > 0 {
		combined := append([]Library{}, s.Libraries...)
		var existingRaw string
		var existing []Library
		if db.QueryRow("SELECT value FROM settings WHERE key='libraries'").Scan(&existingRaw) == nil && json.Unmarshal([]byte(existingRaw), &existing) == nil {
			for _, old := range existing {
				duplicate := false
				for _, l := range combined {
					if l.Path == old.Path {
						duplicate = true
					}
				}
				if !duplicate {
					combined = append(combined, old)
				}
			}
		}
		if e := validateLibraries(root, combined); e != nil {
			s.Issues = append(s.Issues, e.Error())
		}
	}
	var profiles []struct {
		ID             int
		Name           string
		UpgradeAllowed bool
		Cutoff         int
		MinFormatScore int
		FormatItems    []struct {
			Format int
			Name   string
			Score  int
		}
		Items []struct {
			ID      int
			Name    string
			Allowed bool
			Quality struct {
				ID   int
				Name string
			}
			Items []struct {
				Allowed bool
				Quality struct {
					ID   int
					Name string
				}
			}
		}
	}
	if e := json.Unmarshal(data["qualityprofile"], &profiles); e != nil {
		return s, e
	}
	for _, p := range profiles {
		n := migrationProfile{ID: p.ID, Name: p.Name, Review: []string{}, Profile: QualityProfile{Kind: kind, Name: p.Name, Upgrade: p.UpgradeAllowed, MinMB: 0, MaxMB: 0, MinimumScore: p.MinFormatScore, Qualities: []string{}, Groups: [][]string{}}}
		for _, item := range p.Items {
			group := []string{}
			if item.Quality.ID > 0 && item.Allowed {
				group = append(group, arrQuality(item.Quality.Name))
				if p.Cutoff == item.Quality.ID {
					n.Profile.Cutoff = arrQuality(item.Quality.Name)
				}
			}
			for _, child := range item.Items {
				if child.Allowed && item.Allowed {
					group = append(group, arrQuality(child.Quality.Name))
					if p.Cutoff == child.Quality.ID {
						n.Profile.Cutoff = arrQuality(child.Quality.Name)
					}
				}
			}
			if len(group) > 0 {
				n.Profile.Groups = append(n.Profile.Groups, group)
				n.Profile.Qualities = append(n.Profile.Qualities, group...)
				if p.Cutoff == item.ID {
					n.Profile.Cutoff = group[0]
				}
			}
		}
		if len(n.Profile.Qualities) == 0 {
			n.Review = append(n.Review, "No supported allowed qualities")
		}
		if p.UpgradeAllowed && n.Profile.Cutoff == "" {
			n.Review = append(n.Review, "Upgrade cutoff needs review")
		}
		for _, f := range p.FormatItems {
			if f.Score == 0 {
				continue
			}
			native, err := translateArrFormat(data["customformat"], f.Format, f.Score)
			if err != nil {
				n.Review = append(n.Review, err.Error())
			} else {
				n.Profile.Formats = append(n.Profile.Formats, native)
			}
		}
		n.Profile.ReviewRequired = len(n.Review) > 0
		s.Profiles = append(s.Profiles, n)
	}
	var titles []struct {
		ID               int
		TmdbID           int
		Title            string
		Year             int
		Path             string
		RootFolderPath   string
		QualityProfileID int
		Monitored        bool
		Tags             []int
		Seasons          []struct {
			Number    int  `json:"seasonNumber"`
			Monitored bool `json:"monitored"`
		}
	}
	if e := json.Unmarshal(data[media], &titles); e != nil {
		return s, e
	}
	for _, t := range titles {
		n := migrationTitle{ID: t.ID, TMDB: t.TmdbID, Name: t.Title, Year: t.Year, Profile: t.QualityProfileID, Monitored: t.Monitored, Tags: t.Tags, Seasons: t.Seasons}
		if n.TMDB < 1 {
			s.Issues = append(s.Issues, "Missing TMDB identifier: "+t.Title)
		}
		matched := ""
		for old, newRoot := range mappings {
			rel, e := filepath.Rel(old, t.Path)
			if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && len(old) > len(matched) {
				matched = old
				n.Path = newRoot
			}
		}
		if n.Path == "" {
			s.Issues = append(s.Issues, "No root mapping for: "+t.Title)
		}
		var count int
		db.QueryRow("SELECT count(*) FROM titles WHERE kind=? AND tmdb=?", kind, n.TMDB).Scan(&count)
		n.Conflict = count > 0
		s.Titles = append(s.Titles, n)
	}
	var defs []struct {
		Quality struct{ Name string }
		MinSize float64
		MaxSize float64
	}
	if e := json.Unmarshal(data["qualitydefinition"], &defs); e != nil {
		return s, e
	}
	for _, d := range defs {
		s.Definitions = append(s.Definitions, qualityDefinition{Name: arrQuality(d.Quality.Name), MinMBPerMinute: d.MinSize, MaxMBPerMinute: d.MaxSize})
	}
	naming, warning := translateArrNaming(db, source, data["namingconfig"])
	if warning != "" {
		s.Warnings = append(s.Warnings, warning)
	} else {
		s.Naming = &naming
	}
	return s, nil
}
func importMigration(db *sql.DB, s migrationSnapshot) error {
	if len(s.Issues) > 0 {
		return errors.New("resolve all blocking preview issues")
	}
	kind := "tv"
	if s.Source == "radarr" {
		kind = "movie"
	}
	if e := tagsSchema(db); e != nil {
		return e
	}
	if e := catalogueSchema(db); e != nil {
		return e
	}
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if s.PreviewToken != "" {
		res, e := tx.Exec("UPDATE migration_previews SET applied=1 WHERE token=? AND applied=0", s.PreviewToken)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return errors.New("migration preview already applied")
		}
	}
	profileIDs := map[int]int64{}
	for _, p := range s.Profiles {
		name := s.Source + " · " + p.Name + " · " + strconv.Itoa(p.ID)
		p.Profile.Name = name
		var id int64
		e = tx.QueryRow("SELECT id FROM quality_profiles WHERE kind=? AND name=?", kind, name).Scan(&id)
		if e == sql.ErrNoRows {
			res, err := tx.Exec("INSERT INTO quality_profiles(kind,name,data) VALUES(?,?,?)", kind, name, encode(p.Profile))
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
		} else if e != nil {
			return e
		}
		profileIDs[p.ID] = id
	}
	var raw string
	var libraries []Library
	if tx.QueryRow("SELECT value FROM settings WHERE key='libraries'").Scan(&raw) == nil {
		if e = json.Unmarshal([]byte(raw), &libraries); e != nil {
			return e
		}
	}
	for _, l := range s.Libraries {
		found := false
		for _, old := range libraries {
			if old.Path == l.Path {
				found = true
			}
		}
		if !found {
			libraries = append(libraries, l)
		}
	}
	if _, e = tx.Exec("INSERT INTO settings VALUES('libraries',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", encode(libraries)); e != nil {
		return e
	}
	for _, t := range s.Titles {
		if t.Conflict {
			continue
		}
		profile := profileIDs[t.Profile]
		if t.TMDB < 1 || profile == 0 {
			return errors.New("title validation failed")
		}
		res, err := tx.Exec("INSERT INTO titles(kind,tmdb,name,overview,poster,year,path,profile,monitored) VALUES(?,?,?,'','',?,?,?,?)", kind, t.TMDB, t.Name, strconv.Itoa(t.Year), t.Path, profile, t.Monitored)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if e = importSourceEpisodes(tx, s, t, id); e != nil {
			return e
		}
		var sourceTags []struct {
			ID    int
			Label string
		}
		if e = json.Unmarshal(s.Data["tag"], &sourceTags); e != nil {
			return e
		}
		for _, tagID := range t.Tags {
			for _, tag := range sourceTags {
				if tag.ID == tagID {
					if _, e = tx.Exec("INSERT OR IGNORE INTO media_tags VALUES(?,?)", id, tag.Label); e != nil {
						return e
					}
				}
			}
		}
		if _, e = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?)", fmt.Sprintf("migration:%s:title:%d", s.Source, id), encode(t)); e != nil {
			return e
		}
	}
	if s.Naming != nil {
		if _, e = tx.Exec("INSERT INTO settings VALUES('naming',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", encode(s.Naming)); e != nil {
			return e
		}
	}
	if len(s.Definitions) > 0 {
		if _, e = tx.Exec("INSERT INTO settings VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "quality_definitions:"+kind, encode(s.Definitions)); e != nil {
			return e
		}
	}
	if _, e = tx.Exec("INSERT INTO settings VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "migration:"+s.Source+":settings", encode(s.Data)); e != nil {
		return e
	}
	return tx.Commit()
}
func registerMigration(m *http.ServeMux, db *sql.DB, root string, conns *connections.Store, audit func(string)) {
	if _, e := db.Exec("CREATE TABLE IF NOT EXISTS migration_previews(token TEXT PRIMARY KEY,data TEXT NOT NULL,created INTEGER NOT NULL,applied INTEGER NOT NULL DEFAULT 0)"); e != nil {
		panic(e)
	}
	m.HandleFunc("GET /api/migration/{source}", func(w http.ResponseWriter, r *http.Request) {
		data, e := discoverArr(r.Context(), r.PathValue("source"), conns)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		jsonResponse(w, data)
	})
	m.HandleFunc("POST /api/migration/{source}/preview", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Mappings map[string]string `json:"mappings"`
		}
		if !readJSON(w, r, &v) {
			return
		}
		data, e := discoverArr(r.Context(), r.PathValue("source"), conns)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		if r.PathValue("source") == "sonarr" {
			if e = resolveSonarrTMDB(r.Context(), data); e != nil {
				http.Error(w, "TMDB identifier resolution failed", 502)
				return
			}
		}
		s, e := normalizeMigration(db, r.PathValue("source"), data, v.Mappings, root)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		key := token()
		if _, e = db.Exec("INSERT INTO migration_previews(token,data,created) VALUES(?,?,?)", key, encode(s), time.Now().Unix()); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		audit("read-only migration preview created")
		jsonResponse(w, map[string]any{"token": key, "preview": s})
	})
	m.HandleFunc("POST /api/migration/{source}/import", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Token         string `json:"token"`
			SkipConflicts bool   `json:"skip_conflicts"`
		}
		if !readJSON(w, r, &v) {
			return
		}
		var raw string
		if db.QueryRow("SELECT data FROM migration_previews WHERE token=? AND applied=0 AND created>?", v.Token, time.Now().Add(-time.Hour).Unix()).Scan(&raw) != nil {
			http.Error(w, "Preview expired or already applied", 409)
			return
		}
		var s migrationSnapshot
		if json.Unmarshal([]byte(raw), &s) != nil || s.Source != r.PathValue("source") {
			http.Error(w, "Invalid preview", 400)
			return
		}
		for _, t := range s.Titles {
			if t.Conflict && !v.SkipConflicts {
				http.Error(w, "Confirm skipping existing titles", 409)
				return
			}
		}
		if e := validateLibraries(root, s.Libraries); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		s.PreviewToken = v.Token
		if e := importMigration(db, s); e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		audit("migration transaction imported: " + s.Source)
		go func() {
			rows, e := db.Query("SELECT id FROM titles WHERE kind=?", map[string]string{"sonarr": "tv", "radarr": "movie"}[s.Source])
			if e != nil {
				return
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			for _, id := range ids {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				if e = refreshTitle(ctx, db, id); e != nil {
					audit("migration metadata refresh failed")
				}
				cancel()
			}
		}()
		w.WriteHeader(204)
	})
}
func resolveSonarrTMDB(ctx context.Context, data map[string]json.RawMessage) error {
	var series []map[string]json.RawMessage
	if e := json.Unmarshal(data["series"], &series); e != nil {
		return e
	}
	for _, s := range series {
		var id, tvdbID int
		json.Unmarshal(s["tmdbId"], &id)
		if id > 0 {
			continue
		}
		json.Unmarshal(s["tvdbId"], &tvdbID)
		if tvdbID < 1 {
			continue
		}
		var found struct {
			TV []struct{ ID int } `json:"tv_results"`
		}
		if e := tmdb(ctx, "/find/"+strconv.Itoa(tvdbID), url.Values{"external_source": {"tvdb_id"}}, &found); e != nil {
			return e
		}
		if len(found.TV) == 1 {
			s["tmdbId"] = json.RawMessage(strconv.Itoa(found.TV[0].ID))
		}
	}
	raw, e := json.Marshal(series)
	if e == nil {
		data["series"] = raw
	}
	return e
}

func arrQuality(name string) string {
	replacer := strings.NewReplacer("WEBDL-", "WEB-DL ", "WEBRip-", "WEBRip ", "HDTV-", "HDTV ", "Bluray-", "Bluray ", "Remux-", "Remux ")
	return replacer.Replace(name)
}
