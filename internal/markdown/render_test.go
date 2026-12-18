package markdown

import (
	"strings"
	"testing"
)

func TestRenderBasicMarkdown(t *testing.T) {
	html := Render("# 标题\n\n正文 **加粗** 和 `代码`。")
	for _, want := range []string{"<h1", "标题", "<strong>加粗</strong>", "<code>代码</code>"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestRenderGFMTable(t *testing.T) {
	html := Render("| a | b |\n| - | - |\n| 1 | 2 |")
	if !strings.Contains(html, "<table>") || !strings.Contains(html, "<td>1</td>") {
		t.Fatalf("table not rendered: %s", html)
	}
}

func TestRenderDropsRawHTML(t *testing.T) {
	html := Render("前<script>alert(1)</script>后 <img src=x onerror=alert(1)>")
	if strings.Contains(strings.ToLower(html), "<script") || strings.Contains(html, "onerror") {
		t.Fatalf("raw html survived: %s", html)
	}
	if !strings.Contains(html, "前") || !strings.Contains(html, "后") {
		t.Fatalf("text around raw html was lost: %s", html)
	}
}

func TestRenderDropsUnsafeLinks(t *testing.T) {
	html := Render("[点我](javascript:alert(1)) [正常](https://example.com/a)")
	if strings.Contains(html, "javascript:") {
		t.Fatalf("javascript url survived: %s", html)
	}
	if !strings.Contains(html, "https://example.com/a") {
		t.Fatalf("safe link was removed: %s", html)
	}
	if !strings.Contains(html, `rel="nofollow`) {
		t.Fatalf("links are missing rel=nofollow: %s", html)
	}
}

func TestRenderKeepsHTTPSImages(t *testing.T) {
	html := Render("![图](https://example.com/a.png)\n\n![坏](data:image/png;base64,AAAA)")
	if !strings.Contains(html, "https://example.com/a.png") {
		t.Fatalf("https image was removed: %s", html)
	}
	if strings.Contains(html, "data:image") {
		t.Fatalf("data image survived: %s", html)
	}
}

func TestRenderEmpty(t *testing.T) {
	if got := Render(""); got != "" {
		t.Fatalf("empty input returned %q", got)
	}
}

func TestCountImages(t *testing.T) {
	html := Render("![a](https://cdn.example/a.png)\n\n正文\n\n![b](https://cdn.example/b.png)")
	if got := CountImages(html); got != 2 {
		t.Fatalf("image count = %d html=%s", got, html)
	}
	if got := CountImages(`<p>no images</p>`); got != 0 {
		t.Fatalf("empty image count = %d", got)
	}
}
