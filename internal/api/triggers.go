package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

func (s *Server) listTriggers(c *gin.Context) {
	items, err := s.App.ListTriggerRules(c.Request.Context(), currentAccount(c).ID, currentProfile(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func triggerBody(c *gin.Context) (app.TriggerInput, bool) {
	var body struct {
		Name         string         `json:"name"`
		Condition    string         `json:"condition"`
		Action       string         `json:"action"`
		ActionConfig map[string]any `json:"action_config"`
		Enabled      *bool          `json:"enabled"`
		VideoID      *int64         `json:"video_id"`
	}
	if !bind(c, &body) {
		return app.TriggerInput{}, false
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	return app.TriggerInput{
		Name: body.Name, Condition: body.Condition, Action: body.Action,
		ActionConfig: body.ActionConfig, Enabled: enabled, VideoID: body.VideoID,
	}, true
}

func (s *Server) createTrigger(c *gin.Context) {
	in, ok := triggerBody(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	rule, err := s.App.CreateTriggerRule(c.Request.Context(), acc.ID, currentProfile(c), in, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"rule": rule})
}

func (s *Server) updateTrigger(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "Rule id is not valid")
		return
	}
	in, ok := triggerBody(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	rule, err := s.App.UpdateTriggerRule(c.Request.Context(), acc.ID, currentProfile(c), id, in, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"rule": rule})
}

func (s *Server) deleteTrigger(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "Rule id is not valid")
		return
	}
	acc := currentAccount(c)
	if err := s.App.DeleteTriggerRule(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
