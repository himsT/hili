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
	c.Header("Cache-Control", "public, max-age=10")
	c.JSON(http.StatusOK, space)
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
