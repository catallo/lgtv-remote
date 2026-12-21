package main

import (
	"encoding/hex"
	"fmt"
	"net"
	"strings"
)

// SendWOL sends a Wake-on-LAN magic packet to the given MAC address.
func SendWOL(macAddr, tvIP string) error {
	mac, err := parseMAC(macAddr)
	if err != nil {
		return fmt.Errorf("invalid MAC address %q: %w", macAddr, err)
	}

	// Magic packet: 6 bytes of 0xFF followed by MAC repeated 16 times
	packet := make([]byte, 102)
	for i := 0; i < 6; i++ {
		packet[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(packet[6+i*6:], mac)
	}

	local, broadcast := wolTarget(net.ParseIP(tvIP), localIPv4Networks())
	conn, err := net.DialUDP("udp4", local, &net.UDPAddr{
		IP:   broadcast,
		Port: 9,
	})
	if err != nil {
		return fmt.Errorf("creating UDP connection: %w", err)
	}
	defer conn.Close()

	_, err = conn.Write(packet)
	if err != nil {
		return fmt.Errorf("sending magic packet: %w", err)
	}
	return nil
}

func parseMAC(s string) ([]byte, error) {
	s = strings.ReplaceAll(s, ":", "")
	s = strings.ReplaceAll(s, "-", "")
	if len(s) != 12 {
		return nil, fmt.Errorf("expected 12 hex digits, got %d", len(s))
	}
	return hex.DecodeString(s)
}

func localIPv4Networks() []*net.IPNet {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var networks []*net.IPNet
	for _, iface := range interfaces {
		const required = net.FlagUp | net.FlagBroadcast
		if iface.Flags&required != required || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil {
				networks = append(networks, n)
			}
		}
	}
	return networks
}

// Prefer the most specific connected subnet and bind to its local address.
func wolTarget(tv net.IP, networks []*net.IPNet) (*net.UDPAddr, net.IP) {
	var local *net.UDPAddr
	broadcast := net.IPv4bcast
	best := 0
	for _, n := range networks {
		prefix, bits := n.Mask.Size()
		ip := n.IP.To4()
		if bits != 32 || prefix <= best || prefix > 30 || ip == nil || ip.IsLoopback() || ip.IsUnspecified() || !n.Contains(tv) {
			continue
		}
		best = prefix
		local = &net.UDPAddr{IP: ip}
		broadcast = make(net.IP, net.IPv4len)
		for i := range broadcast {
			broadcast[i] = ip[i] | ^n.Mask[i]
		}
	}
	return local, broadcast
}
