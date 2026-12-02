package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"github.com/CINR-IO/cinr/internal/mediafs"
	"github.com/CINR-IO/cinr/internal/quality"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func fileDigest(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	before, e := f.Stat()
	if e != nil || !before.Mode().IsRegular() {
		return "", errors.New("not a regular media file")
	}
	h := sha256.New()
	n, e := io.Copy(h, f)
	if e != nil {
		return "", e
	}
	after, e := f.Stat()
	if e != nil || n != before.Size() || after.Size() != n || !after.ModTime().Equal(before.ModTime()) {
		return "", errors.New("media changed while hashing")
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func importJournalSchema(db *sql.DB) error {
	for _, q := range []string{`CREATE TABLE IF NOT EXISTS import_journal(destination TEXT PRIMARY KEY,source TEXT NOT NULL,sha256 TEXT NOT NULL,title_id INTEGER NOT NULL,season INTEGER NOT NULL,episode INTEGER NOT NULL,state TEXT NOT NULL)`, `CREATE TABLE IF NOT EXISTS media_versions(id INTEGER PRIMARY KEY,title_id INTEGER,season INTEGER,episode INTEGER,path TEXT UNIQUE,quality TEXT,score INTEGER,size INTEGER,archived INTEGER NOT NULL DEFAULT (unixepoch()))`} {
		if _, e := db.Exec(q); e != nil {
			return e
		}
	}
	return nil
}
func (a *acquisition) publishMedia(ctx context.Context, t Title, p quality.Profile, src string, season, episode int, releaseName string, releaseSize int64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	var current, path string
	var currentScore int
	var oldSize int64
	e := a.db.QueryRow("SELECT quality,score,path,size FROM media_files WHERE title_id=? AND season=? AND episode=?", t.ID, season, episode).Scan(&current, &currentScore, &path, &oldSize)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	info, e := os.Stat(src)
	if e != nil {
		return e
	}
	parsed := quality.Parse(releaseName)
	naming := loadNaming(a.db)
	if t.Kind == "tv" {
		a.db.QueryRow("SELECT name FROM episodes WHERE title_id=? AND season=? AND number=?", t.ID, season, episode).Scan(&t.EpisodeName)
	}
	dst, e := mediaDestination(naming, t, season, episode, parsed.Quality, strings.ToLower(filepath.Ext(src)))
	if e != nil {
		return e
	}
	// A release-specific suffix keeps upgraded files separate even with a terse template.
	ext := filepath.Ext(dst)
	dst = strings.TrimSuffix(dst, ext) + " [" + digest(releaseName)[:10] + "]" + ext
	if _, e = mediafs.Within(a.root, dst); e != nil {
		return e
	}
	if _, e = mediafs.Within(a.downloadRoot, src); e != nil {
		return e
	}
	var expected, source, state string
	var journalTitle int64
	var journalSeason, journalEpisode int
	journalErr := a.db.QueryRow("SELECT sha256,source,state,title_id,season,episode FROM import_journal WHERE destination=?", dst).Scan(&expected, &source, &state, &journalTitle, &journalSeason, &journalEpisode)
	if journalErr == nil && (journalTitle != t.ID || journalSeason != season || journalEpisode != episode || source != src) {
		return errors.New("import journal ownership mismatch")
	}
	if path == dst && journalErr == nil && state == "complete" {
		hash, e := fileDigest(dst)
		if e != nil || hash != expected {
			return errors.New("previously imported media changed")
		}
		return nil
	}
	if path != "" && current == "" {
		return errors.New("existing media quality is unknown; review before upgrading")
	}
	decision := quality.Evaluate(p, releaseName, releaseSize, current, currentScore)
	if !decision.Accepted {
		return errors.New(strings.Join(decision.Reasons, "; "))
	}
	if reason := a.sizeDecision(t, parsed, releaseSize); reason != "" {
		return errors.New(reason)
	}
	hash, e := fileDigest(src)
	if e != nil {
		return e
	}
	if journalErr == sql.ErrNoRows {
		if _, e = os.Lstat(dst); !os.IsNotExist(e) {
			return errors.New("destination exists without an import journal; retained")
		}
		if _, e = a.db.Exec("INSERT INTO import_journal VALUES(?,?,?,?,?,?,'planned')", dst, src, hash, t.ID, season, episode); e != nil {
			return e
		}
		expected = hash
	} else if journalErr != nil {
		return journalErr
	} else if expected != hash {
		return errors.New("download changed since import was planned")
	}
	if _, e = os.Stat(dst); os.IsNotExist(e) {
		if e = mediafs.Import(a.downloadRoot, a.root, src, dst, naming.ImportMode); e != nil {
			return e
		}
	} else if e != nil {
		return e
	}
	actual, e := fileDigest(dst)
	if e != nil || actual != expected {
		return errors.New("published media checksum mismatch; source retained")
	}
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if path != "" && path != dst {
		if _, e = tx.Exec("INSERT OR IGNORE INTO media_versions(title_id,season,episode,path,quality,score,size) VALUES(?,?,?,?,?,?,?)", t.ID, season, episode, path, current, currentScore, oldSize); e != nil {
			return e
		}
	}
	if _, e = tx.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,score,size) VALUES(?,?,?,?,?,?,?) ON CONFLICT(title_id,season,episode) DO UPDATE SET path=excluded.path,quality=excluded.quality,score=excluded.score,size=excluded.size", t.ID, season, episode, dst, decision.Quality, decision.Score, info.Size()); e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE import_journal SET state='complete' WHERE destination=?", dst); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	a.audit("media imported and checksum verified: " + dst)
	return nil
}
