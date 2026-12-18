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
