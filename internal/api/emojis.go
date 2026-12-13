package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) listEmojis(c *gin.Context) {
	items, err := s.App.ListEmojis(c.Request.Context())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createEmoji(c *gin.Context) {
	var body struct {
		Name     string `json:"name"`
		URL      string `json:"url"`
		IsPublic bool   `json:"is_public"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	emoji, err := s.App.CreateEmoji(c.Request.Context(), acc.ID, currentProfile(c),
		body.Name, body.URL, body.IsPublic, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"emoji": emoji})
}

func (s *Server) deleteEmoji(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "Emoji id is not valid")
		return
	}
	acc := currentAccount(c)
	if err := s.App.DeleteEmoji(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
