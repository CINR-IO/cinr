package pairing

import (
	"net/http"

	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/web"
)

func (s *Service) devices(owner string) ([]Device, error) {
	rows, err := s.db.Query(deviceColumns+" WHERE owner=? ORDER BY id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Owner, &d.Name, &d.Platform, &d.Created, &d.Seen); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// remove deletes one of an account's rows.
func (s *Service) remove(query, owner string, r *http.Request) error {
	id, err := web.ID(r, "id")
	if err != nil {
		return err
	}
	res, err := s.db.Exec(query, id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return web.NotFound("Not found")
	}
	return nil
}

// Private adds the routes for signed-in people. The auth layer must be in
// front.
func (s *Service) Private(m *http.ServeMux) {
	m.HandleFunc("GET /api/pair/{code}", web.Handler(s.show))
	m.HandleFunc("POST /api/pair/approve", web.Handler(s.decide(true)))
	m.HandleFunc("POST /api/pair/deny", web.Handler(s.decide(false)))
	m.HandleFunc("GET /api/devices", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.devices(livetv.Owner(r))
	}))
	m.HandleFunc("POST /api/devices/{id}", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := web.ID(r, "id")
		if err != nil {
			return nil, err
		}
		var v struct {
			Name string `json:"name"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		if label(v.Name, "") == "" {
			return nil, web.BadRequest("Enter a name")
		}
		res, err := s.db.Exec("UPDATE devices SET name=? WHERE id=? AND owner=?", label(v.Name, ""), id, livetv.Owner(r))
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, web.NotFound("Not found")
		}
		return nil, nil
	}))
	m.HandleFunc("DELETE /api/devices/{id}", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := s.remove("DELETE FROM devices WHERE id=? AND owner=?", livetv.Owner(r), r); err != nil {
			return nil, err
		}
		s.audit("TV removed for " + livetv.Owner(r))
		return nil, nil
	}))
}
