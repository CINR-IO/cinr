package auth

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/CINR-IO/cinr/internal/web"
)

var accountName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")

const loginPage = `<!doctype html><meta name="viewport" content="width=device-width"><title>CINR login</title><h1>cinr.</h1><form method="post"><label>Username <input name="username" value="admin" required></label><label>Password <input type="password" name="password" required></label><button>Sign in</button></form>`

// Public adds the routes that work without being signed in.
func (s *Service) Public(m *http.ServeMux) {
	m.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(loginPage))
	})
	m.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			web.Fail(w, web.BadRequest("Invalid login"))
			return
		}
		name := r.PostForm.Get("username")
		if err := s.check(r, name, r.PostForm.Get("password")); err != nil {
			web.Fail(w, err)
			return
		}
		secret := Secret()
		if _, err := s.db.Exec("INSERT INTO account_sessions VALUES (?,?,?)", Digest(secret), name, time.Now().Add(sessionLife).Unix()); err != nil {
			web.Fail(w, err)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: Cookie, Value: secret, Path: "/", HttpOnly: true, Secure: s.secureCookie, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife / time.Second)})
		s.audit("login")
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	// Phone, tablet and other apps sign in here and keep the token.
	m.HandleFunc("POST /api/auth/token", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Label    string `json:"label"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		if err := s.check(r, v.Username, v.Password); err != nil {
			return nil, err
		}
		label := strings.TrimSpace(v.Label)
		if label == "" || len(label) > 100 {
			label = "App"
		}
		secret, expires := tokenPrefix+Secret(), time.Now().Add(tokenLife).Unix()
		if _, err := s.db.Exec("INSERT INTO api_tokens(name,label,token,created,expires) VALUES(?,?,?,?,?)", v.Username, label, Digest(secret), time.Now().Unix(), expires); err != nil {
			return nil, err
		}
		s.audit("app token issued to " + v.Username)
		return map[string]any{"token": secret, "expires": expires}, nil
	}))
}

type tokenInfo struct {
	ID      int64  `json:"id"`
	Label   string `json:"label"`
	Created int64  `json:"created"`
	Expires int64  `json:"expires"`
}

// Private adds the routes for signed-in accounts. Require must be in front.
func (s *Service) Private(m *http.ServeMux) {
	m.HandleFunc("GET /api/me", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return From(r), nil
	}))
	m.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(Cookie); err == nil {
			if _, err := s.db.Exec("DELETE FROM account_sessions WHERE token=?", Digest(c.Value)); err != nil {
				web.Fail(w, err)
				return
			}
		}
		if secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			if _, err := s.db.Exec("DELETE FROM api_tokens WHERE token=?", Digest(secret)); err != nil {
				web.Fail(w, err)
				return
			}
		}
		http.SetCookie(w, &http.Cookie{Name: Cookie, Path: "/", MaxAge: -1, HttpOnly: true})
		s.audit("logout")
		w.WriteHeader(http.StatusNoContent)
	})
	m.HandleFunc("GET /api/tokens", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		rows, err := s.db.Query("SELECT id,label,created,expires FROM api_tokens WHERE name=? ORDER BY id", From(r).Name)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []tokenInfo{}
		for rows.Next() {
			var t tokenInfo
			if err := rows.Scan(&t.ID, &t.Label, &t.Created, &t.Expires); err != nil {
				return nil, err
			}
			out = append(out, t)
		}
		return out, rows.Err()
	}))
	m.HandleFunc("DELETE /api/tokens/{id}", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		id, err := web.ID(r, "id")
		if err != nil {
			return nil, err
		}
		res, err := s.db.Exec("DELETE FROM api_tokens WHERE id=? AND name=?", id, From(r).Name)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, web.NotFound("Not found")
		}
		return nil, nil
	}))
	m.HandleFunc("GET /api/users", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		rows, err := s.db.Query("SELECT name,role FROM accounts ORDER BY name")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []User{}
		for rows.Next() {
			var u User
			if err := rows.Scan(&u.Name, &u.Role); err != nil {
				return nil, err
			}
			out = append(out, u)
		}
		return out, rows.Err()
	}))
	m.HandleFunc("POST /api/users", web.Handler(s.saveUser))
	m.HandleFunc("DELETE /api/users/{name}", web.Handler(s.removeUser))
}

// saveUser creates or resets an account, and signs it out everywhere.
func (s *Service) saveUser(w http.ResponseWriter, r *http.Request) (any, error) {
	var v struct {
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := web.Decode(w, r, &v); err != nil {
		return nil, err
	}
	validRole := v.Role == Admin || v.Role == Viewer || v.Role == Customer
	if !accountName.MatchString(v.Name) || v.Name == "admin" || len(v.Password) < 16 || len(v.Password) > 72 || !validRole {
		return nil, web.BadRequest("Invalid account")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(v.Password), cost)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, step := range []struct {
		query string
		args  []any
	}{
		{"INSERT INTO accounts VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET hash=excluded.hash,role=excluded.role", []any{v.Name, hash, v.Role}},
		{"DELETE FROM account_sessions WHERE name=?", []any{v.Name}},
		{"DELETE FROM api_tokens WHERE name=?", []any{v.Name}},
	} {
		if _, err := tx.Exec(step.query, step.args...); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.audit("account updated: " + v.Name)
	return nil, nil
}

func (s *Service) removeUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if name == "admin" {
		return nil, web.BadRequest("Protected administrator")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, clean := range s.removalChecks {
		if err := clean(tx, name); err != nil {
			return nil, err
		}
	}
	for _, q := range []string{"DELETE FROM account_sessions WHERE name=?", "DELETE FROM api_tokens WHERE name=?", "DELETE FROM accounts WHERE name=?"} {
		if _, err := tx.Exec(q, name); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.audit("account removed: " + name)
	return nil, nil
}
