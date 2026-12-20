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
