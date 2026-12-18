package geo

import (
	"os"
	"testing"
)

func TestLookupRealDatabase(t *testing.T) {
	path := os.Getenv("HILI_TEST_GEOIP_DB")
	if path == "" {
		t.Skip("set HILI_TEST_GEOIP_DB to a GeoLite2/GeoIP2 City mmdb to run")
	}
	g, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer g.Close()

	cases := map[string]string{
		"81.2.69.160":   "英国 · 英格兰 · 伦敦",
		"216.160.83.56": "美国 · 华盛顿州 · Milton",
		"127.0.0.1":     "",
		"not-an-ip":     "",
	}
	for ip, want := range cases {
		if got := g.Lookup(ip); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", ip, got, want)
		}
	}
}
