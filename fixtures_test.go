package main

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/connections"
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

// sabStore holds one SABnzbd connection, which gets ID 1.
func sabStore(t *testing.T, db *sql.DB, url string) *connections.Store {
	t.Helper()
	store, e := connections.Open(db, testBox(t), catalog())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.Save(connections.Connection{App: "sabnzbd", Name: "SAB", URL: url, APIKey: "fixture", Category: "cinr"}); e != nil {
		t.Fatal(e)
	}
	return store
}
