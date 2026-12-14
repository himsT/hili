package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) createReport(c *gin.Context) {
	var body struct {
		TargetType string `json:"target_type"`
		TargetID   int64  `json:"target_id"`
		Reason     string `json:"reason"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	if err := s.App.CreateReport(c.Request.Context(), acc.ID, currentProfile(c),
		body.TargetType, body.TargetID, body.Reason, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusCreated)
}

func (s *Server) adminReports(c *gin.Context) {
	page := queryInt(c, "page", 1)
	limit := queryInt(c, "page_size", 50)
	if page < 1 {
		page = 1
	}
	items, total, err := s.App.AdminReports(c.Request.Context(),
		c.DefaultQuery("status", "open"), limit, (page-1)*limit)
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
}

func (s *Server) adminResolveReport(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "Report id is not valid")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !bind(c, &body) {
		return
	}
	profileID, ok := s.adminProfileID(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	if err := s.App.AdminResolveReport(c.Request.Context(), acc.ID, profileID,
		id, body.Status, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
