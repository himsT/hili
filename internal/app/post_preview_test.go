package app

import (
	"strings"
	"testing"
)

func TestPreviewPostMarkdown(t *testing.T) {
	preview, err := PreviewPostMarkdown("# 标题\n\n**加粗** <script>alert(1)</script>\n\n![图](https://example.com/a.png)")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !strings.Contains(preview.HTML, "<strong>加粗</strong>") || !strings.Contains(preview.HTML, "https://example.com/a.png") {
		t.Fatalf("html = %s", preview.HTML)
	}
	lower := strings.ToLower(preview.HTML)
	if strings.Contains(lower, "<script") || strings.Contains(lower, "onerror=") || strings.Contains(lower, "javascript:") {
		t.Fatalf("unsafe html survived: %s", preview.HTML)
	}
	if preview.ImageCount != 1 {
		t.Fatalf("image count = %d", preview.ImageCount)
	}

	empty, err := PreviewPostMarkdown("")
	if err != nil || empty.HTML != "" || empty.ImageCount != 0 {
		t.Fatalf("empty preview = %+v err=%v", empty, err)
	}
	if _, err := PreviewPostMarkdown(strings.Repeat("长", maxPostBody)); err == nil {
		t.Fatal("oversized preview accepted")
	}
}
