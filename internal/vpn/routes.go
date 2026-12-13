package vpn

import (
	"net/http"
	"time"

	"github.com/CINR-IO/cinr/internal/web"
)

// Register adds the profile routes. They are for administrators only.
func (s *Service) Register(m *http.ServeMux, audit func(string)) {
	tests := web.NewLimiter(5, 10*time.Second)
	byID := func(pattern string, fn func(w http.ResponseWriter, r *http.Request, id int64) (any, error)) {
		m.HandleFunc(pattern, web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
			id, err := web.ID(r, "id")
			if err != nil {
				return nil, err
			}
			return fn(w, r, id)
		}))
	}
	m.HandleFunc("GET /api/vpn", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		return s.List()
	}))
	m.HandleFunc("POST /api/vpn", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v struct {
			Name   string `json:"name"`
			Config string `json:"config"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		id, err := s.Add(v.Name, v.Config)
		if err != nil {
			return nil, err
		}
		audit("VPN location added")
		return map[string]int64{"id": id}, nil
	}))
	byID("POST /api/vpn/{id}", func(w http.ResponseWriter, r *http.Request, id int64) (any, error) {
		var v struct {
			Name string `json:"name"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.Rename(id, v.Name)
	})
	byID("DELETE /api/vpn/{id}", func(_ http.ResponseWriter, _ *http.Request, id int64) (any, error) {
		if err := s.Delete(id); err != nil {
			return nil, err
		}
		audit("VPN location removed")
		return nil, nil
	})
	byID("POST /api/vpn/{id}/test", func(_ http.ResponseWriter, r *http.Request, id int64) (any, error) {
		if !tests.Allow("test") {
			return nil, &web.Error{Status: http.StatusTooManyRequests, Message: "Wait a moment before testing again"}
		}
		return s.Test(r.Context(), id)
	})
}
