package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

func TestSignedHLSUrl(t *testing.T) {
	secret := "hls-test-secret"
	target := "https://cdn.example/path/seg.ts?token=a&b=2"
	raw := signedHLSURL(secret, 9, "720p", "video", target)
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/api/stream/9/720p/video" {
		t.Fatalf("path = %q", u.Path)
	}
	payload := u.Query().Get("u")
	sig := u.Query().Get("s")
	got, ok := verifyHLSSignature(secret, 9, "720p", "video", payload, sig)
	if !ok || got != target {
		t.Fatalf("verify = %q ok=%v", got, ok)
	}
	if _, ok := verifyHLSSignature(secret, 9, "480p", "video", payload, sig); ok {
		t.Fatal("signature accepted for another quality")
	}
	if _, ok := verifyHLSSignature("other-secret", 9, "720p", "video", payload, sig); ok {
		t.Fatal("signature accepted with another secret")
	}
}

func TestRewriteHLSManifest(t *testing.T) {
	body := []byte(strings.Join([]string{
		"#EXTM3U",
		`#EXT-X-KEY:METHOD=AES-128,URI="keys/k.bin"`,
		`#EXT-X-MAP:URI="../init.mp4"`,
		"#EXT-X-STREAM-INF:BANDWIDTH=800000",
		"720/index.m3u8",
		"#EXTINF:4.0,",
		"/seg/a.ts",
		"https://other.example/x.ts",
		"",
	}, "\n"))
	base := "https://cdn.example/path/master.m3u8?auth=1"
	out := string(rewriteHLSManifest(body, base, func(raw string) string {
		return "SIGNED(" + raw + ")"
	}))
	for _, want := range []string{
		`URI="SIGNED(https://cdn.example/path/keys/k.bin)"`,
		`URI="SIGNED(https://cdn.example/init.mp4)"`,
		"SIGNED(https://cdn.example/path/720/index.m3u8)",
		"SIGNED(https://cdn.example/seg/a.ts)",
		"SIGNED(https://other.example/x.ts)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\n720/index.m3u8") || strings.Contains(out, "\n/seg/a.ts") {
		t.Fatalf("raw uri left in manifest:\n%s", out)
	}
}

func TestHLSManifestDetection(t *testing.T) {
	if !isHLSManifest("https://cdn.example/live/master.m3u8", "") {
		t.Fatal("m3u8 suffix not detected")
	}
	if !isHLSManifest("https://manifest.googlevideo.com/api/manifest/hls_playlist/1", "") {
		t.Fatal("youtube hls path not detected")
	}
	if !isHLSManifest("https://cdn.example/file", "application/vnd.apple.mpegurl") {
		t.Fatal("content type not detected")
	}
	if isHLSManifest("https://cdn.example/seg.ts", "video/mp2t") {
		t.Fatal("segment misdetected as manifest")
	}
}

func TestHLSKeyIsSeparatedFromJWTSecret(t *testing.T) {
	secret := "shared-jwt-secret"
	msg := "1|720p|video|https://cdn.example/a.ts"
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(msg))
	rawSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if rawSig == hlsSignature(secret, 1, "720p", "video", "https://cdn.example/a.ts") {
		t.Fatal("HLS signature used the raw JWT secret")
	}
}
