package api

import (
	"strings"
	"testing"
)

func TestInjectMetaEscapesAndClips(t *testing.T) {
	index := []byte(`<html><head><title>正在载入</title></head><body></body></html>`)
	out := string(injectMeta(index,
		`<script>alert(1)</script> 一个很长的标题`,
		"简介 & 更多",
		`https://cdn.example/c.png?a=1&b=2`,
		`https://hili.example/v/1?x=<y>`,
		"视频站"))
	if strings.Contains(out, "<script>") {
		t.Fatalf("title not escaped: %s", out)
	}
	if !strings.Contains(out, "<title>&lt;script&gt;alert(1)&lt;/script&gt; 一个很长的标题 · 视频站</title>") {
		t.Fatalf("title missing: %s", out)
	}
	if !strings.Contains(out, `content="简介 &amp; 更多"`) {
		t.Fatalf("description not escaped: %s", out)
	}
	if !strings.Contains(out, `content="https://cdn.example/c.png?a=1&amp;b=2"`) {
		t.Fatalf("image not escaped: %s", out)
	}
	if !strings.Contains(out, `content="https://hili.example/v/1?x=&lt;y&gt;"`) {
		t.Fatalf("url not escaped: %s", out)
	}
	if !strings.Contains(out, "summary_large_image") {
		t.Fatalf("twitter card missing: %s", out)
	}
}

func TestClipMetaCollapsesAndTruncates(t *testing.T) {
	if got := clipMeta("a\n\t b   c", 10); got != "a b c" {
		t.Fatalf("collapse = %q", got)
	}
	got := clipMeta(strings.Repeat("字", 90), 80)
	if runes := []rune(got); len(runes) != 81 || runes[80] != '…' {
		t.Fatalf("clip = %q (%d runes)", got, len(runes))
	}
}
