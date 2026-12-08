package main

import (
	"fmt"
	"net"
	"net/http"
	"sort"
)

func detectLANIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var ips []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || !isPrivateIPv4(ip) {
				continue
			}
			ips = append(ips, ip.String())
		}
	}

	sort.Strings(ips)
	ips = dedupeStrings(ips)
	if len(ips) < 2 {
		return ips
	}

	// Connecting a UDP socket selects a local route without sending a packet.
	// Prefer that interface over an alphabetically earlier virtual adapter.
	peer := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 9}
	conn, err := net.DialUDP("udp4", nil, peer)
	if err == nil {
		preferred := conn.LocalAddr().(*net.UDPAddr).IP.String()
		conn.Close()
		for i, ip := range ips {
			if ip == preferred {
				copy(ips[1:i+1], ips[:i])
				ips[0] = preferred
				break
			}
		}
	}
	return ips
}

func isPrivateIPv4(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip[0] == 10 {
		return true
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return true
	}
	if ip[0] == 192 && ip[1] == 168 {
		return true
	}
	return false
}

func makeDisplayURL(host string, port int) string {
	return fmt.Sprintf("http://%s:%d/", host, port)
}

func makeStatusURL(host string, port int) string {
	return fmt.Sprintf("http://%s:%d/status", host, port)
}

func isLoopbackRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
