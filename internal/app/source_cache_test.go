package app

import (
	"strconv"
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
