package source

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBiliGetSendsConfiguredCookie(t *testing.T) {
	t.Setenv("PATH", "")
	var gotCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		_ = json.NewEncoder(w).Encode(map[string]int{"code": 0})
	}))
	defer server.Close()

	var out struct {
		Code int `json:"code"`
	}
	if err := biliGet(context.Background(), server.Client(), server.URL, url.Values{}, "SESSDATA=secret; buvid3=x", &out); err != nil {
		t.Fatalf("biliGet: %v", err)
	}
	if gotCookie != "SESSDATA=secret; buvid3=x" {
		t.Fatalf("cookie = %q", gotCookie)
	}
	if out.Code != 0 {
		t.Fatalf("payload = %+v", out)
	}
}

func TestParseBiliReplies(t *testing.T) {
	data := []byte(`{"code":0,"data":{"replies":[
	  {"rpid":101,"like":7,"ctime":1700000000,"content":{"message":" 第一条评论 "},"member":{"uname":"用户A","avatar":"http://i0.hdslb.com/a.jpg"}},
	  {"rpid":102,"like":0,"ctime":1700000100,"content":{"message":"   "},"member":{"uname":"用户B","avatar":""}}
	]}}`)
	replies, err := parseBiliReplies(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(replies) != 1 || replies[0].ID != 101 || replies[0].Author != "用户A" ||
		replies[0].Message != "第一条评论" || replies[0].Likes != 7 {
		t.Fatalf("replies = %+v", replies)
	}
	if replies[0].Avatar != "https://i0.hdslb.com/a.jpg" {
		t.Fatalf("avatar = %q", replies[0].Avatar)
	}
	if _, err := parseBiliReplies([]byte(`{"code":-400}`)); err == nil {
		t.Fatal("non-zero code accepted")
	}
}

func TestParseBiliDanmaku(t *testing.T) {
	data := []byte(`<i><chatid>1</chatid>
	  <d p="12.5,1,25,16776960,1700000000,0,abc,1">你好 &amp; 世界</d>
	  <d p="3.25,5,25,16777215,1700000000,0,abc,2">顶部弹幕</d>
	  <d p="4,4,25,255,1700000000,0,abc,3">底部</d>
	</i>`)
	items, err := parseBiliDanmaku(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Time != 12.5 || items[0].Mode != "scroll" || items[0].Color != "#ffff00" || items[0].Content != "你好 & 世界" {
		t.Fatalf("first = %+v", items[0])
	}
	if items[1].Mode != "top" || items[2].Mode != "bottom" || items[2].Color != "#0000ff" {
		t.Fatalf("modes = %+v", items)
	}
}

func TestCurlRequestArgsKeepsCookieOutOfArgvAndDisablesRedirects(t *testing.T) {
	args, cfg := curlRequestArgs("20", "SESSDATA=secret; buvid3=x",
		"-A", biliUA, "-H", "Referer: https://www.bilibili.com/")
	joined := strings.Join(args, " ")
	for _, banned := range []string{"-L", "SESSDATA", "secret"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("curl argv contains %q: %v", banned, args)
		}
	}
	for _, want := range []string{"--proto", "=https", "--max-redirs", "0", "-K", "-"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("curl argv missing %q: %v", want, args)
		}
	}
	if !strings.Contains(cfg, `header = "Cookie: SESSDATA=secret; buvid3=x"`) {
		t.Fatalf("curl config = %q", cfg)
	}
	want := "header = \"Cookie: a=\\\"quoted\\\"\\\\path\"\n"
	if got := curlConfigHeader("Cookie", "a=\"quoted\"\\path\r\n"); got != want {
		t.Fatalf("escaped config = %q, want %q", got, want)
	}
}

func TestBilibiliURLsAndRepliesAreSanitized(t *testing.T) {
	if got := httpsURL("javascript:alert(1)"); got != "" {
		t.Fatalf("javascript url survived: %q", got)
	}
	if got := httpsURL("http://i0.hdslb.com/a.jpg"); got != "https://i0.hdslb.com/a.jpg" {
		t.Fatalf("http url = %q", got)
	}
	if got := httpsURL("https://user:pass@example.test/a.jpg"); got != "" {
		t.Fatalf("credential url = %q", got)
	}
	replies, err := parseBiliReplies([]byte(`{"code":0,"data":{"replies":[
	  {"rpid":1,"like":0,"ctime":1700000000,"content":{"message":"ok"},"member":{"uname":"u","avatar":"javascript:alert(1)"}}
	]}}`))
	if err != nil || len(replies) != 1 || replies[0].Avatar != "" {
		t.Fatalf("replies = %+v err=%v", replies, err)
	}
}

func TestResolveBilibiliRejectsForeignHosts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := ResolveBilibiliWithCookie(ctx, "https://evil.example/video/BV1xx411c7mD", ""); !errors.Is(err, ErrUnsafeURL) {
		t.Fatalf("foreign host error = %v", err)
	}
}

func TestParseBiliDanmakuRejectsInvalidTimes(t *testing.T) {
	data := []byte(`<i><d p="NaN,1,25,0">坏时间</d><d p="999999,1,25,0">太晚</d><d p="12,1,25,0">正常</d></i>`)
	items, err := parseBiliDanmaku(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Content != "正常" {
		t.Fatalf("items = %+v", items)
	}
}

func TestBilibiliResponseReadersRejectOversizedOutput(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-curl.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '0123456789'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := runCurlLimited(context.Background(), script, nil, "", 16); err != nil || string(out) != "0123456789" {
		t.Fatalf("small output = %q, %v", out, err)
	}
	if _, err := runCurlLimited(context.Background(), script, nil, "", 4); err == nil {
		t.Fatal("oversized curl output accepted")
	}
	if out, err := readLimited(strings.NewReader("0123456789"), 16); err != nil || string(out) != "0123456789" {
		t.Fatalf("readLimited small = %q, %v", out, err)
	}
	if _, err := readLimited(strings.NewReader("0123456789"), 4); err == nil {
		t.Fatal("readLimited accepted oversized body")
	}
}

func TestParseBiliRepliesCapsOutput(t *testing.T) {
	replies := make([]map[string]any, 260)
	for i := range replies {
		replies[i] = map[string]any{
			"rpid": i + 1, "ctime": 1700000000,
			"content": map[string]string{"message": "ok"},
			"member":  map[string]string{"uname": "u"},
		}
	}
	raw, err := json.Marshal(map[string]any{"code": 0, "data": map[string]any{"replies": replies}})
	if err != nil {
		t.Fatal(err)
	}
	items, err := parseBiliReplies(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != maxBiliRepliesParsed {
		t.Fatalf("parsed replies = %d, want %d", len(items), maxBiliRepliesParsed)
	}
}
