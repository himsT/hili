package app

import "testing"

func TestSanitizeAvatarURL(t *testing.T) {
	valid := "  https://example.com/a.png  "
	if got := sanitizeAvatarURL(&valid); got == nil || *got != "https://example.com/a.png" {
		t.Fatalf("valid avatar = %v", got)
	}
	for _, bad := range []string{"", "javascript:alert(1)", "data:image/png;base64,AA", "https://user:pass@example.com/a.png", "https://example.com/" + string(make([]byte, 501))} {
		value := bad
		if got := sanitizeAvatarURL(&value); got != nil {
			t.Errorf("avatar %q survived: %v", bad, got)
		}
	}
	if got := sanitizeAvatarURL(nil); got != nil {
		t.Fatalf("nil avatar = %v", got)
	}
}
