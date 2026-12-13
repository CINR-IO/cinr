// Package modules holds the switches that decide which parts of CINR are on.
package modules

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/CINR-IO/cinr/internal/web"
)

// Mode is how a module runs.
type Mode string

const (
	// Off hides the module.
	Off Mode = "off"
	// Connected manages apps that are installed separately.
	Connected Mode = "connected"
	// Builtin uses CINR's own features.
	Builtin Mode = "builtin"
)

// Module IDs.
const (
	Series     = "series"
	Movies     = "movies"
	Comics     = "comics"
	Audiobooks = "audiobooks"
	Downloads  = "downloads"
	Management = "management"
	Players    = "players"
	LiveTV     = "livetv"
	VPN        = "vpn"
)

// Module is one switchable area.
type Module struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Mode  Mode   `json:"mode"`
	Modes []Mode `json:"modes"`
}

// The defaults keep what an existing install already does.
var defaults = []Module{
	{Series, "Series", Builtin, []Mode{Off, Connected, Builtin}},
	{Movies, "Movies", Builtin, []Mode{Off, Connected, Builtin}},
	{Comics, "Comics", Off, []Mode{Off, Connected}},
	{Audiobooks, "Audiobooks", Off, []Mode{Off, Connected}},
	{Downloads, "Downloads and indexers", Connected, []Mode{Off, Connected}},
	{Management, "Library management", Off, []Mode{Off, Connected}},
	{Players, "Media players", Connected, []Mode{Off, Connected}},
	{LiveTV, "Live TV", Builtin, []Mode{Off, Builtin}},
	{VPN, "VPN for live TV", Off, []Mode{Off, Builtin}},
}

const key = "modules"

// Registry is the saved set of switches. It is read into memory once, so
// checking a module never waits for the database.
type Registry struct {
	db    *sql.DB
	mu    sync.RWMutex
	saved map[string]Mode
}

// Load reads the switches from the settings table.
func Load(db *sql.DB) (*Registry, error) {
	r := &Registry{db: db, saved: map[string]Mode{}}
	var raw string
	err := db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	return r, json.Unmarshal([]byte(raw), &r.saved)
}

// All lists every module with its current mode.
func (r *Registry) All() []Module {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := slices.Clone(defaults)
	for i := range out {
		if m, ok := r.saved[out[i].ID]; ok && slices.Contains(out[i].Modes, m) {
			out[i].Mode = m
		}
	}
	return out
}

// Mode reports one module's mode. Unknown modules are off.
func (r *Registry) Mode(id string) Mode {
	for _, m := range r.All() {
		if m.ID == id {
			return m.Mode
		}
	}
	return Off
}

// Enabled reports whether a module is on in any mode.
func (r *Registry) Enabled(id string) bool { return r.Mode(id) != Off }

// Set changes and saves one module's mode.
func (r *Registry) Set(id string, mode Mode) error {
	i := slices.IndexFunc(defaults, func(m Module) bool { return m.ID == id })
	if i < 0 {
		return web.NotFound("Unknown module")
	}
	if !slices.Contains(defaults[i].Modes, mode) {
		return web.BadRequest("That module does not have this mode")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next := map[string]Mode{id: mode}
	for k, v := range r.saved {
		if k != id {
			next[k] = v
		}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err := r.db.Exec("INSERT INTO settings VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, string(raw)); err != nil {
		return err
	}
	r.saved = next
	return nil
}

// Register adds the module routes. Changing a mode is for administrators,
// which the auth layer enforces.
func (r *Registry) Register(m *http.ServeMux, audit func(string)) {
	m.HandleFunc("GET /api/modules", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		return r.All(), nil
	}))
	m.HandleFunc("PUT /api/modules/{id}", web.Handler(func(w http.ResponseWriter, req *http.Request) (any, error) {
		var v struct {
			Mode Mode `json:"mode"`
		}
		if err := web.Decode(w, req, &v); err != nil {
			return nil, err
		}
		if err := r.Set(req.PathValue("id"), v.Mode); err != nil {
			return nil, err
		}
		audit("module " + req.PathValue("id") + " set to " + string(v.Mode))
		return nil, nil
	}))
}
