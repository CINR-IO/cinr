// Package outbound makes requests to the services CINR connects to. It refuses
// redirects, limits response sizes and keeps URLs, which often carry
// credentials, out of error messages.
package outbound

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const maxBody = 32 << 20

// Reach says which addresses may be dialled.
type Reach int

const (
	// Network allows private addresses, for services an administrator set up.
	Network Reach = iota
	// Public refuses anything that is not a public address, for URLs supplied
	// by users who must not reach the server's own network.
	Public
)

var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

func allowed(address string, reach Reach) bool {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return false
	}
	ip := ap.Addr().Unmap()
	// Link-local covers cloud metadata services.
	if ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	if reach == Public {
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !sharedRange.Contains(ip)
	}
	return true
}

// IsPublic reports whether an address is on the public internet.
func IsPublic(ip netip.Addr) bool { return allowed(netip.AddrPortFrom(ip, 1).String(), Public) }

// HTTPClient returns a client that enforces reach on every connection.
func HTTPClient(reach Reach, timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if !allowed(address, reach) {
				return errBlocked
			}
			return nil
		},
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = dialer.DialContext
	// A proxy would do the dialling and skip the address check.
	transport.Proxy = nil
	return &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var errBlocked = errors.New("address is not allowed")

// StatusError is a non-2xx answer.
type StatusError struct{ Code int }

func (e *StatusError) Error() string {
	switch e.Code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "the service rejected the credentials"
	default:
		return fmt.Sprintf("the service returned HTTP %d", e.Code)
	}
}

// ParseBase validates a service address.
func ParseBase(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("enter an http or https address without a username or query")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u, nil
}

// Client talks to one service. It keeps cookies for session-based APIs.
type Client struct {
	base *url.URL
	http *http.Client
}

// New builds a client for the service at raw.
func New(raw string) (*Client, error) {
	u, err := ParseBase(raw)
	if err != nil {
		return nil, err
	}
	hc := HTTPClient(Network, 25*time.Second)
	hc.Jar, _ = cookiejar.New(nil)
	return &Client{u, hc}, nil
}

// Base is the validated service address.
func (c *Client) Base() string { return c.base.String() }

// Request describes one call. Set at most one of Form and JSON.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Form   url.Values
	JSON   any
}

// Response is a read, size-limited answer.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Send performs r and returns any status. Errors never include the URL.
func (c *Client) Send(ctx context.Context, r Request) (*Response, error) {
	u := *c.base
	u.Path += r.Path
	u.RawQuery = r.Query.Encode()
	var body io.Reader
	contentType := ""
	switch {
	case r.Form != nil:
		body, contentType = strings.NewReader(r.Form.Encode()), "application/x-www-form-urlencoded"
	case r.JSON != nil:
		b, err := json.Marshal(r.JSON)
		if err != nil {
			return nil, err
		}
		body, contentType = bytes.NewReader(b), "application/json"
	}
	method := r.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, errors.New("invalid service request")
	}
	for k, v := range r.Header {
		req.Header[k] = v
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, errBlocked) {
			return nil, errBlocked
		}
		return nil, errors.New("the service could not be reached")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, errors.New("the service response was cut off")
	}
	if len(raw) > maxBody {
		return nil, errors.New("the service response is too large")
	}
	return &Response{res.StatusCode, res.Header, raw}, nil
}

// Do performs r, requires a 2xx answer and decodes JSON into out when set.
func (c *Client) Do(ctx context.Context, r Request, out any) error {
	res, err := c.Send(ctx, r)
	if err != nil {
		return err
	}
	if res.Status < 200 || res.Status > 299 {
		return &StatusError{res.Status}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(res.Body, out); err != nil {
		return errors.New("the service sent an unexpected response; check the address")
	}
	return nil
}
