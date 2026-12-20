package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) addAlternateSource(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if !bind(c, &body) {
		return
	}
	profileID, ok := s.resolveRequestProfile(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	source, err := s.App.AddAlternateSource(c.Request.Context(), acc.ID, acc.UID, profileID,
		id, body.URL, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"source": source})
}

func (s *Server) deleteAlternateSource(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	sourceID, err := strconv.ParseInt(c.Param("sourceID"), 10, 64)
	if err != nil || sourceID <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "源 ID 无效")
		return
	}
	profileID, ok := s.resolveRequestProfile(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	if err := s.App.DeleteAlternateSource(c.Request.Context(), acc.ID, acc.UID, profileID,
		id, sourceID, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
