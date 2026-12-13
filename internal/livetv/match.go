package livetv

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// guideChannel is one channel the guide knows about.
type guideChannel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Listed bool   `json:"listed,omitempty"` // its programmes are stored
}

// A country tag in front of a channel name, as in "UK: News" or "US | News".
var countryTag = regexp.MustCompile(`^\s*[A-Z]{2,3}\s*[:|]\s*`)

// plain reduces a name so the same channel matches however it is written. "+"
// is kept because "News+" is another channel.
func plain(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' {
			return unicode.ToLower(r)
		}
		return -1
	}, countryTag.ReplaceAllString(name, ""))
}

func (s *Service) guideChannels(id int64) ([]guideChannel, error) {
	var data []byte
	if err := s.db.QueryRow("SELECT guide_channels FROM playlists WHERE id=?", id).Scan(&data); err != nil {
		return nil, err
	}
	var out []guideChannel
	return out, unpack(data, &out)
}

// matchGuide settles which guide channel each channel uses: the one picked by
// hand, else the one the playlist names, else one with the same name.
func (s *Service) matchGuide(id int64, list []Channel, saved map[string]choice) error {
	directory, err := s.guideChannels(id)
	if err != nil {
		return err
	}
	listed, byName := map[string]bool{}, map[string]string{}
	for _, g := range directory {
		if g.Listed {
			listed[g.ID] = true
			if key := plain(g.Name); key != "" && byName[key] == "" {
				byName[key] = g.ID
			}
		}
	}
	for i := range list {
		ch := &list[i]
		if picked := saved[ch.Key].Guide; picked != "" {
			ch.GuideID, ch.GuideChosen = picked, true
		} else if !listed[ch.GuideID] {
			// Renaming a channel must not lose its guide, and a typed name
			// can also find one.
			for _, name := range []string{ch.listName, ch.Name} {
				if found := byName[plain(name)]; found != "" {
					ch.GuideID = found
					break
				}
			}
		}
	}
	return nil
}

// WhatIsOn fills in the current and next programme of each channel. A playlist
// with no guide is left alone.
func (s *Service) WhatIsOn(owner string, id int64, list []Channel) (bool, error) {
	now := s.now()
	guide, err := s.Guide(owner, id, now, now.Add(12*time.Hour))
	if err != nil {
		return false, err
	}
	var has bool
	if err := s.db.QueryRow("SELECT guide IS NOT NULL FROM playlists WHERE id=? AND owner=?", id, owner).Scan(&has); err != nil || !has {
		return false, err
	}
	for i := range list {
		listings := guide[list[i].GuideID]
		list[i].NoGuide = len(listings) == 0
		for _, p := range listings {
			p := p
			if p.Start <= now.Unix() {
				list[i].Now = &p
			} else {
				list[i].Next = &p
				break
			}
		}
	}
	return true, nil
}

// SearchGuide lists guide channels whose name or ID contains the words.
func (s *Service) SearchGuide(owner string, id int64, query string) ([]guideChannel, error) {
	if _, err := s.Get(owner, id); err != nil {
		return nil, err
	}
	directory, err := s.guideChannels(id)
	if err != nil {
		return nil, err
	}
	query = plain(query)
	out := slices.DeleteFunc(directory, func(g guideChannel) bool {
		return !strings.Contains(plain(g.Name), query) && !strings.Contains(plain(g.ID), query)
	})
	return out[:min(len(out), 30)], nil
}

// guideListed reports whether the programmes of a guide channel are stored.
func (s *Service) guideListed(id int64, guideID string) (bool, error) {
	directory, err := s.guideChannels(id)
	return slices.ContainsFunc(directory, func(g guideChannel) bool { return g.ID == guideID && g.Listed }), err
}
