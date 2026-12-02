package main

import (
	"database/sql"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"regexp"
)

var accountName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")

func checkAccount(db *sql.DB, name, password string) bool {
	var h []byte
	if db.QueryRow("SELECT hash FROM accounts WHERE name=?", name).Scan(&h) != nil {
		return false
	}
	return bcrypt.CompareHashAndPassword(h, []byte(password)) == nil
}
func registerAccounts(m *http.ServeMux, db *sql.DB, audit func(string)) {
	m.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		rows, e := db.Query("SELECT name,role FROM accounts ORDER BY name")
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer rows.Close()
		out := []map[string]string{}
		for rows.Next() {
			var n, role string
			if rows.Scan(&n, &role) == nil {
				out = append(out, map[string]string{"name": n, "role": role})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	m.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var v struct{ Name, Password, Role string }
		if json.NewDecoder(r.Body).Decode(&v) != nil || !accountName.MatchString(v.Name) || v.Name == "admin" || len(v.Password) < 16 || len(v.Password) > 72 || (v.Role != "admin" && v.Role != "viewer") {
			http.Error(w, "Invalid account", 400)
			return
		}
		h, e := bcrypt.GenerateFromPassword([]byte(v.Password), 12)
		if e != nil {
			http.Error(w, "Hash error", 500)
			return
		}
		tx, e := db.Begin()
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer tx.Rollback()
		if _, e = tx.Exec("INSERT INTO accounts VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET hash=excluded.hash,role=excluded.role", v.Name, h, v.Role); e == nil {
			_, e = tx.Exec("DELETE FROM account_sessions WHERE name=?", v.Name)
		}
		if e != nil || tx.Commit() != nil {
			http.Error(w, "Database error", 500)
			return
		}
		audit("account updated: " + v.Name)
		w.WriteHeader(204)
	})
	m.HandleFunc("DELETE /api/users/{name}", func(w http.ResponseWriter, r *http.Request) {
		n := r.PathValue("name")
		if n == "admin" {
			http.Error(w, "Protected administrator", 400)
			return
		}
		tx, e := db.Begin()
		if e != nil {
			http.Error(w, "Database error", 500)
			return
		}
		defer tx.Rollback()
		if _, e = tx.Exec("DELETE FROM account_sessions WHERE name=?", n); e == nil {
			_, e = tx.Exec("DELETE FROM accounts WHERE name=?", n)
		}
		if e != nil || tx.Commit() != nil {
			http.Error(w, "Database error", 500)
			return
		}
		audit("account removed: " + n)
		w.WriteHeader(204)
	})
}
