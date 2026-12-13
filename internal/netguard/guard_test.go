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
	blocked := []string{"127.0.0.1", "::1", "10.0.0.1", "169.254.1.1", "fe80::1", "0.0.0.0"}
	for _, raw := range blocked {
		if !IsBlocked(parseIP(t, raw)) {
			t.Errorf("%s not blocked", raw)
		}
	}
	if IsBlocked(parseIP(t, "1.1.1.1")) {
		t.Fatal("public address blocked")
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
