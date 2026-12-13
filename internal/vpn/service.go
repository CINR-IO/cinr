package vpn

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/web"
)

const (
	maxProfiles = 50
	purpose     = "vpn-profile"
)

// Profile is one uploaded location. The keys are never sent back.
type Profile struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Server    string   `json:"server"`
	Playlists []string `json:"playlists"`
}

// Result is what a test found.
type Result struct {
	IP      string `json:"ip"`
	Country string `json:"country,omitempty"`
	Millis  int64  `json:"millis"`
}

// Service keeps the uploaded profiles and their running tunnels.
type Service struct {
	db  *sql.DB
	box *secrets.Box

	// Enabled reports whether the module is on. Unset means it is.
	Enabled func() bool
	// UsedBy names the playlists that go through a profile.
	UsedBy func(id int64) ([]string, error)
	// checkURL answers with the address a request came from.
	checkURL string

	mu      sync.Mutex
	tunnels map[int64]*tunnel
}

// New prepares the table.
func New(db *sql.DB, box *secrets.Box) (*Service, error) {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS vpn_profiles(
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, config TEXT NOT NULL)`)
	return &Service{db: db, box: box, checkURL: "https://www.cloudflare.com/cdn-cgi/trace", tunnels: map[int64]*tunnel{}}, err
}

func (s *Service) config(id int64) (config, error) {
	var sealed string
	err := s.db.QueryRow("SELECT config FROM vpn_profiles WHERE id=?", id).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return config{}, web.NotFound("That VPN location no longer exists")
	}
	if err != nil {
		return config{}, err
	}
	text, err := s.box.Open(purpose, sealed)
	if err != nil {
		return config{}, err
	}
	return parse(text)
}

// List returns every profile.
func (s *Service) List() ([]Profile, error) {
	rows, err := s.db.Query("SELECT id,name FROM vpn_profiles ORDER BY name,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		c, err := s.config(out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Server, out[i].Playlists = c.host(), []string{}
		if s.UsedBy != nil {
			if out[i].Playlists, err = s.UsedBy(out[i].ID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// Exists reports whether a profile can be chosen.
func (s *Service) Exists(id int64) error {
	_, err := s.config(id)
	return err
}

func label(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 {
		return "", web.BadRequest("Enter a name of up to 60 characters")
	}
	return name, nil
}

// Add stores an uploaded file under a name, encrypted.
func (s *Service) Add(name, text string) (int64, error) {
	name, err := label(name)
	if err != nil {
		return 0, err
	}
	if _, err := parse(text); err != nil {
		return 0, err
	}
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM vpn_profiles").Scan(&count); err != nil {
		return 0, err
	}
	if count >= maxProfiles {
		return 0, web.Conflict("Remove a location before adding another")
	}
	sealed, err := s.box.Seal(purpose, text)
	if err != nil {
		return 0, err
	}
	res, err := s.db.Exec("INSERT INTO vpn_profiles(name,config) VALUES(?,?)", name, sealed)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Rename changes what a location is called.
func (s *Service) Rename(id int64, name string) error {
	name, err := label(name)
	if err != nil {
		return err
	}
	res, err := s.db.Exec("UPDATE vpn_profiles SET name=? WHERE id=?", name, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return web.NotFound("That VPN location no longer exists")
	}
	return nil
}

// Delete removes a location nothing uses. A playlist is never moved to the
// home connection behind its owner's back.
func (s *Service) Delete(id int64) error {
	if s.UsedBy != nil {
		used, err := s.UsedBy(id)
		if err != nil {
			return err
		}
		if len(used) > 0 {
			return web.Conflict("Change these playlists first: " + strings.Join(used, ", "))
		}
	}
	res, err := s.db.Exec("DELETE FROM vpn_profiles WHERE id=?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return web.NotFound("That VPN location no longer exists")
	}
	s.drop(id)
	return nil
}

// Transport sends requests through a location, starting its tunnel if needed.
// Any failure is returned: there is no falling back to a direct connection.
func (s *Service) Transport(ctx context.Context, id int64) (http.RoundTripper, error) {
	if s.Enabled != nil && !s.Enabled() {
		return nil, web.Conflict("The VPN module is switched off, and this playlist is set to use it")
	}
	if t := s.running(id); t != nil {
		return t.transport, nil
	}
	c, err := s.config(id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	t, err := open(ctx, c)
	if err != nil {
		return nil, web.Upstream(err)
	}
	// Starting one looks a name up, so it is done without holding the lock.
	s.mu.Lock()
	defer s.mu.Unlock()
	if first := s.tunnels[id]; first != nil {
		t.close()
		return first.transport, nil
	}
	s.tunnels[id] = t
	return t.transport, nil
}

func (s *Service) running(id int64) *tunnel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tunnels[id]
}

// drop stops a tunnel, so the next use starts afresh.
func (s *Service) drop(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.tunnels[id]; t != nil {
		t.close()
		delete(s.tunnels, id)
	}
}

// Test connects through a location and reports the address others see.
func (s *Service) Test(ctx context.Context, id int64) (Result, error) {
	via, err := s.Transport(ctx, id)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.checkURL, nil)
	if err != nil {
		return Result{}, err
	}
	failed := web.Upstream(errors.New("nothing came back through the VPN; check the file and that the location is still valid"))
	start := time.Now()
	res, err := via.RoundTrip(req)
	if err != nil {
		// The VPN server may have moved, so look it up again next time.
		s.drop(id)
		return Result{}, failed
	}
	defer res.Body.Close()
	out := Result{Millis: time.Since(start).Milliseconds()}
	lines := bufio.NewScanner(io.LimitReader(res.Body, 4096))
	for lines.Scan() {
		if v, ok := strings.CutPrefix(lines.Text(), "ip="); ok {
			out.IP = v
		}
		if v, ok := strings.CutPrefix(lines.Text(), "loc="); ok {
			out.Country = v
		}
	}
	if res.StatusCode != http.StatusOK || out.IP == "" {
		return Result{}, failed
	}
	return out, nil
}

// Close stops every tunnel.
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, t := range s.tunnels {
		t.close()
		delete(s.tunnels, id)
	}
}
