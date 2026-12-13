// Package vpn runs WireGuard tunnels inside CINR, so live TV can be fetched
// through a VPN without root, a network device or another container. Only the
// connections CINR makes through a tunnel use it.
package vpn

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"

	"github.com/CINR-IO/cinr/internal/web"
)

const maxConfig = 16 << 10

// config is what CINR uses from a WireGuard file. Keys are hex encoded.
type config struct {
	privateKey, publicKey, presharedKey string
	endpoint                            string
	addresses, dns                      []netip.Addr
	mtu, keepalive                      int
}

func (c config) host() string {
	host, _, _ := net.SplitHostPort(c.endpoint)
	return host
}

// parse reads a wg-quick file. Lines such as PostUp run commands in other
// clients; they are ignored here and nothing from the file is ever executed.
func parse(text string) (config, error) {
	c := config{mtu: 1420}
	bad := func(message string) (config, error) { return config{}, web.BadRequest(message) }
	if len(text) > maxConfig {
		return bad("That file is too large to be a WireGuard configuration")
	}
	section, peers := "", 0
	var routesAll bool
	for _, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			if section == "[peer]" {
				peers++
			}
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
		var err error
		switch section + name {
		case "[interface]privatekey":
			c.privateKey, err = key(value)
		case "[peer]publickey":
			c.publicKey, err = key(value)
		case "[peer]presharedkey":
			c.presharedKey, err = key(value)
		case "[interface]address":
			err = addresses(value, &c.addresses)
		case "[interface]dns":
			// wg-quick also takes search domains here; only servers matter.
			for _, v := range strings.Split(value, ",") {
				if ip, e := netip.ParseAddr(strings.TrimSpace(v)); e == nil {
					c.dns = append(c.dns, ip)
				}
			}
		case "[interface]mtu":
			if n, e := strconv.Atoi(value); e == nil && n >= 576 && n <= 1500 {
				c.mtu = n
			}
		case "[peer]endpoint":
			host, port, e := net.SplitHostPort(value)
			if n, e2 := strconv.Atoi(port); e != nil || e2 != nil || n < 1 || n > 65535 || host == "" {
				err = errors.New("endpoint")
			}
			c.endpoint = value
		case "[peer]allowedips":
			for _, v := range strings.Split(value, ",") {
				if p, e := netip.ParsePrefix(strings.TrimSpace(v)); e == nil && p.Bits() == 0 {
					routesAll = true
				}
			}
		case "[peer]persistentkeepalive":
			if n, e := strconv.Atoi(value); e == nil && n >= 0 && n <= 65535 {
				c.keepalive = n
			}
		}
		if err != nil {
			return bad("The file has a " + name + " that is not valid")
		}
	}
	switch {
	case c.privateKey == "" || c.publicKey == "" || c.endpoint == "" || len(c.addresses) == 0:
		return bad("Upload a WireGuard .conf file with a PrivateKey, Address, PublicKey and Endpoint")
	case peers != 1:
		return bad("The file must have exactly one [Peer] section")
	case !routesAll:
		return bad("This file only sends some traffic through the VPN. AllowedIPs must include 0.0.0.0/0")
	}
	if len(c.dns) == 0 {
		c.dns = []netip.Addr{netip.MustParseAddr("1.1.1.1")}
	}
	return c, nil
}

func key(value string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return "", errors.New("key")
	}
	return hex.EncodeToString(raw), nil
}

func addresses(value string, out *[]netip.Addr) error {
	for _, v := range strings.Split(value, ",") {
		v = strings.TrimSpace(v)
		if p, err := netip.ParsePrefix(v); err == nil {
			*out = append(*out, p.Addr())
		} else if a, err := netip.ParseAddr(v); err == nil {
			*out = append(*out, a)
		} else {
			return err
		}
	}
	return nil
}
