// Package apps defines what CINR can do with the software it connects to.
// Each app implements App plus whichever capability interfaces it supports, so
// one API serves all of them.
package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Settings is how to reach one installed app.
type Settings struct {
	URL      string
	APIKey   string
	Username string
	Password string
}

// Info describes a reachable app.
type Info struct {
	Version string `json:"version"`
}

// App is implemented by every connector.
type App interface {
	Test(ctx context.Context) (Info, error)
}

// Item is a series, film, book or comic.
type Item struct {
	ID         string `json:"id"`
	ExternalID string `json:"external_id,omitempty"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle,omitempty"`
	Year       int    `json:"year,omitempty"`
	Poster     string `json:"poster,omitempty"`
	Monitored  bool   `json:"monitored"`
	Have       int    `json:"have"`
	Total      int    `json:"total"`
}

// File is a file an app holds for a title.
type File struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Quality string `json:"quality,omitempty"`
}

// Episode is one episode of a series.
type Episode struct {
	ID        string     `json:"id"`
	Season    int        `json:"season"`
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	AirDate   *time.Time `json:"air_date,omitempty"`
	Monitored bool       `json:"monitored"`
	HasFile   bool       `json:"has_file"`
	File      *File      `json:"file,omitempty"`
}

// Details is everything about one title: a film's file, or a series' episodes.
type Details struct {
	Overview string    `json:"overview,omitempty"`
	Path     string    `json:"path,omitempty"`
	Size     int64     `json:"size"`
	File     *File     `json:"file,omitempty"`
	Episodes []Episode `json:"episodes"`
}

// Job is one download.
type Job struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"` // 0 to 1
	Size     int64   `json:"size"`
	Speed    int64   `json:"speed"` // bytes per second
	Category string  `json:"category,omitempty"`
	Path     string  `json:"path,omitempty"`
	Error    string  `json:"error,omitempty"`
}

// Job states shared by every downloader.
const (
	Queued      = "queued"
	Downloading = "downloading"
	Processing  = "processing"
	Paused      = "paused"
	Completed   = "completed"
	Failed      = "failed"
)

// Event is a release or air date.
type Event struct {
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle,omitempty"`
	Date     time.Time `json:"date"`
	Have     bool      `json:"have"`
}

// NewsServer is a Usenet provider configured in a download client.
type NewsServer struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	TLS         bool   `json:"tls"`
	Connections int    `json:"connections"`
	Priority    int    `json:"priority"`
	Enabled     bool   `json:"enabled"`
}

// Stat is one dashboard figure.
type Stat struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"` // "bytes", "bytes/s" or empty
}

// Action is something an app can be told to do.
type Action struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Session is something currently playing.
type Session struct {
	User   string `json:"user"`
	Device string `json:"device"`
	Title  string `json:"title"`
	Paused bool   `json:"paused"`
}

// Choice is a selectable quality profile or root folder.
type Choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Options are the choices needed to add an item.
type Options struct {
	Profiles    []Choice `json:"profiles"`
	RootFolders []Choice `json:"root_folders"`
}

// AddRequest adds a search result to an app's library.
type AddRequest struct {
	ExternalID string `json:"external_id"`
	Profile    string `json:"profile"`
	RootFolder string `json:"root_folder"`
	Monitored  bool   `json:"monitored"`
	Search     bool   `json:"search"`
}

// Capabilities. The names in Capabilities() match the API routes.
type (
	Library interface {
		Library(ctx context.Context) ([]Item, error)
	}
	Lookup interface {
		Lookup(ctx context.Context, term string) ([]Item, error)
	}
	Adder interface {
		Options(ctx context.Context) (Options, error)
		Add(ctx context.Context, r AddRequest) error
	}
	Monitor interface {
		SetMonitored(ctx context.Context, id string, monitored bool) error
	}
	Detailer interface {
		Details(ctx context.Context, id string) (Details, error)
	}
	Episodes interface {
		SetEpisodesMonitored(ctx context.Context, ids []string, monitored bool) error
		SearchEpisodes(ctx context.Context, ids []string) error
		SearchSeason(ctx context.Context, id string, season int) error
	}
	Searcher interface {
		SearchNow(ctx context.Context, id string) error
	}
	Queue interface {
		Jobs(ctx context.Context) ([]Job, error)
	}
	// Control pauses, resumes and removes downloads. Remove keeps the files.
	Control interface {
		Pause(ctx context.Context, id string) error
		Resume(ctx context.Context, id string) error
		Remove(ctx context.Context, id string) error
	}
	// Downloader accepts an NZB or torrent link and returns the job ID when
	// the app reports one.
	Downloader interface {
		Queue
		AddURL(ctx context.Context, link, name, category string) (string, error)
	}
	Calendar interface {
		Calendar(ctx context.Context, from, to time.Time) ([]Event, error)
	}
	NewsServers interface {
		NewsServers(ctx context.Context) ([]NewsServer, error)
	}
	Stats interface {
		Stats(ctx context.Context) ([]Stat, error)
	}
	Actions interface {
		Actions(ctx context.Context) ([]Action, error)
		Run(ctx context.Context, id string) error
	}
	Sessions interface {
		Sessions(ctx context.Context) ([]Session, error)
	}
)

// Capabilities lists what a connector supports.
func Capabilities(a App) []string {
	out := []string{}
	add := func(ok bool, name string) {
		if ok {
			out = append(out, name)
		}
	}
	_, ok := a.(Library)
	add(ok, "library")
	_, ok = a.(Lookup)
	add(ok, "lookup")
	_, ok = a.(Adder)
	add(ok, "add")
	_, ok = a.(Monitor)
	add(ok, "monitor")
	_, ok = a.(Searcher)
	add(ok, "search")
	_, ok = a.(Queue)
	add(ok, "queue")
	_, ok = a.(Control)
	add(ok, "control")
	_, ok = a.(Downloader)
	add(ok, "add-url")
	_, ok = a.(Calendar)
	add(ok, "calendar")
	_, ok = a.(Detailer)
	add(ok, "details")
	_, ok = a.(NewsServers)
	add(ok, "news-servers")
	_, ok = a.(Stats)
	add(ok, "stats")
	_, ok = a.(Actions)
	add(ok, "actions")
	_, ok = a.(Sessions)
	add(ok, "sessions")
	return out
}

// Kind describes one supported app.
type Kind struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Module string   `json:"module"`
	Fields []string `json:"fields"` // which credentials it takes
	// New builds a connector. It must not make requests.
	New func(Settings) (App, error) `json:"-"`
}

// Catalog is the set of supported apps.
type Catalog struct {
	mu    sync.RWMutex
	kinds map[string]Kind
}

// NewCatalog registers kinds, and panics on a duplicate because that is a
// programming mistake.
func NewCatalog(kinds ...Kind) *Catalog {
	c := &Catalog{kinds: map[string]Kind{}}
	for _, k := range kinds {
		if _, ok := c.kinds[k.ID]; ok || k.ID == "" || k.New == nil {
			panic("invalid app kind " + k.ID)
		}
		c.kinds[k.ID] = k
	}
	return c
}

// Get returns the kind with the given ID.
func (c *Catalog) Get(id string) (Kind, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	k, ok := c.kinds[id]
	return k, ok
}

// All returns every kind, ordered by ID.
func (c *Catalog) All() []Kind {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Kind, 0, len(c.kinds))
	for _, k := range c.kinds {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b Kind) int {
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	return out
}

// ErrUnsupported is returned for a capability an app does not have.
var ErrUnsupported = errors.New("this app does not support that")

// ErrInvalid marks a bad value supplied by the caller.
var ErrInvalid = errors.New("invalid")

// Invalid reports a bad identifier supplied by the caller.
func Invalid(what string) error { return fmt.Errorf("%w %s", ErrInvalid, what) }
