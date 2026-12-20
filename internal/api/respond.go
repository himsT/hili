package api

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, errorBody{Error: errorPayload{Code: code, Message: message}})
}

func unauthorized(c *gin.Context) {
	// One message for missing token, bad signature, wrong key and disabled
	// account. Callers learn nothing about which part failed.
	fail(c, http.StatusUnauthorized, "unauthorized", "请先登录")
}

func forbidden(c *gin.Context) {
	fail(c, http.StatusForbidden, "forbidden", "没有权限")
}

func internal(c *gin.Context, err error) {
	log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	fail(c, http.StatusInternalServerError, "internal", "服务器出错了，请稍后再试")
}

func handleErr(c *gin.Context, err error) {
	var v *app.ValidationError
	switch {
	case errors.As(err, &v):
		code := v.Code
		status := http.StatusBadRequest
		switch code {
		case "":
			code = "invalid"
		case "no_formats":
			status = http.StatusUnprocessableEntity
		case "parse_timeout":
			status = http.StatusGatewayTimeout
		case "parsing_disabled":
			status = http.StatusForbidden
		}
		fail(c, status, code, v.Message)
	case errors.Is(err, app.ErrUnauthorized):
		unauthorized(c)
	case errors.Is(err, app.ErrForbidden):
		forbidden(c)
	case errors.Is(err, app.ErrNotFound):
		fail(c, http.StatusNotFound, "not_found", "内容不存在")
	case errors.Is(err, app.ErrConflict), errors.Is(err, app.ErrSetupDone):
		fail(c, http.StatusConflict, "conflict", "操作已经完成")
	default:
		internal(c, err)
	}
}

const (
	maxPageNumber = 1000
	maxFeedOffset = 10000
)

// pageWindow normalizes page/page_size query values in one place. Out-of-range
// values fall back or clamp before multiplying, so huge integers cannot
// overflow into a negative OFFSET or reach the database as an unbounded scan.
func pageWindow(c *gin.Context, defaultSize, maxSize int) (page, limit, offset int) {
	page = 1
	if raw := c.Query("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 {
			page = n
		}
	}
	if page > maxPageNumber {
		page = maxPageNumber
	}
	if maxSize < 1 {
		maxSize = 1
	}
	if defaultSize < 1 || defaultSize > maxSize {
		defaultSize = maxSize
	}
	limit = defaultSize
	if raw := c.Query("page_size"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 {
			limit = n
		}
	}
	if limit > maxSize {
		limit = maxSize
	}
	offset = (page - 1) * limit
	return page, limit, offset
}
