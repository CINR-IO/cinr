// Package transfer defines the shared download engine boundary.
package transfer

import "context"

type Protocol string

const (
	Usenet  Protocol = "usenet"
	Torrent Protocol = "torrent"
)

type State string

const (
	Queued      State = "queued"
	Downloading State = "downloading"
	Paused      State = "paused"
	Complete    State = "complete"
	Failed      State = "failed"
)

type Request struct {
	Source         string
	Category       string
	Priority       int
	IdempotencyKey string
}
type Job struct {
	ID              string
	State           State
	Name            string
	DownloadedBytes int64
	TotalBytes      int64
	OutputPath      string
	Error           string
}
type Driver interface {
	Protocol() Protocol
	Submit(context.Context, Request) (string, error)
	Jobs(context.Context) ([]Job, error)
	Pause(context.Context, string) error
	Resume(context.Context, string) error
}
