package vpn

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/vpn/vpntest"
)

const example = `[Interface]
PrivateKey = AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=
Address = 10.2.0.2/32, fd00::2/128
DNS = 10.2.0.1, home.lan
MTU = 1280

[Peer]
# NL-FREE#1
PublicKey = AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = vpn.example.com:51820
PersistentKeepalive = 25
`

func TestParse(t *testing.T) {
	c, err := parse("\ufeff" + strings.ReplaceAll(example, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.host() != "vpn.example.com" || len(c.addresses) != 2 || len(c.dns) != 1 || c.mtu != 1280 || c.keepalive != 25 {
		t.Fatalf("%+v", c)
	}
	for name, text := range map[string]string{
		"an OpenVPN file":   "client\nremote vpn.example.com 1194\n",
		"no key":            strings.Replace(example, "PrivateKey", "Private", 1),
		"a short key":       strings.Replace(example, "PrivateKey = AAEC", "PrivateKey = ", 1),
		"split tunnel":      strings.Replace(example, "0.0.0.0/0, ::/0", "10.0.0.0/8", 1),
		"two peers":         example + "[Peer]\n",
		"a bad endpoint":    strings.Replace(example, "vpn.example.com:51820", "vpn.example.com", 1),
		"a bad address":     strings.Replace(example, "10.2.0.2/32", "nonsense", 1),
		"an injected value": strings.Replace(example, "vpn.example.com:51820", "host:1\nPublicKey = x", 1),
		"too large":         example + strings.Repeat("#", maxConfig),
	} {
		if _, err := parse(text); err == nil {
			t.Error("accepted", name)
		}
	}
}

func service(t *testing.T) *Service {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	box, err := secrets.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(db, box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// A real WireGuard server on the far side of a real tunnel.
func TestTunnel(t *testing.T) {
	conf := vpntest.Start(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := strings.Cut(r.RemoteAddr, ":")
		fmt.Fprintf(w, "fl=1\nip=%s\nloc=NL\n", host)
	}))
	s := service(t)
	s.checkURL = "http://" + vpntest.Address + "/trace"
	id, err := s.Add("Netherlands", conf)
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := s.db.QueryRow("SELECT config FROM vpn_profiles").Scan(&stored); err != nil || !secrets.Sealed(stored) || strings.Contains(stored, "PrivateKey") {
		t.Fatal("the keys are not encrypted", err)
	}
	got, err := s.Test(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.IP != "10.9.0.2" || got.Country != "NL" {
		t.Fatalf("not through the tunnel: %+v", got)
	}
	// Nothing private is dialled, on either side.
	via, err := s.Transport(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"http://10.0.0.1/", "http://127.0.0.1/", "http://169.254.169.254/", "http://[::1]/"} {
		req, _ := http.NewRequest(http.MethodGet, address, nil)
		if _, err := via.RoundTrip(req); err == nil {
			t.Error("reached", address)
		}
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Server != "127.0.0.1" {
		t.Fatal(list, err)
	}

	s.UsedBy = func(int64) ([]string, error) { return []string{"Home"}, nil }
	if err := s.Delete(id); err == nil || !strings.Contains(err.Error(), "Home") {
		t.Fatal("removed a location in use", err)
	}
	s.UsedBy = nil
	s.Enabled = func() bool { return false }
	if _, err := s.Transport(context.Background(), id); err == nil {
		t.Fatal("used while switched off")
	}
	s.Enabled = nil
	if err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Transport(context.Background(), id); err == nil {
		t.Fatal("used after removal")
	}
}

// With a wrong key nothing answers, and nothing goes out another way.
func TestWrongKeyReachesNothing(t *testing.T) {
	reached := false
	conf := vpntest.Start(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	conf = regexp.MustCompile(`PublicKey = .*`).ReplaceAllString(conf, "PublicKey = AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
	s := service(t)
	id, err := s.Add("Broken", conf)
	if err != nil {
		t.Fatal(err)
	}
	via, err := s.Transport(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+vpntest.Address, nil)
	if _, err := via.RoundTrip(req); err == nil || reached {
		t.Fatal("got through with the wrong key")
	}
}
