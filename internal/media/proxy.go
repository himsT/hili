package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hili/internal/netguard"
)

// BlockedError means the source refused the stream (403/410). The caller should
// count it toward a refresh and tell the viewer the source is unavailable.
type BlockedError struct {
	Status int
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("source returned %d", e.Status)
}

type Proxy struct {
	client   *http.Client
	validate func(context.Context, string) error
}

func New() *Proxy {
	return NewWithTransport(&http.Transport{
		DialContext:           netguard.SafeDialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
	})
}

// NewWithTransport is for tests. Production uses New.
func NewWithTransport(rt http.RoundTripper) *Proxy {
	p := &Proxy{
		validate: netguard.ValidateURL,
	}
	p.client = &http.Client{
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return p.validate(req.Context(), req.URL.String())
		},
	}
	return p
}

// Open fetches a media URL with the headers stored on video_streams. Only a
// fixed header set is forwarded; cookies and credentials are dropped even if a
// row somehow contains them. The body is not buffered.
func (p *Proxy) Open(ctx context.Context, target string, headers map[string]string, rangeHeader string) (*http.Response, error) {
	if err := p.validate(ctx, target); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range safeHeaders(headers) {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; hili/0.1)")
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		_ = resp.Body.Close()
		return nil, &BlockedError{Status: resp.StatusCode}
	}
	return resp, nil
}

var forwardedResponseHeaders = []string{
	"Content-Type",
	"Content-Length",
	"Content-Range",
	"Accept-Ranges",
	"ETag",
	"Last-Modified",
}

// CopyResponseHeaders copies the media headers a player needs. CORS and Set-Cookie
// never leave this function.
func CopyResponseHeaders(dst, src http.Header) {
	for _, key := range forwardedResponseHeaders {
		if value := src.Get(key); value != "" {
			dst.Set(key, value)
		}
	}
}

var safeVideoTypes = map[string]bool{
	"video/mp4":        true,
	"video/webm":       true,
	"video/mp2t":       true,
	"video/ogg":        true,
	"video/quicktime":  true,
	"video/x-matroska": true,
}

var safeAudioTypes = map[string]bool{
	"audio/mp4":  true,
	"audio/webm": true,
	"audio/mpeg": true,
	"audio/ogg":  true,
	"audio/aac":  true,
	"audio/flac": true,
	"audio/wav":  true,
}

// SafeMediaContentType never forwards arbitrary upstream Content-Type values
// (an attacker-controlled source could return text/html or image/svg+xml on
// our origin). Only known audio/video types survive; otherwise the element kind
// decides the fallback.
func SafeMediaContentType(kind, contentType string) string {
	base := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.IndexByte(base, ';'); idx >= 0 {
		base = strings.TrimSpace(base[:idx])
	}
	if kind == "audio" {
		if safeAudioTypes[base] {
			return base
		}
		return "audio/mp4"
	}
	if safeVideoTypes[base] {
		return base
	}
	return "video/mp4"
}

func safeHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	allowed := map[string]string{
		"user-agent":      "User-Agent",
		"referer":         "Referer",
		"origin":          "Origin",
		"accept":          "Accept",
		"accept-language": "Accept-Language",
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if canonical, ok := allowed[strings.ToLower(k)]; ok {
			if cleaned := safeHeaderValue(v); cleaned != "" {
				out[canonical] = cleaned
			}
		}
	}
	return out
}

func safeHeaderValue(v string) string {
	v = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(v))
	if runes := []rune(v); len(runes) > 1024 {
		return string(runes[:1024])
	}
	return v
}
