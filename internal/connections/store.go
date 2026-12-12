// Package connections stores the apps CINR is connected to and serves the API
// that manages them.
package connections

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/mediafs"
	"github.com/CINR-IO/cinr/internal/outbound"
	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/web"
)

// Connection is one configured app. The credential fields are never sent back
// to a browser.
type Connection struct {
	ID         int64  `json:"id"`
	App        string `json:"app"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Category   string `json:"category"`
	RemotePath string `json:"remote_path"`
	LocalPath  string `json:"local_path"`
	APIKey     string `json:"api_key,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
}

// Public is the connection without its credentials.
func (c Connection) Public() Connection {
	c.APIKey, c.Username, c.Password = "", "", ""
	return c
}

func (c Connection) settings() apps.Settings {
	return apps.Settings{URL: c.URL, APIKey: c.APIKey, Username: c.Username, Password: c.Password}
}

type credentials struct {
	APIKey   string `json:"api_key,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type options struct {
	Category   string `json:"category,omitempty"`
	RemotePath string `json:"remote_path,omitempty"`
	LocalPath  string `json:"local_path,omitempty"`
}

const purpose = "connection"

// Store keeps connections with their credentials encrypted.
type Store struct {
	db      *sql.DB
	box     *secrets.Box
	catalog *apps.Catalog

	// LocalRoot is where downloads may be imported from.
	LocalRoot string
	// Enabled reports whether a module is on. All are on when it is nil.
	Enabled func(module string) bool
	// BeforeDelete can stop a connection that is in use from being removed.
	BeforeDelete func(id int64) error
}

// Open creates the table and moves older download clients into it.
func Open(db *sql.DB, box *secrets.Box, catalog *apps.Catalog) (*Store, error) {
	// AUTOINCREMENT stops an ID being reused, because queue history refers to it.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS connections(id INTEGER PRIMARY KEY AUTOINCREMENT, app TEXT NOT NULL, name TEXT NOT NULL, url TEXT NOT NULL, secrets TEXT NOT NULL, options TEXT NOT NULL)`); err != nil {
		return nil, err
	}
	s := &Store{db: db, box: box, catalog: catalog, LocalRoot: "/downloads"}
	return s, s.migrate()
}

// migrate moves rows from download_clients, which held passwords in plain text.
// The IDs stay the same because the download queue and automatic search use
// them.
func (s *Store) migrate() error {
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='download_clients'").Scan(&n); err != nil || n == 0 {
		return err
	}
	rows, err := s.db.Query("SELECT id,data FROM download_clients ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	var old []Connection
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		var v struct {
			Connection
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return err
		}
		v.Connection.ID, v.Connection.App = id, v.Kind
		old = append(old, v.Connection)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if len(old) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range old {
		sealed, opts, err := s.encode(c)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO connections(id,app,name,url,secrets,options) VALUES(?,?,?,?,?,?)", c.ID, c.App, c.Name, c.URL, sealed, opts); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM download_clients"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) encode(c Connection) (sealed, opts string, err error) {
	raw, err := json.Marshal(credentials{c.APIKey, c.Username, c.Password})
	if err != nil {
		return "", "", err
	}
	if sealed, err = s.box.Seal(purpose, string(raw)); err != nil {
		return "", "", err
	}
	raw, err = json.Marshal(options{c.Category, c.RemotePath, c.LocalPath})
	return sealed, string(raw), err
}

const columns = "SELECT id,app,name,url,secrets,options FROM connections"

func (s *Store) query(where string, args ...any) ([]Connection, error) {
	rows, err := s.db.Query(columns+" "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		var sealed, opts string
		if err := rows.Scan(&c.ID, &c.App, &c.Name, &c.URL, &sealed, &opts); err != nil {
			return nil, err
		}
		plain, err := s.box.Open(purpose, sealed)
		if err != nil {
			return nil, err
		}
		var secret credentials
		var o options
		if err := errors.Join(json.Unmarshal([]byte(plain), &secret), json.Unmarshal([]byte(opts), &o)); err != nil {
			return nil, err
		}
		c.APIKey, c.Username, c.Password = secret.APIKey, secret.Username, secret.Password
		c.Category, c.RemotePath, c.LocalPath = o.Category, o.RemotePath, o.LocalPath
		out = append(out, c)
	}
	return out, rows.Err()
}

// List returns every connection, with credentials.
func (s *Store) List() ([]Connection, error) { return s.query("") }

// Get returns one connection.
func (s *Store) Get(id int64) (Connection, error) {
	list, err := s.query("WHERE id=?", id)
	if err != nil {
		return Connection{}, err
	}
	if len(list) == 0 {
		return Connection{}, web.NotFound("Connection not found")
	}
	return list[0], nil
}

func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// Save adds a connection when the ID is zero, and otherwise updates it. Blank
// credentials keep the saved ones.
func (s *Store) Save(c Connection) (int64, error) {
	c.Name, c.Category = strings.TrimSpace(c.Name), strings.TrimSpace(c.Category)
	if c.Name == "" || len(c.Name) > 100 || len(c.Category) > 100 {
		return 0, web.BadRequest("Enter a name of up to 100 characters")
	}
	kind, ok := s.catalog.Get(c.App)
	if !ok {
		return 0, web.BadRequest("Unsupported app")
	}
	base, err := outbound.ParseBase(c.URL)
	if err != nil {
		return 0, web.BadRequest(err.Error())
	}
	c.URL = base.String()
	if c.ID != 0 {
		old, err := s.Get(c.ID)
		if err != nil {
			return 0, err
		}
		blank := c.APIKey == "" && c.Username == "" && c.Password == ""
		// Saved credentials are not sent to a different server.
		if blank && origin(old.URL) != origin(c.URL) && (old.APIKey != "" || old.Password != "") {
			return 0, web.BadRequest("Enter the credentials again when changing the address")
		}
		if c.APIKey == "" {
			c.APIKey = old.APIKey
		}
		if c.Username == "" {
			c.Username = old.Username
		}
		if c.Password == "" {
			c.Password = old.Password
		}
	}
	if _, err := kind.New(c.settings()); err != nil {
		return 0, web.BadRequest(err.Error())
	}
	if c.RemotePath != "" || c.LocalPath != "" {
		if !filepath.IsAbs(c.RemotePath) || !filepath.IsAbs(c.LocalPath) {
			return 0, web.BadRequest("Absolute mapping paths required")
		}
		if _, err := mediafs.Within(s.LocalRoot, c.LocalPath); err != nil {
			return 0, web.BadRequest(err.Error())
		}
	}
	sealed, opts, err := s.encode(c)
	if err != nil {
		return 0, err
	}
	if c.ID == 0 {
		res, err := s.db.Exec("INSERT INTO connections(app,name,url,secrets,options) VALUES(?,?,?,?,?)", c.App, c.Name, c.URL, sealed, opts)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	_, err = s.db.Exec("UPDATE connections SET app=?,name=?,url=?,secrets=?,options=? WHERE id=?", c.App, c.Name, c.URL, sealed, opts, c.ID)
	return c.ID, err
}

// Delete forgets a connection. It changes nothing in the app itself.
func (s *Store) Delete(id int64) error {
	if _, err := s.Get(id); err != nil {
		return err
	}
	if s.BeforeDelete != nil {
		if err := s.BeforeDelete(id); err != nil {
			return err
		}
	}
	_, err := s.db.Exec("DELETE FROM connections WHERE id=?", id)
	return err
}

func (s *Store) enabled(module string) bool { return s.Enabled == nil || s.Enabled(module) }

// Build returns the connector for a connection whose module is on.
func (s *Store) Build(c Connection) (apps.App, error) {
	kind, ok := s.catalog.Get(c.App)
	if !ok {
		return nil, web.Conflict("This app is no longer supported")
	}
	if !s.enabled(kind.Module) {
		return nil, web.Conflict("The " + kind.Module + " module is switched off")
	}
	return kind.New(c.settings())
}

// Client returns the connector and settings for an ID.
func (s *Store) Client(id int64) (apps.App, Connection, error) {
	c, err := s.Get(id)
	if err != nil {
		return nil, c, err
	}
	app, err := s.Build(c)
	return app, c, err
}
