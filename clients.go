package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps/downloads"
	"github.com/CINR-IO/cinr/internal/connections"
	"github.com/CINR-IO/cinr/internal/indexer"
	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/web"
)

// clientView is the shape of /api/download-clients, which the current web app
// uses. New screens should use /api/connections.
type clientView struct {
	connections.Connection
	Kind string `json:"kind"`
}

func registerDownloadClients(m *http.ServeMux, conns *connections.Store, audit func(string)) {
	m.HandleFunc("GET /api/download-clients", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		list, err := conns.List()
		if err != nil {
			return nil, err
		}
		out := []clientView{}
		for _, c := range list {
			if downloads.Protocol(c.App) != "" {
				out = append(out, clientView{c.Public(), c.App})
			}
		}
		return out, nil
	}))
	m.HandleFunc("POST /api/download-clients", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v clientView
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		if strings.TrimSpace(v.Name) == "" || strings.TrimSpace(v.Category) == "" {
			return nil, web.BadRequest("Name and dedicated category required")
		}
		if downloads.Protocol(v.Kind) == "" {
			return nil, web.BadRequest("Unsupported download client")
		}
		v.App = v.Kind
		if v.ID != 0 {
			old, err := conns.Get(v.ID)
			if err != nil {
				return nil, err
			}
			if downloads.Protocol(old.App) == "" {
				return nil, web.NotFound("Connection not found")
			}
		}
		if _, err := conns.Save(v.Connection); err != nil {
			return nil, err
		}
		audit("download client configuration updated")
		return nil, nil
	}))
	m.HandleFunc("POST /api/download-clients/{id}/test", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		id, err := web.ID(r, "id")
		if err != nil {
			return nil, err
		}
		app, _, err := conns.Client(id)
		if err != nil {
			return nil, err
		}
		if _, err := app.Test(r.Context()); err != nil {
			return nil, web.Upstream(err)
		}
		return nil, nil
	}))
}

// sameServer reports whether two addresses name the same scheme and host.
func sameServer(a, b string) bool {
	x, errX := url.Parse(a)
	y, errY := url.Parse(b)
	return errX == nil && errY == nil && x.Scheme == y.Scheme && strings.EqualFold(x.Host, y.Host)
}

const indexerPurpose = "indexer"

// loadIndexers returns indexers with their API keys opened.
func loadIndexers(db *sql.DB, box *secrets.Box) ([]indexer.Config, error) {
	list, err := configs[indexer.Config](db, "indexers")
	if err != nil || box == nil {
		return list, err
	}
	for i := range list {
		if list[i].APIKey, err = box.Open(indexerPurpose, list[i].APIKey); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func saveIndexer(db *sql.DB, box *secrets.Box, c indexer.Config) error {
	if c.APIKey != "" {
		sealed, err := box.Seal(indexerPurpose, c.APIKey)
		if err != nil {
			return err
		}
		c.APIKey = sealed
	}
	return saveConfig(db, "indexers", c.ID, c)
}

// sealIndexers encrypts keys saved by earlier versions.
func sealIndexers(db *sql.DB, box *secrets.Box) error {
	rows, err := db.Query("SELECT id,data FROM indexers")
	if err != nil {
		return err
	}
	defer rows.Close()
	var plain []indexer.Config
	for rows.Next() {
		var id int64
		var raw string
		var c indexer.Config
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return err
		}
		c.ID = id
		if c.APIKey != "" && !secrets.Sealed(c.APIKey) {
			plain = append(plain, c)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, c := range plain {
		if err := saveIndexer(db, box, c); err != nil {
			return err
		}
	}
	return nil
}
