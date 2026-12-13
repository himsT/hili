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

// IsBlocked reports whether an address must not be dialed.
func IsBlocked(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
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
