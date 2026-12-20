package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"hili/internal/app"
	"hili/internal/media"
	"hili/internal/netguard"
	"hili/internal/source"
)

func parseFailureCode(err error) string {
	var invalid *app.ValidationError
	if errors.As(err, &invalid) && invalid.Code != "" {
		return invalid.Code
	}
	return "parse_failed"
}

func parseVideoID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "稿件 ID 无效")
		return 0, false
	}
	return id, true
}

// resolveRequestProfile resolves the X-Profile-Id header for handlers that
// are outside profileScope (so slow external parsing does not hold a database
// transaction) but still need a validated profile for RLS and audit rows.
func (s *Server) resolveRequestProfile(c *gin.Context) (uuid.UUID, bool) {
	acc := currentAccount(c)
	if acc == nil {
		unauthorized(c)
		return uuid.Nil, false
	}
	profileID, err := s.App.ResolveProfile(c.Request.Context(), acc.ID, c.GetHeader("X-Profile-Id"))
	if err != nil {
		if errors.Is(err, app.ErrForbidden) || errors.Is(err, app.ErrNotFound) {
			fail(c, http.StatusForbidden, "profile_not_found", "画像不存在")
			return uuid.Nil, false
		}
		internal(c, err)
		return uuid.Nil, false
	}
	return profileID, true
}

func (s *Server) parseVideo(c *gin.Context) {
	var body struct {
		URL string `json:"url"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	preview, err := s.App.PrepareParse(c.Request.Context(), acc.ID, body.URL)
	if err != nil {
		var validation *app.ValidationError
		if !errors.As(err, &validation) || validation.Code != "parsing_disabled" {
			_ = s.App.RecordParseFailure(c.Request.Context(), acc.ID, body.URL, parseFailureCode(err))
		}
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (s *Server) publishVideo(c *gin.Context) {
	var body struct {
		ParseID     string   `json:"parse_id"`
		URL         string   `json:"url"`
		Title       *string  `json:"title"`
		CoverURL    *string  `json:"cover_url"`
		Description *string  `json:"description"`
		AuthorName  *string  `json:"author_name"`
		Tags        []string `json:"tags"`
		PublishAt   *string  `json:"publish_at"`
	}
	if !bind(c, &body) {
		return
	}

	var publishAt *time.Time
	if body.PublishAt != nil && strings.TrimSpace(*body.PublishAt) != "" {
		t, err := time.Parse(time.RFC3339, *body.PublishAt)
		if err != nil {
			fail(c, http.StatusBadRequest, "invalid_time", "定时发布时间格式不正确，需为 RFC3339")
			return
		}
		publishAt = &t
	}

	acc := currentAccount(c)
	profileID, ok := s.resolveRequestProfile(c)
	if !ok {
		return
	}

	in := app.PublishVideoInput{
		URL:         body.URL,
		Title:       body.Title,
		CoverURL:    body.CoverURL,
		Description: body.Description,
		AuthorName:  body.AuthorName,
		Tags:        body.Tags,
		PublishAt:   publishAt,
	}

	var video *app.Video
	var pubErr error
	if body.ParseID != "" {
		resolved, err := s.App.TakeParse(acc.ID, body.ParseID)
		if err != nil {
			handleErr(c, err)
			return
		}
		video, pubErr = s.App.PublishParsed(c.Request.Context(), acc.ID, acc.UID, profileID, resolved, in, c.ClientIP())
	} else {
		video, pubErr = s.App.PublishVideo(c.Request.Context(), acc.ID, acc.UID, profileID, in, c.ClientIP())
	}
	if pubErr != nil {
		var exists *app.AlreadyPublishedError
		if errors.As(pubErr, &exists) {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{
				"error":    gin.H{"code": "already_published", "message": "This video is already on the site"},
				"video_id": exists.VideoID,
			})
			return
		}
		handleErr(c, pubErr)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"video": video})
}

func (s *Server) publishPost(c *gin.Context) {
	var body struct {
		ContentType string   `json:"content_type"`
		Title       string   `json:"title"`
		BodyMD      string   `json:"body_md"`
		CoverURL    string   `json:"cover_url"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
		PublishAt   *string  `json:"publish_at"`
	}
	if !bind(c, &body) {
		return
	}

	var publishAt *time.Time
	if body.PublishAt != nil && strings.TrimSpace(*body.PublishAt) != "" {
		t, err := time.Parse(time.RFC3339, *body.PublishAt)
		if err != nil {
			fail(c, http.StatusBadRequest, "invalid_time", "定时发布时间格式不正确，需为 RFC3339")
			return
		}
		publishAt = &t
	}

	acc := currentAccount(c)
	video, err := s.App.PublishPost(c.Request.Context(), acc.ID, acc.UID, currentProfile(c),
		app.PostInput{
			ContentType: body.ContentType,
			Title:       body.Title,
			BodyMD:      body.BodyMD,
			CoverURL:    body.CoverURL,
			Description: body.Description,
			Tags:        body.Tags,
			PublishAt:   publishAt,
		}, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"video": video})
}

func (s *Server) previewPost(c *gin.Context) {
	var body struct {
		BodyMD string `json:"body_md"`
	}
	if !bind(c, &body) {
		return
	}
	preview, err := app.PreviewPostMarkdown(body.BodyMD)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (s *Server) postDraft(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	draft, err := s.App.PostDraft(c.Request.Context(), currentAccount(c).UID, id)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"post": draft})
}

func (s *Server) updatePost(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		Title       string   `json:"title"`
		BodyMD      string   `json:"body_md"`
		CoverURL    string   `json:"cover_url"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
		PublishAt   *string  `json:"publish_at"`
	}
	if !bind(c, &body) {
		return
	}

	var publishAt *time.Time
	if body.PublishAt != nil && strings.TrimSpace(*body.PublishAt) != "" {
		t, err := time.Parse(time.RFC3339, *body.PublishAt)
		if err != nil {
			fail(c, http.StatusBadRequest, "invalid_time", "定时发布时间格式不正确，需为 RFC3339")
			return
		}
		publishAt = &t
	}

	acc := currentAccount(c)
	video, err := s.App.UpdatePost(c.Request.Context(), acc.ID, acc.UID, currentProfile(c), id,
		app.PostInput{
			Title:       body.Title,
			BodyMD:      body.BodyMD,
			CoverURL:    body.CoverURL,
			Description: body.Description,
			Tags:        body.Tags,
			PublishAt:   publishAt,
		}, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"video": video})
}

func (s *Server) videoManageDraft(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	draft, err := s.App.VideoDraft(c.Request.Context(), acc.UID, id)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"video": draft})
}

func (s *Server) updateVideoMeta(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		Title       string   `json:"title"`
		CoverURL    string   `json:"cover_url"`
		Description string   `json:"description"`
		AuthorName  string   `json:"author_name"`
		Tags        []string `json:"tags"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	draft, err := s.App.UpdateVideoMeta(c.Request.Context(), acc.ID, acc.UID, currentProfile(c), id,
		app.VideoMetaInput{
			Title:       body.Title,
			CoverURL:    body.CoverURL,
			Description: body.Description,
			AuthorName:  body.AuthorName,
			Tags:        body.Tags,
		}, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"video": draft})
}

func (s *Server) relatedVideos(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "4"))
	if limit < 1 || limit > 12 {
		limit = 4
	}
	var bl app.Blacklist
	var profileID *uuid.UUID
	if acc := currentAccount(c); acc != nil {
		bl, _ = s.App.BlacklistFor(c.Request.Context(), acc.ID)
		if id := currentProfile(c); id != uuid.Nil {
			profileID = &id
		}
	}
	items, err := s.App.RelatedVideos(c.Request.Context(), id, limit, bl, profileID)
	if err != nil {
		handleErr(c, err)
		return
	}
	if currentAccount(c) != nil {
		c.Header("Cache-Control", "private, no-store")
	} else {
		c.Header("Cache-Control", "public, max-age=10")
		addVary(c.Writer.Header(), "Authorization, X-Profile-Id")
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) publicFeed(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "24"))
	if limit < 1 || limit > 48 {
		limit = 24
	}
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if offset < 0 {
		offset = 0
	} else if offset > maxFeedOffset {
		offset = maxFeedOffset
	}
	var bl app.Blacklist
	var profileID *uuid.UUID
	popular := false
	if acc := currentAccount(c); acc != nil {
		bl, _ = s.App.BlacklistFor(c.Request.Context(), acc.ID)
		personalized := true
		var settings map[string]any
		if len(acc.GlobalSettings) > 0 && json.Unmarshal(acc.GlobalSettings, &settings) == nil {
			if v, ok := settings["personalized_feed"].(bool); ok {
				personalized = v
			}
		}
		if personalized {
			// optionalProfileScope already opened the RLS-scoped transaction;
			// the feed query reads profile_events through that scope.
			if id := currentProfile(c); id != uuid.Nil {
				profileID = &id
			}
		} else {
			popular = true
		}
	}
	query := strings.TrimSpace(c.Query("q"))
	contentType := c.Query("type")
	switch contentType {
	case "", "video", "text", "image_text":
	default:
		fail(c, http.StatusBadRequest, "invalid_type", "内容类型无效")
		return
	}
	tag, ok := app.NormalizeTagFilter(c.Query("tag"))
	if !ok {
		fail(c, http.StatusBadRequest, "invalid_tag", "标签最多 24 个字符，不能包含空白")
		return
	}
	var items []app.FeedVideo
	var err error
	if popular {
		items, err = s.App.PublicFeedPopularTag(c.Request.Context(), limit, offset, query, contentType, tag, bl)
	} else {
		items, err = s.App.PublicFeedPageTag(c.Request.Context(), limit, offset, query, contentType, tag, bl, profileID)
	}
	if err != nil {
		handleErr(c, err)
		return
	}
	if currentAccount(c) != nil {
		c.Header("Cache-Control", "private, no-store")
	} else {
		c.Header("Cache-Control", "public, max-age=10")
		addVary(c.Writer.Header(), "Authorization, X-Profile-Id")
	}
	response := gin.H{"items": items}
	// The home page can ask for its continue-watching rail in the same request,
	// so the feed and the rail arrive together without an extra roundtrip or a
	// layout shift when the rail appears later.
	if c.Query("include") == "continue" && offset == 0 && currentAccount(c) != nil {
		if id := currentProfile(c); id != uuid.Nil {
			if cont, cerr := s.App.ContinueWatchingFiltered(c.Request.Context(), id, 8, bl); cerr == nil {
				response["continue"] = cont
			}
		}
	}
	c.JSON(http.StatusOK, response)
}

func (s *Server) rank(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	local, total, halfLife, err := s.App.RankBoards(c.Request.Context(), limit)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=30")
	c.JSON(http.StatusOK, gin.H{"local": local, "total": total, "half_life_days": halfLife})
}

func (s *Server) suggest(c *gin.Context) {
	var bl app.Blacklist
	if acc := currentAccount(c); acc != nil {
		bl, _ = s.App.BlacklistFor(c.Request.Context(), acc.ID)
	}
	items, err := s.App.SuggestionsFiltered(c.Request.Context(), c.Query("q"), 6, bl)
	if err != nil {
		handleErr(c, err)
		return
	}
	if currentAccount(c) != nil {
		c.Header("Cache-Control", "private, no-store")
	} else {
		c.Header("Cache-Control", "public, max-age=10")
		addVary(c.Writer.Header(), "Authorization, X-Profile-Id")
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) publicVideo(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	detail, err := s.App.PublicVideo(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=10")
	c.JSON(http.StatusOK, detail)
}

func (s *Server) manifest(c *gin.Context) {
	name := c.Param("file")
	raw := strings.TrimSuffix(name, ".mpd")
	if raw == name || raw == "" {
		fail(c, http.StatusNotFound, "not_found", "内容不存在")
		return
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusNotFound, "not_found", "内容不存在")
		return
	}
	duration, parts, err := s.App.ManifestParts(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	data, err := source.BuildMPD(duration, parts)
	if err != nil {
		internal(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=15")
	c.Data(http.StatusOK, "application/dash+xml; charset=utf-8", data)
}

func (s *Server) stream(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	quality := c.Param("quality")
	kind := c.Param("kind")
	if quality == "" || (kind != "video" && kind != "audio") {
		fail(c, http.StatusNotFound, "not_found", "内容不存在")
		return
	}

	target, err := s.App.StreamSource(c.Request.Context(), id, quality, kind)
	if err != nil {
		handleErr(c, err)
		return
	}
	if payload := c.Query("u"); payload != "" || c.Query("s") != "" {
		child, ok := verifyHLSSignature(s.Cfg.Auth.JWTSecret, id, quality, kind, payload, c.Query("s"))
		if !ok {
			fail(c, http.StatusForbidden, "invalid_signature", "播放链接无效")
			return
		}
		target.URL = child
	}

	rangeHeader := c.GetHeader("Range")
	if target.ManiMode == "hls" || strings.Contains(strings.ToLower(target.URL), ".m3u8") {
		rangeHeader = ""
	}
	resp, err := s.Media.Open(c.Request.Context(), target.URL, target.Headers, rangeHeader)
	if err != nil {
		var blocked *media.BlockedError
		switch {
		case errors.As(err, &blocked):
			s.App.MarkStreamBlocked(c.Request.Context(), target.RowID)
			fail(c, http.StatusServiceUnavailable, "source_blocked", "源站暂时不可用")
		case errors.Is(err, netguard.ErrBlockedURL), errors.Is(err, netguard.ErrBlockedHost):
			fail(c, http.StatusBadGateway, "source_blocked", "源站地址不被允许")
		default:
			fail(c, http.StatusBadGateway, "source_error", "无法连接源站")
		}
		return
	}
	defer resp.Body.Close()

	if isHLSManifest(target.URL, resp.Header.Get("Content-Type")) {
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			fail(c, http.StatusBadGateway, "source_error", "无法读取 HLS 清单")
			return
		}
		const maxHLSManifestBytes = 4 << 20
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxHLSManifestBytes+1))
		if err != nil || len(body) > maxHLSManifestBytes {
			fail(c, http.StatusBadGateway, "source_error", "无法读取 HLS 清单")
			return
		}
		rewritten := rewriteHLSManifest(body, target.URL, func(child string) string {
			return signedHLSURL(s.Cfg.Auth.JWTSecret, id, quality, kind, child)
		})
		c.Header("Content-Type", "application/vnd.apple.mpegurl")
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusOK)
		if c.Request.Method == http.MethodHead {
			return
		}
		_, _ = c.Writer.Write(rewritten)
		return
	}

	media.CopyResponseHeaders(c.Writer.Header(), resp.Header)
	// Never forward an arbitrary upstream Content-Type: some CDNs label
	// audio-only m4s as video/mp4 and a hostile source could return HTML/SVG on
	// our origin. The element kind plus a small media allowlist decides.
	c.Writer.Header().Set("Content-Type",
		media.SafeMediaContentType(kind, resp.Header.Get("Content-Type")))
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	c.Status(resp.StatusCode)
	if c.Request.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(c.Writer, resp.Body)
}

func (s *Server) react(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		Type string `json:"type"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	stats, active, err := s.App.ToggleReaction(c.Request.Context(), acc.ID, currentProfile(c), id, body.Type, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"active": active, "local": stats})
}

func (s *Server) viewerState(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	state, err := s.App.ViewerReactions(c.Request.Context(), currentProfile(c), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, state)
}

func (s *Server) comments(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	page, limit, offset := pageWindow(c, 20, 100)
	var bl app.Blacklist
	if acc := currentAccount(c); acc != nil {
		bl, _ = s.App.BlacklistFor(c.Request.Context(), acc.ID)
	}
	items, total, err := s.App.CommentsPage(c.Request.Context(), id, limit, offset,
		c.DefaultQuery("sort", "new"), bl)
	if err != nil {
		handleErr(c, err)
		return
	}
	if currentAccount(c) != nil {
		c.Header("Cache-Control", "private, no-store")
	} else {
		c.Header("Cache-Control", "public, max-age=10")
		addVary(c.Writer.Header(), "Authorization, X-Profile-Id")
	}
	c.JSON(http.StatusOK, gin.H{"comments": items, "total": total, "page": page})
}

func (s *Server) library(c *gin.Context) {
	page, limit, offset := pageWindow(c, 24, 48)
	var groupID *int64
	ungrouped := false
	switch raw := c.DefaultQuery("group", "all"); raw {
	case "", "all":
	case "none":
		ungrouped = true
	default:
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fail(c, http.StatusBadRequest, "invalid_group", "分组 ID 无效")
			return
		}
		groupID = &id
	}
	items, total, err := s.App.LibraryFilteredQuery(c.Request.Context(), currentProfile(c),
		c.DefaultQuery("kind", "favorite"), groupID, ungrouped, c.Query("q"), limit, offset)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
}

func (s *Server) watchHistory(c *gin.Context) {
	page, limit, offset := pageWindow(c, 24, 48)
	items, total, err := s.App.WatchHistory(c.Request.Context(), currentProfile(c), limit, offset)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page})
}

func (s *Server) clearHistory(c *gin.Context) {
	acc := currentAccount(c)
	cleared, err := s.App.ClearWatchHistory(c.Request.Context(), acc.ID, currentProfile(c), c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cleared": cleared})
}

func (s *Server) removeHistory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "稿件 ID 无效")
		return
	}
	acc := currentAccount(c)
	if err := s.App.RemoveWatchHistory(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) videoStats(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	acc := currentAccount(c)
	stats, err := s.App.VideoStats(c.Request.Context(), acc.UID, id, days)
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (s *Server) notInterestedCount(c *gin.Context) {
	count, err := s.App.CountNotInterested(c.Request.Context(), currentProfile(c))
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
}

func (s *Server) clearNotInterested(c *gin.Context) {
	acc := currentAccount(c)
	cleared, err := s.App.ClearNotInterested(c.Request.Context(), acc.ID, currentProfile(c), c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cleared": cleared})
}

func (s *Server) markNotInterested(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	acc := currentAccount(c)
	if err := s.App.MarkNotInterested(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) postComment(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	var body struct {
		Content  string `json:"content"`
		ParentID *int64 `json:"parent_id"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	comment, err := s.App.AddCommentTo(c.Request.Context(), acc.ID, currentProfile(c), id,
		body.ParentID, body.Content, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"comment": comment})
}

func (s *Server) toggleCommentLike(c *gin.Context) {
	commentID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || commentID <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "评论 ID 无效")
		return
	}
	acc := currentAccount(c)
	liked, count, err := s.App.ToggleCommentLike(c.Request.Context(), acc.ID, currentProfile(c), commentID, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"liked": liked, "likes": count})
}

func (s *Server) deleteComment(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "invalid_id", "评论 ID 无效")
		return
	}
	acc := currentAccount(c)
	if err := s.App.DeleteComment(c.Request.Context(), acc.ID, currentProfile(c), id, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
