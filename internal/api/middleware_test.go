package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

func TestFailureLimiterBlocksAfterLimit(t *testing.T) {
	l := newLimiters(3)
	now := time.Now()
	key := "203.0.113.9"
	if l.blocked(key, now) {
		t.Fatal("new key is blocked")
	}
	for i := 0; i < 3; i++ {
		if !l.allow(key, now) {
			t.Fatalf("attempt %d rejected", i+1)
		}
	}
	if !l.blocked(key, now) {
		t.Fatal("key should be blocked after three failures")
	}
	if l.blocked("198.51.100.4", now) {
		t.Fatal("another key must stay open")
	}
	if l.blocked(key, now.Add(61*time.Second)) {
		t.Fatal("key should unblock after the window")
	}
}

func TestLimiterLimitCanChange(t *testing.T) {
	l := newLimiters(1)
	now := time.Now()
	key := "203.0.113.10"
	if !l.allow(key, now) {
		t.Fatal("first request rejected")
	}
	if l.allow(key, now) {
		t.Fatal("second request allowed at limit 1")
	}
	l.setLimit(2)
	if !l.allow(key, now) {
		t.Fatal("second request rejected after raising limit")
	}
	if l.allow(key, now) {
		t.Fatal("third request allowed at limit 2")
	}
	l.setLimit(1)
	if l.allow(key, now) {
		t.Fatal("request allowed after lowering limit below current hits")
	}
}

func TestLimiterKeyMapIsBounded(t *testing.T) {
	l := newLimiters(1)
	l.maxKeys = 64
	now := time.Now()
	for i := 0; i < 200; i++ {
		if !l.allow("ip:"+strconv.Itoa(i), now) {
			t.Fatalf("new key %d rejected", i)
		}
	}
	if len(l.hits) > 64 {
		t.Fatalf("limiter map grew to %d entries", len(l.hits))
	}
}

func TestAccountRateLimitKeyedByAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		uid, _ := strconv.ParseInt(c.GetHeader("X-Test-Uid"), 10, 64)
		ctx := contextWithAccountValue(c.Request.Context(), &app.Account{UID: uid})
		c.Request = c.Request.WithContext(ctx)
	})
	s := &Server{}
	r.POST("/act", s.accountRateLimit("act", 1), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	call := func(uid string) int {
		req := httptest.NewRequest(http.MethodPost, "/act", nil)
		req.Header.Set("X-Test-Uid", uid)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "60" {
			t.Fatalf("missing Retry-After")
		}
		return rec.Code
	}
	if code := call("7"); code != http.StatusNoContent {
		t.Fatalf("first = %d", code)
	}
	if code := call("7"); code != http.StatusTooManyRequests {
		t.Fatalf("second same account = %d", code)
	}
	if code := call("8"); code != http.StatusNoContent {
		t.Fatalf("other account = %d", code)
	}
}

func TestAccountWriteRateLimitSkipsReadsAndLimitsWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		ctx := contextWithAccountValue(context.Background(), &app.Account{UID: 7})
		c.Request = c.Request.WithContext(ctx)
	})
	s := &Server{}
	limit := s.accountWriteRateLimit("write", 1)
	r.GET("/read", limit, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.POST("/write", limit, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	call := func(method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	if call(http.MethodGet, "/read") != http.StatusNoContent || call(http.MethodGet, "/read") != http.StatusNoContent {
		t.Fatal("read requests were limited")
	}
	if call(http.MethodPost, "/write") != http.StatusNoContent {
		t.Fatal("first write rejected")
	}
	if code := call(http.MethodPost, "/write"); code != http.StatusTooManyRequests {
		t.Fatalf("second write = %d", code)
	}
}
