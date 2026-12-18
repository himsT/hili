package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) listConversations(c *gin.Context) {
	acc := currentAccount(c)
	items, err := s.App.ListConversations(c.Request.Context(), acc.ID, currentProfile(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	unread, err := s.App.MessageUnread(c.Request.Context(), acc.ID, currentProfile(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "unread": unread})
}

func (s *Server) openThread(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || uid <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "User id is not valid")
		return
	}
	thread, err := s.App.OpenThread(c.Request.Context(), currentAccount(c).ID, currentProfile(c), uid)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, thread)
}

func (s *Server) sendMessage(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || uid <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "User id is not valid")
		return
	}
	var body struct {
		Content string `json:"content"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	msg, err := s.App.SendMessage(c.Request.Context(), acc.ID, acc.UID, currentProfile(c),
		uid, body.Content, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": msg})
}
