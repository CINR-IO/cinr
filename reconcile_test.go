package main

import "testing"

func TestMissingFiles(t *testing.T) {
	a := Report{Catalogue: []File{{"/data/a", 1}, {"/data/b", 2}}}
	b := Report{Catalogue: []File{{"/data/b", 2}}}
	if x := missingFiles(a, b); len(x) != 1 || x[0].Path != "/data/a" {
		t.Fatal(x)
	}
	b.Errors = []string{"unavailable"}
	if len(missingFiles(a, b)) != 0 {
		t.Fatal("unsafe reconciliation")
	}
}
