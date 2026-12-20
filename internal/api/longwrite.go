package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// isLongStreamPath reports whether the response can write for longer than the
// global HTTP write timeout. Media and manifest responses follow the source
// stream, so they clear the deadline for that request instead of forcing the
// whole server to keep an unlimited write timeout.
func isLongStreamPath(path string) bool {
	return strings.HasPrefix(path, "/api/stream/") || strings.HasPrefix(path, "/api/manifest/")
}

func allowLongStreamWrite() gin.HandlerFunc {
	return func(c *gin.Context) {
		if isLongStreamPath(c.Request.URL.Path) {
			// ResponseRecorder in tests does not support deadlines; a real
			// server does. Ignore unsupported controllers and keep the
			// request alive.
			_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{})
		}
		c.Next()
	}
}
