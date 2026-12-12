package livetv

import (
	"bufio"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
)

// Programme is one guide listing.
type Programme struct {
	Start       int64  `json:"start"`
	Stop        int64  `json:"stop"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

const (
	maxProgrammes  = 300_000
	maxGuideBytes  = 512 << 20
	guidePast      = 6 * time.Hour
	guideFuture    = 72 * time.Hour
	maxDescription = 500
)

// latin1 converts the one older encoding that guides still use.
type latin1 struct {
	in      *bufio.Reader
	pending []byte
}

func (l *latin1) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(l.pending) > 0 {
			c := copy(p[n:], l.pending)
			n, l.pending = n+c, l.pending[c:]
			continue
		}
		b, err := l.in.ReadByte()
		if err != nil {
			return n, err
		}
		l.pending = []byte(string(rune(b)))
	}
	return n, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// parseGuide reads XMLTV, gzipped or not, keeping listings near now for the
// wanted channels. Keys are lower case guide IDs.
func parseGuide(r io.Reader, wanted map[string]bool, now time.Time) (map[string][]Programme, error) {
	buffered := bufio.NewReader(r)
	var in io.Reader = buffered
	if magic, err := buffered.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		unzipped, err := gzip.NewReader(buffered)
		if err != nil {
			return nil, errors.New("the guide is damaged")
		}
		defer unzipped.Close()
		in = unzipped
	}
	decoder := xml.NewDecoder(io.LimitReader(in, maxGuideBytes))
	decoder.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		if c := strings.ToLower(charset); c == "iso-8859-1" || c == "windows-1252" {
			return &latin1{in: bufio.NewReader(input)}, nil
		}
		return nil, errors.New("unsupported guide encoding")
	}
	from, to := now.Add(-guidePast).Unix(), now.Add(guideFuture).Unix()
	out := map[string][]Programme{}
	count, root := 0, false
	for count < maxProgrammes {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("the guide could not be read")
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if !root {
			if start.Name.Local != "tv" {
				return nil, errors.New("this is not an XMLTV guide")
			}
			root = true
			continue
		}
		if start.Name.Local != "programme" {
			continue
		}
		var v struct {
			Channel string `xml:"channel,attr"`
			Start   string `xml:"start,attr"`
			Stop    string `xml:"stop,attr"`
			Title   string `xml:"title"`
			Desc    string `xml:"desc"`
		}
		if err := decoder.DecodeElement(&v, &start); err != nil {
			return nil, errors.New("the guide could not be read")
		}
		id := strings.ToLower(v.Channel)
		begin, ok1 := xmlTime(v.Start)
		end, ok2 := xmlTime(v.Stop)
		if !wanted[id] || !ok1 || !ok2 || end <= from || begin >= to || end <= begin {
			continue
		}
		out[id] = append(out[id], Programme{begin, end, clip(v.Title, 200), clip(v.Desc, maxDescription)})
		count++
	}
	if !root {
		return nil, errors.New("this is not an XMLTV guide")
	}
	for _, list := range out {
		slices.SortFunc(list, func(a, b Programme) int { return int(a.Start - b.Start) })
	}
	return out, nil
}

// xmlTime reads "20260102150405 +0100"; a missing zone means UTC.
func xmlTime(s string) (int64, bool) {
	for _, layout := range []string{"20060102150405 -0700", "20060102150405", "200601021504 -0700", "200601021504"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t.Unix(), true
		}
	}
	return 0, false
}
