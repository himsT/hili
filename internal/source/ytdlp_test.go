package source

import (
	"context"
	"testing"
	"time"
)

func TestNewYTDLPKeepsConfiguredPath(t *testing.T) {
	y := NewYTDLP(2, 5*time.Second, 5*time.Second, "/usr/local/bin/yt-dlp", "SESSDATA=abc")
	if y.binPath != "/usr/local/bin/yt-dlp" {
		t.Fatalf("bin path = %q", y.binPath)
	}
	if y.Concurrency() != 2 {
		t.Fatalf("concurrency = %d", y.Concurrency())
	}
	if y.bilibiliCookie != "SESSDATA=abc" {
		t.Fatalf("cookie = %q", y.bilibiliCookie)
	}
}

func TestYTDLPConcurrencyCanChangeAtRuntime(t *testing.T) {
	y := NewYTDLP(1, 5*time.Second, 5*time.Second, "", "")
	ctx := context.Background()
	if err := y.acquire(ctx); err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	blocked, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := y.acquire(blocked); err == nil {
		t.Fatal("acquire succeeded over the limit")
	}

	y.SetConcurrency(2)
	if err := y.acquire(ctx); err != nil {
		t.Fatalf("acquire after raising limit: %v", err)
	}
	blocked, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := y.acquire(blocked); err == nil {
		t.Fatal("acquire succeeded over the new limit")
	}

	y.release()
	if err := y.acquire(ctx); err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	y.SetConcurrency(1)
	blocked, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
	if err := y.acquire(blocked); err == nil {
		t.Fatal("acquire succeeded after lowering limit")
	}
	cancel()
	y.release()
	y.release()
}
