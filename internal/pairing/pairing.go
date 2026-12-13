// Package pairing signs TVs in with a short code, and serves paired TVs.
//
// A TV asks for a code and shows it, with a QR code of the link. The person
// opens the link on a phone or computer, signs in and approves. The TV then
// receives its own token. This follows the OAuth device flow (RFC 8628).
package pairing

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/CINR-IO/cinr/internal/auth"
	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/web"
)

const (
	codeLife   = 10 * time.Minute
	interval   = 5 * time.Second
	maxPending = 500
	maxDevices = 25

	tokenPrefix = "cinrtv_"
	// No letters or digits that look alike on a TV across the room.
	alphabet = "BCDFGHJKLMNPQRSTVWXZ23456789"
)

type pending struct {
	name, platform string
	address        string
	userCode       string
	owner          string
	denied         bool
	expires        time.Time
	polled         time.Time
}

// Service holds paired devices. Codes waiting for approval are kept in memory,
// so a restart only means asking the TV for a new one.
type Service struct {
	db        *sql.DB
	playlists *livetv.Service
	publicURL string
	audit     func(string)
	now       func() time.Time

	// LiveTV reports whether the live TV module is on.
	LiveTV func() bool
	// Relay gives a TV its own link for an address on a playlist that goes
	// through a VPN. Without it such channels have no address at all.
	Relay func(base string, device, playlist int64, upstream string) string
	// Catalogue reports whether CINR runs series or films itself.
	Catalogue func() (series, movies bool)

	mu      sync.Mutex
	codes   map[string]*pending // by digest of the device code
	starts  *web.Limiter
	guesses *web.Limiter
}

// New prepares the tables. publicURL is the address people reach CINR on; the
// request's own host is used when it is empty.
func New(db *sql.DB, playlists *livetv.Service, publicURL string, audit func(string)) (*Service, error) {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS devices(id INTEGER PRIMARY KEY AUTOINCREMENT, owner TEXT NOT NULL, name TEXT NOT NULL, platform TEXT NOT NULL, token TEXT NOT NULL, created INTEGER NOT NULL, seen INTEGER NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS devices_token ON devices(token)`,
		`CREATE TABLE IF NOT EXISTS media_servers(id INTEGER PRIMARY KEY AUTOINCREMENT, owner TEXT NOT NULL, kind TEXT NOT NULL, name TEXT NOT NULL, url TEXT NOT NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			return nil, err
		}
	}
	return &Service{
		db: db, playlists: playlists, publicURL: strings.TrimRight(publicURL, "/"), audit: audit, now: time.Now,
		codes:  map[string]*pending{},
		starts: web.NewLimiter(6, 20*time.Second), guesses: web.NewLimiter(10, 3*time.Second),
	}, nil
}

// RemoveOwner unpairs an account's TVs when the account is deleted.
func (s *Service) RemoveOwner(tx *sql.Tx, owner string) error {
	s.mu.Lock()
	for _, p := range s.codes {
		if p.owner == owner {
			p.owner, p.denied = "", true
		}
	}
	s.mu.Unlock()
	for _, q := range []string{"DELETE FROM devices WHERE owner=?", "DELETE FROM media_servers WHERE owner=?"} {
		if _, err := tx.Exec(q, owner); err != nil {
			return err
		}
	}
	return nil
}

func userCode() string {
	out := make([]byte, 0, 9)
	b := make([]byte, 1)
	for len(out) < 9 {
		if len(out) == 4 {
			out = append(out, '-')
			continue
		}
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		// Discard the top of the range so every letter is equally likely.
		if int(b[0]) < 256-256%len(alphabet) {
			out = append(out, alphabet[int(b[0])%len(alphabet)])
		}
	}
	return string(out)
}

// clean accepts a code typed in any case, with or without the dash.
func clean(code string) string {
	code = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	if len(code) != 8 {
		return ""
	}
	return code[:4] + "-" + code[4:]
}

func label(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	if len(s) > 60 {
		s = strings.ToValidUTF8(s[:60], "")
	}
	return s
}

func (s *Service) prune() {
	now := s.now()
	for k, p := range s.codes {
		if now.After(p.expires) {
			delete(s.codes, k)
		}
	}
}

// Code is what a TV shows.
type Code struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	CompleteURI     string `json:"verification_uri_complete"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func (s *Service) address(r *http.Request) string {
	if s.publicURL != "" {
		return s.publicURL
	}
	scheme := "http"
	if web.HTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Service) start(w http.ResponseWriter, r *http.Request) (any, error) {
	if !s.starts.Allow(web.ClientIP(r)) {
		return nil, &web.Error{Status: http.StatusTooManyRequests, Message: "Retry shortly"}
	}
	var v struct {
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if err := web.Decode(w, r, &v); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	if len(s.codes) >= maxPending {
		return nil, &web.Error{Status: http.StatusTooManyRequests, Message: "Too many TVs are waiting to pair"}
	}
	secret, code := auth.Secret(), userCode()
	for s.byUserCode(code) != nil {
		code = userCode()
	}
	s.codes[auth.Digest(secret)] = &pending{name: label(v.Name, "TV"), platform: label(v.Platform, "unknown"), address: web.ClientIP(r), userCode: code, expires: s.now().Add(codeLife)}
	uri := s.address(r) + "/link"
	return Code{secret, code, uri, uri + "?code=" + code, int(codeLife / time.Second), int(interval / time.Second)}, nil
}

// byUserCode needs the lock.
func (s *Service) byUserCode(code string) *pending {
	for _, p := range s.codes {
		if p.userCode == code && s.now().Before(p.expires) {
			return p
		}
	}
	return nil
}

// oauthError is the shape RFC 8628 gives polling TVs.
func oauthError(w http.ResponseWriter, code string) {
	web.Status(w, http.StatusBadRequest, map[string]string{"error": code})
}

// token is polled by the TV until the code is approved.
func (s *Service) token(w http.ResponseWriter, r *http.Request) {
	var v struct {
		DeviceCode string `json:"device_code"`
	}
	if err := web.Decode(w, r, &v); err != nil {
		web.Fail(w, err)
		return
	}
	key := auth.Digest(v.DeviceCode)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	p := s.codes[key]
	switch {
	case p == nil:
		oauthError(w, "expired_token")
		return
	case p.denied:
		delete(s.codes, key)
		oauthError(w, "access_denied")
		return
	case s.now().Sub(p.polled) < interval-time.Second:
		p.polled = s.now()
		oauthError(w, "slow_down")
		return
	}
	p.polled = s.now()
	if p.owner == "" {
		oauthError(w, "authorization_pending")
		return
	}
	secret := tokenPrefix + auth.Secret()
	now := s.now().Unix()
	res, err := s.db.Exec("INSERT INTO devices(owner,name,platform,token,created,seen) VALUES(?,?,?,?,?,?)", p.owner, p.name, p.platform, auth.Digest(secret), now, now)
	if err != nil {
		web.Fail(w, err)
		return
	}
	id, _ := res.LastInsertId()
	delete(s.codes, key) // a code works once
	s.audit("TV paired to " + p.owner)
	web.JSON(w, map[string]any{"access_token": secret, "token_type": "Bearer", "device_id": id})
}

// waiting finds a code a signed-in person typed. Attempts are limited so codes
// cannot be searched.
func (s *Service) waiting(r *http.Request, code string) (*pending, error) {
	if !s.guesses.Allow(auth.From(r).Name) {
		return nil, &web.Error{Status: http.StatusTooManyRequests, Message: "Retry shortly"}
	}
	p := s.byUserCode(clean(code))
	if p == nil || p.owner != "" || p.denied {
		return nil, web.NotFound("That code is not valid or has expired")
	}
	return p, nil
}

func (s *Service) show(_ http.ResponseWriter, r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.waiting(r, r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": p.name, "platform": p.platform, "address": p.address, "expires_in": int(p.expires.Sub(s.now()) / time.Second)}, nil
}

func (s *Service) decide(approve bool) func(http.ResponseWriter, *http.Request) (any, error) {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v struct {
			Code string `json:"user_code"`
			Name string `json:"name"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		owner := livetv.Owner(r)
		var count int
		if err := s.db.QueryRow("SELECT count(*) FROM devices WHERE owner=?", owner).Scan(&count); err != nil {
			return nil, err
		}
		if approve && count >= maxDevices {
			return nil, web.Conflict("Remove a TV before adding another")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		p, err := s.waiting(r, v.Code)
		if err != nil {
			return nil, err
		}
		if approve {
			p.owner, p.name = owner, label(v.Name, p.name)
		} else {
			p.denied = true
		}
		return nil, nil
	}
}

// Device is a paired TV.
type Device struct {
	ID       int64  `json:"id"`
	Owner    string `json:"-"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Created  int64  `json:"created"`
	Seen     int64  `json:"seen"`
}

const deviceColumns = "SELECT id,owner,name,platform,created,seen FROM devices"

var errUnpaired = errors.New("not paired")

func (s *Service) device(r *http.Request) (Device, error) {
	var d Device
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(secret, tokenPrefix) {
		return d, errUnpaired
	}
	err := s.db.QueryRow(deviceColumns+" WHERE token=?", auth.Digest(secret)).Scan(&d.ID, &d.Owner, &d.Name, &d.Platform, &d.Created, &d.Seen)
	if errors.Is(err, sql.ErrNoRows) {
		return d, errUnpaired
	}
	// Record activity, but not on every request.
	if now := s.now().Unix(); err == nil && now-d.Seen > 300 {
		_, err = s.db.Exec("UPDATE devices SET seen=? WHERE id=?", now, d.ID)
	}
	return d, err
}
