package pairing

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/web"
)

// MediaServer is a server a person's TVs should show. It holds no login: each
// TV signs in to the server itself.
type MediaServer struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

const maxServers = 10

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

func (s *Service) servers(owner string) ([]MediaServer, error) {
	rows, err := s.db.Query("SELECT id,kind,name,url FROM media_servers WHERE owner=? ORDER BY id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediaServer{}
	for rows.Next() {
		var m MediaServer
		if err := rows.Scan(&m.ID, &m.Kind, &m.Name, &m.URL); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) saveServer(owner string, m MediaServer) error {
	m.Name = strings.TrimSpace(m.Name)
	u, err := url.Parse(strings.TrimSpace(m.URL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(m.URL) > 2048 {
		return web.BadRequest("Enter the server's http or https address")
	}
	if m.Name == "" || len(m.Name) > 100 {
		return web.BadRequest("Enter a name of up to 100 characters")
	}
	if m.Kind != "silo" && m.Kind != "jellyfin" && m.Kind != "emby" {
		return web.BadRequest("Choose Silo, Jellyfin or Emby")
	}
	m.URL = strings.TrimRight(u.String(), "/")
	if m.ID != 0 {
		res, err := s.db.Exec("UPDATE media_servers SET kind=?,name=?,url=? WHERE id=? AND owner=?", m.Kind, m.Name, m.URL, m.ID, owner)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return web.NotFound("Server not found")
		}
		return nil
	}
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM media_servers WHERE owner=?", owner).Scan(&count); err != nil {
		return err
	}
	if count >= maxServers {
		return web.Conflict("An account can have up to 10 media servers")
	}
	_, err = s.db.Exec("INSERT INTO media_servers(owner,kind,name,url) VALUES(?,?,?,?)", owner, m.Kind, m.Name, m.URL)
	return err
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
	m.HandleFunc("GET /api/media-servers", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.servers(livetv.Owner(r))
	}))
	m.HandleFunc("POST /api/media-servers", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v MediaServer
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.saveServer(livetv.Owner(r), v)
	}))
	m.HandleFunc("DELETE /api/media-servers/{id}", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return nil, s.remove("DELETE FROM media_servers WHERE id=? AND owner=?", livetv.Owner(r), r)
	}))
}
