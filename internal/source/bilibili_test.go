package source

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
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
