// Package relay passes live streams to a TV through CINR, for TVs that cannot
// run a VPN themselves. The TV is given links that only CINR can read or make:
// they hide the provider's address and login, work for one TV and playlist, and
// stop working when the TV is unlinked or they expire.
package relay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/web"
)

const (
	purpose = "stream-relay"
	prefix  = "/api/tv/stream/"
	// A TV may sit on one channel list for days; the links inside a stream are
	// renewed every few seconds.
	listLife   = 7 * 24 * time.Hour
	streamLife = 12 * time.Hour

	maxManifest = 4 << 20
	// A live stream that sends nothing for this long has stopped.
	idle = 30 * time.Second
)

// ticket is what a link carries, sealed.
type ticket struct {
	Device   int64  `json:"d"`
	Playlist int64  `json:"p"`
	URL      string `json:"u"`
	Expires  int64  `json:"e"`
}

// Service makes and serves relay links.
type Service struct {
	box *secrets.Box
	now func() time.Time

	// Route says how to reach a playlist's streams for a paired TV, and refuses
	// a TV that may not have them.
	Route func(ctx context.Context, device, playlist int64) (http.RoundTripper, error)
}

// New builds the relay.
func New(box *secrets.Box) *Service { return &Service{box: box, now: time.Now} }

// Link gives a TV its own address for a channel or logo. base is how the TV
// reaches CINR. An address that cannot be relayed gives an empty link, so the
// TV is never handed the direct one.
func (s *Service) Link(base string, device, playlist int64, upstream string) string {
	return s.link(base, device, playlist, upstream, listLife)
}

var urlSafe = strings.NewReplacer("+", "-", "/", "_")
var urlUnsafe = strings.NewReplacer("-", "+", "_", "/")

func (s *Service) link(base string, device, playlist int64, upstream string, life time.Duration) string {
	u, err := url.Parse(upstream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	raw, err := json.Marshal(ticket{device, playlist, upstream, s.now().Add(life).Unix()})
	if err != nil {
		return ""
	}
	sealed, err := s.box.Seal(purpose, string(raw))
	if err != nil {
		return ""
	}
	// Some players choose how to play from the ending.
	ext := strings.ToLower(path.Ext(u.Path))
	switch ext {
	case ".ts", ".m3u8", ".mp4", ".mkv", ".avi", ".mov", ".m4v", ".m4s", ".aac", ".key", ".png", ".jpg", ".jpeg", ".svg", ".webp":
	default:
		ext = ""
	}
	return base + prefix + urlSafe.Replace(sealed[strings.LastIndex(sealed, ":")+1:]) + ext
}

var errLink = &web.Error{Status: http.StatusNotFound, Message: "This stream link no longer works"}

func (s *Service) open(name string) (ticket, error) {
	var t ticket
	name, _, _ = strings.Cut(name, ".")
	plain, err := s.box.Open(purpose, "enc:v1:"+urlUnsafe.Replace(name))
	if err != nil || json.Unmarshal([]byte(plain), &t) != nil || t.Expires < s.now().Unix() {
		return t, errLink
	}
	return t, nil
}

// Register adds the route TVs play from. It takes no login: the link is the
// permission, because TV players cannot send one.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("GET "+prefix+"{ticket}", s.serve)
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request) {
	t, err := s.open(r.PathValue("ticket"))
	if err != nil {
		web.Fail(w, err)
		return
	}
	if s.Route == nil {
		web.Fail(w, errLink)
		return
	}
	via, err := s.Route(r.Context(), t.Device, t.Playlist)
	if err != nil {
		web.Fail(w, err)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL, nil)
	if err != nil {
		web.Fail(w, errLink)
		return
	}
	// Some providers only answer players they know.
	for _, name := range []string{"User-Agent", "Range"} {
		if v := r.Header.Get(name); v != "" {
			req.Header.Set(name, v)
		}
	}
	client := &http.Client{Transport: via, CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	}}
	watch := time.AfterFunc(idle, cancel)
	defer watch.Stop()
	// Errors from the client include the address, which holds the login, so
	// they are not passed on.
	res, err := client.Do(req)
	if err != nil {
		http.Error(w, "The stream could not be reached through the VPN", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		http.Error(w, "The provider did not send the stream", http.StatusBadGateway)
		return
	}
	// Players that run in a web page read HLS with scripts.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	// What the provider sends is served from CINR's own address, so it must
	// never act as a page or script there.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")

	body := bufio.NewReaderSize(res.Body, 64<<10)
	kind := res.Header.Get("Content-Type")
	final := res.Request.URL
	manifest := strings.Contains(strings.ToLower(kind), "mpegurl") || strings.HasSuffix(strings.ToLower(final.Path), ".m3u8")
	if !manifest && res.StatusCode == http.StatusOK {
		start, _ := body.Peek(7)
		manifest = string(start) == "#EXTM3U"
	}
	if manifest {
		s.rewrite(w, r, t, final, body)
		return
	}
	w.Header().Set("Content-Type", mediaType(kind))
	for _, name := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	buf := make([]byte, 64<<10)
	out := http.NewResponseController(w)
	for {
		watch.Reset(idle)
		n, err := body.Read(buf)
		if n > 0 {
			// A TV that is slow to take data is not an idle provider.
			watch.Stop()
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			_ = out.Flush()
		}
		if err != nil {
			return
		}
	}
}

// mediaType keeps the types a player or picture needs and nothing else.
func mediaType(kind string) string {
	base, _, _ := strings.Cut(strings.ToLower(kind), ";")
	switch base = strings.TrimSpace(base); {
	case strings.HasPrefix(base, "video/"), strings.HasPrefix(base, "audio/"), strings.HasPrefix(base, "image/"):
		return base
	}
	return "application/octet-stream"
}

var tagURI = regexp.MustCompile(`URI="([^"]*)"`)

// rewrite sends every address in an HLS playlist back through the relay, or the
// player would fetch the video directly.
func (s *Service) rewrite(w http.ResponseWriter, r *http.Request, t ticket, base *url.URL, body io.Reader) {
	data, err := io.ReadAll(io.LimitReader(body, maxManifest+1))
	if err != nil || len(data) > maxManifest {
		http.Error(w, "The provider's stream list could not be read", http.StatusBadGateway)
		return
	}
	link := func(ref string) string {
		u, err := base.Parse(ref)
		if err != nil {
			return ""
		}
		// Just the last part, which the player resolves beside this playlist, so
		// it works however the TV reached CINR.
		return strings.TrimPrefix(s.link("", t.Device, t.Playlist, u.String(), streamLife), prefix)
	}
	var out bytes.Buffer
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "":
		case strings.HasPrefix(trimmed, "#"):
			line = tagURI.ReplaceAllStringFunc(line, func(found string) string {
				return `URI="` + link(tagURI.FindStringSubmatch(found)[1]) + `"`
			})
		default:
			line = link(trimmed)
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	if r.Method != http.MethodHead {
		_, _ = w.Write(bytes.TrimRight(out.Bytes(), "\n"))
	}
}
