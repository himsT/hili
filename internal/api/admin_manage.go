package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"hili/internal/app"
)

func (s *Server) adminProfileID(c *gin.Context) (uuid.UUID, bool) {
	acc := currentAccount(c)
	profileID, err := s.App.ResolveProfile(c.Request.Context(), acc.ID, c.GetHeader("X-Profile-Id"))
	if err != nil {
		if errors.Is(err, app.ErrForbidden) || errors.Is(err, app.ErrNotFound) {
			fail(c, http.StatusForbidden, "profile_not_found", "Profile not found")
			return uuid.Nil, false
		}
		internal(c, err)
		return uuid.Nil, false
	}
	return profileID, true
}

func (s *Server) adminUsers(c *gin.Context) {
	page := queryInt(c, "page", 1)
	limit := queryInt(c, "page_size", 30)
	items, total, err := s.App.AdminUsers(c.Request.Context(), c.Query("q"), limit, (page-1)*limit)
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
}

func (s *Server) adminSetUserBan(disabled bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
		if err != nil || uid <= 0 {
			fail(c, http.StatusBadRequest, "invalid_uid", "User id is not valid")
			return
		}
		profileID, ok := s.adminProfileID(c)
		if !ok {
			return
		}
		acc := currentAccount(c)
		if err := s.App.AdminSetUserDisabled(c.Request.Context(), acc.ID, profileID, uid, disabled, c.ClientIP()); err != nil {
			handleErr(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func (s *Server) adminBlocked(c *gin.Context) {
	items, err := s.App.AdminBlocked(c.Request.Context(), 50)
	if err != nil {
		internal(c, err)
		return
	}
	var total int64
	for _, item := range items {
		total += item.Blocked
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func (s *Server) adminParseFailures(c *gin.Context) {
	items, err := s.App.AdminParseFailures(c.Request.Context(), 50)
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) adminVideos(c *gin.Context) {
	page := queryInt(c, "page", 1)
	limit := queryInt(c, "page_size", 30)
	items, total, err := s.App.AdminVideos(c.Request.Context(), c.Query("q"), limit, (page-1)*limit)
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
}

func (s *Server) adminSetVideoVisibility(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "Video id is not valid")
		return
	}
	var body struct {
		Visibility string `json:"visibility"`
	}
	if !bind(c, &body) {
		return
	}
	profileID, ok := s.adminProfileID(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	if err := s.App.AdminSetVideoVisibility(c.Request.Context(), acc.ID, profileID, id, body.Visibility, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminBulkVideos(c *gin.Context) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Action string  `json:"action"`
	}
	if !bind(c, &body) {
		return
	}
	profileID, ok := s.adminProfileID(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	n, err := s.App.AdminBulkVideos(c.Request.Context(), acc.ID, profileID, body.IDs, body.Action, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"affected": n})
}

func (s *Server) adminComments(c *gin.Context) {
	page := queryInt(c, "page", 1)
	limit := queryInt(c, "page_size", 30)
	items, total, err := s.App.AdminComments(c.Request.Context(), c.Query("q"), limit, (page-1)*limit)
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
}

func (s *Server) adminDeleteComment(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "Comment id is not valid")
		return
	}
	profileID, ok := s.adminProfileID(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	if err := s.App.AdminDeleteComment(c.Request.Context(), acc.ID, profileID, id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func queryInt(c *gin.Context, key string, fallback int) int {
	n, err := strconv.Atoi(c.DefaultQuery(key, strconv.Itoa(fallback)))
	if err != nil || n < 1 {
		return fallback
	}
	if n > 100 {
		return 100
	}
	return n
}
