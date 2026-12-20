package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/app"
	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/mail"
)

type testMailer struct {
	sent []mail.Message
}

func (m *testMailer) Send(_ context.Context, msg mail.Message) error {
	m.sent = append(m.sent, msg)
	return nil
}

func (m *testMailer) token(t *testing.T, path string) string {
	t.Helper()
	if len(m.sent) == 0 {
		t.Fatal("no mail sent")
	}
	re := regexp.MustCompile(regexp.QuoteMeta(path) + `\?token=([A-Za-z0-9_-]+)`)
	match := re.FindStringSubmatch(m.sent[len(m.sent)-1].Text)
	if len(match) != 2 {
		t.Fatalf("token missing from mail: %s", m.sent[len(m.sent)-1].Text)
	}
	raw, err := url.QueryUnescape(match[1])
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestEmailVerificationHTTP(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the email HTTP test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	readSetting := func(key string) string {
		var raw string
		if err := db.Admin.QueryRow(ctx, `SELECT value::text FROM site_settings WHERE key = $1`, key).Scan(&raw); err != nil {
			t.Fatalf("read setting %s: %v", key, err)
		}
		return raw
	}
	// setup_completed and registration_open stay true for the rest of the test
	// run; only the verification flag is restored because other HTTP tests write
	// with accounts that have no email.
	originalVerify := readSetting("email_verification_enabled")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(),
			`UPDATE site_settings SET value = $1::jsonb WHERE key = 'email_verification_enabled'`, originalVerify)
	}()
	for _, key := range []string{"setup_completed", "email_verification_enabled", "registration_open"} {
		if _, err := db.Admin.Exec(ctx,
			`UPDATE site_settings SET value = 'true'::jsonb WHERE key = $1`, key); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Config{}
	cfg.Auth.JWTSecret = "email-e2e-secret-that-is-long-enough-for-hs256"
	cfg.Server.Mode = "test"
	cfg.Server.BaseURL = "http://127.0.0.1:8080"
	a := app.New(db, cfg)
	mailer := &testMailer{}
	a.Mail = mailer
	router := New(a, cfg)
	server := httptest.NewServer(router)
	defer server.Close()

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

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	username := "mailhttp_" + suffix
	email := username + "@example.test"
	password := "initial-password-123"

	res := send(http.MethodPost, "/api/auth/register", "", map[string]string{
		"username": username, "password": password, "email": email,
	})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d", res.StatusCode)
	}
	var session struct {
		Token            string `json:"token"`
		DefaultProfileID string `json:"default_profile_id"`
		Account          struct {
			ID              int64   `json:"-"`
			UID             int64   `json:"uid"`
			EmailVerifiedAt *string `json:"email_verified_at"`
		} `json:"account"`
	}
	if err := json.NewDecoder(res.Body).Decode(&session); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if session.Token == "" || session.Account.EmailVerifiedAt != nil {
		t.Fatalf("register session = %+v", session)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, session.Account.UID)
		_, _ = db.Admin.Exec(context.Background(),
			`DELETE FROM accounts WHERE uid = $1`, session.Account.UID)
	}()

	res = send(http.MethodGet, "/api/site", "", nil)
	var site struct {
		EmailVerification bool `json:"email_verification_enabled"`
	}
	if err := json.NewDecoder(res.Body).Decode(&site); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !site.EmailVerification {
		t.Fatal("site endpoint did not expose email verification flag")
	}

	res = send(http.MethodPost, "/api/posts", session.Token, map[string]string{
		"content_type": "text", "title": "unverified", "body_md": "body",
	})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("unverified post = %d", res.StatusCode)
	}
	var denied errorBody
	if err := json.NewDecoder(res.Body).Decode(&denied); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if denied.Error.Code != "email_unverified" {
		t.Fatalf("denied code = %q", denied.Error.Code)
	}

	verifyToken := mailer.token(t, "/verify-email")
	res = send(http.MethodPost, "/api/auth/verify-email", "", map[string]string{"token": verifyToken})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("verify = %d", res.StatusCode)
	}
	res.Body.Close()
	res = send(http.MethodPost, "/api/auth/verify-email", "", map[string]string{"token": verifyToken})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("reused verify = %d", res.StatusCode)
	}
	res.Body.Close()

	res = send(http.MethodPost, "/api/posts", session.Token, map[string]string{
		"content_type": "text", "title": "verified", "body_md": "body",
	})
	if res.StatusCode != http.StatusCreated {
		res.Body.Close()
		t.Fatalf("verified post = %d", res.StatusCode)
	}
	res.Body.Close()

	res = send(http.MethodPost, "/api/auth/forgot-password", "", map[string]string{"email": strings.ToUpper(email)})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("forgot = %d", res.StatusCode)
	}
	res.Body.Close()
	resetToken := mailer.token(t, "/reset-password")
	newPassword := "new-password-456"
	res = send(http.MethodPost, "/api/auth/reset-password", "", map[string]string{
		"token": resetToken, "password": newPassword,
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("reset = %d", res.StatusCode)
	}
	res.Body.Close()

	res = send(http.MethodPost, "/api/auth/login", "", map[string]string{"username": username, "password": password})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password login = %d", res.StatusCode)
	}
	res.Body.Close()
	res = send(http.MethodPost, "/api/auth/login", "", map[string]string{"username": username, "password": newPassword})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("new password login = %d", res.StatusCode)
	}
	var loginSession struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&loginSession); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	res = send(http.MethodPost, "/api/auth/forgot-password", "", map[string]string{"email": "none-" + suffix + "@example.test"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("unknown forgot = %d", res.StatusCode)
	}
	res.Body.Close()

	// Issue two API keys while the address is verified, then change to an
	// unverified address. API-key writes must require a verified email too.
	var keys [2]string
	for i := 1; i <= 2; i++ {
		res = send(http.MethodPost, "/api/me/keys/"+strconv.Itoa(i), loginSession.Token, nil)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("issue key %d = %d", i, res.StatusCode)
		}
		var issued struct {
			Key string `json:"key"`
		}
		if err := json.NewDecoder(res.Body).Decode(&issued); err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		keys[i-1] = issued.Key
	}
	res = send(http.MethodPatch, "/api/me/email", loginSession.Token, map[string]string{
		"email": "new-" + email, "password": newPassword,
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("change email = %d", res.StatusCode)
	}
	res.Body.Close()
	req, err := http.NewRequest(http.MethodPatch, server.URL+"/api/v1/settings", strings.NewReader(`{"player_autoplay":false}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Uid", strconv.FormatInt(session.Account.UID, 10))
	req.Header.Set("X-Api-Key", keys[0])
	req.Header.Set("X-Api-Key2", keys[1])
	req.Header.Set("X-Profile-Id", session.DefaultProfileID)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("unverified api-key write = %d %s", res.StatusCode, body)
	}
	var deniedKey errorBody
	if err := json.NewDecoder(res.Body).Decode(&deniedKey); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if deniedKey.Error.Code != "email_unverified" {
		t.Fatalf("unverified api-key code = %q", deniedKey.Error.Code)
	}
}
