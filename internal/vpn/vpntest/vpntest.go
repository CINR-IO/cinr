// Package vpntest runs a real WireGuard server in memory, standing in for a VPN
// provider in tests.
package vpntest

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"testing"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

// Address is where the handler answers, reachable only through the tunnel.
const Address = "203.0.113.1"

// Start serves handler at http://Address behind a WireGuard server and returns
// the .conf file a client uploads to reach it.
func Start(t *testing.T, handler http.Handler) string {
	t.Helper()
	key := func() *ecdh.PrivateKey {
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	server, client := key(), key()
	nic, stack, err := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr(Address)}, nil, 1420)
	if err != nil {
		t.Fatal(err)
	}
	d := device.NewDevice(nic, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(d.Close)
	// A free port is found first: on a machine without IPv6 the device does not
	// report the one it chose.
	probe, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := probe.LocalAddr().(*net.UDPAddr).Port
	probe.Close()
	err = d.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=%d\npublic_key=%s\nallowed_ip=10.9.0.2/32\n",
		hex.EncodeToString(server.Bytes()), port, hex.EncodeToString(client.PublicKey().Bytes())))
	if err == nil {
		err = d.Up()
	}
	if err != nil {
		t.Fatal(err)
	}
	listener, err := stack.ListenTCP(&net.TCPAddr{IP: net.ParseIP(Address), Port: 80})
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: handler}
	go srv.Serve(listener)
	t.Cleanup(func() { srv.Close() })
	encode := base64.StdEncoding.EncodeToString
	return fmt.Sprintf(`[Interface]
PrivateKey = %s
Address = 10.9.0.2/32
PostUp = touch /tmp/must-not-run

[Peer]
PublicKey = %s
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = 127.0.0.1:%d
`, encode(client.Bytes()), encode(server.PublicKey().Bytes()), port)
}
