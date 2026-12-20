package media

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOpenForwardsOnlySafeHeaders(t *testing.T) {
	var seen *http.Request
	p := NewWithTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		seen = r
		return &http.Response{
			StatusCode: 206,
			Body:       io.NopCloser(strings.NewReader("data")),
			Header:     http.Header{"Content-Range": []string{"bytes 0-3/10"}},
		}, nil
	}))
	p.validate = func(context.Context, string) error { return nil }

	resp, err := p.Open(context.Background(), "https://cdn.example/v.m4s", map[string]string{
		"Referer":       "https://www.bilibili.com",
		"User-Agent":    "UA",
		"Cookie":        "SESSDATA=secret",
		"Authorization": "Bearer secret",
	}, "bytes=0-3")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if seen.Header.Get("Referer") != "https://www.bilibili.com" {
		t.Fatalf("referer = %q", seen.Header.Get("Referer"))
	}
	if seen.Header.Get("Range") != "bytes=0-3" {
		t.Fatalf("range = %q", seen.Header.Get("Range"))
	}
	if seen.Header.Get("Cookie") != "" || seen.Header.Get("Authorization") != "" {
		t.Fatalf("sensitive headers forwarded: %v", seen.Header)
	}
}

func TestOpenReportsBlockedSource(t *testing.T) {
	p := NewWithTransport(rtFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusForbidden,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}))
	p.validate = func(context.Context, string) error { return nil }

	_, err := p.Open(context.Background(), "https://cdn.example/v.m4s", nil, "")
	var blocked *BlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("err = %v, want BlockedError", err)
	}
	if blocked.Status != 403 {
		t.Fatalf("status = %d", blocked.Status)
	}
}

func TestCopyResponseHeaders(t *testing.T) {
	src := http.Header{
		"Content-Type":                []string{"video/mp4"},
		"Content-Range":               []string{"bytes 0-3/10"},
		"Set-Cookie":                  []string{"a=b"},
		"Access-Control-Allow-Origin": []string{"*"},
	}
	dst := http.Header{}
	CopyResponseHeaders(dst, src)
	if dst.Get("Content-Type") != "video/mp4" || dst.Get("Content-Range") == "" {
		t.Fatalf("media headers missing: %v", dst)
	}
	if dst.Get("Set-Cookie") != "" || dst.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected headers copied: %v", dst)
	}
}

func TestSafeMediaContentTypeOnlyAllowsMedia(t *testing.T) {
	cases := []struct {
		kind, input, want string
	}{
		{"video", "video/mp4", "video/mp4"},
		{"video", "video/webm; charset=binary", "video/webm"},
		{"video", "video/mp2t", "video/mp2t"},
		{"video", "text/html", "video/mp4"},
		{"video", "image/svg+xml", "video/mp4"},
		{"video", "", "video/mp4"},
		{"audio", "audio/mp4", "audio/mp4"},
		{"audio", "audio/mpeg", "audio/mpeg"},
		{"audio", "application/xhtml+xml", "audio/mp4"},
		{"audio", "video/mp4", "audio/mp4"},
	}
	for _, tc := range cases {
		if got := SafeMediaContentType(tc.kind, tc.input); got != tc.want {
			t.Errorf("SafeMediaContentType(%q, %q) = %q, want %q", tc.kind, tc.input, got, tc.want)
		}
	}
}

func TestSafeHeaderValueStripsControlCharsAndCapsLength(t *testing.T) {
	in := map[string]string{"User-Agent": "UA\r\nX: y\x00" + strings.Repeat("a", 2000)}
	out := safeHeaders(in)
	got := out["User-Agent"]
	if strings.ContainsAny(got, "\r\n\x00") || len([]rune(got)) > 1024 || !strings.HasPrefix(got, "UAX: y") {
		t.Fatalf("header not sanitized: %q", got)
	}
}
