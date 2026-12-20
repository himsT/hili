package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/app"
	"hili/internal/auth"
	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestHTTPRoutesEndToEnd(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the HTTP test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	username := "http_" + suffix
	password := "http-test-password-123"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	var accountID, accountUID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, $2) RETURNING id, uid`,
		username, hash).Scan(&accountID, &accountUID); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`INSERT INTO profiles (account_id, name, is_default) VALUES ($1, 'p', true)`, accountID); err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, accountUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()

	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"),
		[]byte(`<html><head><title>正在载入</title></head><body></body></html>`), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(staticDir, "assets"), 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "boot.js"), []byte("window.__hiliBoot={};"), 0o644); err != nil {
		t.Fatalf("write boot script: %v", err)
	}
	cfg := config.Config{}
	cfg.Auth.JWTSecret = "e2e-test-secret-that-is-long-enough-for-hs256"
	cfg.Server.Mode = "test"
	cfg.Server.StaticDir = staticDir
	a := app.New(db, cfg)
	router := New(a, cfg)
	server := httptest.NewServer(router)
	defer server.Close()

	get := func(path, token string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	send := func(method, path, token string, payload any) *http.Response {
		t.Helper()
		var reader io.Reader
		if payload != nil {
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, server.URL+path, reader)
		if err != nil {
			t.Fatal(err)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	res := get("/api/health", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("health = %d", res.StatusCode)
	}
	res.Body.Close()

	formSetup, err := http.Post(server.URL+"/api/setup", "application/x-www-form-urlencoded", strings.NewReader("site_name=x"))
	if err != nil {
		t.Fatal(err)
	}
	if formSetup.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("form setup = %d, want 415", formSetup.StatusCode)
	}
	formSetup.Body.Close()

	dupSetup := send(http.MethodPost, "/api/setup", "", map[string]string{
		"site_name": "dup", "admin_username": "dupadmin",
		"admin_password": "duplicate-setup-password", "admin_email": "",
	})
	if dupSetup.StatusCode != http.StatusConflict {
		body, _ := io.ReadAll(dupSetup.Body)
		t.Fatalf("setup after completion = %d %s", dupSetup.StatusCode, body)
	}
	dupSetup.Body.Close()

	res = get("/api/site", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("site = %d", res.StatusCode)
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("missing CSP: %q", csp)
	}
	res.Body.Close()

	res = get("/api/me", "")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous me = %d", res.StatusCode)
	}
	res.Body.Close()

	loginBody, _ := json.Marshal(map[string]string{"username": username, "password": password})
	res, err = http.Post(server.URL+"/api/auth/login", "text/plain", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain login = %d, want 415", res.StatusCode)
	}
	res.Body.Close()

	res, err = http.Post(server.URL+"/api/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("login cache control = %q", cc)
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&session); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if session.Token == "" {
		t.Fatal("empty token")
	}

	res = get("/api/me", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("me = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("me cache control = %q", cc)
	}
	res.Body.Close()

	res = get("/api/me/triggers", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("trigger rules = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/admin/users", session.Token)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin admin route = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/videos?limit=5&type=text", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public feed = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("anonymous feed cache control = %q", cc)
	}
	res.Body.Close()

	res = get("/api/videos?limit=5", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("authed feed = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("authed feed cache control = %q", cc)
	}
	res.Body.Close()

	res = get("/api/videos?limit=5&include=continue", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("authed feed with continue = %d", res.StatusCode)
	}
	var feedWithContinue struct {
		Items    []app.FeedVideo    `json:"items"`
		Continue []app.ContinueItem `json:"continue"`
	}
	if err := json.NewDecoder(res.Body).Decode(&feedWithContinue); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if feedWithContinue.Continue == nil {
		t.Fatal("feed include=continue did not return a continue array")
	}

	res = get("/api/me/badges", "")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous badges = %d", res.StatusCode)
	}
	res.Body.Close()
	res = get("/api/me/badges", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("authed badges = %d", res.StatusCode)
	}
	var badges struct {
		Notifications int   `json:"notifications"`
		Messages      int64 `json:"messages"`
	}
	if err := json.NewDecoder(res.Body).Decode(&badges); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	res = get("/api/users/"+strconv.FormatInt(accountUID, 10), session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("authed space = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("authed space cache control = %q", cc)
	}
	res.Body.Close()

	res = get("/robots.txt", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("robots = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/sitemap.xml", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("sitemap = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "xml") {
		t.Fatalf("sitemap content type = %q", ct)
	}
	res.Body.Close()

	res = get("/feed.xml", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("rss = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "rss") {
		t.Fatalf("rss content type = %q", ct)
	}
	res.Body.Close()

	res = get("/manifest.webmanifest", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("manifest = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "manifest") {
		t.Fatalf("manifest content type = %q", ct)
	}
	var manifest struct {
		Icons []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
		} `json:"icons"`
	}
	if err := json.NewDecoder(res.Body).Decode(&manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	has192, has512 := false, false
	for _, icon := range manifest.Icons {
		if icon.Src == "/icon-192.png" && icon.Sizes == "192x192" {
			has192 = true
		}
		if icon.Src == "/icon-512.png" && icon.Sizes == "512x512" {
			has512 = true
		}
	}
	if !has192 || !has512 {
		t.Fatalf("manifest icons missing png sizes: %+v", manifest.Icons)
	}
	res.Body.Close()

	res = get("/boot.js", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("boot script = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("boot script cache control = %q", cc)
	}
	res.Body.Close()

	res = get("/assets/app.js", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("asset = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("asset cache control = %q", cc)
	}
	if vary := res.Header.Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Fatalf("asset vary = %q", vary)
	}
	res.Body.Close()

	gzipReq, err := http.NewRequest(http.MethodGet, server.URL+"/assets/app.js", nil)
	if err != nil {
		t.Fatal(err)
	}
	gzipReq.Header.Set("Accept-Encoding", "gzip")
	res, err = http.DefaultClient.Do(gzipReq)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip asset status=%d encoding=%q", res.StatusCode, res.Header.Get("Content-Encoding"))
	}
	gzr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	assetBody, err := io.ReadAll(gzr)
	if err != nil {
		t.Fatalf("read gzip asset: %v", err)
	}
	_ = gzr.Close()
	res.Body.Close()
	if string(assetBody) != "console.log(1)" {
		t.Fatalf("gzip asset body = %q", assetBody)
	}

	apiGzipReq, err := http.NewRequest(http.MethodGet, server.URL+"/api/site", nil)
	if err != nil {
		t.Fatal(err)
	}
	apiGzipReq.Header.Set("Accept-Encoding", "gzip")
	apiRes, err := http.DefaultClient.Do(apiGzipReq)
	if err != nil {
		t.Fatal(err)
	}
	if apiRes.StatusCode != http.StatusOK || apiRes.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip api status=%d encoding=%q", apiRes.StatusCode, apiRes.Header.Get("Content-Encoding"))
	}
	apiGzr, err := gzip.NewReader(apiRes.Body)
	if err != nil {
		t.Fatalf("api gzip reader: %v", err)
	}
	if _, err := io.ReadAll(apiGzr); err != nil {
		t.Fatalf("read gzip api: %v", err)
	}
	_ = apiGzr.Close()
	apiRes.Body.Close()

	res = get("/v/999999999", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("spa fallback = %d", res.StatusCode)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(page), "正在载入") {
		t.Fatalf("spa fallback body = %q", page)
	}

	res = get("/api/does-not-exist", "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown api = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/search/suggest?q=x", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("suggest = %d", res.StatusCode)
	}
	res.Body.Close()

	res = send(http.MethodPost, "/api/posts", session.Token, map[string]string{
		"content_type": "text",
		"title":        "e2e 文字稿",
		"body_md":      "第一版正文",
	})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create post = %d", res.StatusCode)
	}
	var created struct {
		Video struct {
			ID int64 `json:"id"`
		} `json:"video"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Video.ID == 0 {
		t.Fatal("empty post id")
	}

	res = get("/api/posts/"+strconv.FormatInt(created.Video.ID, 10), session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("draft = %d", res.StatusCode)
	}
	draftBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(draftBody), "第一版正文") {
		t.Fatalf("draft body = %s", draftBody)
	}

	res = send(http.MethodPatch, "/api/posts/"+strconv.FormatInt(created.Video.ID, 10), session.Token,
		map[string]string{"title": "改过的标题", "body_md": "第二版正文"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update post = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/v/"+strconv.FormatInt(created.Video.ID, 10), "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("updated detail = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/posts/"+strconv.FormatInt(created.Video.ID, 10), "")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous draft = %d", res.StatusCode)
	}
	res.Body.Close()

	postPath := "/api/videos/" + strconv.FormatInt(created.Video.ID, 10)
	reaction := func(kind string) (bool, int) {
		t.Helper()
		res = send(http.MethodPost, postPath+"/reactions", session.Token, map[string]string{"type": kind})
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s = %d", kind, res.StatusCode)
		}
		var body struct {
			Active bool `json:"active"`
			Local  struct {
				Likes int `json:"likes"`
			} `json:"local"`
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return body.Active, body.Local.Likes
	}

	if active, likes := reaction("like"); !active || likes != 1 {
		t.Fatalf("like active=%v likes=%d", active, likes)
	}
	res = get(postPath+"/viewer", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("viewer = %d", res.StatusCode)
	}
	var viewer struct {
		Liked     bool `json:"liked"`
		Favorited bool `json:"favorited"`
		Coins     int  `json:"coins"`
	}
	if err := json.NewDecoder(res.Body).Decode(&viewer); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !viewer.Liked {
		t.Fatal("viewer did not persist like")
	}
	if active, _ := reaction("favorite"); !active {
		t.Fatal("favorite did not activate")
	}
	reaction("coin")
	reaction("coin")
	res = send(http.MethodPost, postPath+"/reactions", session.Token, map[string]string{"type": "coin"})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("third coin = %d", res.StatusCode)
	}
	res.Body.Close()

	res = send(http.MethodPost, postPath+"/comments", session.Token, map[string]string{
		"content": "e2e 持久化评论",
	})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create comment = %d", res.StatusCode)
	}
	var commented struct {
		Comment struct {
			ID int64 `json:"id"`
		} `json:"comment"`
	}
	if err := json.NewDecoder(res.Body).Decode(&commented); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	res = get(postPath+"/comments", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("comments = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("anonymous comments cache control = %q", cc)
	}
	if vary := res.Header.Get("Vary"); !strings.Contains(vary, "Authorization") || !strings.Contains(vary, "X-Profile-Id") {
		t.Fatalf("anonymous comments vary = %q", vary)
	}
	commentsBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(commentsBody), "e2e 持久化评论") {
		t.Fatalf("comment missing: %s", commentsBody)
	}
	res = get(postPath+"/comments", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("auth comments = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("auth comments cache control = %q", cc)
	}
	res.Body.Close()
	res = get("/api/emojis", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("anonymous emojis = %d", res.StatusCode)
	}
	if vary := res.Header.Get("Vary"); !strings.Contains(vary, "Authorization") || !strings.Contains(vary, "X-Profile-Id") {
		t.Fatalf("anonymous emojis vary = %q", vary)
	}
	res.Body.Close()
	res = get("/api/emojis", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("auth emojis = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("auth emojis cache control = %q", cc)
	}
	res.Body.Close()

	// Public v1 API: anonymous list/search, detail stats, comments and rank.
	var originalRateLimit int
	if err := db.Admin.QueryRow(ctx,
		`SELECT (value #>> '{}')::int FROM site_settings WHERE key = 'ip_rate_limit'`).Scan(&originalRateLimit); err != nil {
		t.Fatalf("read public rate limit: %v", err)
	}
	if err := a.SetSiteSetting(ctx, "ip_rate_limit", 100); err != nil {
		t.Fatalf("raise public rate limit: %v", err)
	}
	defer func() {
		_ = a.SetSiteSetting(context.Background(), "ip_rate_limit", originalRateLimit)
	}()

	res = get("/api/v1/public/videos?q="+url.QueryEscape("改过的标题")+"&limit=10", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public videos = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("public videos cache control = %q", cc)
	}
	var publicVideos struct {
		Items      []app.FeedVideo `json:"items"`
		Limit      int             `json:"limit"`
		Offset     int             `json:"offset"`
		NextOffset *int            `json:"next_offset"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicVideos); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	foundPublic := false
	for _, item := range publicVideos.Items {
		if item.ID == created.Video.ID {
			foundPublic = true
		}
	}
	if !foundPublic || publicVideos.Limit != 10 || publicVideos.Offset != 0 {
		t.Fatalf("public videos = %+v", publicVideos)
	}
	res = get("/api/v1/public/videos?limit=0", "")
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid public limit = %d", res.StatusCode)
	}
	res.Body.Close()
	res = get("/api/v1/public/videos?type=bad", "")
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid public type = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/v1/public/videos/"+strconv.FormatInt(created.Video.ID, 10), "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public video detail = %d", res.StatusCode)
	}
	var publicDetail app.VideoDetail
	if err := json.NewDecoder(res.Body).Decode(&publicDetail); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if publicDetail.Video.ID != created.Video.ID || publicDetail.Local.Likes != 1 || publicDetail.Local.Comments != 1 {
		t.Fatalf("public detail = %+v", publicDetail)
	}
	res = get("/api/v1/public/videos/999999999", "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing public video = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/v1/public/videos/"+strconv.FormatInt(created.Video.ID, 10)+"/comments?sort=hot", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public comments = %d", res.StatusCode)
	}
	var publicComments struct {
		Comments []app.Comment `json:"comments"`
		Total    int           `json:"total"`
		Page     int           `json:"page"`
		PageSize int           `json:"page_size"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicComments); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if publicComments.Total != 1 || len(publicComments.Comments) != 1 ||
		publicComments.Comments[0].Content != "e2e 持久化评论" || publicComments.PageSize != 20 {
		t.Fatalf("public comments = %+v", publicComments)
	}
	res = get("/api/v1/public/videos/"+strconv.FormatInt(created.Video.ID, 10)+"/comments?sort=bad", "")
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid public sort = %d", res.StatusCode)
	}
	res.Body.Close()

	res = get("/api/v1/public/rank?limit=5", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public rank = %d", res.StatusCode)
	}
	var publicRank struct {
		Local        []app.RankItem `json:"local"`
		Total        []app.RankItem `json:"total"`
		HalfLifeDays float64        `json:"half_life_days"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicRank); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if publicRank.HalfLifeDays <= 0 {
		t.Fatalf("public rank half life = %v", publicRank.HalfLifeDays)
	}

	res = send(http.MethodDelete, "/api/comments/"+strconv.FormatInt(commented.Comment.ID, 10), session.Token, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete comment = %d", res.StatusCode)
	}
	res.Body.Close()
	res = get(postPath+"/comments", "")
	commentsBody, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if strings.Contains(string(commentsBody), "e2e 持久化评论") {
		t.Fatal("deleted comment still visible")
	}

	if active, _ := reaction("like"); active {
		t.Fatal("unlike did not deactivate")
	}
	if active, _ := reaction("favorite"); active {
		t.Fatal("unfavorite did not deactivate")
	}

	originalSource := a.Source
	a.Source = &staticSource{results: []*source.Result{
		{
			Platform: "one", VideoID: "alt-main-" + suffix, SourceURL: "https://one.example/v",
			Title: "主源", DurationSeconds: 30,
			Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/main.mp4"}},
		},
		{
			Platform: "two", VideoID: "alt-copy-" + suffix, SourceURL: "https://two.example/v",
			Title: "备用", DurationSeconds: 30,
			Streams: []source.Stream{{Quality: "480p", Mode: "direct", URL: "https://cdn.example/alt.mp4"}},
		},
	}}
	defer func() { a.Source = originalSource }()
	res = send(http.MethodPost, "/api/videos", session.Token, map[string]string{"url": "https://one.example/v"})
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("publish with stub source = %d %s", res.StatusCode, body)
	}
	var stubVideo struct {
		Video struct {
			ID int64 `json:"id"`
		} `json:"video"`
	}
	if err := json.NewDecoder(res.Body).Decode(&stubVideo); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	res = send(http.MethodPost, "/api/videos/"+strconv.FormatInt(stubVideo.Video.ID, 10)+"/sources",
		session.Token, map[string]string{"url": "https://two.example/v"})
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("add alternate source = %d %s", res.StatusCode, body)
	}
	var alt struct {
		Source struct {
			ID int64 `json:"id"`
		} `json:"source"`
	}
	if err := json.NewDecoder(res.Body).Decode(&alt); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if alt.Source.ID == 0 {
		t.Fatal("alternate source id missing")
	}
	var defaultProfileID string
	if err := db.Admin.QueryRow(ctx,
		`SELECT id::text FROM profiles WHERE account_id = $1 AND is_default`, accountID).Scan(&defaultProfileID); err != nil {
		t.Fatalf("default profile: %v", err)
	}
	var logged int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs
		 WHERE action = 'video.source_add' AND target_id = $1 AND profile_id::text = $2`,
		stubVideo.Video.ID, defaultProfileID).Scan(&logged); err != nil {
		t.Fatal(err)
	}
	if logged == 0 {
		t.Fatal("alternate source audit was not recorded on the current profile")
	}
	res = send(http.MethodDelete,
		"/api/videos/"+strconv.FormatInt(stubVideo.Video.ID, 10)+"/sources/"+strconv.FormatInt(alt.Source.ID, 10),
		session.Token, nil)
	if res.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("delete alternate source = %d %s", res.StatusCode, body)
	}
	res.Body.Close()
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs
		 WHERE action = 'video.source_remove' AND target_id = $1 AND profile_id::text = $2`,
		stubVideo.Video.ID, defaultProfileID).Scan(&logged); err != nil {
		t.Fatal(err)
	}
	if logged == 0 {
		t.Fatal("alternate source delete audit was not recorded on the current profile")
	}

	// Tags are stored on the post and exposed through the public filter and tag cloud.
	tag := "e2e" + suffix
	res = send(http.MethodPost, "/api/posts", session.Token, map[string]any{
		"content_type": "text", "title": "标签稿件 " + suffix, "body_md": "正文", "tags": []string{tag},
	})
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("tagged post = %d %s", res.StatusCode, body)
	}
	var tagged struct {
		Video struct {
			ID   int64    `json:"id"`
			Tags []string `json:"tags"`
		} `json:"video"`
	}
	if err := json.NewDecoder(res.Body).Decode(&tagged); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(tagged.Video.Tags) != 1 || tagged.Video.Tags[0] != tag {
		t.Fatalf("tagged post tags = %#v", tagged.Video.Tags)
	}
	res = get("/api/videos?tag="+tag, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("tag feed = %d", res.StatusCode)
	}
	var tagFeed struct {
		Items []app.FeedVideo `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&tagFeed); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	foundTagged := false
	for _, item := range tagFeed.Items {
		if item.ID == tagged.Video.ID {
			foundTagged = true
		}
	}
	if !foundTagged {
		t.Fatalf("tag feed = %+v", tagFeed.Items)
	}
	res = get("/api/videos?tag=bad%20tag", "")
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid tag filter = %d", res.StatusCode)
	}
	res.Body.Close()
	res = get("/api/tags?limit=50", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("tags = %d", res.StatusCode)
	}
	var cloud struct {
		Items []app.TagCount `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&cloud); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	foundCloud := false
	for _, item := range cloud.Items {
		if item.Tag == tag {
			foundCloud = true
		}
	}
	if !foundCloud {
		t.Fatalf("tag cloud = %+v", cloud.Items)
	}
	res = get("/api/v1/public/videos?tag="+tag, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public v1 tag feed = %d", res.StatusCode)
	}
	var publicTagFeed struct {
		Items []app.FeedVideo `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicTagFeed); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	foundPublicTag := false
	for _, item := range publicTagFeed.Items {
		if item.ID == tagged.Video.ID {
			foundPublicTag = true
		}
	}
	if !foundPublicTag {
		t.Fatalf("public v1 tag feed = %+v", publicTagFeed.Items)
	}
	res = get("/api/v1/public/videos?tag=bad%20tag", "")
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("public v1 invalid tag = %d", res.StatusCode)
	}
	res.Body.Close()

	// Fan groups share the interaction group endpoints without exposing
	// follower grouping to non-owners.
	res = send(http.MethodPost, "/api/me/groups", session.Token, map[string]any{
		"group_type": "fan", "name": "HTTP粉丝组",
	})
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("create fan group = %d %s", res.StatusCode, body)
	}
	var fanGroup struct {
		Group app.InteractionGroup `json:"group"`
	}
	if err := json.NewDecoder(res.Body).Decode(&fanGroup); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	res = get("/api/me/groups?type=fan", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("fan groups = %d", res.StatusCode)
	}
	var fanGroups struct {
		Items []app.InteractionGroup `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&fanGroups); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(fanGroups.Items) == 0 || fanGroups.Items[0].GroupType != "fan" {
		t.Fatalf("fan groups = %+v", fanGroups.Items)
	}
	res = get("/api/me/fan-groups", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("fan assignments = %d", res.StatusCode)
	}
	res.Body.Close()
	res = send(http.MethodPost, "/api/me/fans/"+strconv.FormatInt(accountUID, 10)+"/group",
		session.Token, map[string]any{"group_id": fanGroup.Group.ID})
	if res.StatusCode != http.StatusBadRequest {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("assign non-follower = %d %s", res.StatusCode, body)
	}
	res.Body.Close()
	res = send(http.MethodDelete, "/api/me/groups/"+strconv.FormatInt(fanGroup.Group.ID, 10),
		session.Token, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete fan group = %d", res.StatusCode)
	}
	res.Body.Close()

	// Pathological page numbers clamp before multiplication and never return 500.
	res = get("/api/logs?page=9223372036854775807&page_size=999999", session.Token)
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("huge logs page = %d %s", res.StatusCode, body)
	}
	res.Body.Close()

	// The deployment parsing switch blocks new source work with a stable code.
	originalParsing := a.ParsingEnabled(ctx)
	defer func() { _ = a.SetSiteSetting(context.Background(), "parsing_enabled", originalParsing) }()
	if err := a.SetSiteSetting(ctx, "parsing_enabled", false); err != nil {
		t.Fatalf("disable parsing: %v", err)
	}
	res = send(http.MethodPost, "/api/videos/parse", session.Token, map[string]string{"url": "https://example.com/x"})
	if res.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("disabled parse = %d %s", res.StatusCode, body)
	}
	var parseOff struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parseOff); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if parseOff.Error.Code != "parsing_disabled" {
		t.Fatalf("disabled parse code = %q", parseOff.Error.Code)
	}
	if err := a.SetSiteSetting(ctx, "parsing_enabled", originalParsing); err != nil {
		t.Fatalf("restore parsing: %v", err)
	}

	// Related videos exclude the anchor and keep the anonymous/auth cache split.
	res = get("/api/videos/"+strconv.FormatInt(stubVideo.Video.ID, 10)+"/related?limit=4", "")
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("anonymous related = %d %s", res.StatusCode, body)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("anonymous related cache control = %q", cc)
	}
	if vary := res.Header.Get("Vary"); !strings.Contains(vary, "Authorization") || !strings.Contains(vary, "X-Profile-Id") {
		t.Fatalf("anonymous related vary = %q", vary)
	}
	var related struct {
		Items []app.FeedVideo `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&related); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	for _, item := range related.Items {
		if item.ID == stubVideo.Video.ID {
			t.Fatal("related list included the current video")
		}
	}
	res = get("/api/videos/"+strconv.FormatInt(stubVideo.Video.ID, 10)+"/related?limit=4", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("auth related = %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("auth related cache control = %q", cc)
	}
	res.Body.Close()
	res = get("/api/videos/999999999/related", "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing related = %d", res.StatusCode)
	}
	res.Body.Close()
	res = get("/api/videos/abc/related", "")
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid related id = %d", res.StatusCode)
	}
	res.Body.Close()

	// Admin writes and expensive reads have their own account rate limits.
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET is_admin = true WHERE id = $1`, accountID); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	for i := 0; i < 6; i++ {
		res = send(http.MethodPost, "/api/admin/audit/cleanup", session.Token, nil)
		want := http.StatusOK
		if i >= 5 {
			want = http.StatusTooManyRequests
		}
		if res.StatusCode != want {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("admin cleanup %d = %d %s", i, res.StatusCode, body)
		}
		res.Body.Close()
	}
	for i := 0; i < 11; i++ {
		res = get("/api/admin/audit/export", session.Token)
		want := http.StatusOK
		if i >= 10 {
			want = http.StatusTooManyRequests
		}
		if res.StatusCode != want {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("admin export %d = %d %s", i, res.StatusCode, body)
		}
		res.Body.Close()
	}

	res = get("/api/me/sessions", session.Token)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("sessions = %d", res.StatusCode)
	}
	var sessions struct {
		Items []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&sessions); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(sessions.Items) != 1 || !sessions.Items[0].Current {
		t.Fatalf("sessions = %+v", sessions.Items)
	}
	res = send(http.MethodDelete, "/api/me/sessions/"+sessions.Items[0].ID, session.Token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("revoke session = %d", res.StatusCode)
	}
	res.Body.Close()
	res = get("/api/me", session.Token)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token still works: %d", res.StatusCode)
	}
	res.Body.Close()
}
