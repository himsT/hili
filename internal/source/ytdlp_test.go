package source

import (
	"testing"
	"time"
)

func TestNewYTDLPKeepsConfiguredPath(t *testing.T) {
	y := NewYTDLP(2, 5*time.Second, 5*time.Second, "/usr/local/bin/yt-dlp", "SESSDATA=abc")
	if y.binPath != "/usr/local/bin/yt-dlp" {
		t.Fatalf("bin path = %q", y.binPath)
	}
	if cap(y.sem) != 2 {
		t.Fatalf("semaphore = %d", cap(y.sem))
	}
	if y.bilibiliCookie != "SESSDATA=abc" {
		t.Fatalf("cookie = %q", y.bilibiliCookie)
	}
}
