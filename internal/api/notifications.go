package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) notifications(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	unreadOnly := c.Query("unread") == "1" || c.Query("unread") == "true"
	items, total, err := s.App.NotificationsFiltered(c.Request.Context(), limit, (page-1)*limit, unreadOnly)
	if err != nil {
		handleErr(c, err)
		return
	}
	unread, _ := s.App.UnreadNotifications(c.Request.Context())
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "unread": unread, "page": page})
}

func (s *Server) notificationUnread(c *gin.Context) {
	count, err := s.App.UnreadNotifications(c.Request.Context())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
}

func (s *Server) readNotification(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "通知 ID 无效")
		return
	}
	if err := s.App.MarkNotificationRead(c.Request.Context(), id); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) readAllNotifications(c *gin.Context) {
	if err := s.App.MarkAllNotificationsRead(c.Request.Context()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
