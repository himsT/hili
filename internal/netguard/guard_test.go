package netguard

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestValidateURLBlocksInternalTargets(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cases := []string{
		"http://127.0.0.1/x",
		"http://[::1]/x",
		"http://169.254.169.254/latest/meta-data",
		"http://10.1.2.3/x",
		"http://192.168.0.1/x",
		"http://172.16.0.1/x",
		"http://localhost/x",
		"http://service.internal/x",
		"ftp://example.com/x",
		"https://user:pass@example.com/x",
	}
	for _, raw := range cases {
		if err := ValidateURL(ctx, raw); !errors.Is(err, ErrBlockedURL) {
			t.Errorf("%q: err = %v", raw, err)
		}
	}
}

func TestSafeDialContextRefusesLoopback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := SafeDialContext(ctx, "tcp", "127.0.0.1:80")
	if !errors.Is(err, ErrBlockedHost) {
		t.Fatalf("err = %v, want ErrBlockedHost", err)
	}
}

func TestIsBlocked(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "::1", "10.0.0.1", "169.254.1.1", "fe80::1", "0.0.0.0",
		"100.64.0.1", "100.127.255.254", "198.18.0.1", "198.19.255.254",
		"192.0.0.1", "192.0.2.1", "198.51.100.1", "203.0.113.1",
		"224.0.0.1", "240.0.0.1", "255.255.255.255",
		"2001:db8::1", "2001::1", "2002:7f00:1::1", "64:ff9b::7f00:1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "fc00::1", "ff02::1",
	}
	for _, raw := range blocked {
		if !IsBlocked(parseIP(t, raw)) {
			t.Errorf("%s not blocked", raw)
		}
	}
	public := []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2606:4700:4700::1111", "::ffff:1.1.1.1"}
	for _, raw := range public {
		if IsBlocked(parseIP(t, raw)) {
			t.Errorf("public address %s blocked", raw)
		}
	}
}

func parseIP(t *testing.T, raw string) net.IP {
	t.Helper()
	ip := net.ParseIP(raw)
	if ip == nil {
		t.Fatalf("bad test IP %q", raw)
	}
	return ip
}

func TestIsBlockedAdditionalReservedIPv6(t *testing.T) {
	for _, raw := range []string{"fec0::1", "2001:20::1", "3fff::1"} {
		if !IsBlocked(parseIP(t, raw)) {
			t.Errorf("%s not blocked", raw)
		}
	}
}
