package api

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) webManifest(c *gin.Context) {
	name := s.App.SiteName(c.Request.Context())
	if name == "" {
		name = "视频站"
	}
	short := name
	if runes := []rune(short); len(runes) > 12 {
		short = string(runes[:12])
	}
	body, err := json.Marshal(map[string]any{
		"name":             name,
		"short_name":       short,
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"background_color": "#ffffff",
		"theme_color":      "#ffffff",
		"icons": []map[string]string{
			{"src": "/icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
			{"src": "/icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any maskable"},
			{"src": "/favicon.svg", "sizes": "any", "type": "image/svg+xml", "purpose": "any"},
		},
	})
	if err != nil {
		internal(c, err)
		return
	}
	c.Header("Content-Type", "application/manifest+json; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(http.StatusOK, "application/manifest+json; charset=utf-8", body)
}
