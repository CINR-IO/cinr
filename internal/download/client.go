// Package download adapts external download clients; CINR never removes their jobs.
package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type Config struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	URL        string `json:"url"`
	APIKey     string `json:"api_key,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Category   string `json:"category"`
	RemotePath string `json:"remote_path"`
	LocalPath  string `json:"local_path"`
}
type Item struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Progress float64 `json:"progress"`
	State    string  `json:"state"`
	Path     string  `json:"path"`
	Category string  `json:"category"`
	Error    string  `json:"error"`
}
type Client struct {
	config Config
	http   *http.Client
}

func New(c Config) (*Client, error) {
	u, e := url.Parse(c.URL)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid download client URL")
	}
	if c.Kind != "sabnzbd" && c.Kind != "qbittorrent" {
		return nil, errors.New("unsupported download client")
	}
	jar, _ := cookiejar.New(nil)
	return &Client{c, &http.Client{Timeout: 25 * time.Second, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) request(ctx context.Context, path string, v url.Values) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.config.URL, "/")+path, strings.NewReader(v.Encode()))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.config.URL)
	res, e := c.http.Do(req)
	if e != nil {
		return nil, errors.New("download client unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("download client returned HTTP %d", res.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 8<<20+1))
	if len(raw) > 8<<20 {
		return nil, errors.New("response too large")
	}
	return raw, e
}
func (c *Client) sab(ctx context.Context, v url.Values, out any) error {
	v.Set("apikey", c.config.APIKey)
	v.Set("output", "json")
	b, e := c.request(ctx, "/api", v)
	if e != nil {
		return e
	}
	var status struct {
		Status *bool
		Error  string
	}
	if json.Unmarshal(b, &status) != nil {
		return errors.New("invalid SABnzbd response")
	}
	if status.Status != nil && !*status.Status {
		return errors.New("SABnzbd request rejected")
	}
	return json.Unmarshal(b, out)
}
func (c *Client) login(ctx context.Context) error {
	b, e := c.request(ctx, "/api/v2/auth/login", url.Values{"username": {c.config.Username}, "password": {c.config.Password}})
	if e != nil {
		return e
	}
	if strings.TrimSpace(string(b)) != "Ok." {
		return errors.New("qBittorrent login failed")
	}
	return nil
}
func (c *Client) Test(ctx context.Context) error {
	if c.config.Kind == "sabnzbd" {
		var v struct{ Version string }
		if e := c.sab(ctx, url.Values{"mode": {"version"}}, &v); e != nil {
			return e
		}
		if v.Version == "" {
			return errors.New("SABnzbd version missing")
		}
		return nil
	}
	if e := c.login(ctx); e != nil {
		return e
	}
	_, e := c.request(ctx, "/api/v2/app/version", nil)
	return e
}
func (c *Client) Submit(ctx context.Context, link, name string) (string, error) {
	if c.config.Kind == "sabnzbd" {
		var v struct {
			IDs []string `json:"nzo_ids"`
		}
		e := c.sab(ctx, url.Values{"mode": {"addurl"}, "name": {link}, "nzbname": {name}, "cat": {c.config.Category}}, &v)
		if e != nil {
			return "", e
		}
		if len(v.IDs) != 1 {
			return "", errors.New("SABnzbd did not return a job ID")
		}
		return v.IDs[0], nil
	}
	if e := c.login(ctx); e != nil {
		return "", e
	}
	b, e := c.request(ctx, "/api/v2/torrents/add", url.Values{"urls": {link}, "category": {c.config.Category}, "tags": {"cinr"}, "rename": {name}})
	if e != nil {
		return "", e
	}
	if strings.TrimSpace(string(b)) != "Ok." {
		return "", errors.New("torrent submission rejected")
	}
	return "", nil
}
func (c *Client) Items(ctx context.Context) ([]Item, error) {
	out := []Item{}
	if c.config.Kind == "qbittorrent" {
		if e := c.login(ctx); e != nil {
			return nil, e
		}
		b, e := c.request(ctx, "/api/v2/torrents/info", url.Values{"category": {c.config.Category}})
		if e != nil {
			return nil, e
		}
		var items []struct {
			Hash, Name, State, Category string
			Progress                    float64
			Path                        string `json:"content_path"`
		}
		if e = json.Unmarshal(b, &items); e != nil {
			return nil, e
		}
		for _, i := range items {
			state := "downloading"
			if i.State == "error" || i.State == "missingFiles" {
				state = "failed"
			} else if i.Progress >= 1 && !strings.HasPrefix(i.State, "checking") && i.State != "moving" {
				state = "completed"
			}
			out = append(out, Item{i.Hash, i.Name, i.Progress, state, i.Path, i.Category, ""})
		}
		return out, nil
	}
	var q struct {
		Queue struct {
			Slots []struct {
				ID                    string `json:"nzo_id"`
				Filename, Status, Cat string
				Percentage            string
			}
		}
	}
	if e := c.sab(ctx, url.Values{"mode": {"queue"}, "limit": {"1000"}}, &q); e != nil {
		return nil, e
	}
	for _, i := range q.Queue.Slots {
		var p float64
		fmt.Sscan(i.Percentage, &p)
		out = append(out, Item{i.ID, i.Filename, p / 100, "downloading", "", i.Cat, ""})
	}
	var h struct {
		History struct {
			Slots []struct {
				ID                              string `json:"nzo_id"`
				Name, Status, Storage, Category string
				Failure                         string `json:"fail_message"`
			}
		}
	}
	if e := c.sab(ctx, url.Values{"mode": {"history"}, "limit": {"1000"}}, &h); e != nil {
		return nil, e
	}
	for _, i := range h.History.Slots {
		state := "downloading"
		if i.Status == "Completed" {
			state = "completed"
		} else if i.Status == "Failed" {
			state = "failed"
		}
		out = append(out, Item{i.ID, i.Name, 1, state, i.Storage, i.Category, i.Failure})
	}
	return out, nil
}
