package vpn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/CINR-IO/cinr/internal/outbound"
)

// tunnel is one running WireGuard connection with its own network stack.
type tunnel struct {
	device    *device.Device
	net       *netstack.Net
	transport *http.Transport
}

func open(ctx context.Context, c config) (*tunnel, error) {
	// The VPN server's own name has to be looked up before the tunnel exists.
	host, port, err := net.SplitHostPort(c.endpoint)
	if err != nil {
		return nil, errors.New("the VPN server address is not valid")
	}
	found, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(found) == 0 {
		return nil, errors.New("the VPN server name could not be found")
	}
	server := found[0]
	for _, ip := range found {
		if ip.Unmap().Is4() {
			server = ip
			break
		}
	}
	number, err := strconv.Atoi(port)
	if err != nil {
		return nil, errors.New("the VPN server port is not valid")
	}
	nic, stack, err := netstack.CreateNetTUN(c.addresses, c.dns, c.mtu)
	if err != nil {
		return nil, fmt.Errorf("start VPN network: %w", err)
	}
	d := device.NewDevice(nic, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	var set strings.Builder
	fmt.Fprintf(&set, "private_key=%s\npublic_key=%s\n", c.privateKey, c.publicKey)
	if c.presharedKey != "" {
		fmt.Fprintf(&set, "preshared_key=%s\n", c.presharedKey)
	}
	fmt.Fprintf(&set, "endpoint=%s\nallowed_ip=0.0.0.0/0\nallowed_ip=::/0\n", netip.AddrPortFrom(server.Unmap(), uint16(number)))
	if c.keepalive > 0 {
		fmt.Fprintf(&set, "persistent_keepalive_interval=%d\n", c.keepalive)
	}
	if err = d.IpcSet(set.String()); err == nil {
		err = d.Up()
	}
	if err != nil {
		d.Close()
		return nil, errors.New("the VPN tunnel could not be started")
	}
	t := &tunnel{device: d, net: stack}
	t.transport = &http.Transport{
		DialContext:           t.dial,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       time.Minute,
		MaxIdleConnsPerHost:   4,
	}
	return t, nil
}

var errUnreachable = errors.New("could not connect through the VPN")

// dial connects through the tunnel. Names are looked up through it too, so the
// home network's DNS never sees them. Only public addresses are dialled: there
// is nothing private to reach on the far side.
func (t *tunnel) dial(ctx context.Context, network, address string) (net.Conn, error) {
	if !strings.HasPrefix(network, "tcp") {
		return nil, errUnreachable
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errUnreachable
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil, errUnreachable
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	names := []string{host}
	if _, err := netip.ParseAddr(host); err != nil {
		if names, err = t.net.LookupContextHost(ctx, host); err != nil {
			return nil, errUnreachable
		}
	}
	for _, name := range names {
		ip, err := netip.ParseAddr(name)
		if err != nil || !outbound.IsPublic(ip) {
			continue
		}
		c, err := t.net.DialContextTCPAddrPort(ctx, netip.AddrPortFrom(ip.Unmap(), uint16(number)))
		if err == nil {
			return c, nil
		}
	}
	return nil, errUnreachable
}

func (t *tunnel) close() {
	t.transport.CloseIdleConnections()
	t.device.Close()
}
