package app

import (
	"strings"
	"testing"
)

func TestClipSearchQuery(t *testing.T) {
	if got := clipSearchQuery("  hello  "); got != "hello" {
		t.Fatalf("trim = %q", got)
	}
	long := strings.Repeat("字", maxSearchQueryRunes+50)
	if got := clipSearchQuery(long); len([]rune(got)) != maxSearchQueryRunes {
		t.Fatalf("clipped runes = %d", len([]rune(got)))
	}
}
