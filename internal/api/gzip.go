package api

import (
	"compress/gzip"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// addVary merges a Vary value into existing headers instead of replacing it,
// so gzip, CORS and authenticated public responses do not lose each other's
// cache key dimensions.
func addVary(h http.Header, values string) {
	var parts []string
	seen := map[string]bool{}
	add := func(raw string) {
		for _, item := range strings.Split(raw, ",") {
			norm := strings.TrimSpace(item)
			if norm == "" || seen[strings.ToLower(norm)] {
				continue
			}
			seen[strings.ToLower(norm)] = true
			parts = append(parts, norm)
		}
	}
	for _, existing := range h.Values("Vary") {
		add(existing)
	}
	add(values)
	if len(parts) > 0 {
		h.Set("Vary", strings.Join(parts, ", "))
	}
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	writer *gzip.Writer
}

func (w *gzipResponseWriter) ensure() {
	if w.writer != nil || w.ResponseWriter.Written() ||
		w.ResponseWriter.Status() != http.StatusOK || w.Header().Get("Content-Encoding") != "" {
		return
	}
	gz, err := gzip.NewWriterLevel(w.ResponseWriter, gzip.DefaultCompression)
	if err != nil {
		return
	}
	w.writer = gz
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Encoding", "gzip")
	addVary(w.Header(), "Accept-Encoding")
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if code == http.StatusOK {
		w.ResponseWriter.WriteHeader(code)
		w.ensure()
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	w.ensure()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *gzipResponseWriter) Write(data []byte) (int, error) {
	w.ensure()
	if w.writer != nil && w.ResponseWriter.Status() == http.StatusOK {
		w.Header().Del("Content-Length")
		return w.writer.Write(data)
	}
	return w.ResponseWriter.Write(data)
}

func (w *gzipResponseWriter) WriteString(data string) (int, error) {
	return w.Write([]byte(data))
}

func compressiblePath(path string) bool {
	if strings.HasPrefix(path, "/assets/") || path == "/boot.js" {
		return true
	}
	if !strings.HasPrefix(path, "/api/") {
		return false
	}
	return !strings.HasPrefix(path, "/api/stream/") && !strings.HasPrefix(path, "/api/manifest/")
}

// responseGzip compresses hashed frontend assets and JSON API responses when
// the client accepts gzip. Media streams, manifests and Range requests are left
// untouched.
func responseGzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !compressiblePath(path) {
			c.Next()
			return
		}
		addVary(c.Writer.Header(), "Accept-Encoding")
		accepts := strings.Contains(strings.ToLower(c.GetHeader("Accept-Encoding")), "gzip")
		if c.Request.Method != http.MethodGet || !accepts || c.GetHeader("Range") != "" {
			c.Next()
			return
		}
		wrapped := &gzipResponseWriter{ResponseWriter: c.Writer}
		c.Writer = wrapped
		c.Next()
		if wrapped.writer != nil {
			_ = wrapped.writer.Close()
		}
	}
}
