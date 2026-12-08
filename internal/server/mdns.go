package server

import (
	"context"
	"log"
	"net"
	"os"

	"github.com/pion/mdns/v2"
	"golang.org/x/net/ipv4"
)

// startMDNS advertises omawebdeck.local on the LAN using pion/mdns/v2 (already in go.mod)
// without leaking version numbers or secrets in TXT records.
func startMDNS(ctx context.Context) {
	addr, err := net.ResolveUDPAddr("udp4", "224.0.0.251:5353")
	if err != nil {
		return
	}
	l4, err := net.ListenUDP("udp4", addr)
	if err != nil {
		log.Printf("[mdns] disabled (bind :5353: %v)", err)
		return
	}
	names := []string{"omawebdeck.local"}
	if h, err := os.Hostname(); err == nil && h != "" {
		names = append(names, h+".local")
	}
	conn, err := mdns.NewServer(
		ipv4.NewPacketConn(l4),
		nil,
		mdns.WithLocalNames(names...),
	)
	if err != nil {
		_ = l4.Close()
		log.Printf("[mdns] server error: %v", err)
		return
	}
	log.Printf("[mdns] advertising %v", names)
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
}
