// Package web holds the small HTTP helpers shared by the API packages.
package web

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Error carries an HTTP status with a message that is safe to show a user.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Errorf-style constructors for the common cases.
func BadRequest(msg string) error { return &Error{http.StatusBadRequest, msg} }
func NotFound(msg string) error   { return &Error{http.StatusNotFound, msg} }
func Conflict(msg string) error   { return &Error{http.StatusConflict, msg} }
func Upstream(err error) error    { return &Error{http.StatusBadGateway, err.Error()} }

// JSON writes v with status 200.
func JSON(w http.ResponseWriter, v any) { Status(w, http.StatusOK, v) }

// Status writes v with the given status.
func Status(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print("write response: ", err)
	}
}

// Fail writes err. Unexpected errors are logged and hidden from the caller.
func Fail(w http.ResponseWriter, err error) {
	var e *Error
	if errors.As(err, &e) {
		http.Error(w, e.Message, e.Status)
		return
	}
	log.Print("request failed: ", err)
	http.Error(w, "Internal error", http.StatusInternalServerError)
}

// Decode reads a JSON body of at most 1 MiB.
func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return BadRequest("Invalid JSON")
	}
	return nil
}

// ID reads a positive numeric path value.
func ID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		return 0, NotFound("Not found")
	}
	return id, nil
}

// Handler adapts a function that returns a value or an error. A nil value
// sends 204.
func Handler(fn func(w http.ResponseWriter, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(w, r)
		switch {
		case err != nil:
			Fail(w, err)
		case v == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			JSON(w, v)
		}
	}
}

// Limiter is a per-key token bucket for sign-in and pairing endpoints.
type Limiter struct {
	mu     sync.Mutex
	burst  float64
	every  time.Duration
	keys   map[string]*bucket
	now    func() time.Time
	maxLen int
}

type bucket struct {
	tokens float64
	seen   time.Time
}

// NewLimiter allows burst requests, then one per interval.
func NewLimiter(burst int, every time.Duration) *Limiter {
	return &Limiter{burst: float64(burst), every: every, keys: map[string]*bucket{}, now: time.Now, maxLen: 10000}
}

// Allow takes one token from key's bucket.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.keys[key]
	if b == nil {
		if len(l.keys) >= l.maxLen {
			l.prune(now)
			if len(l.keys) >= l.maxLen {
				return false
			}
		}
		b = &bucket{tokens: l.burst, seen: now}
		l.keys[key] = b
	}
	b.tokens = min(l.burst, b.tokens+float64(now.Sub(b.seen))/float64(l.every))
	b.seen = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// prune drops buckets that have had time to refill.
func (l *Limiter) prune(now time.Time) {
	full := time.Duration(l.burst) * l.every
	for k, b := range l.keys {
		if now.Sub(b.seen) >= full {
			delete(l.keys, k)
		}
	}
}

// HTTPS reports whether the visitor reached CINR over HTTPS, directly or through
// a reverse proxy. Use it only to tighten what that same visitor receives (a
// Secure cookie, an https link): the header can be sent by anyone.
func HTTPS(r *http.Request) bool {
	proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(proto), "https")
}

// ClientIP is the connecting address. Forwarding headers are not trusted.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
