package livetv

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/outbound"
)

const maxPlaylistBytes = 256 << 20

// source is where a playlist comes from. It holds the login, so it is stored
// encrypted.
type source struct {
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	GuideURL string `json:"guide_url,omitempty"`
	Format   string `json:"format,omitempty"` // Xtream stream format: "ts" or "m3u8"
}

// route is how a provider is reached: which addresses may be dialled, and the
// VPN tunnel to go through, if any.
type route struct {
	reach  outbound.Reach
	tunnel http.RoundTripper
}

// open downloads an address. Errors never include it, because playlist
// addresses carry passwords.
func open(ctx context.Context, address string, via route) (io.ReadCloser, error) {
	client := outbound.HTTPClient(via.reach, 5*time.Minute)
	// A tunnel does its own dialling and only reaches public addresses.
	if via.tunnel != nil {
		client.Transport = via.tunnel
	}
	// Providers redirect often. The reach rule is checked on every connection.
	client.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("invalid address")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("the provider could not be reached")
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, &outbound.StatusError{Code: res.StatusCode}
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(res.Body, maxPlaylistBytes), res.Body}, nil
}

// endpoint builds an Xtream address below the server's base.
func (s source) endpoint(path string, extra url.Values) string {
	q := url.Values{"username": {s.Username}, "password": {s.Password}}
	for k, v := range extra {
		q[k] = v
	}
	return strings.TrimRight(s.URL, "/") + path + "?" + q.Encode()
}

// streamURL is what a TV plays.
func (s source) streamURL(e entry) string {
	if e.URL != "" {
		return e.URL
	}
	format := s.Format
	if format == "" {
		format = "ts"
	}
	return strings.TrimRight(s.URL, "/") + "/live/" + url.PathEscape(s.Username) + "/" + url.PathEscape(s.Password) + "/" + url.PathEscape(e.ID) + "." + format
}

// text reads a value that providers send as either a string or a number.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch value := v.(type) {
	case string:
		*t = text(value)
	case float64:
		*t = text(strconv.FormatFloat(value, 'f', -1, 64))
	}
	return nil
}

func getJSON(ctx context.Context, address string, via route, out any) error {
	body, err := open(ctx, address, via)
	if err != nil {
		return err
	}
	defer body.Close()
	if err := json.NewDecoder(body).Decode(out); err != nil {
		return errors.New("the provider sent an unexpected response")
	}
	return nil
}

// fetchXtream reads the live channels and the connection limit.
func fetchXtream(ctx context.Context, s source, via route) ([]entry, int, error) {
	var login struct {
		User struct {
			Auth   text `json:"auth"`
			Status text `json:"status"`
			Max    text `json:"max_connections"`
		} `json:"user_info"`
	}
	if err := getJSON(ctx, s.endpoint("/player_api.php", nil), via, &login); err != nil {
		return nil, 0, err
	}
	if login.User.Auth == "0" || login.User.Auth == "" {
		return nil, 0, errors.New("the provider rejected the login")
	}
	if status := string(login.User.Status); status != "" && !strings.EqualFold(status, "active") {
		return nil, 0, errors.New("the provider says this account is " + clip(status, 40))
	}
	var categories []struct {
		ID   text `json:"category_id"`
		Name text `json:"category_name"`
	}
	if err := getJSON(ctx, s.endpoint("/player_api.php", url.Values{"action": {"get_live_categories"}}), via, &categories); err != nil {
		return nil, 0, err
	}
	names := map[text]string{}
	for _, c := range categories {
		names[c.ID] = string(c.Name)
	}
	var list []struct {
		Name     text `json:"name"`
		ID       text `json:"stream_id"`
		Icon     text `json:"stream_icon"`
		GuideID  text `json:"epg_channel_id"`
		Category text `json:"category_id"`
	}
	if err := getJSON(ctx, s.endpoint("/player_api.php", url.Values{"action": {"get_live_streams"}}), via, &list); err != nil {
		return nil, 0, err
	}
	if len(list) > maxStreams {
		return nil, 0, errors.New("the playlist has too many channels")
	}
	out := make([]entry, 0, len(list))
	for _, c := range list {
		if c.ID == "" || c.Name == "" {
			continue
		}
		out = append(out, entry{ID: string(c.ID), Name: string(c.Name), Category: names[c.Category], GuideID: string(c.GuideID), Logo: string(c.Icon)})
	}
	limit, _ := strconv.Atoi(string(login.User.Max))
	return out, limit, nil
}
