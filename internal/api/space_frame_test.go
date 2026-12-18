package api

import (
	"bytes"
	"strings"
	"testing"

	"hili/internal/app"
)

func TestSpaceFrameEscapesUserContent(t *testing.T) {
	badCover := "javascript:alert(1)"
	view := spaceFrameView{
		User: app.PublicUser{
			UID:      1,
			Username: `<script>alert("name")</script>`,
			Bio:      stringPtr(`<b>bold</b>`),
		},
		Videos: []app.FeedVideo{{
			ID:       2,
			Title:    `<img src=x onerror=alert(1)>`,
			CoverURL: &badCover,
		}},
		VideoCount: 1,
		Initial:    "<",
		CSS:        "",
	}

	var buf bytes.Buffer
	if err := spaceFrameTemplate.Execute(&buf, view); err != nil {
		t.Fatalf("execute template: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, "<script") {
		t.Fatalf("script survived: %s", html)
	}
	if strings.Contains(html, "<img src=x") {
		t.Fatalf("raw html tag survived: %s", html)
	}
	if strings.Contains(html, "javascript:") {
		t.Fatalf("javascript url survived: %s", html)
	}
	if !strings.Contains(html, "&lt;b&gt;bold&lt;/b&gt;") {
		t.Fatalf("bio was not escaped: %s", html)
	}
	for _, oldColor := range []string{"#5f5f68", "#8d8d95"} {
		if strings.Contains(html, oldColor) {
			t.Fatalf("low-contrast frame color survived: %s", oldColor)
		}
	}
}

func stringPtr(v string) *string { return &v }
