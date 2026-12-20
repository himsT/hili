package source

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidateSourceURLBlocksUnsafeTargets(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cases := []string{
		"",
		"not a url",
		"ftp://example.com/video",
		"javascript:alert(1)",
		"https://user:pass@example.com/video",
		"http://localhost/video",
		"http://localhost./video",
		"http://127.0.0.1/video",
		"http://[::1]/video",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.1/video",
		"http://192.168.1.1/video",
	}
	for _, raw := range cases {
		if err := ValidateSourceURL(ctx, raw); !errors.Is(err, ErrUnsafeURL) {
			t.Errorf("%q accepted or wrong error: %v", raw, err)
		}
	}
}

func TestValidateSourceURLRejectsOversized(t *testing.T) {
	raw := "https://example.com/" + strings.Repeat("a", 4100)
	if err := ValidateSourceURL(context.Background(), raw); !errors.Is(err, ErrUnsafeURL) {
		t.Fatalf("oversized URL err = %v", err)
	}
}
