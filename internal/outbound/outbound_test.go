package outbound

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAllowedAddresses(t *testing.T) {
	for _, tc := range []struct {
		address         string
		network, public bool
	}{
		{"93.184.216.34:80", true, true},
		{"192.168.1.10:80", true, false},
		{"127.0.0.1:80", true, false},
		{"100.100.0.1:80", true, false},
		{"[::1]:80", true, false},
		{"[::ffff:10.0.0.1]:80", true, false},
		{"169.254.169.254:80", false, false},
		{"0.0.0.0:80", false, false},
	} {
		if got := allowed(tc.address, Network); got != tc.network {
			t.Errorf("network %s = %v", tc.address, got)
		}
		if got := allowed(tc.address, Public); got != tc.public {
			t.Errorf("public %s = %v", tc.address, got)
		}
	}
}

func TestPublicReachBlocksLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("reached") }))
	defer server.Close()
	if _, err := HTTPClient(Public, time.Second).Get(server.URL); err == nil {
		t.Fatal("expected refusal")
	}
}

func TestErrorsHideCredentialsAndRedirectsStop(t *testing.T) {
	c, err := New("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Send(context.Background(), Request{Path: "/api", Query: map[string][]string{"apikey": {"topsecret"}}})
	if err == nil || strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("error = %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.invalid/", http.StatusFound)
	}))
	defer server.Close()
	c, _ = New(server.URL)
	res, err := c.Send(context.Background(), Request{})
	if err != nil || res.Status != http.StatusFound {
		t.Fatalf("redirect: %v %v", res, err)
	}
	for _, bad := range []string{"file:///etc/passwd", "http://user:pw@host", "http://host?x=1", "host:80"} {
		if _, err := ParseBase(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
