package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

func (s *Server) sourceComments(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	items, err := s.App.SourceComments(c.Request.Context(), id, page)
	if err != nil {
		if err == app.ErrNotFound {
			handleErr(c, err)
			return
		}
		fail(c, http.StatusBadGateway, "source_error", "Source comments are temporarily unavailable")
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(http.StatusOK, gin.H{"items": items, "page": page})
}

func (s *Server) sourceDanmaku(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	items, err := s.App.SourceDanmaku(c.Request.Context(), id)
	if err != nil {
		if err == app.ErrNotFound {
			handleErr(c, err)
			return
		}
		fail(c, http.StatusBadGateway, "source_error", "Source danmaku is temporarily unavailable")
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(http.StatusOK, gin.H{"items": items})
}
