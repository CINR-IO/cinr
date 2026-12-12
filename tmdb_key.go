package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"

	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/web"
)

const tmdbKeyPurpose = "tmdb-key"

var storedTMDBKey atomic.Value // func() string

// tmdbKey is the key from the environment, or the one entered during setup.
func tmdbKey() string {
	if key := os.Getenv("TMDB_API_KEY"); key != "" {
		return key
	}
	if stored, ok := storedTMDBKey.Load().(func() string); ok {
		return stored()
	}
	return ""
}

func registerTMDBKey(m *http.ServeMux, db *sql.DB, box *secrets.Box, audit func(string)) {
	stored := func() string {
		var sealed string
		if db.QueryRow("SELECT value FROM settings WHERE key='tmdb_key'").Scan(&sealed) != nil {
			return ""
		}
		key, e := box.Open(tmdbKeyPurpose, sealed)
		if e != nil {
			return ""
		}
		return key
	}
	storedTMDBKey.Store(stored)
	// The key itself is never sent back.
	m.HandleFunc("GET /api/metadata/key", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		source := ""
		switch {
		case os.Getenv("TMDB_API_KEY") != "":
			source = "environment"
		case stored() != "":
			source = "settings"
		}
		return map[string]any{"configured": source != "", "source": source}, nil
	}))
	m.HandleFunc("POST /api/metadata/key", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v struct {
			Key string `json:"key"`
		}
		if e := web.Decode(w, r, &v); e != nil {
			return nil, e
		}
		key := strings.TrimSpace(v.Key)
		if key == "" {
			_, e := db.Exec("DELETE FROM settings WHERE key='tmdb_key'")
			return nil, e
		}
		if len(key) > 500 {
			return nil, web.BadRequest("That is not a TMDB API key")
		}
		if e := checkTMDBKey(r.Context(), key); e != nil {
			return nil, web.BadRequest("TMDB did not accept that key. Copy the API key (v3) from your TMDB settings")
		}
		sealed, e := box.Seal(tmdbKeyPurpose, key)
		if e != nil {
			return nil, e
		}
		if _, e = db.Exec("INSERT INTO settings VALUES('tmdb_key',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", sealed); e != nil {
			return nil, e
		}
		audit("TMDB key saved")
		return nil, nil
	}))
}

func checkTMDBKey(ctx context.Context, key string) error {
	var out struct{}
	return collectionRequest(ctx, "GET", "https://api.themoviedb.org/3", "/configuration", "", url.Values{"api_key": {key}}, &out)
}
