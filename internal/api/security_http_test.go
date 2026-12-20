package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"context"

	"github.com/gin-gonic/gin"

	"hili/internal/config"
	"hili/internal/source"
)

func TestApplyTrustedProxiesIgnoresSpoofedForwardedFor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	newEngine := func(proxies []string) *gin.Engine {
		r := gin.New()
		if err := applyTrustedProxies(r, proxies); err != nil {
			t.Fatalf("applyTrustedProxies: %v", err)
		}
		r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
		return r
	}
	request := func(engine *gin.Engine, remote, forwarded string) string {
		req := httptest.NewRequest(http.MethodGet, "/ip", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec.Body.String()
	}

	direct := newEngine(nil)
	if got := request(direct, "203.0.113.5:1234", "198.51.100.9"); got != "203.0.113.5" {
		t.Fatalf("untrusted proxy used forwarded IP: %q", got)
	}

	behindProxy := newEngine([]string{"10.0.0.0/8"})
	if got := request(behindProxy, "10.1.2.3:1234", "198.51.100.9"); got != "198.51.100.9" {
		t.Fatalf("trusted proxy did not use forwarded IP: %q", got)
	}
	if got := request(behindProxy, "203.0.113.5:1234", "198.51.100.9"); got != "203.0.113.5" {
		t.Fatalf("untrusted peer used forwarded IP: %q", got)
	}
}

func TestSpoofedForwardedForCannotBypassRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := applyTrustedProxies(r, nil); err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	r.GET("/limited", s.rateLimit("test", 2), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	call := func(forwarded string) int {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		req.RemoteAddr = "203.0.113.7:9999"
		req.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call("198.51.100.1"); code != http.StatusNoContent {
		t.Fatalf("first = %d", code)
	}
	if code := call("198.51.100.2"); code != http.StatusNoContent {
		t.Fatalf("second = %d", code)
	}
	if code := call("198.51.100.3"); code != http.StatusTooManyRequests {
		t.Fatalf("spoofed header bypassed limiter: %d", code)
	}
}

func TestAccessLogOmitsQueryAndTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldWriter := gin.DefaultWriter
	var buf bytes.Buffer
	gin.DefaultWriter = &buf
	defer func() { gin.DefaultWriter = oldWriter }()

	r := gin.New()
	r.Use(requestID(), accessLog())
	r.GET("/reset-password", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	req := httptest.NewRequest(http.MethodGet, "/reset-password?token=super-secret-token&q=private", nil)
	req.RemoteAddr = "203.0.113.8:1234"
	req.Header.Set("X-Request-Id", "req-test-1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	logged := buf.String()
	if !strings.Contains(logged, "/reset-password") || !strings.Contains(logged, "203.0.113.8") || !strings.Contains(logged, "req-test-1") {
		t.Fatalf("log missing expected fields: %q", logged)
	}
	if strings.Contains(logged, "super-secret-token") || strings.Contains(logged, "token=") || strings.Contains(logged, "private") {
		t.Fatalf("log leaked query: %q", logged)
	}
}

func TestPanicRecoveryDoesNotLeakHeadersOrQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldWriter := gin.DefaultErrorWriter
	var buf bytes.Buffer
	gin.DefaultErrorWriter = &buf
	defer func() { gin.DefaultErrorWriter = oldWriter }()

	r := gin.New()
	r.Use(requestID(), accessLog(), recoverPanics())
	r.GET("/boom", func(c *gin.Context) {
		panic("test panic")
	})
	req := httptest.NewRequest(http.MethodGet, "/boom?token=top-secret", nil)
	req.Header.Set("Authorization", "Bearer jwt-secret")
	req.Header.Set("X-Api-Key", "hk1_secret")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	logged := buf.String()
	if !strings.Contains(logged, "/boom") {
		t.Fatalf("panic log missing path: %q", logged)
	}
	for _, secret := range []string{"top-secret", "jwt-secret", "hk1_secret", "token="} {
		if strings.Contains(logged, secret) {
			t.Fatalf("panic log leaked %q: %q", secret, logged)
		}
	}
}

func TestBindRequiresJSONContentType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	run := func(contentType string) (int, string) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/api/test", strings.NewReader(`{"name":"x"}`))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		c.Request = req
		var dst struct {
			Name string `json:"name"`
		}
		if !bind(c, &dst) {
			var body errorBody
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			return rec.Code, body.Error.Code
		}
		return http.StatusOK, dst.Name
	}
	if code, codeName := run("text/plain"); code != http.StatusUnsupportedMediaType || codeName != "unsupported_media_type" {
		t.Fatalf("text/plain = %d %q", code, codeName)
	}
	if code, _ := run(""); code != http.StatusUnsupportedMediaType {
		t.Fatalf("missing content type = %d", code)
	}
	if code, name := run("application/json; charset=utf-8"); code != http.StatusOK || name != "x" {
		t.Fatalf("json = %d %q", code, name)
	}
	if code, name := run("application/vnd.api+json"); code != http.StatusOK || name != "x" {
		t.Fatalf("+json = %d %q", code, name)
	}
}

type staticSource struct {
	results []*source.Result
	next    int
}

func (s *staticSource) Resolve(context.Context, string) (*source.Result, error) {
	if s.next >= len(s.results) {
		return nil, ErrStaticSourceExhausted
	}
	result := s.results[s.next]
	s.next++
	return result, nil
}

var ErrStaticSourceExhausted = &staticSourceError{}

type staticSourceError struct{}

func (*staticSourceError) Error() string { return "static source exhausted" }

func TestRequestIDAndAccessLogSanitizeControlChars(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldWriter := gin.DefaultWriter
	var buf bytes.Buffer
	gin.DefaultWriter = &buf
	defer func() { gin.DefaultWriter = oldWriter }()

	r := gin.New()
	r.Use(requestID(), accessLog())
	r.GET("/*path", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	req := httptest.NewRequest(http.MethodGet, "/boom%0Aforged", nil)
	req.RemoteAddr = "203.0.113.8:1234"
	req.Header.Set("X-Request-Id", "bad id")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	rid := rec.Header().Get("X-Request-Id")
	if rid == "" || rid == "bad id" || len(rid) > 64 {
		t.Fatalf("request id not sanitized: %q", rid)
	}
	logged := buf.String()
	if strings.Count(logged, "\n") != 1 {
		t.Fatalf("log injection changed line count: %q", logged)
	}
	if strings.Contains(logged, "\nforged") || strings.Contains(logged, "bad id") {
		t.Fatalf("log leaked unsafe value: %q", logged)
	}
	if !strings.Contains(logged, "/boom?forged") {
		t.Fatalf("sanitized path missing: %q", logged)
	}

	// A safe caller supplied request ID is preserved.
	buf.Reset()
	req = httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.RemoteAddr = "203.0.113.8:1234"
	req.Header.Set("X-Request-Id", "req-safe_1.2")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-Id"); got != "req-safe_1.2" {
		t.Fatalf("safe request id changed: %q", got)
	}
	if !strings.Contains(buf.String(), "rid=req-safe_1.2") {
		t.Fatalf("log missing request id: %q", buf.String())
	}
}

func TestSecurityHeadersAddsHSTSOnlyForHTTPS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	run := func(baseURL string) string {
		r := gin.New()
		r.Use(securityHeaders(baseURL))
		r.GET("/", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Header().Get("Strict-Transport-Security")
	}
	if got := run("https://video.example"); got == "" {
		t.Fatal("HTTPS base URL did not set HSTS")
	}
	if got := run("http://127.0.0.1:8080"); got != "" {
		t.Fatalf("HTTP deployment set HSTS: %q", got)
	}
}

func TestBindRejectsTrailingJSONValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	run := func(body string) int {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/api/test", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		var dst struct {
			Name string `json:"name"`
		}
		bind(c, &dst)
		return rec.Code
	}
	if code := run(`{"name":"x"}{"name":"y"}`); code != http.StatusBadRequest {
		t.Fatalf("trailing object status = %d", code)
	}
	if code := run(`{"name":"x"}junk`); code != http.StatusBadRequest {
		t.Fatalf("trailing junk status = %d", code)
	}
	if code := run("  {\"name\":\"x\"}  \n"); code != http.StatusOK {
		t.Fatalf("valid whitespace status = %d", code)
	}
}

func TestBaseURLRejectsMalformedHostFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &Server{}
	cases := map[string]string{
		"example.test:8080": "http://example.test:8080",
		"[::1]:8080":        "http://[::1]:8080",
		"evil.test/path":    "http://localhost",
		"user@evil.test":    "http://localhost",
		"evil.test?x=1":     "http://localhost",
		"":                  "http://localhost",
	}
	for host, want := range cases {
		req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		if got := s.baseURL(c); got != want {
			t.Errorf("baseURL(host %q) = %q, want %q", host, got, want)
		}
	}
}

func TestBindRejectsNULInStrings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/api/test", strings.NewReader(`{"name":"a\u0000b"}`))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	var dst struct {
		Name string `json:"name"`
	}
	if bind(c, &dst) {
		t.Fatal("NUL string accepted")
	}
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "空字符") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAddVaryCombinesValues(t *testing.T) {
	h := http.Header{}
	h.Set("Vary", "Origin")
	addVary(h, "Authorization, X-Profile-Id")
	addVary(h, "Origin, Accept-Encoding")
	joined := strings.Join(h.Values("Vary"), ", ")
	for _, want := range []string{"Origin", "Authorization", "X-Profile-Id", "Accept-Encoding"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("Vary missing %q: %q", want, joined)
		}
	}
	if strings.Count(joined, "Origin") != 1 {
		t.Fatalf("Vary duplicated Origin: %q", joined)
	}
}

func TestCORSVariesOnDisallowedOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &Server{Cfg: config.Config{HTTP: config.HTTP{CORSOrigins: []string{"https://ok.example"}}}}
	r := gin.New()
	r.Use(s.cors())
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	denied := httptest.NewRequest(http.MethodGet, "/", nil)
	denied.Header.Set("Origin", "https://other.example")
	deniedRec := httptest.NewRecorder()
	r.ServeHTTP(deniedRec, denied)
	if got := deniedRec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("denied origin got ACAO %q", got)
	}
	if vary := deniedRec.Header().Get("Vary"); !strings.Contains(vary, "Origin") {
		t.Fatalf("denied origin Vary = %q", vary)
	}

	allowed := httptest.NewRequest(http.MethodGet, "/", nil)
	allowed.Header.Set("Origin", "https://ok.example")
	allowedRec := httptest.NewRecorder()
	r.ServeHTTP(allowedRec, allowed)
	if got := allowedRec.Header().Get("Access-Control-Allow-Origin"); got != "https://ok.example" {
		t.Fatalf("allowed origin ACAO = %q", got)
	}
	if vary := allowedRec.Header().Get("Vary"); !strings.Contains(vary, "Origin") {
		t.Fatalf("allowed origin Vary = %q", vary)
	}
}

func TestLongStreamPathDetection(t *testing.T) {
	for _, path := range []string{"/api/stream/1/720p/video", "/api/manifest/1.mpd"} {
		if !isLongStreamPath(path) {
			t.Fatalf("%s should allow long writes", path)
		}
	}
	for _, path := range []string{"/api/videos", "/assets/app.js", "/api/streamx"} {
		if isLongStreamPath(path) {
			t.Fatalf("%s should keep the global write timeout", path)
		}
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(allowLongStreamWrite())
	r.GET("/api/stream/1/720p/video", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stream/1/720p/video", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("stream middleware status = %d", rec.Code)
	}
}
