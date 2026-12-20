package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"hili/internal/app"
)

const maxJSONBody = 64 << 10

func bind(c *gin.Context, dst any) bool {
	rawType := strings.TrimSpace(c.GetHeader("Content-Type"))
	mediaType := ""
	if rawType != "" {
		if parsed, _, err := mime.ParseMediaType(rawType); err == nil {
			mediaType = strings.ToLower(parsed)
		}
	}
	if mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		fail(c, http.StatusUnsupportedMediaType, "unsupported_media_type", "请求内容类型需要 application/json")
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBody)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		fail(c, http.StatusBadRequest, "invalid_body", "请求内容不是有效的 JSON")
		return false
	}
	if containsNULText(reflect.ValueOf(dst)) {
		fail(c, http.StatusBadRequest, "invalid_body", "请求内容不能包含空字符")
		return false
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		fail(c, http.StatusBadRequest, "invalid_body", "请求只能包含一个 JSON 值")
		return false
	}
	return true
}

func containsNULText(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return false
		}
		return containsNULText(v.Elem())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if containsNULText(v.Field(i)) {
				return true
			}
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			if containsNULText(iter.Key()) || containsNULText(iter.Value()) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if containsNULText(v.Index(i)) {
				return true
			}
		}
	case reflect.String:
		return strings.IndexByte(v.String(), 0) >= 0
	}
	return false
}

func (s *Server) site(c *gin.Context) {
	ctx := c.Request.Context()
	var registrationOpen, personalized, emailVerification bool
	_ = s.App.SiteSetting(ctx, "registration_open", &registrationOpen)
	_ = s.App.SiteSetting(ctx, "personalized_feed_enabled", &personalized)
	_ = s.App.SiteSetting(ctx, "email_verification_enabled", &emailVerification)
	required, err := s.App.SetupRequired(ctx)
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"site_name":                  s.App.SiteName(ctx),
		"registration_open":          registrationOpen,
		"personalized_feed_enabled":  personalized,
		"email_verification_enabled": emailVerification,
		"setup_required":             required,
	})
}

func (s *Server) setupStatus(c *gin.Context) {
	required, err := s.App.SetupRequired(c.Request.Context())
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"required": required, "site_name": s.App.SiteName(c.Request.Context())})
}

func (s *Server) setupComplete(c *gin.Context) {
	var body struct {
		SiteName      string `json:"site_name"`
		AdminUsername string `json:"admin_username"`
		AdminPassword string `json:"admin_password"`
		AdminEmail    string `json:"admin_email"`
	}
	if !bind(c, &body) {
		return
	}
	session, err := s.App.CompleteSetup(c.Request.Context(), app.SetupInput{
		SiteName:      body.SiteName,
		AdminUsername: body.AdminUsername,
		AdminPassword: body.AdminPassword,
		AdminEmail:    body.AdminEmail,
	}, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, session)
}

func (s *Server) register(c *gin.Context) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	if !bind(c, &body) {
		return
	}
	session, err := s.App.Register(c.Request.Context(), app.RegisterInput{
		Username: body.Username, Password: body.Password, Email: body.Email,
	}, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, session)
}

func (s *Server) login(c *gin.Context) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !bind(c, &body) {
		return
	}
	session, err := s.App.Login(c.Request.Context(), body.Username, body.Password,
		c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, session)
}

func (s *Server) me(c *gin.Context) {
	acc := currentAccount(c)
	profiles, err := s.App.ListProfiles(c.Request.Context(), acc.ID)
	if err != nil {
		internal(c, err)
		return
	}
	defaultID, err := s.App.ResolveProfile(c.Request.Context(), acc.ID, "")
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"account":            acc,
		"profiles":           profiles,
		"default_profile_id": defaultID,
	})
}

func (s *Server) updateLocation(c *gin.Context) {
	var body struct {
		City string `json:"city"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	updated, err := s.App.UpdateLocation(c.Request.Context(), acc.ID, currentProfile(c), body.City, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"account": updated})
}

func (s *Server) changeUsername(c *gin.Context) {
	var body struct {
		Username string `json:"username"`
	}
	if !bind(c, &body) {
		return
	}
	acc, err := s.App.ChangeUsername(c.Request.Context(), currentAccount(c).ID,
		currentProfile(c), body.Username, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"account": acc})
}

func (s *Server) changePassword(c *gin.Context) {
	var body struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if !bind(c, &body) {
		return
	}
	token, sessionID, err := s.App.ChangePassword(c.Request.Context(), currentAccount(c).ID,
		currentProfile(c), body.OldPassword, body.NewPassword, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "session_id": sessionID})
}

func (s *Server) changeGlobalSettings(c *gin.Context) {
	var body map[string]any
	if !bind(c, &body) {
		return
	}
	acc, err := s.App.MergeGlobalSettings(c.Request.Context(), currentAccount(c).ID,
		currentProfile(c), body, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"account": acc})
}

func parseSlot(c *gin.Context) (int, bool) {
	slot, err := strconv.Atoi(c.Param("slot"))
	if err != nil || (slot != 1 && slot != 2) {
		fail(c, http.StatusBadRequest, "invalid_slot", "密钥槽位只能是 1 或 2")
		return 0, false
	}
	return slot, true
}

func (s *Server) listKeys(c *gin.Context) {
	keys, err := s.App.ListAPIKeys(c.Request.Context(), currentAccount(c).ID)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"keys": keys})
}

func (s *Server) issueKey(c *gin.Context) {
	slot, ok := parseSlot(c)
	if !ok {
		return
	}
	plain, err := s.App.IssueAPIKey(c.Request.Context(), currentAccount(c).ID,
		currentProfile(c), slot, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	// Shown once. There is no endpoint that returns this value again.
	c.JSON(http.StatusCreated, gin.H{"slot": slot, "key": plain})
}

func (s *Server) deleteKey(c *gin.Context) {
	slot, ok := parseSlot(c)
	if !ok {
		return
	}
	if err := s.App.DeleteAPIKey(c.Request.Context(), currentAccount(c).ID,
		currentProfile(c), slot, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) noteKey(c *gin.Context) {
	slot, ok := parseSlot(c)
	if !ok {
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if !bind(c, &body) {
		return
	}
	if err := s.App.SetAPIKeyNote(c.Request.Context(), currentAccount(c).ID,
		currentProfile(c), slot, body.Note, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) logs(c *gin.Context) {
	action := c.Query("action")
	limit, _ := strconv.Atoi(c.DefaultQuery("page_size", "30"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	entries, total, err := s.App.ListLogs(c.Request.Context(), requestTx(c), action,
		limit, (page-1)*limit)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"logs": entries, "total": total, "page": page})
}

func (s *Server) listProfiles(c *gin.Context) {
	profiles, err := s.App.ListProfiles(c.Request.Context(), currentAccount(c).ID)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"profiles": profiles})
}

func (s *Server) createProfile(c *gin.Context) {
	var body struct {
		Name string `json:"name"`
	}
	if !bind(c, &body) {
		return
	}
	p, err := s.App.CreateProfile(c.Request.Context(), currentAccount(c).ID, body.Name, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"profile": p})
}

func parseProfileID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_id", "画像 ID 无效")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) renameProfile(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !bind(c, &body) {
		return
	}
	p, err := s.App.RenameProfile(c.Request.Context(), currentAccount(c).ID, id, body.Name, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"profile": p})
}

func (s *Server) deleteProfile(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	if err := s.App.DeleteProfile(c.Request.Context(), currentAccount(c).ID, id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminStats(c *gin.Context) {
	stats, err := s.App.AdminStats(c.Request.Context())
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (s *Server) adminSettings(c *gin.Context) {
	settings, err := s.App.ListSiteSettings(c.Request.Context())
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"settings":       settings,
		"effective_port": s.Cfg.Server.Port,
	})
}

func (s *Server) adminUpdateSettings(c *gin.Context) {
	var body map[string]any
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	profileID, err := s.App.ResolveProfile(c.Request.Context(), acc.ID, c.GetHeader("X-Profile-Id"))
	if err != nil {
		if errors.Is(err, app.ErrForbidden) || errors.Is(err, app.ErrNotFound) {
			fail(c, http.StatusForbidden, "profile_not_found", "画像不存在")
			return
		}
		internal(c, err)
		return
	}
	if err := s.App.UpdateSiteSettings(c.Request.Context(), acc.ID,
		profileID, body, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
