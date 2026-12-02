package auth

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// ClientIPResolver trusts forwarding headers only when RemoteAddr belongs to
// a configured reverse-proxy network.
type ClientIPResolver struct {
	TrustedProxyCIDRs []*net.IPNet
}

// ParseTrustedProxyCIDRs parses a comma-separated CIDR allowlist. Empty input
// means forwarded headers are ignored.
func ParseTrustedProxyCIDRs(value string) ([]*net.IPNet, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var networks []*net.IPNet
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, errors.New("trusted proxy CIDR list contains an empty entry")
		}
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR")
		}
		networks = append(networks, network)
	}
	return networks, nil
}

// Resolve returns the client address from the peer unless that peer is a
// configured trusted proxy. In that case, it walks X-Forwarded-For from the
// nearest hop outward and returns the first address outside trusted networks.
func (r ClientIPResolver) Resolve(request *http.Request) (string, bool) {
	if request == nil {
		return "", false
	}
	peer := parseRemoteIP(request.RemoteAddr)
	if peer == nil {
		return "", false
	}
	if !r.isTrusted(peer) {
		return peer.String(), true
	}

	forwarded := strings.TrimSpace(request.Header.Get("X-Forwarded-For"))
	if forwarded == "" {
		return peer.String(), true
	}
	addresses := strings.Split(forwarded, ",")
	for i := len(addresses) - 1; i >= 0; i-- {
		address := parseForwardedIP(addresses[i])
		if address == nil {
			return "", false
		}
		if !r.isTrusted(address) {
			return address.String(), true
		}
	}
	return peer.String(), true
}

func (r ClientIPResolver) isTrusted(ip net.IP) bool {
	for _, network := range r.TrustedProxyCIDRs {
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

func parseRemoteIP(remoteAddress string) net.IP {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err == nil {
		return normalizeIP(net.ParseIP(host))
	}
	return normalizeIP(net.ParseIP(strings.Trim(remoteAddress, "[]")))
}

func parseForwardedIP(value string) net.IP {
	value = strings.TrimSpace(value)
	return normalizeIP(net.ParseIP(strings.Trim(value, "[]")))
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if ipv4 := ip.To4(); ipv4 != nil {
		return ipv4
	}
	return ip.To16()
}
