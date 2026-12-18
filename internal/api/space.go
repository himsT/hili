package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

func (s *Server) userSpace(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || uid <= 0 {
		fail(c, http.StatusBadRequest, "invalid_uid", "User id is not valid")
		return
	}
	space, err := s.App.UserSpace(c.Request.Context(), uid)
	if err != nil {
		handleErr(c, err)
		return
	}
	if currentAccount(c) != nil {
		c.Header("Cache-Control", "private, no-store")
	} else {
		c.Header("Cache-Control", "public, max-age=10")
		c.Header("Vary", "Authorization, X-Profile-Id")
	}
	c.JSON(http.StatusOK, space)
}

func (s *Server) userVideos(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || uid <= 0 {
		fail(c, http.StatusBadRequest, "invalid_uid", "User id is not valid")
		return
	}
	page := queryInt(c, "page", 1)
	limit := queryInt(c, "page_size", 24)
	if page < 1 {
		page = 1
	}
	items, err := s.App.UserVideos(c.Request.Context(), uid, c.DefaultQuery("sort", "latest"),
		limit, (page-1)*limit)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=10")
	c.JSON(http.StatusOK, gin.H{"items": items, "page": page})
}

func (s *Server) followList(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
		if err != nil || uid <= 0 {
			fail(c, http.StatusBadRequest, "invalid_uid", "User id is not valid")
			return
		}
		page := queryInt(c, "page", 1)
		limit := queryInt(c, "page_size", 30)
		items, total, err := s.App.FollowList(c.Request.Context(), uid, kind, limit, (page-1)*limit)
		if err != nil {
			handleErr(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
	}
}

func (s *Server) toggleFollow(c *gin.Context) {
	targetUID, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || targetUID <= 0 {
		fail(c, http.StatusBadRequest, "invalid_uid", "User id is not valid")
		return
	}
	acc := currentAccount(c)
	state, err := s.App.ToggleFollow(c.Request.Context(), acc.ID, acc.UID, targetUID,
		currentProfile(c), c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, state)
}

func (s *Server) updateSpace(c *gin.Context) {
	var body struct {
		AvatarURL     *string        `json:"avatar_url"`
		Bio           *string        `json:"bio"`
		SpaceSettings map[string]any `json:"space_settings"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	account, err := s.App.UpdateSpace(c.Request.Context(), acc.ID, currentProfile(c), app.SpaceInput{
		AvatarURL:     body.AvatarURL,
		Bio:           body.Bio,
		SpaceSettings: body.SpaceSettings,
	}, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"account": account})
}
