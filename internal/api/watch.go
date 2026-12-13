package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) saveWatch(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		PositionSeconds float64 `json:"position_seconds"`
		DurationSeconds float64 `json:"duration_seconds"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	if err := s.App.SaveWatchProgress(c.Request.Context(), acc.ID, currentProfile(c), id,
		body.PositionSeconds, body.DurationSeconds); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) continueWatching(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "12"))
	items, err := s.App.ContinueWatching(c.Request.Context(), currentProfile(c), limit)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
