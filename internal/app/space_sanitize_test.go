package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeSpaceSettingsDropsInvalidLegacyValues(t *testing.T) {
	raw := []byte(`{
		"upper_bg":"#f6f6f7",
		"lower_bg":"javascript:alert(1)",
		"overall_bg":"https://example.test/bg.jpg;color:red",
		"custom_css":".name{color:red}",
		"unknown":"x"
	}`)
	clean := sanitizeSpaceSettings(raw)
	var out map[string]any
	if err := json.Unmarshal(clean, &out); err != nil {
		t.Fatal(err)
	}
	if out["upper_bg"] != "#f6f6f7" || out["custom_css"] != ".name{color:red}" {
		t.Fatalf("valid values dropped: %s", clean)
	}
	if _, ok := out["lower_bg"]; ok {
		t.Fatalf("unsafe lower_bg survived: %s", clean)
	}
	if _, ok := out["overall_bg"]; ok {
		t.Fatalf("semicolon background survived: %s", clean)
	}
	if _, ok := out["unknown"]; ok {
		t.Fatalf("unknown key survived: %s", clean)
	}

	valid := sanitizeSpaceSettings([]byte(`{"overall_bg":"https://example.test/bg.jpg?a=1","custom_css":"@import url(x)"}`))
	if strings.Contains(string(valid), "custom_css") {
		t.Fatalf("unsafe CSS survived sanitize: %s", valid)
	}
	if !strings.Contains(string(valid), "https://example.test/bg.jpg?a=1") {
		t.Fatalf("valid background dropped: %s", valid)
	}
}
