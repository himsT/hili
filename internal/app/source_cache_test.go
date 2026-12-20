package app

import (
	"strconv"
	"strings"
	"testing"
)

func TestSourceCacheIsStrictlyBounded(t *testing.T) {
	a := &App{sourceCache: map[string]sourceCacheEntry{}}
	for i := 0; i < maxSourceCacheEntries+100; i++ {
		a.sourceCacheSet("k"+strconv.Itoa(i), i)
	}
	a.sourceMu.Lock()
	got := len(a.sourceCache)
	a.sourceMu.Unlock()
	if got > maxSourceCacheEntries {
		t.Fatalf("source cache grew to %d entries", got)
	}
}

func TestSourceCacheRespectsByteBudget(t *testing.T) {
	a := &App{sourceCache: map[string]sourceCacheEntry{}}
	big := strings.Repeat("x", 3<<20)
	for i := 0; i < 6; i++ {
		a.sourceCacheSet("big-"+strconv.Itoa(i), big)
	}
	a.sourceMu.Lock()
	entries, bytes := len(a.sourceCache), a.sourceCacheBytes
	a.sourceMu.Unlock()
	if bytes > maxSourceCacheBytes || entries > 5 {
		t.Fatalf("cache entries=%d bytes=%d limit=%d", entries, bytes, maxSourceCacheBytes)
	}
}
