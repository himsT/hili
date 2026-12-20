package api

import "testing"

func TestCSVSafeEscapesFormulaAndControlPrefixes(t *testing.T) {
	cases := map[string]string{
		"=1+1":         "'=1+1",
		"+cmd":         "'+cmd",
		"-2+3":         "'-2+3",
		"@SUM(A1:A2)":  "'@SUM(A1:A2)",
		"\t=1+1":       "'\t=1+1",
		" \t=cmd":      "' \t=cmd",
		"\r=1+1":       "'\r=1+1",
		"normal":       "normal",
		"https://a/b":  "https://a/b",
		"":             "",
		"  plain text": "  plain text",
	}
	for input, want := range cases {
		if got := csvSafe(input); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCSVSafeEscapesUnicodePrefixes(t *testing.T) {
	cases := map[string]string{
		"\u00a0=1+1": "'\u00a0=1+1",
		"\ufeff+cmd": "'\ufeff+cmd",
		"\x01=cmd":   "'\x01=cmd",
		"\u200b@SUM": "'\u200b@SUM",
		"plain text": "plain text",
	}
	for input, want := range cases {
		if got := csvSafe(input); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", input, got, want)
		}
	}
}
