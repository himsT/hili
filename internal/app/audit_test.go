package app

import "testing"

func TestNormalizeAuditIP(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1":      "127.0.0.1",
		" 203.0.113.9 ":  "203.0.113.9",
		"2001:db8::1":    "2001:db8::1",
		"not-an-ip":      "",
		"127.0.0.1;drop": "",
		"":               "",
	}
	for input, want := range cases {
		if got := normalizeAuditIP(input); got != want {
			t.Errorf("normalizeAuditIP(%q) = %q, want %q", input, got, want)
		}
	}
}
