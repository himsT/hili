package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) listDanmaku(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	items, err := s.App.Danmaku(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=10")
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) sendDanmaku(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		TimeSeconds float64 `json:"time_seconds"`
		Content     string  `json:"content"`
		Color       string  `json:"color"`
		Mode        string  `json:"mode"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	d, err := s.App.SendDanmaku(c.Request.Context(), acc.ID, currentProfile(c), id,
		body.TimeSeconds, body.Content, body.Color, body.Mode, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"danmaku": d})
}
