package main

import (
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/secrets"
)

func testBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, e := secrets.New(strings.Repeat("test-key", 4))
	if e != nil {
		t.Fatal(e)
	}
	return box
}
