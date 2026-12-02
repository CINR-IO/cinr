package main

import (
	"context"
	"github.com/CINR-IO/cinr/internal/mediafs"
	"github.com/CINR-IO/cinr/internal/quality"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverPublishedImportAndKeepPreviousVersion(t *testing.T) {
	db := acquisitionDB(t)
	media, downloads := t.TempDir(), t.TempDir()
	src := filepath.Join(downloads, "Example.Movie.2025.720p.HDTV.mkv")
	os.WriteFile(src, []byte("low quality test"), 0600)
	title := Title{ID: 1, Name: "Example Movie", Year: "2025", TMDB: 42, Kind: "movie", Path: media}
	profile := quality.Profile{Qualities: []string{"HDTV 720p", "WEB-DL 1080p"}, Upgrade: true, Cutoff: "WEB-DL 1080p"}
	a := &acquisition{db: db, root: media, downloadRoot: downloads, audit: func(string) {}}
	name := filepath.Base(src)
	dst, e := mediaDestination(defaultNaming(), title, 0, 0, "HDTV 720p", ".mkv")
	if e != nil {
		t.Fatal(e)
	}
	ext := filepath.Ext(dst)
	dst = strings.TrimSuffix(dst, ext) + " [" + digest(name)[:10] + "]" + ext
	hash, _ := fileDigest(src)
	db.Exec("INSERT INTO import_journal VALUES(?,?,?,?,?,?,'planned')", dst, src, hash, title.ID, 0, 0)
	if e = mediafs.Import(downloads, media, src, dst, "copy"); e != nil {
		t.Fatal(e)
	}
	// Simulate a crash after publishing the destination, before recording media_files.
	if e = a.publishMedia(context.Background(), title, profile, src, 0, 0, name, 100); e != nil {
		t.Fatal(e)
	}
	if e = a.publishMedia(context.Background(), title, profile, src, 0, 0, name, 100); e != nil {
		t.Fatal("idempotent recovery failed", e)
	}
	upgraded := filepath.Join(downloads, "Example.Movie.2025.1080p.WEB-DL.mkv")
	os.WriteFile(upgraded, []byte("higher quality test"), 0600)
	if e = a.publishMedia(context.Background(), title, profile, upgraded, 0, 0, filepath.Base(upgraded), 200); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(dst); e != nil || string(b) != "low quality test" {
		t.Fatal("previous version lost", e)
	}
	var n int
	db.QueryRow("SELECT count(*) FROM media_versions").Scan(&n)
	if n != 1 {
		t.Fatal("previous version was not recorded")
	}
}
func TestNamingRejectsPathTraversal(t *testing.T) {
	title := Title{Name: "../Unsafe/Title", Kind: "movie", Path: t.TempDir()}
	for _, template := range []string{"../{Title}", "{Unknown}", "/absolute"} {
		n := defaultNaming()
		n.MovieFile = template
		if _, e := mediaDestination(n, title, 1, 1, "WEB-DL 1080p", ".mkv"); e == nil {
			t.Fatal("unsafe template accepted")
		}
	}
}

func TestCompletedImportChecksActualFileSize(t *testing.T) {
	db := acquisitionDB(t)
	media, downloads := t.TempDir(), t.TempDir()
	source := filepath.Join(downloads, "Example.Movie.2025.1080p.WEB-DL.mkv")
	os.WriteFile(source, []byte("smaller than declared release"), 0600)
	a := &acquisition{db: db, root: media, downloadRoot: downloads, audit: func(string) {}}
	title := Title{ID: 1, Kind: "movie", Name: "Example Movie", Year: "2025", Path: media}
	profile := quality.Profile{Qualities: []string{"WEB-DL 1080p"}, MinMB: 1, MaxMB: 10}
	if e := a.publishMedia(context.Background(), title, profile, source, 0, 0, filepath.Base(source), 2<<20); e == nil {
		t.Fatal("release metadata bypassed actual import size limits")
	}
	var count int
	db.QueryRow("SELECT count(*) FROM media_files").Scan(&count)
	if count != 0 {
		t.Fatal("rejected file entered catalogue")
	}
	if _, e := os.Stat(source); e != nil {
		t.Fatal("rejected source was removed", e)
	}
}
