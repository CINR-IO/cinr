package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScan(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b"} {
		if e := os.WriteFile(filepath.Join(root, n), []byte("duplicate"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Link(filepath.Join(root, "a"), filepath.Join(root, "link")); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(filepath.Join(root, "empty"), 0700); e != nil {
		t.Fatal(e)
	}
	r := scan(root)
	if r.Files != 3 || r.Bytes != 18 || len(r.Duplicates) != 1 || len(r.Duplicates[0]) != 2 || len(r.Empty) != 1 {
		t.Fatalf("unexpected report: %+v", r)
	}
}
