// Package apptest provides a fake app server for connector tests.
package apptest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/CINR-IO/cinr/internal/apps"
)

// Call is one request the fake received.
type Call struct {
	Method string
	Path   string
	Query  string
	Body   string
	Header http.Header
}

// Server records calls and answers from a route table.
type Server struct {
	mu    sync.Mutex
	calls []Call
	URL   string
}

// Calls returns the requests received so far.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// Last returns the most recent request.
func (s *Server) Last() Call {
	calls := s.Calls()
	if len(calls) == 0 {
		return Call{}
	}
	return calls[len(calls)-1]
}

// Settings points a connector at the fake.
func (s *Server) Settings() apps.Settings {
	return apps.Settings{URL: s.URL, APIKey: "key", Username: "user", Password: "pass"}
}

// New starts a fake. Routes map "METHOD /path" to a JSON answer; anything else
// is a 404.
func New(t *testing.T, routes map[string]string) *Server {
	t.Helper()
	return NewFunc(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		body, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, body)
	})
}

// NewFunc starts a fake with a custom handler.
func NewFunc(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, body string)) *Server {
	t.Helper()
	s := &Server{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.calls = append(s.calls, Call{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()})
		s.mu.Unlock()
		handle(w, r, string(body))
	}))
	t.Cleanup(ts.Close)
	s.URL = ts.URL
	return s
}
