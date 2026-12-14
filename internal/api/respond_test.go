package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

func runHandleErr(t *testing.T, err error) (*httptest.ResponseRecorder, errorBody) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/videos/parse", nil)
	handleErr(c, err)
	var body errorBody
	if decErr := json.NewDecoder(rec.Body).Decode(&body); decErr != nil {
		t.Fatalf("decode: %v", decErr)
	}
	return rec, body
}

func TestHandleErrMapsParseCodes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{app.InvalidCode("no_formats", "none"), http.StatusUnprocessableEntity, "no_formats"},
		{app.InvalidCode("parse_timeout", "slow"), http.StatusGatewayTimeout, "parse_timeout"},
		{app.Invalid("bad"), http.StatusBadRequest, "invalid"},
		{errors.New("boom"), http.StatusInternalServerError, "internal"},
	}
	for _, tc := range cases {
		rec, body := runHandleErr(t, tc.err)
		if rec.Code != tc.status || body.Error.Code != tc.code {
			t.Fatalf("%v -> %d %q, want %d %q", tc.err, rec.Code, body.Error.Code, tc.status, tc.code)
		}
	}
}

func TestParseFailureCodeUsesTypedCode(t *testing.T) {
	if got := parseFailureCode(app.InvalidCode("unsafe_url", "blocked")); got != "unsafe_url" {
		t.Fatalf("typed code = %q", got)
	}
	if got := parseFailureCode(app.Invalid("bad")); got != "parse_failed" {
		t.Fatalf("plain invalid = %q", got)
	}
	if got := parseFailureCode(errors.New("boom")); got != "parse_failed" {
		t.Fatalf("generic = %q", got)
	}
}
