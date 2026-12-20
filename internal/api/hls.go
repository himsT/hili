package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var hlsURIAttr = regexp.MustCompile(`URI="([^"]+)"`)

func isHLSManifest(targetURL, contentType string) bool {
	ct := strings.ToLower(contentType)
	u := strings.ToLower(targetURL)
	return strings.Contains(ct, "mpegurl") ||
		strings.Contains(u, ".m3u8") ||
		strings.Contains(u, "hls_playlist") ||
		strings.Contains(u, "/manifest/hls")
}

func hlsSigningKey(secret string) []byte {
	sum := sha256.Sum256([]byte("hili-hls-signing-v1:" + secret))
	return sum[:]
}

func hlsSignature(secret string, videoID int64, quality, kind, targetURL string) string {
	mac := hmac.New(sha256.New, hlsSigningKey(secret))
	fmt.Fprintf(mac, "%d|%s|%s|%s", videoID, quality, kind, targetURL)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func signedHLSURL(secret string, videoID int64, quality, kind, targetURL string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(targetURL))
	sig := hlsSignature(secret, videoID, quality, kind, targetURL)
	query := url.Values{"u": {payload}, "s": {sig}}
	return fmt.Sprintf("/api/stream/%d/%s/%s?%s",
		videoID, url.PathEscape(quality), url.PathEscape(kind), query.Encode())
}

func verifyHLSSignature(secret string, videoID int64, quality, kind, payload, sig string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || len(raw) == 0 {
		return "", false
	}
	target := string(raw)
	expected := hlsSignature(secret, videoID, quality, kind, target)
	if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
		return "", false
	}
	return target, true
}

func resolveHLSRef(base *url.URL, raw string) (string, bool) {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || ref.String() == "" {
		return "", false
	}
	if ref.Scheme == "" {
		ref = base.ResolveReference(ref)
	}
	if ref.Scheme != "http" && ref.Scheme != "https" {
		return "", false
	}
	return ref.String(), true
}

// rewriteHLSManifest turns every variant, segment, key and init-map URI into a
// signed URL on this server, so playlists keep working through the proxy and
// source addresses never reach the browser.
func rewriteHLSManifest(body []byte, baseURL string, sign func(string) string) []byte {
	base, err := url.Parse(baseURL)
	if err != nil {
		return body
	}
	lines := strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if strings.Contains(trimmed, `URI="`) {
				lines[i] = hlsURIAttr.ReplaceAllStringFunc(trimmed, func(match string) string {
					raw := match[5 : len(match)-1]
					resolved, ok := resolveHLSRef(base, raw)
					if !ok {
						return match
					}
					return `URI="` + sign(resolved) + `"`
				})
			}
			continue
		}
		if resolved, ok := resolveHLSRef(base, trimmed); ok {
			lines[i] = sign(resolved)
		}
	}
	return []byte(strings.Join(lines, "\n"))
}
