package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (s *Server) listSessions(c *gin.Context) {
	items, err := s.App.ListSessions(c.Request.Context(), currentAccount(c).ID, currentSession(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) revokeSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		fail(c, http.StatusBadRequest, "invalid_id", "Session id is not valid")
		return
	}
	acc := currentAccount(c)
	if err := s.App.RevokeSession(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"revoked": true, "current": id == currentSession(c)})
}

func (s *Server) revokeOtherSessions(c *gin.Context) {
	acc := currentAccount(c)
	count, err := s.App.RevokeOtherSessions(c.Request.Context(), acc.ID, currentProfile(c),
		currentSession(c), c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"revoked": count})
}
