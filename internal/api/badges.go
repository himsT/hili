package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// badgeCounts returns both unread badge counters in one request so the shell
// does not open two transactions and two connections just to draw the bell and
// message badges.
func (s *Server) badgeCounts(c *gin.Context) {
	acc := currentAccount(c)
	notifications, messages, err := s.App.BadgeCounts(c.Request.Context(), acc.ID)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"notifications": notifications,
		"messages":      messages,
	})
}
