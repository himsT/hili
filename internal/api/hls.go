package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var hlsURIAttr = regexp.MustCompile(`URI="([^"]+)"`)

const (
	maxHLSTargetURL  = 4096
	maxHLSPayloadLen = 5500 // base64url of 4096 bytes plus a small margin
)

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
	// Length-prefix every field: quality labels and target URLs are untrusted
	// strings and may contain delimiter characters.
	for _, field := range []string{strconv.FormatInt(videoID, 10), quality, kind, targetURL} {
		fmt.Fprintf(mac, "%d:%s", len(field), field)
	}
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
	if len(payload) == 0 || len(payload) > maxHLSPayloadLen || len(sig) > 128 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || len(raw) == 0 || len(raw) > maxHLSTargetURL {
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
	resolved := ref.String()
	if len(resolved) == 0 || len(resolved) > maxHLSTargetURL {
		return "", false
	}
	return resolved, true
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
						return `URI=""`
					}
					return `URI="` + sign(resolved) + `"`
				})
			}
			continue
		}
		if resolved, ok := resolveHLSRef(base, trimmed); ok {
			lines[i] = sign(resolved)
		} else {
			// Never leave an unproxied source URI in the manifest: native HLS
			// players could fetch it directly outside our proxy checks.
			lines[i] = ""
		}
	}
	return []byte(strings.Join(lines, "\n"))
}
