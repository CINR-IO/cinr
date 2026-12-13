package auth

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	"github.com/CINR-IO/cinr/internal/web"
)

const adminPassword = "a-long-admin-password"

func TestFirstVisitCreatesTheAdminOnce(t *testing.T) {
	s, err := New(open(t), false, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureAdmin(""); err != nil {
		t.Fatal(err)
	}
	m := http.NewServeMux()
	s.Public(m)
	post := func(password, confirm string, header map[string]string) *httptest.ResponseRecorder {
		form := url.Values{"password": {password}, "confirm": {confirm}}
		r := httptest.NewRequest("POST", "/welcome", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range header {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		return w
	}
	page := httptest.NewRecorder()
	m.ServeHTTP(page, httptest.NewRequest("GET", "/login", nil))
	if !strings.Contains(page.Body.String(), "Create your account") {
		t.Fatal("no first-visit form")
	}
	for _, c := range []struct {
		name, password, confirm string
		header                  map[string]string
		want                    int
	}{
		{"short", "short", "short", nil, 400},
		{"different", adminPassword, adminPassword + "x", nil, 400},
		{"other site", adminPassword, adminPassword, map[string]string{"Origin": "https://evil.example"}, 403},
		{"cross-site", adminPassword, adminPassword, map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"first create", adminPassword, adminPassword, map[string]string{"Origin": "http://example.com"}, 303},
	} {
		if got := post(c.password, c.confirm, c.header).Code; got != c.want {
			t.Fatalf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	if needed, err := s.NeedsAdmin(); err != nil || needed {
		t.Fatal("account missing", err)
	}
	second := post("another-long-password", "another-long-password", nil)
	if second.Code != 303 || second.Header().Get("Location") != "/login" || len(second.Result().Cookies()) != 0 {
		t.Fatal("second visitor got in", second.Code)
	}
	// A password set later does not replace the account, even a bad one.
	if err := s.EnsureAdmin("short"); err != nil {
		t.Fatal(err)
	}
}

func TestCookieFollowsHTTPSWhenNotConfigured(t *testing.T) {
	for _, c := range []struct {
		proto          string
		detect, secure bool
	}{{"", true, false}, {"https", true, true}, {"http", true, false}, {"https", false, false}} {
		site, s := newSite(t)
		if c.detect {
			s.DetectHTTPS()
		}
		form := url.Values{"username": {"admin"}, "password": {adminPassword}}
		r := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c.proto != "" {
			r.Header.Set("X-Forwarded-Proto", c.proto)
		}
		w := httptest.NewRecorder()
		site.handler.ServeHTTP(w, r)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Secure != c.secure {
			t.Fatalf("proto %q detect %v: cookies %v", c.proto, c.detect, cookies)
		}
	}
}

func TestMain(m *testing.M) {
	cost = bcrypt.MinCost
	os.Exit(m.Run())
}

func open(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

type site struct {
	t       *testing.T
	handler http.Handler
}

func newSite(t *testing.T) (site, *Service) {
	t.Helper()
	s, err := New(open(t), false, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureAdmin(adminPassword); err != nil {
		t.Fatal(err)
	}
	public, private := http.NewServeMux(), http.NewServeMux()
	s.Public(public)
	s.Private(private)
	private.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	public.Handle("/", s.Require(private))
	return site{t, public}, s
}

func (s site) do(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w
}

func (s site) token(name, password string) map[string]string {
	w := s.do("POST", "/api/auth/token", `{"username":"`+name+`","password":"`+password+`"}`, nil)
	var v struct{ Token string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		s.t.Fatal("no token", w.Code, w.Body)
	}
	return map[string]string{"Authorization": "Bearer " + v.Token}
}

func TestCookieSessionNeedsActionHeader(t *testing.T) {
	s, _ := newSite(t)
	form := url.Values{"username": {"admin"}, "password": {adminPassword}}.Encode()
	w := s.do("POST", "/login", form, map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if w.Code != 303 || len(w.Result().Cookies()) != 1 {
		t.Fatal("login failed", w.Code)
	}
	c := w.Result().Cookies()[0]
	cookie := map[string]string{"Cookie": c.Name + "=" + c.Value}
	if w := s.do("GET", "/api/me", "", cookie); w.Code != 200 || !strings.Contains(w.Body.String(), `"admin"`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := s.do("POST", "/api/anything", "", cookie); w.Code != 403 {
		t.Fatal("changed without the header", w.Code)
	}
	cookie["X-CINR-Action"] = "edit"
	if w := s.do("POST", "/api/anything", "", cookie); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w := s.do("POST", "/api/logout", "", cookie); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w := s.do("GET", "/api/me", "", cookie); w.Code != 401 {
		t.Fatal("session survived logout", w.Code)
	}
}

func TestRoles(t *testing.T) {
	s, _ := newSite(t)
	admin := s.token("admin", adminPassword)
	for _, role := range []string{Viewer, Customer} {
		w := s.do("POST", "/api/users", `{"name":"`+role+`1","password":"a-long-password-here","role":"`+role+`"}`, admin)
		if w.Code != 204 {
			t.Fatal(w.Code, w.Body)
		}
	}
	viewer, customer := s.token("viewer1", "a-long-password-here"), s.token("customer1", "a-long-password-here")
	if got := s.do("GET", "/api/playlists?owner=nobody", "", admin).Code; got != 404 {
		t.Error("acted for a missing account", got)
	}
	for _, tc := range []struct {
		method, path     string
		viewer, customer int
	}{
		{"GET", "/api/media", 204, 403},
		{"POST", "/api/media", 403, 403},
		{"GET", "/api/connections", 403, 403},
		{"GET", "/api/dashboard", 403, 403},
		{"GET", "/api/users", 403, 403},
		{"PUT", "/api/modules/series", 403, 403},
		{"GET", "/", 204, 204},
		{"POST", "/api/playlists", 204, 204},
		{"GET", "/api/playlists-other", 204, 403},
		{"DELETE", "/api/devices/1", 204, 204},
	} {
		if got := s.do(tc.method, tc.path, "", viewer).Code; got != tc.viewer {
			t.Errorf("viewer %s %s = %d", tc.method, tc.path, got)
		}
		if got := s.do(tc.method, tc.path, "", customer).Code; got != tc.customer {
			t.Errorf("customer %s %s = %d", tc.method, tc.path, got)
		}
	}
	if w := s.do("DELETE", "/api/users/customer1", "", admin); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	if w := s.do("GET", "/api/me", "", customer); w.Code != 401 {
		t.Fatal("token survived account removal", w.Code)
	}
}

func TestTokensBelongToOneAccount(t *testing.T) {
	s, _ := newSite(t)
	admin := s.token("admin", adminPassword)
	s.do("POST", "/api/users", `{"name":"v","password":"a-long-password-here","role":"viewer"}`, admin)
	viewer := s.token("v", "a-long-password-here")
	// Token 1 is the administrator's.
	if w := s.do("DELETE", "/api/tokens/1", "", viewer); w.Code != 404 {
		t.Fatal("removed someone else's token", w.Code)
	}
	if w := s.do("GET", "/api/tokens", "", viewer); strings.Count(w.Body.String(), `"id"`) != 1 {
		t.Fatal(w.Body)
	}
}

func TestPasswordGuessingIsLimited(t *testing.T) {
	s, service := newSite(t)
	// No refill during the test, however slow the machine is.
	service.byIP = web.NewLimiter(10, time.Hour)
	limited := false
	for range 15 {
		w := s.do("POST", "/api/auth/token", `{"username":"admin","password":"wrong"}`, nil)
		if w.Code == 429 {
			limited = true
			break
		}
		if w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	if !limited {
		t.Fatal("never limited")
	}
}

func TestUpgradeKeepsAccounts(t *testing.T) {
	db := open(t)
	for _, q := range []string{
		"CREATE TABLE accounts (name TEXT PRIMARY KEY, hash BLOB NOT NULL, role TEXT NOT NULL CHECK(role IN ('admin','viewer')))",
		"INSERT INTO accounts VALUES('old','x','viewer')",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := New(db, false, func(string) {}); err != nil {
			t.Fatal(err)
		}
	}
	var role string
	if err := db.QueryRow("SELECT role FROM accounts WHERE name='old'").Scan(&role); err != nil || role != Viewer {
		t.Fatal(role, err)
	}
	if _, err := db.Exec("INSERT INTO accounts VALUES('c','x','customer')"); err != nil {
		t.Fatal(err)
	}
}

func TestPairingLinkSurvivesSignIn(t *testing.T) {
	for code, want := range map[string]string{
		"ABCD-EFGH":            "/link?code=ABCD-EFGH",
		"abcdefgh":             "/link?code=abcdefgh",
		"":                     "/",
		"//evil.example":       "/",
		`ABCD-EFGH"><script>`:  "/",
		"ABCD-EFGH&next=/api/": "/",
	} {
		if got := afterLogin(code); got != want {
			t.Errorf("%q led to %q", code, got)
		}
	}
}
