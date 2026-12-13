// Package auth owns accounts, web sessions, API tokens and the check that runs
// in front of every private route.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/CINR-IO/cinr/internal/web"
)

// Roles.
const (
	// Admin can do everything.
	Admin = "admin"
	// Viewer can look at the library and manage their own TVs and playlists.
	Viewer = "viewer"
	// Customer can only manage their own TVs and playlists.
	Customer = "customer"
)

// Cookie is the name of the web session cookie.
const Cookie = "cinr_session"

// cost is the bcrypt work factor. Tests lower it.
var cost = 12

const (
	sessionLife = 24 * time.Hour
	tokenLife   = 365 * 24 * time.Hour
	tokenPrefix = "cinr_"
)

// Secret returns a new random value with 256 bits.
func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Digest is how secrets are stored and looked up.
func Digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// User is the signed-in account.
type User struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type contextKey struct{}

// From returns the account making the request.
func From(r *http.Request) User {
	u, _ := r.Context().Value(contextKey{}).(User)
	return u
}

// With attaches an account to a request. Tests use it.
func With(r *http.Request, u User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), contextKey{}, u))
}

// Service holds the account database.
type Service struct {
	db           *sql.DB
	audit        func(string)
	secureCookie bool
	// cookieFollowsRequest marks the cookie Secure whenever sign-in used HTTPS.
	cookieFollowsRequest bool
	byIP, byName         *web.Limiter
	unknownHash          []byte
	removalChecks        []func(tx *sql.Tx, name string) error
}

// New prepares the tables and upgrades older ones.
func New(db *sql.DB, secureCookie bool, audit func(string)) (*Service, error) {
	if err := schema(db); err != nil {
		return nil, err
	}
	// Compared against when a name does not exist, so that both cases take the
	// same time.
	hash, err := bcrypt.GenerateFromPassword([]byte(Secret()), cost)
	if err != nil {
		return nil, err
	}
	return &Service{
		db: db, audit: audit, secureCookie: secureCookie, unknownHash: hash,
		byIP:   web.NewLimiter(10, time.Second),
		byName: web.NewLimiter(20, 500*time.Millisecond),
	}, nil
}

// DetectHTTPS is for installs that do not say whether they are behind HTTPS.
func (s *Service) DetectHTTPS() { s.cookieFollowsRequest = true }

// OnRemove adds cleanup that runs when an account is deleted.
func (s *Service) OnRemove(fn func(tx *sql.Tx, name string) error) {
	s.removalChecks = append(s.removalChecks, fn)
}

const accountsTable = `(name TEXT PRIMARY KEY, hash BLOB NOT NULL, role TEXT NOT NULL CHECK(role IN ('admin','viewer','customer')))`

func schema(db *sql.DB) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS accounts ` + accountsTable,
		`CREATE TABLE IF NOT EXISTS account_sessions (token TEXT PRIMARY KEY, name TEXT NOT NULL, expires INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS api_tokens (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, label TEXT NOT NULL, token TEXT NOT NULL UNIQUE, created INTEGER NOT NULL, expires INTEGER NOT NULL)`,
		`DELETE FROM account_sessions WHERE expires < unixepoch()`,
		`DELETE FROM api_tokens WHERE expires < unixepoch()`,
	} {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	// Older installs only allow two roles, and SQLite cannot change a CHECK.
	var definition string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='accounts'").Scan(&definition); err != nil {
		return err
	}
	if strings.Contains(definition, "'customer'") {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TABLE accounts_new ` + accountsTable,
		`INSERT INTO accounts_new SELECT name,hash,role FROM accounts`,
		`DROP TABLE accounts`,
		`ALTER TABLE accounts_new RENAME TO accounts`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// NeedsAdmin reports whether nobody has created the first account yet.
func (s *Service) NeedsAdmin() (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT count(*) FROM accounts WHERE name='admin'").Scan(&n)
	return n == 0, err
}

// createAdmin makes the first administrator from a password typed in the
// browser. It reports false if there already is one, so two visitors cannot
// both claim an install.
func (s *Service) createAdmin(password string) (bool, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return false, err
	}
	res, err := s.db.Exec("INSERT OR IGNORE INTO accounts VALUES('admin',?,'admin')", hash)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func validPassword(password string) bool {
	return len(password) >= 16 && len(password) <= 72 && password != "replace-with-a-long-random-password"
}

// EnsureAdmin creates the first administrator from the given password if there
// is none. With no password the first visitor creates the account instead. It
// reads the older single-user table when upgrading.
func (s *Service) EnsureAdmin(password string) error {
	if _, err := s.db.Exec("CREATE TABLE IF NOT EXISTS users (name TEXT PRIMARY KEY, hash BLOB NOT NULL)"); err != nil {
		return err
	}
	var hash []byte
	err := s.db.QueryRow("SELECT hash FROM users WHERE name='admin'").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		if needed, err := s.NeedsAdmin(); err != nil || !needed || password == "" {
			return err
		}
		if !validPassword(password) {
			return errors.New("set unique CINR_PASSWORD (16–72 bytes)")
		}
		if hash, err = bcrypt.GenerateFromPassword([]byte(password), cost); err != nil {
			return err
		}
		if _, err = s.db.Exec("INSERT INTO users VALUES('admin',?)", hash); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR IGNORE INTO accounts VALUES('admin',?,'admin')", hash)
	return err
}

// check verifies a password, limiting attempts by address and by name.
func (s *Service) check(r *http.Request, name, password string) error {
	if !s.byIP.Allow(web.ClientIP(r)) || !s.byName.Allow(name) {
		return &web.Error{Status: http.StatusTooManyRequests, Message: "Retry shortly"}
	}
	var hash []byte
	err := s.db.QueryRow("SELECT hash FROM accounts WHERE name=?", name).Scan(&hash)
	if err != nil {
		hash = s.unknownHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil {
		return &web.Error{Status: http.StatusUnauthorized, Message: "Invalid login"}
	}
	return nil
}

func (s *Service) lookup(r *http.Request) (user User, bearer bool, err error) {
	query := "SELECT a.name,a.role FROM account_sessions s JOIN accounts a ON a.name=s.name WHERE s.token=? AND s.expires>?"
	var secret string
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		secret, bearer = strings.TrimPrefix(header, "Bearer "), true
		query = "SELECT a.name,a.role FROM api_tokens s JOIN accounts a ON a.name=s.name WHERE s.token=? AND s.expires>?"
	} else {
		cookie, err := r.Cookie(Cookie)
		if err != nil {
			return user, false, err
		}
		secret = cookie.Value
	}
	err = s.db.QueryRow(query, Digest(secret), time.Now().Unix()).Scan(&user.Name, &user.Role)
	return user, bearer, err
}

// under reports whether path is one of the prefixes or below one.
func under(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

var (
	// Every account manages its own items under these, and the handlers filter
	// by owner.
	selfService = []string{"/api/playlists", "/api/devices", "/api/pair", "/api/media-servers", "/api/tokens", "/api/logout"}
	// Only administrators may even read these.
	adminOnly = []string{
		"/api/search-automation", "/api/indexers", "/api/download-clients", "/api/migration",
		"/api/users", "/api/metadata", "/api/audit", "/api/backup", "/api/backups",
		"/api/apps", "/api/connections", "/api/dashboard", "/api/folders", "/api/vpn",
	}
)

func allowed(role, method, path string) bool {
	if role == Admin || under(path, selfService) {
		return true
	}
	reading := method == http.MethodGet || method == http.MethodHead
	if !reading || under(path, adminOnly) {
		return false
	}
	if role == Viewer {
		return true
	}
	// Customers get the web app's files and their own details, nothing else.
	return !strings.HasPrefix(path, "/api/") || path == "/api/me"
}

// Require lets a request through only for a signed-in account whose role
// allows it.
func (s *Service) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, bearer, err := s.lookup(r)
		if err != nil {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
			} else {
				// A TV's QR code survives signing in.
				to := "/login"
				if code := r.URL.Query().Get("code"); r.URL.Path == "/link" && pairCode.MatchString(code) {
					to += "?code=" + code
				}
				http.Redirect(w, r, to, http.StatusSeeOther)
			}
			return
		}
		// Browsers send cookies by themselves, so a change needs a header that
		// another site cannot add. Tokens are only sent on purpose.
		mutating := r.Method != http.MethodGet && r.Method != http.MethodHead
		if mutating && !bearer && r.Header.Get("X-CINR-Action") == "" {
			http.Error(w, "Invalid request", http.StatusForbidden)
			return
		}
		if !allowed(user.Role, r.Method, r.URL.Path) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		// Administrators may set things up for another account.
		if other := r.URL.Query().Get("owner"); other != "" && user.Role == Admin {
			var n int
			if err := s.db.QueryRow("SELECT count(*) FROM accounts WHERE name=?", other).Scan(&n); err != nil || n != 1 {
				http.Error(w, "Account not found", http.StatusNotFound)
				return
			}
		}
		next.ServeHTTP(w, With(r, user))
	})
}
