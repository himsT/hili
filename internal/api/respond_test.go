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
		{app.InvalidCode("parsing_disabled", "off"), http.StatusForbidden, "parsing_disabled"},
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

func TestPageWindowClampsAndAvoidsOverflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query          string
		def, max       int
		page, lim, off int
	}{
		{"?page=3&page_size=20", 30, 100, 3, 20, 40},
		{"?page=9223372036854775807&page_size=999999", 30, 100, 1000, 100, 99900},
		{"?page=abc&page_size=-5", 24, 48, 1, 24, 0},
		{"?page=0&page_size=0", 20, 50, 1, 20, 0},
		{"?page=7&page_size=500", 24, 48, 7, 48, 288},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/test"+tc.query, nil)
		page, limit, offset := pageWindow(c, tc.def, tc.max)
		if page != tc.page || limit != tc.lim || offset != tc.off {
			t.Fatalf("%s -> page=%d limit=%d offset=%d, want %d/%d/%d",
				tc.query, page, limit, offset, tc.page, tc.lim, tc.off)
		}
		if offset < 0 || offset > maxPageNumber*100*2 {
			t.Fatalf("%s produced unsafe offset %d", tc.query, offset)
		}
	}
}
