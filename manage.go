package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/mediafs"
	"github.com/CINR-IO/cinr/internal/quality"
	"github.com/CINR-IO/cinr/internal/web"
)

// titleFile is one file CINR knows belongs to a title.
type titleFile struct {
	Path    string `json:"path"`
	Season  int    `json:"season"`
	Episode int    `json:"episode"`
	Quality string `json:"quality"`
	Size    int64  `json:"size"`
	Exists  bool   `json:"exists"`
}

// diskFile is one video file in a library folder, matched to a title or not.
type diskFile struct {
	Path    string `json:"path"`
	Library string `json:"library"`
	Size    int64  `json:"size"`
	Quality string `json:"quality"`
	TitleID int64  `json:"title_id,omitempty"`
	Title   string `json:"title,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Season  int    `json:"season"`
	Episode int    `json:"episode"`
	// Status is matched, unmatched or gone (recorded, but not on disk).
	Status string `json:"status"`
	// Guess is what the file name looks like, to help match it by hand.
	Guess quality.Release `json:"guess"`
}

type library struct {
	db    *sql.DB
	root  string
	audit func(string)
}

// within reports whether path sits inside dir.
func within(dir, path string) bool {
	rel, e := filepath.Rel(dir, path)
	return e == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// roots are the configured library folders.
func (l library) roots() []string {
	out := []string{}
	for _, lib := range loadLibraries(l.db, l.root) {
		out = append(out, filepath.Clean(lib.Path))
	}
	return out
}

// rootOf returns the library folder holding path, or "" when none does. Files
// outside every library are never touched.
func (l library) rootOf(path string) string {
	for _, root := range l.roots() {
		if within(root, path) && within(l.root, path) {
			return root
		}
	}
	return ""
}

func (l library) files(titleID int64) ([]titleFile, error) {
	rows, e := l.db.Query("SELECT path,season,episode,quality,size FROM media_files WHERE title_id=? ORDER BY season,episode", titleID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []titleFile{}
	for rows.Next() {
		var f titleFile
		if e = rows.Scan(&f.Path, &f.Season, &f.Episode, &f.Quality, &f.Size); e != nil {
			return nil, e
		}
		if info, e := os.Stat(f.Path); e == nil && info.Mode().IsRegular() {
			f.Exists, f.Size = true, info.Size()
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// forget drops the records of a file, not the file.
func (l library) forget(path string) error {
	for _, q := range []string{"DELETE FROM media_files WHERE path=?", "DELETE FROM media_versions WHERE path=?", "DELETE FROM import_journal WHERE destination=?"} {
		if _, e := l.db.Exec(q, path); e != nil {
			return e
		}
	}
	return nil
}

// disk lists every video in the libraries, then records whose file has gone.
func (l library) disk() ([]diskFile, []string, error) {
	rows, e := l.db.Query("SELECT f.path,f.quality,f.size,f.season,f.episode,t.id,t.name,t.kind FROM media_files f JOIN titles t ON t.id=f.title_id")
	if e != nil {
		return nil, nil, e
	}
	known := map[string]diskFile{}
	for rows.Next() {
		var f diskFile
		if e = rows.Scan(&f.Path, &f.Quality, &f.Size, &f.Season, &f.Episode, &f.TitleID, &f.Title, &f.Kind); e != nil {
			rows.Close()
			return nil, nil, e
		}
		known[f.Path] = f
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, nil, e
	}
	out, problems := []diskFile{}, []string{}
	for _, lib := range loadLibraries(l.db, l.root) {
		if lib.Kind == "music" {
			continue
		}
		report := inventory(lib.Path)
		problems = append(problems, report.Errors...)
		for _, file := range report.Catalogue {
			if !isVideo(file.Path) {
				continue
			}
			f, matched := known[file.Path]
			delete(known, file.Path)
			if matched {
				f.Status = "matched"
			} else {
				f = diskFile{Path: file.Path, Status: "unmatched", Guess: quality.Parse(filepath.Base(file.Path))}
				f.Quality = f.Guess.Quality
			}
			f.Library, f.Size = lib.Name, file.Size
			out = append(out, f)
		}
	}
	for _, f := range known {
		if _, e := os.Stat(f.Path); os.IsNotExist(e) {
			f.Status = "gone"
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, problems, nil
}

// match records that a file on disk belongs to a title or episode.
func (l library) match(path string, titleID int64, season, episode int) error {
	path = filepath.Clean(path)
	if l.rootOf(path) == "" || !isVideo(path) {
		return web.BadRequest("Choose a video file inside a library folder")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return web.BadRequest("That file is not there")
	}
	var kind string
	if l.db.QueryRow("SELECT kind FROM titles WHERE id=?", titleID).Scan(&kind) != nil {
		return web.NotFound("Title not found")
	}
	if kind == "movie" {
		season, episode = 0, 0
	} else {
		var n int
		l.db.QueryRow("SELECT count(*) FROM episodes WHERE title_id=? AND season=? AND number=?", titleID, season, episode).Scan(&n)
		if n != 1 {
			return web.BadRequest("Choose an episode of this series")
		}
	}
	var current string
	e = l.db.QueryRow("SELECT path FROM media_files WHERE title_id=? AND season=? AND episode=?", titleID, season, episode).Scan(&current)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	if current != "" && current != path {
		if _, e = os.Stat(current); !os.IsNotExist(e) {
			return web.Conflict("That slot already has a file. Delete or unmatch it first")
		}
	}
	tx, e := l.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM media_files WHERE path=? OR (title_id=? AND season=? AND episode=?)", path, titleID, season, episode); e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(?,?,?,?,?,?)", titleID, season, episode, path, quality.Parse(filepath.Base(path)).Quality, info.Size()); e != nil {
		return e
	}
	return tx.Commit()
}

func (l library) deleteFile(path string) error {
	path = filepath.Clean(path)
	root := l.rootOf(path)
	if root == "" || !isVideo(path) {
		return web.BadRequest("Only video files inside a library folder can be deleted")
	}
	if e := mediafs.Remove(root, path); e != nil {
		return web.Conflict(e.Error())
	}
	if e := l.forget(path); e != nil {
		return e
	}
	l.audit("media file deleted: " + path)
	return nil
}

// deleteTitle removes a title, and its files only when asked.
func (l library) deleteTitle(id int64, withFiles bool) error {
	var name string
	if l.db.QueryRow("SELECT name FROM titles WHERE id=?", id).Scan(&name) != nil {
		return web.NotFound("Title not found")
	}
	var active int
	if e := l.db.QueryRow("SELECT count(*) FROM download_queue WHERE title_id=? AND state NOT IN ('failed','imported')", id).Scan(&active); e != nil {
		return e
	}
	if active > 0 {
		return web.Conflict("Stop this title's downloads first")
	}
	if withFiles {
		rows, e := l.db.Query("SELECT path FROM media_files WHERE title_id=? UNION SELECT path FROM media_versions WHERE title_id=?", id, id)
		if e != nil {
			return e
		}
		paths := []string{}
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil {
				paths = append(paths, p)
			}
		}
		rows.Close()
		for _, p := range paths {
			root := l.rootOf(p)
			if root == "" {
				continue
			}
			if e := mediafs.Remove(root, p); e != nil {
				return web.Conflict(e.Error())
			}
		}
	}
	tx, e := l.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// IDs are reused, so nothing may still point at this one.
	for _, table := range []string{"episodes", "metadata_cache", "media_files", "media_versions", "media_tags", "release_candidates", "import_journal", "download_queue", "search_history"} {
		if _, e = tx.Exec("DELETE FROM "+table+" WHERE title_id=?", id); e != nil {
			return e
		}
	}
	if _, e = tx.Exec("DELETE FROM titles WHERE id=?", id); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	l.audit("title removed: " + name)
	return nil
}

type rename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

var importSuffix = regexp.MustCompile(` \[[0-9a-f]{10}\](\.[^.]+)$`)

var sidecars = []string{".srt", ".ass", ".sub", ".idx", ".vtt", ".nfo"}

// renames lists the files that do not follow the naming settings, with the
// subtitles and notes that travel with them.
func (l library) renames(id int64) ([]rename, error) {
	var t Title
	if l.db.QueryRow("SELECT id,kind,tmdb,name,year,path FROM titles WHERE id=?", id).Scan(&t.ID, &t.Kind, &t.TMDB, &t.Name, &t.Year, &t.Path) != nil {
		return nil, web.NotFound("Title not found")
	}
	files, e := l.files(id)
	if e != nil {
		return nil, e
	}
	naming, out := loadNaming(l.db), []rename{}
	for _, f := range files {
		if !f.Exists {
			continue
		}
		q := f.Quality
		if q == "" {
			q = "Unknown"
		}
		t.EpisodeName = ""
		l.db.QueryRow("SELECT name FROM episodes WHERE title_id=? AND season=? AND number=?", id, f.Season, f.Episode).Scan(&t.EpisodeName)
		to, e := mediaDestination(naming, t, f.Season, f.Episode, q, strings.ToLower(filepath.Ext(f.Path)))
		if e != nil {
			return nil, web.BadRequest(e.Error())
		}
		// Imports add a release suffix, which still counts as well named.
		if to == f.Path || to == importSuffix.ReplaceAllString(f.Path, "$1") {
			continue
		}
		out = append(out, rename{f.Path, to})
		stem, newStem := strings.TrimSuffix(f.Path, filepath.Ext(f.Path)), strings.TrimSuffix(to, filepath.Ext(to))
		entries, _ := os.ReadDir(filepath.Dir(f.Path))
		for _, entry := range entries {
			path := filepath.Join(filepath.Dir(f.Path), entry.Name())
			if entry.Type().IsRegular() && strings.HasPrefix(path, stem+".") && slices.Contains(sidecars, strings.ToLower(filepath.Ext(path))) {
				out = append(out, rename{path, newStem + strings.TrimPrefix(path, stem)})
			}
		}
	}
	return out, nil
}

func (l library) applyRenames(id int64) (int, error) {
	list, e := l.renames(id)
	if e != nil {
		return 0, e
	}
	for i, r := range list {
		from := l.rootOf(r.From)
		if from == "" || l.rootOf(r.To) == "" {
			return i, web.Conflict("Renaming stays inside library folders")
		}
		if e := mediafs.Move(l.root, r.From, r.To, l.roots()...); e != nil {
			return i, web.Conflict(filepath.Base(r.From) + ": " + e.Error())
		}
		if _, e := l.db.Exec("UPDATE media_files SET path=? WHERE path=?", r.To, r.From); e != nil {
			return i, e
		}
		if _, e := l.db.Exec("DELETE FROM import_journal WHERE destination=?", r.From); e != nil {
			return i, e
		}
		l.audit("media renamed: " + r.To)
	}
	return len(list), nil
}

// wantedItem is a film or episode still to be found, or bettered.
type wantedItem struct {
	TitleID     int64  `json:"title_id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Poster      string `json:"poster"`
	Season      int    `json:"season"`
	Episode     int    `json:"episode"`
	EpisodeName string `json:"episode_name"`
	Date        string `json:"date"`
	// Reason is missing or upgrade.
	Reason  string `json:"reason"`
	Quality string `json:"quality"`
	Cutoff  string `json:"cutoff"`
}

// belowCutoff reports whether a file should still be upgraded.
func belowCutoff(p quality.Profile, q string) bool {
	return p.Upgrade && q != "" && p.Rank(p.Cutoff) >= 0 && p.Rank(q) < p.Rank(p.Cutoff)
}

// wanted lists what monitored titles still need.
func wanted(db *sql.DB, titleID int64) ([]wantedItem, error) {
	var t Title
	if e := db.QueryRow("SELECT id,kind,name,poster,year,profile,monitored FROM titles WHERE id=?", titleID).Scan(&t.ID, &t.Kind, &t.Name, &t.Poster, &t.Year, &t.Profile, &t.Monitored); e != nil {
		return nil, e
	}
	out := []wantedItem{}
	if !t.Monitored {
		return out, nil
	}
	var p quality.Profile
	var raw string
	if db.QueryRow("SELECT data FROM quality_profiles WHERE id=?", t.Profile).Scan(&raw) == nil {
		if e := json.Unmarshal([]byte(raw), &p); e != nil {
			return nil, e
		}
	}
	files := map[string]titleFile{}
	list, e := library{db: db}.files(t.ID)
	if e != nil {
		return nil, e
	}
	for _, f := range list {
		if f.Exists {
			files[episodeKey(f.Season, f.Episode)] = f
		}
	}
	item := wantedItem{TitleID: t.ID, Kind: t.Kind, Name: t.Name, Poster: t.Poster, Cutoff: p.Cutoff}
	add := func(season, episode int, name, date string, missing bool) {
		item.Season, item.Episode, item.EpisodeName, item.Date = season, episode, name, date
		f, have := files[episodeKey(season, episode)]
		switch {
		case !have && missing:
			item.Reason, item.Quality = "missing", ""
		case have && belowCutoff(p, f.Quality):
			item.Reason, item.Quality = "upgrade", f.Quality
		default:
			return
		}
		out = append(out, item)
	}
	if t.Kind == "movie" {
		add(0, 0, "", t.Year, t.Year != "" && t.Year <= time.Now().Format("2006"))
		return out, nil
	}
	eps, e := catalogueEpisodes(db, t.ID)
	if e != nil {
		return nil, e
	}
	for _, ep := range eps {
		if ep.Monitored {
			add(ep.Season, ep.Number, ep.Name, ep.AirDate, ep.Missing)
		}
	}
	return out, nil
}

func monitoredTitles(db *sql.DB, kind string) ([]int64, error) {
	rows, e := db.Query("SELECT id FROM titles WHERE monitored=1 AND (?='' OR kind=?) ORDER BY name LIMIT 5000", kind, kind)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// afterAdd applies what was chosen when a title was added.
func (a *acquisition) afterAdd(ctx context.Context, id int64, monitor string, search bool) {
	if monitor == "future" {
		// Only episodes still to air stay monitored.
		if _, e := a.db.Exec("UPDATE episodes SET monitored=0 WHERE title_id=? AND air_date<>'' AND air_date<=?", id, time.Now().Format("2006-01-02")); e != nil {
			a.audit("monitoring choice not applied: " + e.Error())
		}
	}
	t, _, e := a.title(id)
	if !search || e != nil || !a.enabled(t.Kind) {
		return
	}
	items, e := wanted(a.db, id)
	if e != nil || len(items) == 0 {
		return
	}
	if e = a.searchWanted(ctx, id, items); e != nil {
		a.audit("search after adding failed: " + e.Error())
	}
}

func registerManage(m *http.ServeMux, a *acquisition) {
	db := a.db
	l := library{db, a.root, a.audit}
	handle := func(pattern string, fn func(http.ResponseWriter, *http.Request) (any, error)) {
		m.HandleFunc(pattern, web.Handler(fn))
	}
	type fileBody struct {
		Path    string `json:"path"`
		TitleID int64  `json:"title_id"`
		Season  int    `json:"season"`
		Episode int    `json:"episode"`
	}
	handle("GET /api/media/{id}", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		var t Title
		if db.QueryRow("SELECT id,kind,tmdb,name,overview,poster,year,path,profile,monitored FROM titles WHERE id=?", pathID(r)).Scan(&t.ID, &t.Kind, &t.TMDB, &t.Name, &t.Overview, &t.Poster, &t.Year, &t.Path, &t.Profile, &t.Monitored) != nil {
			return nil, web.NotFound("Title not found")
		}
		files, e := l.files(t.ID)
		if e != nil {
			return nil, e
		}
		t.FileCount, t.Missing = titleAvailability(db, t)
		for _, f := range files {
			if f.Exists {
				t.Size += f.Size
			}
		}
		var profile string
		db.QueryRow("SELECT name FROM quality_profiles WHERE id=?", t.Profile).Scan(&profile)
		return struct {
			Title
			ProfileName string      `json:"profile_name"`
			Files       []titleFile `json:"files"`
		}{t, profile, files}, nil
	})
	handle("DELETE /api/media/{id}", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		a.mu.Lock() // not while an import is running
		defer a.mu.Unlock()
		return nil, l.deleteTitle(pathID(r), r.URL.Query().Get("files") == "true")
	})
	handle("POST /api/media/{id}/folder", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v fileBody
		if e := web.Decode(w, r, &v); e != nil {
			return nil, e
		}
		var kind string
		if db.QueryRow("SELECT kind FROM titles WHERE id=?", pathID(r)).Scan(&kind) != nil {
			return nil, web.NotFound("Title not found")
		}
		if !validRoot(db, a.root, kind, v.Path) {
			return nil, web.BadRequest("Choose a configured root folder")
		}
		_, e := db.Exec("UPDATE titles SET path=? WHERE id=?", filepath.Clean(v.Path), pathID(r))
		return nil, e
	})
	handle("GET /api/media/{id}/rename", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return l.renames(pathID(r))
	})
	handle("POST /api/media/{id}/rename", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		n, e := l.applyRenames(pathID(r))
		if e != nil {
			return nil, e
		}
		return map[string]int{"renamed": n}, nil
	})
	handle("POST /api/media/{id}/grab", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		want, e := requestTarget(r)
		if e != nil {
			return nil, web.BadRequest(e.Error())
		}
		items, e := wanted(db, pathID(r))
		if e != nil {
			return nil, web.NotFound("Title not found")
		}
		keys := map[string]bool{}
		for _, item := range items {
			if (want.Season < 0 || item.Season == want.Season) && (want.Episode == 0 || item.Episode == want.Episode) {
				keys[episodeKey(item.Season, item.Episode)] = true
			}
		}
		// Asking for one episode by name searches it even when unmonitored.
		if want.Episode > 0 {
			keys[episodeKey(want.Season, want.Episode)] = true
		}
		if len(keys) == 0 {
			return map[string]any{"grabbed": []string{}, "message": "Nothing is wanted here"}, nil
		}
		grabbed, e := a.grab(r.Context(), pathID(r), want, keys)
		if e != nil {
			return nil, web.Conflict(e.Error())
		}
		message := "No release matched your quality profile"
		if len(grabbed) > 0 {
			message = "Sent to the download client"
		}
		return map[string]any{"grabbed": grabbed, "message": message}, nil
	})
	handle("GET /api/wanted", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		kind, reason := r.URL.Query().Get("kind"), r.URL.Query().Get("reason")
		ids, e := monitoredTitles(db, kind)
		if e != nil {
			return nil, e
		}
		out := []wantedItem{}
		for _, id := range ids {
			items, e := wanted(db, id)
			if e != nil {
				return nil, e
			}
			for _, item := range items {
				if (reason == "" || item.Reason == reason) && a.builtin(item.Kind) {
					out = append(out, item)
				}
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
		return out, nil
	})
	handle("GET /api/files", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		all, problems, e := l.disk()
		if e != nil {
			return nil, e
		}
		q, status := strings.ToLower(r.URL.Query().Get("q")), r.URL.Query().Get("status")
		counts := map[string]int{"matched": 0, "unmatched": 0, "gone": 0}
		found, total := []diskFile{}, 0
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		for _, f := range all {
			if q != "" && !strings.Contains(strings.ToLower(f.Path+" "+f.Title), q) {
				continue
			}
			counts[f.Status]++
			if status != "" && f.Status != status {
				continue
			}
			if total >= offset && len(found) < 200 {
				found = append(found, f)
			}
			total++
		}
		return map[string]any{"files": found, "total": total, "counts": counts, "problems": problems}, nil
	})
	change := func(pattern string, fn func(fileBody) error) {
		handle(pattern, func(w http.ResponseWriter, r *http.Request) (any, error) {
			var v fileBody
			if e := web.Decode(w, r, &v); e != nil {
				return nil, e
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			return nil, fn(v)
		})
	}
	change("POST /api/files/match", func(v fileBody) error { return l.match(v.Path, v.TitleID, v.Season, v.Episode) })
	change("POST /api/files/unmatch", func(v fileBody) error { return l.forget(filepath.Clean(v.Path)) })
	change("POST /api/files/delete", func(v fileBody) error { return l.deleteFile(v.Path) })
	handle("DELETE /api/downloads/{id}", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		res, e := db.Exec("DELETE FROM download_queue WHERE id=? AND state IN ('failed','imported')", pathID(r))
		if e != nil {
			return nil, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, web.Conflict("Only finished downloads can be removed from history")
		}
		return nil, nil
	})
	handle("POST /api/downloads/{id}/retry", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		res, e := db.Exec("UPDATE download_queue SET state='downloading',error='' WHERE id=? AND state='import_failed'", pathID(r))
		if e != nil {
			return nil, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, web.Conflict("Only a failed import can be retried")
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		if e := a.poll(ctx); e != nil {
			return nil, web.Conflict(e.Error())
		}
		return nil, nil
	})
	handle("DELETE /api/blocklist/{key}", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		_, e := db.Exec("DELETE FROM release_blocklist WHERE release_key=?", r.PathValue("key"))
		return nil, e
	})
}
