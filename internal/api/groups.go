package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) groups(c *gin.Context) {
	groupType := c.DefaultQuery("type", "favorite")
	items, err := s.App.Groups(c.Request.Context(), currentProfile(c), groupType)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) followGroupAssignments(c *gin.Context) {
	items, err := s.App.FollowGroupAssignments(c.Request.Context(), currentProfile(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) fanGroupAssignments(c *gin.Context) {
	items, err := s.App.FanGroupAssignments(c.Request.Context(), currentProfile(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createGroup(c *gin.Context) {
	var body struct {
		GroupType string `json:"group_type"`
		Name      string `json:"name"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	group, err := s.App.CreateGroup(c.Request.Context(), acc.ID, currentProfile(c),
		body.GroupType, body.Name, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"group": group})
}

func (s *Server) renameGroup(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "分组 ID 无效")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	if err := s.App.RenameGroup(c.Request.Context(), acc.ID, currentProfile(c), id, body.Name, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteGroup(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "分组 ID 无效")
		return
	}
	acc := currentAccount(c)
	if err := s.App.DeleteGroup(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) assignFavoriteGroup(c *gin.Context) {
	videoID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || videoID <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "稿件 ID 无效")
		return
	}
	var body struct {
		GroupID *int64 `json:"group_id"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	if err := s.App.AssignFavoriteGroup(c.Request.Context(), acc.ID, currentProfile(c),
		videoID, body.GroupID, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) assignFollowGroup(c *gin.Context) {
	targetUID, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || targetUID <= 0 {
		fail(c, http.StatusBadRequest, "invalid_uid", "用户 ID 无效")
		return
	}
	var body struct {
		GroupID *int64 `json:"group_id"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	if err := s.App.AssignFollowGroup(c.Request.Context(), acc.ID, currentProfile(c),
		targetUID, body.GroupID, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) assignFanGroup(c *gin.Context) {
	followerUID, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || followerUID <= 0 {
		fail(c, http.StatusBadRequest, "invalid_uid", "用户 ID 无效")
		return
	}
	var body struct {
		GroupID *int64 `json:"group_id"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	if err := s.App.AssignFanGroup(c.Request.Context(), acc.ID, currentProfile(c),
		followerUID, body.GroupID, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
