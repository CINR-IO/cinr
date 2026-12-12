// Package indexer implements the common Newznab and Torznab search protocol.
package indexer

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	APIKey     string `json:"api_key,omitempty"`
	Protocol   string `json:"protocol"`
	Categories []int  `json:"categories"`
	Enabled    bool   `json:"enabled"`
}
type Release struct {
	Title    string `json:"title"`
	GUID     string `json:"guid"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
	Seeders  int    `json:"seeders"`
	Indexer  int64  `json:"indexer"`
	Protocol string `json:"protocol"`
}

var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func Endpoint(c Config, q url.Values) (string, error) {
	u, e := url.Parse(c.URL)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return "", errors.New("invalid indexer URL; use the API endpoint without query parameters")
	}
	if c.Protocol != "usenet" && c.Protocol != "torrent" {
		return "", errors.New("protocol must be usenet or torrent")
	}
	q.Set("apikey", c.APIKey)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func request(ctx context.Context, c Config, q url.Values, out any) error {
	endpoint, e := Endpoint(c, q)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return e
	}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("indexer unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("indexer returned HTTP %d", res.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 8<<20+1))
	if e != nil || len(raw) > 8<<20 {
		return errors.New("indexer response too large")
	}
	var failure struct {
		XMLName xml.Name
		Code    string `xml:"code,attr"`
	}
	if xml.Unmarshal(raw, &failure) == nil && failure.XMLName.Local == "error" {
		return fmt.Errorf("indexer API error %s", failure.Code)
	}
	return xml.Unmarshal(raw, out)
}
func Test(ctx context.Context, c Config) error {
	var caps struct{ XMLName xml.Name }
	if e := request(ctx, c, url.Values{"t": {"caps"}}, &caps); e != nil {
		return e
	}
	if caps.XMLName.Local != "caps" {
		return errors.New("invalid capabilities response")
	}
	return nil
}
func Search(ctx context.Context, c Config, query string) ([]Release, error) {
	return search(ctx, c, url.Values{"t": {"search"}, "q": {query}})
}

// SearchEpisode asks for one season of a series, or one episode when episode
// is above zero.
func SearchEpisode(ctx context.Context, c Config, series string, season, episode int) ([]Release, error) {
	q := url.Values{"t": {"tvsearch"}, "q": {series}, "season": {strconv.Itoa(season)}}
	if episode > 0 {
		q.Set("ep", strconv.Itoa(episode))
	}
	return search(ctx, c, q)
}

func search(ctx context.Context, c Config, q url.Values) ([]Release, error) {
	q.Set("limit", "100")
	q.Set("extended", "1")
	cats := []string{}
	for _, cat := range c.Categories {
		cats = append(cats, strconv.Itoa(cat))
	}
	if len(cats) > 0 {
		q.Set("cat", strings.Join(cats, ","))
	}
	var rss struct {
		XMLName xml.Name
		Channel struct {
			Items []struct {
				Title     string `xml:"title"`
				GUID      string `xml:"guid"`
				Link      string `xml:"link"`
				Size      int64  `xml:"size"`
				Enclosure struct {
					URL    string `xml:"url,attr"`
					Length int64  `xml:"length,attr"`
				} `xml:"enclosure"`
				Attrs []struct {
					Name  string `xml:"name,attr"`
					Value string `xml:"value,attr"`
				} `xml:"attr"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if e := request(ctx, c, q, &rss); e != nil {
		return nil, e
	}
	if rss.XMLName.Local != "rss" {
		return nil, errors.New("invalid RSS response")
	}
	out := []Release{}
	for _, i := range rss.Channel.Items {
		r := Release{Title: i.Title, GUID: i.GUID, URL: i.Enclosure.URL, Size: i.Enclosure.Length, Indexer: c.ID, Protocol: c.Protocol}
		if r.URL == "" {
			r.URL = i.Link
		}
		if r.Size == 0 {
			r.Size = i.Size
		}
		for _, a := range i.Attrs {
			switch a.Name {
			case "size":
				r.Size, _ = strconv.ParseInt(a.Value, 10, 64)
			case "seeders":
				r.Seeders, _ = strconv.Atoi(a.Value)
			}
		}
		if r.GUID == "" {
			r.GUID = r.URL
		}
		if r.Title != "" && r.URL != "" && r.GUID != "" {
			out = append(out, r)
		}
	}
	return out, nil
}
