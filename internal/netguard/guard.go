// Package netguard keeps server-side fetches away from loopback, private and
// link-local addresses. It is used by the source parser and the stream proxy.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

var (
	ErrBlockedURL  = errors.New("target URL is not allowed")
	ErrBlockedHost = errors.New("target host resolves to a blocked address")
)

// ValidateURL checks the shape of a URL and every address its host resolves to.
func ValidateURL(ctx context.Context, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ErrBlockedURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ErrBlockedURL
	}
	if u.User != nil {
		return ErrBlockedURL
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") {
		return ErrBlockedURL
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("%w: cannot resolve host", ErrBlockedURL)
	}
	for _, addr := range ips {
		if IsBlocked(addr.IP) {
			return ErrBlockedURL
		}
	}
	return nil
}

var blockedV4 = mustCIDRs(
	"0.0.0.0/8",       // this network / unspecified
	"10.0.0.0/8",      // private
	"100.64.0.0/10",   // carrier-grade NAT
	"127.0.0.0/8",     // loopback
	"169.254.0.0/16",  // link-local / cloud metadata
	"172.16.0.0/12",   // private
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation
	"192.88.99.0/24",  // 6to4 relay anycast
	"192.168.0.0/16",  // private
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"224.0.0.0/4",     // multicast
	"240.0.0.0/4",     // reserved / broadcast
)

var blockedV6 = mustCIDRs(
	"::/128",         // unspecified
	"::1/128",        // loopback
	"100::/64",       // discard-only
	"2001::/32",      // Teredo (can tunnel an IPv4 address)
	"2001:2::/48",    // benchmarking
	"2001:10::/28",   // ORCHID
	"2001:20::/28",   // ORCHIDv2
	"2001:db8::/32",  // documentation
	"2002::/16",      // 6to4 (can embed an IPv4 address)
	"3fff::/20",      // documentation (RFC 9637)
	"fec0::/10",      // deprecated site-local
	"64:ff9b::/96",   // NAT64 well-known prefix
	"64:ff9b:1::/48", // NAT64 local-use prefix
	"fc00::/7",       // unique local
	"fe80::/10",      // link-local
	"ff00::/8",       // multicast
)

func mustCIDRs(raw ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(raw))
	for _, item := range raw {
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			panic(err)
		}
		out = append(out, network)
	}
	return out
}

// IsBlocked reports whether an address must not be dialed. IPv4-mapped IPv6
// addresses are reduced to IPv4 first so ::ffff:127.0.0.1 cannot bypass the
// IPv4 checks.
func IsBlocked(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		for _, network := range blockedV4 {
			if network.Contains(v4) {
				return true
			}
		}
		return false
	}
	ip16 := ip.To16()
	if ip16 == nil {
		return true
	}
	for _, network := range blockedV6 {
		if network.Contains(ip16) {
			return true
		}
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// SafeDialContext resolves once, rejects blocked addresses, then dials the IP
// it checked. The hostname is not resolved again, so a second DNS answer
// cannot swap in an internal address between the check and the connection.
func SafeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, ip := range ips {
		if IsBlocked(ip.IP) {
			continue
		}
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, ErrBlockedHost
}
