package livetv

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/CINR-IO/cinr/internal/auth"
	grouping "github.com/CINR-IO/cinr/internal/channels"
	"github.com/CINR-IO/cinr/internal/web"
)

// choices is what a person changed. It survives a refresh.
type choices struct {
	Channels         map[string]choice `json:"channels,omitempty"`
	HiddenCategories []string          `json:"hidden_categories,omitempty"`
	Pins             map[string]string `json:"pins,omitempty"` // stream ID to group
}

type choice struct {
	Favourite bool   `json:"favourite,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	Name      string `json:"name,omitempty"`
	Position  int    `json:"position,omitempty"`
}

// Quality is one version of a channel. The URL is only filled in for TVs.
type Quality struct {
	Label  string `json:"label"`
	Stream string `json:"stream"`
	URL    string `json:"url,omitempty"`
}

// Channel is one channel with its versions, best first.
type Channel struct {
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Logo      string    `json:"logo,omitempty"`
	GuideID   string    `json:"guide_id,omitempty"`
	Favourite bool      `json:"favourite"`
	Hidden    bool      `json:"hidden"`
	Review    string    `json:"review,omitempty"`
	Qualities []Quality `json:"qualities"`

	position int
}

var labels = map[grouping.Quality]string{grouping.UHD: "4K", grouping.FHD: "FHD", grouping.HD: "HD", grouping.SD: "SD", grouping.Unknown: "Auto"}

func group(streams []entry, c choices) []grouping.Channel {
	in := make([]grouping.Stream, len(streams))
	for i, e := range streams {
		in[i] = grouping.Stream{ID: e.ID, Name: e.Name, Category: e.Category, GuideID: e.GuideID, Pin: c.Pins[e.ID]}
	}
	return grouping.Group(in)
}

// build merges the streams and applies the person's choices.
func build(src source, streams []entry, c choices, withURLs bool) []Channel {
	byID := make(map[string]entry, len(streams))
	for _, e := range streams {
		byID[e.ID] = e
	}
	hidden := map[string]bool{}
	for _, name := range c.HiddenCategories {
		hidden[name] = true
	}
	grouped := group(streams, c)
	out := make([]Channel, 0, len(grouped))
	for _, g := range grouped {
		ch := Channel{Key: g.Key, Name: g.Name, Category: g.Category, Review: g.Review, Qualities: []Quality{}}
		for _, v := range g.Versions {
			e := byID[v.Stream.ID]
			q := Quality{Label: labels[v.Quality], Stream: e.ID}
			if withURLs {
				q.URL = src.streamURL(e)
			}
			ch.Qualities = append(ch.Qualities, q)
			if ch.Logo == "" {
				ch.Logo = e.Logo
			}
			if ch.GuideID == "" {
				ch.GuideID = strings.ToLower(e.GuideID)
			}
		}
		own := c.Channels[g.Key]
		ch.Favourite, ch.Hidden, ch.position = own.Favourite, own.Hidden || hidden[g.Category], own.Position
		if own.Name != "" {
			ch.Name = own.Name
		}
		out = append(out, ch)
	}
	// Numbered channels come first in their order; the rest keep the list's.
	slices.SortStableFunc(out, func(a, b Channel) int {
		switch {
		case a.position == b.position:
			return 0
		case a.position == 0:
			return 1
		case b.position == 0:
			return -1
		}
		return cmp.Compare(a.position, b.position)
	})
	return out
}

// Channels lists a playlist's channels. Hidden ones are left out unless asked
// for.
func (s *Service) Channels(owner string, id int64, includeHidden, withURLs bool) ([]Channel, error) {
	src, streams, c, err := s.data(owner, id)
	if err != nil {
		return nil, err
	}
	all := build(src, streams, c, withURLs)
	if !includeHidden {
		all = slices.DeleteFunc(all, func(ch Channel) bool { return ch.Hidden })
	}
	return all, nil
}

// Category is a group of channels.
type Category struct {
	Name     string `json:"name"`
	Channels int    `json:"channels"`
	Hidden   bool   `json:"hidden"`
}

// Categories lists the groups in playlist order.
func (s *Service) Categories(owner string, id int64) ([]Category, error) {
	_, streams, c, err := s.data(owner, id)
	if err != nil {
		return nil, err
	}
	index := map[string]int{}
	out := []Category{}
	for _, g := range group(streams, c) {
		i, ok := index[g.Category]
		if !ok {
			i = len(out)
			index[g.Category] = i
			out = append(out, Category{Name: g.Category, Hidden: slices.Contains(c.HiddenCategories, g.Category)})
		}
		out[i].Channels++
	}
	return out, nil
}

// change edits the saved choices in one transaction.
func (s *Service) change(owner string, id int64, edit func(*choices, []entry) error) error {
	_, streams, _, err := s.data(owner, id)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	var c choices
	if err := tx.QueryRow("SELECT choices FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&raw); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return err
	}
	if c.Channels == nil {
		c.Channels = map[string]choice{}
	}
	if c.Pins == nil {
		c.Pins = map[string]string{}
	}
	if err := edit(&c, streams); err != nil {
		return err
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if len(encoded) > 4<<20 {
		return web.Conflict("Too many saved choices")
	}
	if _, err := tx.Exec("UPDATE playlists SET choices=?,channel_count=? WHERE id=?", string(encoded), len(group(streams, c)), id); err != nil {
		return err
	}
	return tx.Commit()
}

func find(streams []entry, c choices, key string) (grouping.Channel, error) {
	for _, g := range group(streams, c) {
		if g.Key == key {
			return g, nil
		}
	}
	return grouping.Channel{}, web.NotFound("Channel not found")
}

// ChannelEdit changes one channel. Only the fields that are set are changed.
type ChannelEdit struct {
	Favourite *bool   `json:"favourite"`
	Hidden    *bool   `json:"hidden"`
	Name      *string `json:"name"`
	Position  *int    `json:"position"`
}

// EditChannel saves a favourite, hidden flag, name or number.
func (s *Service) EditChannel(owner string, id int64, key string, e ChannelEdit) error {
	if (e.Name != nil && len(*e.Name) > 200) || (e.Position != nil && (*e.Position < 0 || *e.Position > 100_000)) {
		return web.BadRequest("Invalid channel change")
	}
	return s.change(owner, id, func(c *choices, streams []entry) error {
		if _, err := find(streams, *c, key); err != nil {
			return err
		}
		v := c.Channels[key]
		if e.Favourite != nil {
			v.Favourite = *e.Favourite
		}
		if e.Hidden != nil {
			v.Hidden = *e.Hidden
		}
		if e.Name != nil {
			v.Name = strings.TrimSpace(*e.Name)
		}
		if e.Position != nil {
			v.Position = *e.Position
		}
		if v == (choice{}) {
			delete(c.Channels, key)
		} else {
			c.Channels[key] = v
		}
		return nil
	})
}

// HideCategory shows or hides a whole group.
func (s *Service) HideCategory(owner string, id int64, name string, hidden bool) error {
	return s.change(owner, id, func(c *choices, _ []entry) error {
		c.HiddenCategories = slices.DeleteFunc(c.HiddenCategories, func(n string) bool { return n == name })
		if hidden {
			c.HiddenCategories = append(c.HiddenCategories, name)
		}
		return nil
	})
}

// move carries saved choices from one channel key to the new one.
func move(c *choices, from, streamID string, streams []entry) {
	saved, ok := c.Channels[from]
	if !ok {
		return
	}
	delete(c.Channels, from)
	for _, g := range group(streams, *c) {
		for _, v := range g.Versions {
			if v.Stream.ID == streamID {
				c.Channels[g.Key] = saved
				return
			}
		}
	}
}

// Merge joins channels into one; the first names it.
func (s *Service) Merge(owner string, id int64, keys []string) error {
	if len(keys) < 2 || len(keys) > 20 {
		return web.BadRequest("Choose between 2 and 20 channels to merge")
	}
	return s.change(owner, id, func(c *choices, streams []entry) error {
		var members []grouping.Version
		for i, key := range keys {
			if slices.Contains(keys[:i], key) {
				return web.BadRequest("A channel was chosen twice")
			}
			g, err := find(streams, *c, key)
			if err != nil {
				return err
			}
			members = append(members, g.Versions...)
		}
		pin := auth.Secret()[:16]
		for _, v := range members {
			c.Pins[v.Stream.ID] = pin
		}
		move(c, keys[0], members[0].Stream.ID, streams)
		for _, key := range keys[1:] {
			delete(c.Channels, key)
		}
		return nil
	})
}

// Split separates every version of a channel.
func (s *Service) Split(owner string, id int64, key string) error {
	return s.change(owner, id, func(c *choices, streams []entry) error {
		g, err := find(streams, *c, key)
		if err != nil {
			return err
		}
		if len(g.Versions) < 2 {
			return web.Conflict("This channel has only one version")
		}
		for _, v := range g.Versions {
			c.Pins[v.Stream.ID] = auth.Secret()[:16]
		}
		move(c, key, g.Versions[0].Stream.ID, streams)
		return nil
	})
}

// Automatic returns a channel's streams to automatic grouping.
func (s *Service) Automatic(owner string, id int64, key string) error {
	return s.change(owner, id, func(c *choices, streams []entry) error {
		g, err := find(streams, *c, key)
		if err != nil {
			return err
		}
		for _, v := range g.Versions {
			delete(c.Pins, v.Stream.ID)
		}
		move(c, key, g.Versions[0].Stream.ID, streams)
		return nil
	})
}
