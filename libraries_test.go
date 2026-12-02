package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdentify(t *testing.T) {
	m := identify("Example.Show.S02E03.1080p.mkv")
	if m.Kind != "episode" || m.Episode != "S02E03" || m.Title != "Example Show" {
		t.Fatal(m)
	}
	m = identify("Example.Movie.2024.mkv")
	if m.Year != "2024" || m.Title != "Example Movie" {
		t.Fatal(m)
	}
}
func TestLibraries(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "movies")
	os.Mkdir(p, 0700)
	if e := validateLibraries(r, []Library{{"Movies", p, "movies"}}); e != nil {
		t.Fatal(e)
	}
	if validateLibraries(r, []Library{{"Outside", filepath.Dir(r), "mixed"}}) == nil {
		t.Fatal("outside root accepted")
	}
}
