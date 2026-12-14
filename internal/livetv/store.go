// Package livetv holds each account's playlists and serves their channels and
// guide to the web app and to paired TVs.
package livetv

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/CINR-IO/cinr/internal/outbound"
	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/web"
)

// Playlist kinds.
const (
	M3U    = "m3u"
	Xtream = "xtream"
)

const (
	maxPlaylists = 10
	refreshEvery = 12 * time.Hour
)

// Playlist is a summary. The address and password are never sent back.
type Playlist struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	Host           string `json:"host"`
	Username       string `json:"username,omitempty"`
	Channels       int    `json:"channels"`
	Streams        int    `json:"streams"`
	Movies         int    `json:"movies"`
	Series         int    `json:"series"`
	MaxConnections int    `json:"max_connections,omitempty"`
	HasGuide       bool   `json:"has_guide"`
	Refreshed      int64  `json:"refreshed"`
	Error          string `json:"error,omitempty"`
	VPN            int64  `json:"vpn"` // VPN location, 0 for a direct connection
}

// Input creates or changes a playlist. Blank fields keep what is saved.
type Input struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	GuideURL string `json:"guide_url"`
	Format   string `json:"format"`
	// VPN is used when creating, so the first download already goes through it.
	VPN int64 `json:"vpn"`
}

// Service stores playlists.
type Service struct {
	db  *sql.DB
	box *secrets.Box
	now func() time.Time

	// Tunnel returns the way through a VPN location. Without it, a playlist set
	// to use one cannot load.
	Tunnel func(ctx context.Context, location int64) (http.RoundTripper, error)

	// slots limits how many large downloads run at once.
	slots chan struct{}
	mu    sync.Mutex
	busy  map[int64]bool
	// Unpacked film and series lists, and what providers said about titles.
	cache   map[int64]cachedCatalogue
	details map[string]cachedDetails
}

// New prepares the table.
func New(db *sql.DB, box *secrets.Box) (*Service, error) {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS playlists(
		id INTEGER PRIMARY KEY AUTOINCREMENT, owner TEXT NOT NULL, name TEXT NOT NULL, kind TEXT NOT NULL,
		source TEXT NOT NULL, trusted INTEGER NOT NULL, choices TEXT NOT NULL DEFAULT '{}',
		streams TEXT NOT NULL DEFAULT '', guide BLOB,
		channel_count INTEGER NOT NULL DEFAULT 0, stream_count INTEGER NOT NULL DEFAULT 0,
		max_connections INTEGER NOT NULL DEFAULT 0, refreshed INTEGER NOT NULL DEFAULT 0,
		error TEXT NOT NULL DEFAULT '')`)
	if err != nil {
		return nil, err
	}
	// Added after the first release.
	var has int
	if err = db.QueryRow("SELECT count(*) FROM pragma_table_info('playlists') WHERE name='guide_channels'").Scan(&has); err != nil {
		return nil, err
	}
	if has == 0 {
		// Zero makes the next pass reload, which fills the new column.
		if _, err = db.Exec("ALTER TABLE playlists ADD COLUMN guide_channels BLOB; UPDATE playlists SET refreshed=0"); err != nil {
			return nil, err
		}
	}
	if err = db.QueryRow("SELECT count(*) FROM pragma_table_info('playlists') WHERE name='vpn'").Scan(&has); err != nil {
		return nil, err
	}
	if has == 0 {
		if _, err = db.Exec("ALTER TABLE playlists ADD COLUMN vpn INTEGER NOT NULL DEFAULT 0"); err != nil {
			return nil, err
		}
	}
	if err = db.QueryRow("SELECT count(*) FROM pragma_table_info('playlists') WHERE name='vod'").Scan(&has); err != nil {
		return nil, err
	}
	if has == 0 {
		// Zero makes the next pass reload, which finds the films and series.
		if _, err = db.Exec(`ALTER TABLE playlists ADD COLUMN vod TEXT NOT NULL DEFAULT '';
			ALTER TABLE playlists ADD COLUMN vod_loaded INTEGER NOT NULL DEFAULT 0;
			ALTER TABLE playlists ADD COLUMN movie_count INTEGER NOT NULL DEFAULT 0;
			ALTER TABLE playlists ADD COLUMN series_count INTEGER NOT NULL DEFAULT 0;
			UPDATE playlists SET refreshed=0`); err != nil {
			return nil, err
		}
	}
	if _, err = db.Exec(watchingTable); err != nil {
		return nil, err
	}
	return &Service{db: db, box: box, now: time.Now, slots: make(chan struct{}, 2), busy: map[int64]bool{},
		cache: map[int64]cachedCatalogue{}, details: map[string]cachedDetails{}}, nil
}

// RemoveOwner deletes an account's playlists with the account.
func (s *Service) RemoveOwner(tx *sql.Tx, owner string) error {
	_, err := tx.Exec("DELETE FROM watching WHERE owner=?; DELETE FROM playlists WHERE owner=?", owner, owner)
	return err
}

const (
	sourcePurpose  = "playlist-source"
	streamsPurpose = "playlist-streams"
)

func (s *Service) source(sealed string) (source, error) {
	var out source
	plain, err := s.box.Open(sourcePurpose, sealed)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal([]byte(plain), &out)
}

const summary = "SELECT id,name,kind,source,channel_count,stream_count,max_connections,guide IS NOT NULL,refreshed,error,vpn,movie_count,series_count FROM playlists"

func (s *Service) query(where string, args ...any) ([]Playlist, error) {
	rows, err := s.db.Query(summary+" "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Playlist{}
	for rows.Next() {
		var p Playlist
		var sealed string
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &sealed, &p.Channels, &p.Streams, &p.MaxConnections, &p.HasGuide, &p.Refreshed, &p.Error, &p.VPN, &p.Movies, &p.Series); err != nil {
			return nil, err
		}
		src, err := s.source(sealed)
		if err != nil {
			return nil, err
		}
		if u, err := url.Parse(src.URL); err == nil {
			p.Host = u.Host
		}
		if p.Kind == Xtream {
			p.Username = src.Username
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// List returns an account's playlists.
func (s *Service) List(owner string) ([]Playlist, error) { return s.query("WHERE owner=?", owner) }

// Get returns one playlist if the account owns it.
func (s *Service) Get(owner string, id int64) (Playlist, error) {
	list, err := s.query("WHERE owner=? AND id=?", owner, id)
	if err != nil {
		return Playlist{}, err
	}
	if len(list) == 0 {
		return Playlist{}, web.NotFound("Playlist not found")
	}
	return list[0], nil
}

// apply merges input into a saved source and checks the result.
func apply(kind string, saved source, in Input) (source, error) {
	out := saved
	if in.URL != "" {
		u, ok := webURL(strings.TrimSpace(in.URL))
		if !ok || len(in.URL) > 4096 {
			return out, web.BadRequest("Enter an http or https address")
		}
		// A saved password is not sent to a different server.
		if old, ok := webURL(saved.URL); ok && !strings.EqualFold(old.Host, u.Host) {
			if kind == Xtream && in.Password == "" {
				return out, web.BadRequest("Enter the password again when changing the address")
			}
			out.GuideURL = ""
		}
		out.URL = u.String()
		if kind == Xtream {
			// People paste the whole get.php link, so keep only the server.
			u.RawQuery, u.Fragment, u.User = "", "", nil
			u.Path = strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/get.php"), "/player_api.php")
			u.RawPath = ""
			out.URL = u.String()
		}
	}
	if in.Username != "" {
		out.Username = in.Username
	}
	if in.Password != "" {
		out.Password = in.Password
	}
	if in.GuideURL != "" {
		if _, ok := webURL(in.GuideURL); !ok || len(in.GuideURL) > 4096 {
			return out, web.BadRequest("Enter an http or https guide address")
		}
		out.GuideURL = in.GuideURL
	}
	if in.Format != "" {
		if in.Format != "ts" && in.Format != "m3u8" {
			return out, web.BadRequest("Choose the ts or m3u8 format")
		}
		out.Format = in.Format
	}
	if out.URL == "" {
		return out, web.BadRequest("Enter the playlist address")
	}
	if kind == Xtream && (out.Username == "" || out.Password == "") {
		return out, web.BadRequest("Enter the username and password")
	}
	return out, nil
}

// Create adds a playlist and loads it. A load failure is kept on the playlist
// so it can be corrected. Trusted means an administrator supplied the address,
// which lets it be on the local network.
func (s *Service) Create(ctx context.Context, owner string, in Input, trusted bool) (Playlist, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 100 {
		return Playlist{}, web.BadRequest("Enter a name of up to 100 characters")
	}
	if in.Kind != M3U && in.Kind != Xtream {
		return Playlist{}, web.BadRequest("Choose an M3U or Xtream playlist")
	}
	src, err := apply(in.Kind, source{}, in)
	if err != nil {
		return Playlist{}, err
	}
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM playlists WHERE owner=?", owner).Scan(&count); err != nil {
		return Playlist{}, err
	}
	if count >= maxPlaylists {
		return Playlist{}, web.Conflict("An account can have up to 10 playlists")
	}
	sealed, err := s.seal(src)
	if err != nil {
		return Playlist{}, err
	}
	res, err := s.db.Exec("INSERT INTO playlists(owner,name,kind,source,trusted,vpn) VALUES(?,?,?,?,?,?)", owner, name, in.Kind, sealed, trusted, in.VPN)
	if err != nil {
		return Playlist{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Playlist{}, err
	}
	s.tryRefresh(ctx, id)
	return s.Get(owner, id)
}

func (s *Service) seal(src source) (string, error) {
	raw, err := json.Marshal(src)
	if err != nil {
		return "", err
	}
	return s.box.Seal(sourcePurpose, string(raw))
}

// Update changes a playlist and reloads it.
func (s *Service) Update(ctx context.Context, owner string, id int64, in Input, trusted bool) (Playlist, error) {
	var kind, name, sealed string
	var wasTrusted bool
	err := s.db.QueryRow("SELECT kind,name,source,trusted FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&kind, &name, &sealed, &wasTrusted)
	if errors.Is(err, sql.ErrNoRows) {
		return Playlist{}, web.NotFound("Playlist not found")
	}
	if err != nil {
		return Playlist{}, err
	}
	old, err := s.source(sealed)
	if err != nil {
		return Playlist{}, err
	}
	src, err := apply(kind, old, in)
	if err != nil {
		return Playlist{}, err
	}
	if n := strings.TrimSpace(in.Name); n != "" && len(n) <= 100 {
		name = n
	}
	// Trust follows whoever supplied the address.
	if in.URL != "" || in.GuideURL != "" {
		wasTrusted = trusted
	}
	if sealed, err = s.seal(src); err != nil {
		return Playlist{}, err
	}
	if _, err := s.db.Exec("UPDATE playlists SET name=?,source=?,trusted=? WHERE id=?", name, sealed, wasTrusted, id); err != nil {
		return Playlist{}, err
	}
	s.tryRefresh(ctx, id)
	return s.Get(owner, id)
}

// Delete removes a playlist.
func (s *Service) Delete(owner string, id int64) error {
	res, err := s.db.Exec("DELETE FROM playlists WHERE id=? AND owner=?", id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return web.NotFound("Playlist not found")
	}
	s.forget(id)
	_, err = s.db.Exec("DELETE FROM watching WHERE playlist=?", id)
	return err
}

// forget drops what is held in memory about a playlist.
func (s *Service) forget(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, id)
	clear(s.details)
}

func pack(v any) ([]byte, error) {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if err := json.NewEncoder(z).Encode(v); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func unpack(data []byte, v any) error {
	if len(data) == 0 {
		return nil
	}
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer z.Close()
	return json.NewDecoder(io.LimitReader(z, 1<<30)).Decode(v)
}

// SetVPN chooses how a playlist is reached, then reloads it that way.
func (s *Service) SetVPN(ctx context.Context, owner string, id, location int64) (Playlist, error) {
	res, err := s.db.Exec("UPDATE playlists SET vpn=? WHERE id=? AND owner=?", location, id, owner)
	if err != nil {
		return Playlist{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Playlist{}, web.NotFound("Playlist not found")
	}
	s.tryRefresh(ctx, id)
	return s.Get(owner, id)
}

// UsingVPN names the playlists set to a VPN location.
func (s *Service) UsingVPN(location int64) ([]string, error) {
	rows, err := s.db.Query("SELECT name FROM playlists WHERE vpn=? ORDER BY id", location)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// Route is how a playlist's provider is reached: nil for a direct connection.
// A VPN that cannot be used is an error, never a direct connection instead.
func (s *Service) Route(ctx context.Context, location int64) (http.RoundTripper, error) {
	if location == 0 {
		return nil, nil
	}
	if s.Tunnel == nil {
		return nil, errors.New("this playlist needs a VPN, and none is available")
	}
	return s.Tunnel(ctx, location)
}

// load downloads a playlist and its guide.
func (s *Service) load(ctx context.Context, kind string, src source, via route, picked []string) (streams []entry, vod catalogue, connections int, guide map[string][]Programme, directory []guideChannel, vodErr, guideErr, err error) {
	guideURL, guideVia := src.GuideURL, via
	switch kind {
	case Xtream:
		if streams, connections, err = fetchXtream(ctx, src, via); err != nil {
			return
		}
		// Live TV still loads when the films and series do not.
		vod, vodErr = fetchXtreamVOD(ctx, src, via)
		if guideURL == "" {
			guideURL = src.endpoint("/xmltv.php", nil)
		}
	default:
		var body io.ReadCloser
		if body, err = open(ctx, src.URL, via); err != nil {
			return
		}
		var listed string
		streams, vod, listed, err = parseM3U(body)
		body.Close()
		if err != nil {
			return
		}
		if guideURL == "" && listed != "" {
			guideURL = listed
			// An address found inside the file is less trusted than one a
			// person typed, unless it is the same server.
			a, ok1 := webURL(listed)
			b, ok2 := webURL(src.URL)
			if !ok1 || !ok2 || !strings.EqualFold(a.Host, b.Host) {
				guideVia.reach = outbound.Public
			}
		}
	}
	wanted := map[string]bool{}
	for _, e := range streams {
		if e.GuideID != "" {
			wanted[strings.ToLower(e.GuideID)] = true
		}
	}
	for _, id := range picked {
		wanted[id] = true
	}
	names := map[string]bool{}
	for _, g := range group(streams, choices{}) {
		if name := plain(g.Name); name != "" {
			names[name] = true
		}
	}
	if guideURL == "" {
		return
	}
	body, openErr := open(ctx, guideURL, guideVia)
	if openErr != nil {
		guideErr = openErr
		return
	}
	defer body.Close()
	guide, directory, guideErr = parseGuide(body, wanted, names, s.now())
	return
}

func (s *Service) claim(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[id] {
		return false
	}
	s.busy[id] = true
	return true
}

func (s *Service) release(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.busy, id)
}

// Refresh reloads one playlist. A failure keeps the channels already stored.
func (s *Service) Refresh(ctx context.Context, id int64) error {
	if !s.claim(id) {
		return web.Conflict("This playlist is already refreshing")
	}
	defer s.release(id)
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	var kind, sealed, rawChoices string
	var trusted bool
	var location int64
	if err := s.db.QueryRow("SELECT kind,source,trusted,choices,vpn FROM playlists WHERE id=?", id).Scan(&kind, &sealed, &trusted, &rawChoices, &location); err != nil {
		return err
	}
	src, err := s.source(sealed)
	if err != nil {
		return err
	}
	reach := outbound.Public
	if trusted {
		reach = outbound.Network
	}
	var before choices
	if err := json.Unmarshal([]byte(rawChoices), &before); err != nil {
		return err
	}
	var picked []string
	for _, v := range before.Channels {
		if v.Guide != "" {
			picked = append(picked, v.Guide)
		}
	}
	var streams []entry
	var connections int
	var guide map[string][]Programme
	var directory []guideChannel
	var guideErr, vodErr error
	var vod catalogue
	tunnel, err := s.Route(ctx, location)
	if err == nil {
		streams, vod, connections, guide, directory, vodErr, guideErr, err = s.load(ctx, kind, src, route{reach, tunnel}, picked)
	}
	if err == nil && len(streams) == 0 && len(vod.Movies) == 0 && len(vod.Series) == 0 {
		err = errors.New("no channels, films or series were found")
	}
	if err != nil {
		_, dbErr := s.db.Exec("UPDATE playlists SET error=?,refreshed=? WHERE id=?", err.Error(), s.now().Unix(), id)
		return errors.Join(web.Upstream(err), dbErr)
	}
	var c choices
	if err := json.Unmarshal([]byte(rawChoices), &c); err != nil {
		return err
	}
	packed, err := pack(streams)
	if err != nil {
		return err
	}
	blob, err := s.box.Seal(streamsPurpose, string(packed))
	if err != nil {
		return err
	}
	var problems []string
	if vodErr != nil {
		problems = append(problems, "Channels loaded, but the films and series failed: "+vodErr.Error())
	}
	if guideErr != nil {
		problems = append(problems, "Channels loaded, but the guide failed: "+guideErr.Error())
	}
	query, args := "UPDATE playlists SET streams=?,channel_count=?,stream_count=?,max_connections=?,refreshed=?,error=?", []any{blob, len(group(streams, c)), len(streams), connections, s.now().Unix(), strings.Join(problems, " ")}
	// Keep the old films and series when the new ones failed.
	if vodErr == nil {
		packedVOD, err := pack(vod)
		if err != nil {
			return err
		}
		sealedVOD, err := s.box.Seal(vodPurpose, string(packedVOD))
		if err != nil {
			return err
		}
		query, args = query+",vod=?,vod_loaded=?,movie_count=?,series_count=?", append(args, sealedVOD, s.now().UnixNano(), len(vod.Movies), len(vod.Series))
	}
	// Keep the old guide when the new one failed.
	if guideErr == nil {
		var data []byte
		if len(guide) > 0 {
			if data, err = pack(guide); err != nil {
				return err
			}
		}
		var list []byte
		if len(directory) > 0 {
			if list, err = pack(directory); err != nil {
				return err
			}
		}
		query, args = query+",guide=?,guide_channels=?", append(args, data, list)
	}
	_, err = s.db.Exec(query+" WHERE id=?", append(args, id)...)
	s.forget(id)
	return err
}

// tryRefresh leaves any failure on the playlist for the owner to see.
func (s *Service) tryRefresh(ctx context.Context, id int64) {
	var known *web.Error
	if err := s.Refresh(ctx, id); err != nil && !errors.As(err, &known) {
		log.Print("playlist refresh failed: ", err)
	}
}

// RefreshDue reloads playlists that have not been loaded lately.
func (s *Service) RefreshDue(ctx context.Context) error {
	rows, err := s.db.Query("SELECT id FROM playlists WHERE refreshed<? ORDER BY refreshed", s.now().Add(-refreshEvery).Unix())
	if err != nil {
		return err
	}
	defer rows.Close()
	var due []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		due = append(due, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, id := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.tryRefresh(ctx, id)
	}
	return nil
}

// data loads the stored channels of a playlist the account owns.
func (s *Service) data(owner string, id int64) (source, []entry, choices, error) {
	var sealed, blob, raw string
	var c choices
	err := s.db.QueryRow("SELECT source,streams,choices FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&sealed, &blob, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return source{}, nil, c, web.NotFound("Playlist not found")
	}
	if err != nil {
		return source{}, nil, c, err
	}
	src, err := s.source(sealed)
	if err != nil {
		return src, nil, c, err
	}
	plain, err := s.box.Open(streamsPurpose, blob)
	if err != nil {
		return src, nil, c, err
	}
	var streams []entry
	if err := unpack([]byte(plain), &streams); err != nil {
		return src, nil, c, err
	}
	return src, streams, c, json.Unmarshal([]byte(raw), &c)
}

// Guide returns listings between two times, by guide ID.
func (s *Service) Guide(owner string, id int64, from, to time.Time) (map[string][]Programme, error) {
	var data []byte
	err := s.db.QueryRow("SELECT guide FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, web.NotFound("Playlist not found")
	}
	if err != nil {
		return nil, err
	}
	all := map[string][]Programme{}
	if err := unpack(data, &all); err != nil {
		return nil, err
	}
	for id, list := range all {
		kept := list[:0]
		for _, p := range list {
			if p.Stop > from.Unix() && p.Start < to.Unix() {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			delete(all, id)
		} else {
			all[id] = kept
		}
	}
	return all, nil
}
