package livetv

// Films and series: the on-demand part of a playlist.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/outbound"
	"github.com/CINR-IO/cinr/internal/web"
)

// Kinds of on-demand title.
const (
	Movie  = "movie"
	Series = "series"
)

const (
	vodPurpose  = "playlist-vod"
	maxEpisodes = 300_000
	// No one series is longer than this.
	maxSeriesEpisodes = 10_000
	maxPage           = 100
	detailsLife       = time.Hour
	maxDetails        = 200
	// A title watched this far through is finished.
	finishedAt = 0.93
)

// video is a film or a series as stored. Xtream ones have no URL because it is
// built from the login when a TV asks for it.
type video struct {
	ID       string    `json:"i"`
	Name     string    `json:"n"`
	Category string    `json:"c,omitempty"`
	Poster   string    `json:"p,omitempty"`
	Year     string    `json:"y,omitempty"`
	Rating   string    `json:"r,omitempty"`
	Plot     string    `json:"d,omitempty"`
	Genre    string    `json:"g,omitempty"`
	Added    int64     `json:"a,omitempty"`
	URL      string    `json:"u,omitempty"`
	Ext      string    `json:"x,omitempty"`
	Episodes []episode `json:"e,omitempty"` // known from an M3U list
}

type episode struct {
	ID       string `json:"i"`
	Name     string `json:"n,omitempty"`
	Season   int    `json:"s"`
	Number   int    `json:"e"`
	URL      string `json:"u,omitempty"`
	Ext      string `json:"x,omitempty"`
	Plot     string `json:"d,omitempty"`
	Duration int    `json:"l,omitempty"`
}

type catalogue struct {
	Movies []video `json:"m,omitempty"`
	Series []video `json:"s,omitempty"`
}

func (c catalogue) of(kind string) []video {
	if kind == Series {
		return c.Series
	}
	return c.Movies
}

// Title is a film or series in a list.
type Title struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Poster   string `json:"poster,omitempty"`
	Year     string `json:"year,omitempty"`
	Rating   string `json:"rating,omitempty"`
}

func (v video) title() Title {
	return Title{ID: v.ID, Name: v.Name, Category: v.Category, Poster: v.Poster, Year: v.Year, Rating: v.Rating}
}

// Titles is one page of a list.
type Titles struct {
	Total int     `json:"total"`
	Items []Title `json:"items"`
}

// Shelf is one category and how much is in it.
type Shelf struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Library is what a playlist offers on demand.
type Library struct {
	Movies struct {
		Total      int     `json:"total"`
		Categories []Shelf `json:"categories"`
	} `json:"movies"`
	Series struct {
		Total      int     `json:"total"`
		Categories []Shelf `json:"categories"`
	} `json:"series"`
}

// Film is everything about one film, including what to play.
type Film struct {
	Title
	Plot     string `json:"plot,omitempty"`
	Genre    string `json:"genre,omitempty"`
	Duration int    `json:"duration,omitempty"` // seconds
	URL      string `json:"url"`
	Position int    `json:"position,omitempty"` // seconds watched
}

// Episode is one playable part of a series.
type Episode struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Season   int    `json:"season"`
	Number   int    `json:"number"`
	Plot     string `json:"plot,omitempty"`
	Duration int    `json:"duration,omitempty"`
	URL      string `json:"url"`
	Position int    `json:"position,omitempty"`
	Watched  bool   `json:"watched,omitempty"`
}

// Show is a series with its episodes in order.
type Show struct {
	Title
	Plot     string    `json:"plot,omitempty"`
	Genre    string    `json:"genre,omitempty"`
	Episodes []Episode `json:"episodes"`
	// Next is the episode to carry on with, if any has been watched.
	Next string `json:"next,omitempty"`
}

// Progress is how far someone has got.
type Progress struct {
	Kind     string `json:"kind"`
	Item     string `json:"item"`
	Episode  string `json:"episode"`
	Position int    `json:"position"`
	Duration int    `json:"duration"`
}

// Resume is something to carry on watching.
type Resume struct {
	Title
	Kind     string `json:"kind"`
	Episode  string `json:"episode,omitempty"`
	Position int    `json:"position"`
	Duration int    `json:"duration"`
}

var (
	episodeName = regexp.MustCompile(`(?i)^(.*?)[\s._\-|:]*\bS(\d{1,2})[\s._-]?E(\d{1,4})\b[\s._\-|:]*(.*)$`)
	yearName    = regexp.MustCompile(`[(\[]((?:19|20)\d\d)[)\]]\s*$`)
	extension   = regexp.MustCompile(`^[a-z0-9]{1,5}$`)
)

func hashID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// vodBuilder sorts the on-demand lines of an M3U list into films and series.
type vodBuilder struct {
	out      catalogue
	shows    map[string]int
	seen     map[string]int
	episodes int
}

func (b *vodBuilder) add(e entry, u *url.URL) {
	if b.shows == nil {
		b.shows, b.seen = map[string]int{}, map[string]int{}
	}
	m := episodeName.FindStringSubmatch(e.Name)
	if m == nil && !strings.Contains(strings.ToLower(u.Path), "/series/") {
		if len(b.out.Movies) >= maxStreams {
			return
		}
		key := e.Name + "\x00" + e.Category
		b.seen[key]++
		v := video{ID: hashID("m", key, strconv.Itoa(b.seen[key])), Name: e.Name, Category: e.Category, Poster: e.Logo, URL: e.URL}
		if y := yearName.FindStringSubmatch(e.Name); y != nil {
			v.Year = y[1]
		}
		b.out.Movies = append(b.out.Movies, v)
		return
	}
	if b.episodes >= maxEpisodes {
		return
	}
	name, season, number, rest := e.Name, 1, 0, ""
	if m != nil {
		name, rest = strings.TrimSpace(m[1]), strings.TrimSpace(m[4])
		season, _ = strconv.Atoi(m[2])
		number, _ = strconv.Atoi(m[3])
		if name == "" {
			name = e.Name
		}
	}
	key := strings.ToLower(name) + "\x00" + e.Category
	i, ok := b.shows[key]
	if !ok {
		if len(b.out.Series) >= maxStreams {
			return
		}
		i = len(b.out.Series)
		b.shows[key] = i
		b.out.Series = append(b.out.Series, video{ID: hashID("s", key), Name: name, Category: e.Category, Poster: e.Logo})
	}
	show := &b.out.Series[i]
	if number == 0 {
		number = len(show.Episodes) + 1
	}
	b.episodes++
	// Another copy of the same episode still gets its own ID.
	b.seen[show.ID+"\x00"+e.Name]++
	show.Episodes = append(show.Episodes, episode{ID: hashID("e", show.ID, e.Name, strconv.Itoa(b.seen[show.ID+"\x00"+e.Name])), Name: rest, Season: season, Number: number, URL: e.URL})
}

func (b *vodBuilder) done() catalogue {
	for i := range b.out.Series {
		order(b.out.Series[i].Episodes)
	}
	return b.out
}

func order(list []episode) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Season != list[j].Season {
			return list[i].Season < list[j].Season
		}
		return list[i].Number < list[j].Number
	})
}

func number(t text) int {
	n, _ := strconv.ParseFloat(string(t), 64)
	if n < 0 || n > 1<<31 {
		return 0
	}
	return int(n)
}

func rating(t text) string {
	n, err := strconv.ParseFloat(string(t), 64)
	if err != nil || n <= 0 || n > 10 {
		return ""
	}
	return strconv.FormatFloat(n, 'f', 1, 64)
}

func ext(t text) string {
	v := strings.ToLower(strings.TrimPrefix(string(t), "."))
	if !extension.MatchString(v) {
		return "mp4"
	}
	return v
}

func year(dates ...text) string {
	for _, d := range dates {
		if len(d) >= 4 {
			if n, err := strconv.Atoi(string(d[:4])); err == nil && n > 1880 && n < 2100 {
				return string(d[:4])
			}
		}
	}
	return ""
}

func (s source) action(name string, extra ...string) string {
	q := url.Values{"action": {name}}
	if len(extra) == 2 {
		q.Set(extra[0], extra[1])
	}
	return s.endpoint("/player_api.php", q)
}

func xtreamNames(ctx context.Context, s source, via route, action string) (map[text]string, error) {
	var categories []struct {
		ID   text `json:"category_id"`
		Name text `json:"category_name"`
	}
	if err := getJSON(ctx, s.action(action), via, &categories); err != nil {
		return nil, err
	}
	names := map[text]string{}
	for _, c := range categories {
		names[c.ID] = string(c.Name)
	}
	return names, nil
}

// fetchXtreamVOD reads the films and series. Episodes are asked for one series
// at a time, when someone opens it.
func fetchXtreamVOD(ctx context.Context, s source, via route) (catalogue, error) {
	var out catalogue
	names, err := xtreamNames(ctx, s, via, "get_vod_categories")
	if err != nil {
		return out, err
	}
	var films []struct {
		Name     text `json:"name"`
		ID       text `json:"stream_id"`
		Icon     text `json:"stream_icon"`
		Rating   text `json:"rating"`
		Added    text `json:"added"`
		Category text `json:"category_id"`
		Ext      text `json:"container_extension"`
	}
	if err := getJSON(ctx, s.action("get_vod_streams"), via, &films); err != nil {
		return out, err
	}
	for _, f := range films[:min(len(films), maxStreams)] {
		if f.ID == "" || f.Name == "" {
			continue
		}
		v := video{ID: string(f.ID), Name: string(f.Name), Category: names[f.Category], Poster: string(f.Icon), Rating: rating(f.Rating), Added: int64(number(f.Added)), Ext: ext(f.Ext)}
		if y := yearName.FindStringSubmatch(v.Name); y != nil {
			v.Year = y[1]
		}
		out.Movies = append(out.Movies, v)
	}
	if names, err = xtreamNames(ctx, s, via, "get_series_categories"); err != nil {
		return out, err
	}
	var shows []struct {
		Name     text `json:"name"`
		ID       text `json:"series_id"`
		Cover    text `json:"cover"`
		Plot     text `json:"plot"`
		Genre    text `json:"genre"`
		Rating   text `json:"rating"`
		Released text `json:"releaseDate"`
		Release  text `json:"release_date"`
		Modified text `json:"last_modified"`
		Category text `json:"category_id"`
	}
	if err := getJSON(ctx, s.action("get_series"), via, &shows); err != nil {
		return out, err
	}
	for _, f := range shows[:min(len(shows), maxStreams)] {
		if f.ID == "" || f.Name == "" {
			continue
		}
		out.Series = append(out.Series, video{ID: string(f.ID), Name: string(f.Name), Category: names[f.Category], Poster: string(f.Cover), Plot: clip(string(f.Plot), 2000), Genre: clip(string(f.Genre), 200), Rating: rating(f.Rating), Year: year(f.Released, f.Release), Added: int64(number(f.Modified))})
	}
	return out, nil
}

// videoURL is what a TV plays for an Xtream film or episode.
func (s source) videoURL(folder, id, extension string) string {
	return strings.TrimRight(s.URL, "/") + "/" + folder + "/" + url.PathEscape(s.Username) + "/" + url.PathEscape(s.Password) + "/" + url.PathEscape(id) + "." + extension
}

// vod returns a playlist's on-demand titles. Reading them means decrypting and
// unpacking a large list, so it is kept in memory until the playlist reloads.
func (s *Service) vod(owner string, id int64) (catalogue, error) {
	var blob string
	var refreshed int64
	err := s.db.QueryRow("SELECT vod,vod_loaded FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&blob, &refreshed)
	if errors.Is(err, sql.ErrNoRows) {
		return catalogue{}, web.NotFound("Playlist not found")
	}
	if err != nil || blob == "" {
		return catalogue{}, err
	}
	s.mu.Lock()
	cached, ok := s.cache[id]
	s.mu.Unlock()
	if ok && cached.loaded == refreshed {
		return cached.catalogue, nil
	}
	plain, err := s.box.Open(vodPurpose, blob)
	if err != nil {
		return catalogue{}, err
	}
	var out catalogue
	if err := unpack([]byte(plain), &out); err != nil {
		return out, err
	}
	s.mu.Lock()
	s.cache[id] = cachedCatalogue{refreshed, out}
	s.mu.Unlock()
	return out, nil
}

type cachedCatalogue struct {
	loaded    int64
	catalogue catalogue
}

type cachedDetails struct {
	until time.Time
	film  Film
	show  []episode
	plot  string
	genre string
}

func shelves(list []video) []Shelf {
	index := map[string]int{}
	out := []Shelf{}
	for _, v := range list {
		i, ok := index[v.Category]
		if !ok {
			i = len(out)
			index[v.Category] = i
			out = append(out, Shelf{Name: v.Category})
		}
		out[i].Count++
	}
	return out
}

// Library counts a playlist's films and series by category.
func (s *Service) Library(owner string, id int64) (Library, error) {
	var out Library
	c, err := s.vod(owner, id)
	if err != nil {
		return out, err
	}
	out.Movies.Total, out.Movies.Categories = len(c.Movies), shelves(c.Movies)
	out.Series.Total, out.Series.Categories = len(c.Series), shelves(c.Series)
	return out, nil
}

// Query picks a page of films or series.
type Query struct {
	Category *string
	Search   string
	Newest   bool
	Offset   int
	Limit    int
}

// Titles lists films or series a page at a time: playlists hold far more than a
// TV can take at once.
func (s *Service) Titles(owner string, id int64, kind string, q Query) (Titles, error) {
	out := Titles{Items: []Title{}}
	c, err := s.vod(owner, id)
	if err != nil {
		return out, err
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	var matched []video
	for _, v := range c.of(kind) {
		if (q.Category == nil || v.Category == *q.Category) && (search == "" || strings.Contains(strings.ToLower(v.Name), search)) {
			matched = append(matched, v)
		}
	}
	if q.Newest {
		slices.SortStableFunc(matched, func(a, b video) int { return int(b.Added - a.Added) })
	}
	out.Total = len(matched)
	limit := q.Limit
	if limit <= 0 || limit > maxPage {
		limit = maxPage
	}
	for i := max(q.Offset, 0); i < len(matched) && len(out.Items) < limit; i++ {
		out.Items = append(out.Items, matched[i].title())
	}
	return out, nil
}

func (s *Service) find(owner string, id int64, kind, item string) (video, error) {
	c, err := s.vod(owner, id)
	if err != nil {
		return video{}, err
	}
	for _, v := range c.of(kind) {
		if v.ID == item {
			return v, nil
		}
	}
	return video{}, web.NotFound("That is no longer in the playlist")
}

// provider is what is needed to ask an Xtream server about one title.
func (s *Service) provider(ctx context.Context, owner string, id int64) (string, source, route, error) {
	var kind, sealed string
	var trusted bool
	var location int64
	err := s.db.QueryRow("SELECT kind,source,trusted,vpn FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&kind, &sealed, &trusted, &location)
	if errors.Is(err, sql.ErrNoRows) {
		err = web.NotFound("Playlist not found")
	}
	if err != nil {
		return "", source{}, route{}, err
	}
	src, err := s.source(sealed)
	if err != nil || kind != Xtream {
		return kind, src, route{}, err
	}
	reach := outbound.Public
	if trusted {
		reach = outbound.Network
	}
	tunnel, err := s.Route(ctx, location)
	if err != nil {
		return kind, src, route{}, web.Upstream(err)
	}
	return kind, src, route{reach, tunnel}, nil
}

func (s *Service) remembered(key string) (cachedDetails, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.details[key]
	return v, ok && s.now().Before(v.until)
}

func (s *Service) remember(key string, v cachedDetails) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.details) >= maxDetails {
		clear(s.details)
	}
	v.until = s.now().Add(detailsLife)
	s.details[key] = v
}

func detailKey(id int64, kind, item string) string {
	return strconv.FormatInt(id, 10) + "/" + kind + "/" + item
}

// loose reads an object that some providers send as an empty list when they
// have nothing.
func loose(raw json.RawMessage, out any) { _ = json.Unmarshal(raw, out) }

type vodInfo struct {
	Plot        text `json:"plot"`
	Description text `json:"description"`
	Genre       text `json:"genre"`
	Seconds     text `json:"duration_secs"`
	Released    text `json:"releasedate"`
}

// Film returns one film with its address.
func (s *Service) Film(ctx context.Context, owner string, id int64, item string) (Film, error) {
	v, err := s.find(owner, id, Movie, item)
	if err != nil {
		return Film{}, err
	}
	kind, src, via, err := s.provider(ctx, owner, id)
	if err != nil {
		return Film{}, err
	}
	out := Film{Title: v.title(), Plot: v.Plot, Genre: v.Genre, URL: v.URL}
	if kind == Xtream {
		out.URL = src.videoURL("movie", v.ID, v.Ext)
		extra, ok := s.remembered(detailKey(id, Movie, item))
		if !ok {
			// The description is extra: a film still plays without it.
			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			var reply struct {
				Info json.RawMessage `json:"info"`
			}
			if err := getJSON(ctx, src.action("get_vod_info", "vod_id", v.ID), via, &reply); err == nil {
				var info vodInfo
				loose(reply.Info, &info)
				extra.film.Plot = clip(string(info.Plot), 2000)
				if extra.film.Plot == "" {
					extra.film.Plot = clip(string(info.Description), 2000)
				}
				extra.film.Genre, extra.film.Duration = clip(string(info.Genre), 200), number(info.Seconds)
				extra.film.Year = year(info.Released)
				s.remember(detailKey(id, Movie, item), extra)
			}
		}
		out.Plot, out.Genre, out.Duration = extra.film.Plot, extra.film.Genre, extra.film.Duration
		if out.Year == "" {
			out.Year = extra.film.Year
		}
	}
	progress, err := s.progress(owner, id, Movie, item)
	if err != nil {
		return out, err
	}
	if p, ok := progress[""]; ok && !p.finished() {
		out.Position = p.Position
		if out.Duration == 0 {
			out.Duration = p.Duration
		}
	}
	return out, nil
}

type xtreamEpisode struct {
	ID     text            `json:"id"`
	Number text            `json:"episode_num"`
	Season text            `json:"season"`
	Title  text            `json:"title"`
	Ext    text            `json:"container_extension"`
	Info   json.RawMessage `json:"info"`
}

// xtreamEpisodes reads the episode list, which providers send either grouped by
// season number or as a list of lists.
func xtreamEpisodes(raw json.RawMessage) []episode {
	var bySeason map[string][]xtreamEpisode
	if json.Unmarshal(raw, &bySeason) != nil {
		var lists [][]xtreamEpisode
		loose(raw, &lists)
		bySeason = map[string][]xtreamEpisode{}
		for i, l := range lists {
			bySeason[strconv.Itoa(i+1)] = l
		}
	}
	var out []episode
	seasons := make([]string, 0, len(bySeason))
	for k := range bySeason {
		seasons = append(seasons, k)
	}
	sort.Strings(seasons)
	for _, key := range seasons {
		for _, e := range bySeason[key] {
			if e.ID == "" || len(out) >= maxSeriesEpisodes {
				continue
			}
			season := number(e.Season)
			if season == 0 {
				season, _ = strconv.Atoi(key)
			}
			var info vodInfo
			loose(e.Info, &info)
			name := string(e.Title)
			// Providers often repeat the series and number in the title.
			if m := episodeName.FindStringSubmatch(name); m != nil {
				name = m[4]
			}
			out = append(out, episode{ID: string(e.ID), Name: clip(name, 200), Season: season, Number: number(e.Number), Ext: ext(e.Ext), Plot: clip(string(info.Plot), 1000), Duration: number(info.Seconds)})
		}
	}
	order(out)
	return out
}

// Show returns one series with its episodes.
func (s *Service) Show(ctx context.Context, owner string, id int64, item string) (Show, error) {
	v, err := s.find(owner, id, Series, item)
	if err != nil {
		return Show{}, err
	}
	kind, src, via, err := s.provider(ctx, owner, id)
	if err != nil {
		return Show{}, err
	}
	list, plot, genre := v.Episodes, v.Plot, v.Genre
	if kind == Xtream {
		extra, ok := s.remembered(detailKey(id, Series, item))
		if !ok {
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			var reply struct {
				Info     json.RawMessage `json:"info"`
				Episodes json.RawMessage `json:"episodes"`
			}
			if err := getJSON(ctx, src.action("get_series_info", "series_id", v.ID), via, &reply); err != nil {
				return Show{}, web.Upstream(err)
			}
			var info vodInfo
			loose(reply.Info, &info)
			extra = cachedDetails{show: xtreamEpisodes(reply.Episodes), plot: clip(string(info.Plot), 2000), genre: clip(string(info.Genre), 200)}
			s.remember(detailKey(id, Series, item), extra)
		}
		list = extra.show
		if extra.plot != "" {
			plot = extra.plot
		}
		if extra.genre != "" {
			genre = extra.genre
		}
	}
	progress, err := s.progress(owner, id, Series, item)
	if err != nil {
		return Show{}, err
	}
	out := Show{Title: v.title(), Plot: plot, Genre: genre, Episodes: []Episode{}}
	var latest saved
	for _, e := range list {
		address := e.URL
		if kind == Xtream {
			address = src.videoURL("series", e.ID, e.Ext)
		}
		x := Episode{ID: e.ID, Name: e.Name, Season: e.Season, Number: e.Number, Plot: e.Plot, Duration: e.Duration, URL: address}
		if p, ok := progress[e.ID]; ok {
			if p.finished() {
				x.Watched = true
			} else {
				x.Position = p.Position
			}
			if x.Duration == 0 {
				x.Duration = p.Duration
			}
			if p.updated > latest.updated {
				latest, out.Next = p, e.ID
			}
		}
		out.Episodes = append(out.Episodes, x)
	}
	// After a finished episode, carry on with the one that follows.
	if out.Next != "" && latest.finished() {
		i := slices.IndexFunc(out.Episodes, func(e Episode) bool { return e.ID == out.Next })
		if i >= 0 && i+1 < len(out.Episodes) {
			out.Next = out.Episodes[i+1].ID
		}
	}
	return out, nil
}

type saved struct {
	Position, Duration int
	updated            int64
}

func (p saved) finished() bool {
	return p.Duration > 0 && float64(p.Position) >= float64(p.Duration)*finishedAt
}

const watchingTable = `CREATE TABLE IF NOT EXISTS watching(
	owner TEXT NOT NULL, playlist INTEGER NOT NULL, kind TEXT NOT NULL, item TEXT NOT NULL, episode TEXT NOT NULL,
	position INTEGER NOT NULL, duration INTEGER NOT NULL, updated INTEGER NOT NULL,
	PRIMARY KEY(owner,playlist,kind,item,episode))`

// progress is what an account has watched of one title, by episode.
func (s *Service) progress(owner string, id int64, kind, item string) (map[string]saved, error) {
	rows, err := s.db.Query("SELECT episode,position,duration,updated FROM watching WHERE owner=? AND playlist=? AND kind=? AND item=?", owner, id, kind, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]saved{}
	for rows.Next() {
		var key string
		var p saved
		if err := rows.Scan(&key, &p.Position, &p.Duration, &p.updated); err != nil {
			return nil, err
		}
		out[key] = p
	}
	return out, rows.Err()
}

// SaveProgress records how far through a film or episode an account is.
func (s *Service) SaveProgress(owner string, id int64, p Progress) error {
	if p.Kind != Movie && p.Kind != Series {
		return web.BadRequest("Choose a film or a series")
	}
	if p.Position < 0 || p.Duration < 0 || p.Position > 1<<30 || p.Duration > 1<<30 || len(p.Episode) > 100 || (p.Kind == Series) != (p.Episode != "") {
		return web.BadRequest("That position cannot be saved")
	}
	if _, err := s.find(owner, id, p.Kind, p.Item); err != nil {
		return err
	}
	// Milliseconds, so that two saves in a second still have an order.
	_, err := s.db.Exec(`INSERT INTO watching(owner,playlist,kind,item,episode,position,duration,updated) VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(owner,playlist,kind,item,episode) DO UPDATE SET position=excluded.position,duration=excluded.duration,updated=excluded.updated`,
		owner, id, p.Kind, p.Item, p.Episode, p.Position, p.Duration, s.now().UnixMilli())
	return err
}

// Watching lists what to carry on with, newest first: unfinished films, and the
// series last watched.
func (s *Service) Watching(owner string, id int64) ([]Resume, error) {
	c, err := s.vod(owner, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query("SELECT kind,item,episode,position,duration FROM watching WHERE owner=? AND playlist=? ORDER BY updated DESC LIMIT 500", owner, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, seen := []Resume{}, map[string]bool{}
	for rows.Next() && len(out) < 30 {
		var r Resume
		var item string
		if err := rows.Scan(&r.Kind, &item, &r.Episode, &r.Position, &r.Duration); err != nil {
			return nil, err
		}
		if seen[r.Kind+item] {
			continue
		}
		seen[r.Kind+item] = true
		if r.Kind == Movie && (saved{Position: r.Position, Duration: r.Duration}).finished() {
			continue
		}
		list := c.of(r.Kind)
		if i := slices.IndexFunc(list, func(v video) bool { return v.ID == item }); i >= 0 {
			r.Title = list[i].title()
			out = append(out, r)
		}
	}
	return out, rows.Err()
}
