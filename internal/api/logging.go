package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

// applyTrustedProxies configures Gin to trust only explicitly listed reverse
// proxies. An empty list disables X-Forwarded-For / X-Real-IP entirely, which
// keeps rate limits, audit logs and login-session IPs tied to the real peer.
func applyTrustedProxies(r *gin.Engine, proxies []string) error {
	if len(proxies) == 0 {
		return r.SetTrustedProxies(nil)
	}
	return r.SetTrustedProxies(proxies)
}

func safeLogPath(path string) string {
	if path == "" {
		return "/"
	}
	if len(path) > 512 {
		return path[:512] + "..."
	}
	return path
}

// accessLog is deliberately query-string free: email verification/reset links
// carry one-time tokens in the SPA query string and search terms are private.
func accessLog() gin.HandlerFunc {
	out := gin.DefaultWriter
	if out == nil {
		out = os.Stdout
	}
	return func(c *gin.Context) {
		start := time.Now()
		path := safeLogPath(c.Request.URL.Path)
		method := c.Request.Method
		c.Next()
		clientIP := c.ClientIP()
		requestID := c.Writer.Header().Get("X-Request-Id")
		if requestID == "" {
			requestID = "-"
		}
		fmt.Fprintf(out, "[GIN] %s | %3d | %13v | %15s | %-7s %s | rid=%s\n",
			time.Now().Format("2006/01/02 - 15:04:05"), c.Writer.Status(), time.Since(start),
			clientIP, method, path, requestID)
	}
}

// recoverPanics returns a generic 500 and logs only the method, path, panic and
// stack. Unlike Gin's default recovery it never dumps request headers or query
// strings, which can contain API keys or one-time tokens.
func recoverPanics() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(rec)
			}
			logPanic(c, rec)
			if !c.Writer.Written() {
				fail(c, http.StatusInternalServerError, "internal", "服务器出错了，请稍后再试")
			} else {
				c.Abort()
			}
		}()
		c.Next()
	}
}

func logPanic(c *gin.Context, rec any) {
	fmt.Fprintf(gin.DefaultErrorWriter, "[Recovery] panic %s %s: %v\n%s\n",
		c.Request.Method, safeLogPath(c.Request.URL.Path), rec, debug.Stack())
}
