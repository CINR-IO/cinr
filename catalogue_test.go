package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEpisodeMonitoringAndMissing(t *testing.T) {
	db := acquisitionDB(t)
	if e := catalogueSchema(db); e != nil {
		t.Fatal(e)
	}
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	db.Exec("INSERT INTO episodes VALUES(1,1,1,'Past','',?,1),(1,1,2,'Future','',?,1),(1,1,3,'Unmonitored','',?,0)", yesterday, tomorrow, yesterday)
	eps, e := catalogueEpisodes(db, 1)
	if e != nil || len(eps) != 3 || !eps[0].Missing || eps[1].Missing || eps[2].Missing {
		t.Fatal(eps, e)
	}
	path := filepath.Join(t.TempDir(), "ep.mkv")
	os.WriteFile(path, []byte("media"), 0600)
	db.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(1,1,1,?,'WEB-DL 1080p',5)", path)
	eps, e = catalogueEpisodes(db, 1)
	if e != nil || eps[0].Missing {
		t.Fatal(eps, e)
	}
	os.Remove(path)
	eps, e = catalogueEpisodes(db, 1)
	if e != nil || !eps[0].Missing {
		t.Fatal("missing file not detected", e)
	}
}
func TestInventoryDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "private.mkv"), []byte("outside"), 0600)
	os.Symlink(outside, filepath.Join(root, "link"))
	r := inventory(root)
	if len(r.Catalogue) != 0 {
		t.Fatal("followed symlink", r)
	}
}
func TestMovieMissingDetection(t *testing.T) {
	db := acquisitionDB(t)
	if e := catalogueSchema(db); e != nil {
		t.Fatal(e)
	}
	title := Title{ID: 1, Kind: "movie", Monitored: true, Year: "2025"}
	if count, missing := titleAvailability(db, title); count != 0 || missing != 1 {
		t.Fatal(count, missing)
	}
	path := filepath.Join(t.TempDir(), "Movie.mkv")
	os.WriteFile(path, []byte("media"), 0600)
	db.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(1,0,0,?,'WEB-DL 1080p',5)", path)
	if count, missing := titleAvailability(db, title); count != 1 || missing != 0 {
		t.Fatal(count, missing)
	}
}
