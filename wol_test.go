package main

import (
	"net"
	"testing"
)

func TestWOLTarget(t *testing.T) {
	var networks []*net.IPNet
	for _, cidr := range []string{"192.168.1.8/24", "10.3.1.7/16", "10.3.18.6/20", "10.3.19.132/26", "10.3.19.145/31", "10.3.19.144/32", "2001:db8::1/64", "127.0.0.1/8"} {
		ip, n, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		networks = append(networks, n)
	}
	for _, tc := range []struct{ tv, src, dst string }{
		{"192.168.1.42", "192.168.1.8", "192.168.1.255"},
		{"10.3.19.144", "10.3.19.132", "10.3.19.191"},
		{"10.3.21.8", "10.3.18.6", "10.3.31.255"},
		{"10.3.120.12", "10.3.1.7", "10.3.255.255"},
		{"10.4.0.1", "", "255.255.255.255"},
		{"127.0.0.2", "", "255.255.255.255"},
		{"2001:db8::2", "", "255.255.255.255"},
		{"invalid", "", "255.255.255.255"},
		{"", "", "255.255.255.255"},
	} {
		local, dst := wolTarget(net.ParseIP(tc.tv), networks)
		src := ""
		if local != nil {
			src = local.IP.String()
		}
		if src != tc.src || dst.String() != tc.dst {
			t.Errorf("%q: got %s -> %s, want %s -> %s", tc.tv, src, dst, tc.src, tc.dst)
		}
	}
}
