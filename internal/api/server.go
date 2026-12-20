package api

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
	"hili/internal/config"
	"hili/internal/media"
)

type Server struct {
	App            *app.App
	Cfg            config.Config
	Media          *media.Proxy
	apiKeyFailures *limiters
	indexHTML      []byte
	assets         *assetManifest
}

func New(a *app.App, cfg config.Config) *gin.Engine {
	gin.SetMode(cfg.Server.Mode)
	s := &Server{App: a, Cfg: cfg, Media: media.New(), apiKeyFailures: newLimiters(20)}
	if cfg.Server.StaticDir != "" {
		s.indexHTML, _ = os.ReadFile(filepath.Join(cfg.Server.StaticDir, "index.html"))
		s.assets = loadAssetManifest(cfg.Server.StaticDir)
	}

	r := gin.New()
	if err := applyTrustedProxies(r, cfg.Server.TrustedProxies); err != nil {
		log.Printf("server.trusted_proxies rejected (%v); proxy headers disabled", err)
		_ = applyTrustedProxies(r, nil)
	}
	r.Use(requestID(), accessLog(), recoverPanics(), securityHeaders(cfg.Server.BaseURL), s.cors(), responseGzip(), allowLongStreamWrite())
	r.MaxMultipartMemory = 8 << 20

	r.GET("/robots.txt", s.robots)
	r.GET("/sitemap.xml", s.sitemap)
	r.GET("/feed.xml", s.rss)
	r.GET("/manifest.webmanifest", s.webManifest)
	r.GET("/api/health", s.health)
	r.GET("/api/site", s.site)
	r.GET("/api/setup/status", s.setupStatus)
	r.POST("/api/setup", noStore(), s.rateLimit("setup", 5), s.setupComplete)

	r.GET("/api/users/:uid", s.optionalAuth(), s.optionalProfileScope(), s.userSpace)
	r.GET("/api/users/:uid/following", s.optionalAuth(), s.optionalProfileScope(), s.followList("following"))
	r.GET("/api/users/:uid/followers", s.optionalAuth(), s.optionalProfileScope(), s.followList("followers"))
	r.GET("/api/users/:uid/videos", s.userVideos)
	r.GET("/u/:uid/frame", s.spaceFrame)
	r.GET("/api/videos", s.optionalAuth(), s.optionalProfileScope(), s.publicFeed)
	r.GET("/api/rank", s.rank)
	r.GET("/api/search/suggest", s.optionalAuth(), s.optionalProfileScope(), s.suggest)
	r.GET("/api/tags", s.popularTags)
	r.GET("/api/videos/:id/related", s.optionalAuth(), s.optionalProfileScope(), s.relatedVideos)
	r.GET("/api/videos/:id", s.publicVideo)
	r.GET("/api/videos/:id/comments", s.optionalAuth(), s.optionalProfileScope(), s.comments)
	r.GET("/api/videos/:id/danmaku", s.listDanmaku)
	r.GET("/api/videos/:id/source-comments", s.rateLimit("source-comments", 60), s.sourceComments)
	r.GET("/api/videos/:id/source-danmaku", s.rateLimit("source-danmaku", 60), s.sourceDanmaku)
	r.GET("/api/videos/:id/stats", s.requireAuth(), s.videoStats)
	r.GET("/api/emojis", s.optionalAuth(), s.optionalProfileScope(), s.listEmojis)
	r.GET("/api/manifest/:file", s.manifest)
	r.GET("/api/stream/:id/:quality/:kind", s.stream)
	r.HEAD("/api/stream/:id/:quality/:kind", s.stream)

	authRoutes := r.Group("/api/auth", noStore(), s.rateLimit("auth", 10))
	authRoutes.POST("/register", s.register)
	authRoutes.POST("/login", s.login)

	recovery := r.Group("/api/auth", noStore(), s.rateLimit("recovery", 5))
	recovery.POST("/verify-email", s.verifyEmail)
	recovery.POST("/forgot-password", s.forgotPassword)
	recovery.POST("/reset-password", s.resetPassword)

	writeBackstop := s.accountWriteRateLimit("account-write", 300)
	publish := r.Group("/api/videos", s.requireAuth(), writeBackstop, s.requireVerifiedEmail())
	publish.POST("/parse", s.accountRateLimit("parse", 10), s.parseVideo)
	publish.POST("", s.accountRateLimit("publish-video", 20), s.publishVideo)
	publish.POST("/:id/sources", s.accountRateLimit("alternate-source", 10), s.addAlternateSource)
	publish.DELETE("/:id/sources/:sourceID", s.deleteAlternateSource)

	posts := r.Group("/api/posts", s.requireAuth(), writeBackstop, s.profileScope(), s.requireVerifiedEmail())
	posts.POST("", s.accountRateLimit("publish-post", 20), s.publishPost)
	posts.POST("/preview", s.accountRateLimit("post-preview", 30), s.previewPost)
	posts.GET("/:id", s.postDraft)
	posts.PATCH("/:id", s.updatePost)

	users := r.Group("/api/users", s.requireAuth(), writeBackstop, s.profileScope(), s.requireVerifiedEmail())
	users.POST("/:uid/follow", s.accountRateLimit("follow", 30), s.toggleFollow)

	interactions := r.Group("/api/videos", s.requireAuth(), writeBackstop, s.profileScope(), s.requireVerifiedEmail())
	interactions.POST("/:id/reactions", s.accountRateLimit("reaction", 120), s.react)
	interactions.POST("/:id/not-interested", s.markNotInterested)
	interactions.GET("/:id/viewer", s.viewerState)
	interactions.GET("/:id/manage", s.videoManageDraft)
	interactions.PATCH("/:id/manage", s.updateVideoMeta)
	interactions.POST("/:id/comments", s.accountRateLimit("comment", 30), s.postComment)
	interactions.POST("/:id/danmaku", s.accountRateLimit("danmaku", 30), s.sendDanmaku)
	interactions.POST("/:id/watch", s.accountRateLimit("watch-progress", 120), s.saveWatch)

	emojis := r.Group("/api/emojis", s.requireAuth(), writeBackstop, s.profileScope(), s.requireVerifiedEmail())
	emojis.POST("", s.accountRateLimit("emoji-write", 30), s.createEmoji)
	emojis.DELETE("/:id", s.deleteEmoji)

	comments := r.Group("/api/comments", s.requireAuth(), writeBackstop, s.profileScope(), s.requireVerifiedEmail())
	comments.DELETE("/:id", s.deleteComment)
	comments.POST("/:id/like", s.toggleCommentLike)

	me := r.Group("/api", s.requireAuth(), writeBackstop, s.profileScope())
	me.GET("/me", s.me)
	me.GET("/me/badges", s.badgeCounts)
	triggerWriteLimit := s.accountRateLimit("trigger-write", 30)
	me.GET("/me/triggers", s.listTriggers)
	me.POST("/me/triggers", triggerWriteLimit, s.requireVerifiedEmail(), s.createTrigger)
	me.PATCH("/me/triggers/:id", triggerWriteLimit, s.requireVerifiedEmail(), s.updateTrigger)
	me.DELETE("/me/triggers/:id", triggerWriteLimit, s.requireVerifiedEmail(), s.deleteTrigger)
	me.GET("/me/sessions", s.listSessions)
	me.DELETE("/me/sessions", s.revokeOtherSessions)
	me.DELETE("/me/sessions/:id", s.revokeSession)
	me.PATCH("/me/username", s.changeUsername)
	me.PATCH("/me/email", s.rateLimit("email-change", 5), s.updateEmail)
	me.POST("/me/verify-email/resend", s.rateLimit("verify-resend", 5), s.resendVerification)
	me.PATCH("/me/location", s.updateLocation)
	me.POST("/me/password", s.rateLimit("password-change", 5), s.changePassword)
	me.PATCH("/me/settings", s.changeGlobalSettings)
	me.PATCH("/me/space", s.updateSpace)
	me.GET("/me/library", s.library)
	me.GET("/me/history", s.watchHistory)
	me.DELETE("/me/history", s.clearHistory)
	me.DELETE("/me/history/:id", s.removeHistory)
	me.POST("/reports", s.requireVerifiedEmail(), s.accountRateLimit("report", 20), s.createReport)
	me.GET("/me/groups", s.groups)
	me.POST("/me/groups", s.requireVerifiedEmail(), s.createGroup)
	me.PATCH("/me/groups/:id", s.requireVerifiedEmail(), s.renameGroup)
	me.DELETE("/me/groups/:id", s.requireVerifiedEmail(), s.deleteGroup)
	me.POST("/me/library/:id/group", s.requireVerifiedEmail(), s.assignFavoriteGroup)
	me.POST("/me/follows/:uid/group", s.requireVerifiedEmail(), s.assignFollowGroup)
	me.GET("/me/follow-groups", s.followGroupAssignments)
	me.POST("/me/fans/:uid/group", s.requireVerifiedEmail(), s.assignFanGroup)
	me.GET("/me/fan-groups", s.fanGroupAssignments)
	me.GET("/me/not-interested", s.notInterestedCount)
	me.DELETE("/me/not-interested", s.clearNotInterested)
	me.GET("/notifications", s.notifications)
	me.GET("/notifications/unread", s.notificationUnread)
	me.POST("/notifications/:id/read", s.readNotification)
	me.POST("/notifications/read-all", s.readAllNotifications)
	me.GET("/me/continue", s.continueWatching)
	me.GET("/me/keys", s.listKeys)
	me.POST("/me/keys/:slot", s.accountRateLimit("apikey-issue", 10), s.requireVerifiedEmail(), s.issueKey)
	me.PATCH("/me/keys/:slot", s.noteKey)
	me.DELETE("/me/keys/:slot", s.deleteKey)
	me.GET("/logs", s.logs)

	messages := r.Group("/api/messages", s.requireAuth(), writeBackstop, s.profileScope())
	messages.GET("", s.listConversations)
	messages.GET("/:uid", s.openThread)
	messages.POST("/:uid", s.requireVerifiedEmail(), s.accountRateLimit("message", 30), s.sendMessage)

	profiles := r.Group("/api/profiles", s.requireAuth(), writeBackstop, s.profileScope())
	profiles.GET("", s.listProfiles)
	profiles.POST("", s.createProfile)
	profiles.PATCH("/:id", s.renameProfile)
	profiles.DELETE("/:id", s.deleteProfile)

	// Admin reads use the admin pool, which bypasses RLS. Auditing a write
	// resolves the profile when needed instead of opening a second transaction.
	admin := r.Group("/api/admin", s.requireAuth(), s.requireAdmin(),
		s.accountWriteRateLimit("admin-write", 60))
	admin.GET("/stats", s.adminStats)
	admin.GET("/settings", s.adminSettings)
	admin.PATCH("/settings", s.adminUpdateSettings)
	admin.GET("/users", s.adminUsers)
	admin.POST("/users/bulk", s.adminBulkUsers)
	admin.POST("/users/:uid/ban", s.adminSetUserBan(true))
	admin.POST("/users/:uid/unban", s.adminSetUserBan(false))
	admin.GET("/videos", s.adminVideos)
	admin.GET("/blocked", s.adminBlocked)
	admin.GET("/parse-failures", s.adminParseFailures)
	admin.GET("/reports", s.adminReports)
	admin.PATCH("/reports/:id", s.adminResolveReport)
	admin.GET("/audit/export", s.accountRateLimit("admin-export", 10), s.adminAuditExport)
	admin.POST("/audit/cleanup", s.accountRateLimit("admin-cleanup", 5), s.adminAuditCleanup)
	admin.PATCH("/videos/:id", s.adminSetVideoVisibility)
	admin.POST("/videos/bulk", s.adminBulkVideos)
	admin.GET("/comments", s.adminComments)
	admin.DELETE("/comments/:id", s.adminDeleteComment)

	// Account API. Both keys are checked; these requests skip the IP limiter.
	v1 := r.Group("/api/v1", s.apiKeyScope(), s.accountRateLimit("apikey-api", 120), s.profileScope())
	v1.GET("/me", s.me)
	v1.PATCH("/settings", s.requireVerifiedEmail(), s.changeGlobalSettings)

	// No-account API. Three calls per IP per minute.
	public := r.Group("/api/v1/public", s.rateLimitSetting("public", "ip_rate_limit", cfg.HTTP.PublicRateLimitPerMin))
	public.GET("/site", s.site)
	public.GET("/videos", s.publicV1Videos)
	public.GET("/videos/:id", s.publicVideo)
	public.GET("/videos/:id/comments", s.publicV1Comments)
	public.GET("/rank", s.rank)

	// Built frontend. Hashed asset names make long caching safe.
	if cfg.Server.StaticDir != "" {
		r.Static("/assets", cfg.Server.StaticDir+"/assets")
		r.StaticFile("/boot.js", cfg.Server.StaticDir+"/boot.js")
		r.StaticFile("/favicon.svg", cfg.Server.StaticDir+"/favicon.svg")
		r.StaticFile("/icon-192.png", cfg.Server.StaticDir+"/icon-192.png")
		r.StaticFile("/icon-512.png", cfg.Server.StaticDir+"/icon-512.png")
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				fail(c, http.StatusNotFound, "not_found", "内容不存在")
				return
			}
			c.Header("Cache-Control", "no-cache")
			if len(s.indexHTML) == 0 {
				c.File(cfg.Server.StaticDir + "/index.html")
				return
			}
			c.Data(http.StatusOK, "text/html; charset=utf-8", s.renderIndex(c, s.indexHTML))
		})
	}

	return r
}

func requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := safeRequestID(c.GetHeader("X-Request-Id"))
		c.Header("X-Request-Id", id)
		c.Next()
	}
}

func securityHeaders(baseURL string) gin.HandlerFunc {
	httpsBase := strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://")
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else if path == "/favicon.svg" || path == "/icon-192.png" || path == "/icon-512.png" {
			c.Header("Cache-Control", "public, max-age=86400")
		} else if path == "/boot.js" {
			c.Header("Cache-Control", "public, max-age=300")
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("X-Frame-Options", "DENY")
		c.Header("X-Permitted-Cross-Domain-Policies", "none")
		if httpsBase || c.Request.TLS != nil {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Header("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: https: http:; "+
				"media-src 'self' blob: https: http:; connect-src 'self'; "+
				"style-src 'self' 'unsafe-inline'; script-src 'self'; "+
				"font-src 'self' data:; worker-src 'self' blob:; frame-src 'self'; "+
				"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Next()
	}
}

func (s *Server) cors() gin.HandlerFunc {
	allowed := make(map[string]bool, len(s.Cfg.HTTP.CORSOrigins))
	for _, o := range s.Cfg.HTTP.CORSOrigins {
		allowed[o] = true
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			// Always declare Origin as a cache key when the response may
			// depend on it, even for origins we do not allow.
			addVary(c.Writer.Header(), "Origin")
		}
		if origin != "" && allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			addVary(c.Writer.Header(), "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers",
				"Authorization, Content-Type, X-Profile-Id, X-Uid, X-Api-Key, X-Api-Key2, X-Request-Id")
			c.Header("Access-Control-Max-Age", "600")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := s.App.DB.App.Ping(ctx); err != nil {
		fail(c, http.StatusServiceUnavailable, "database", "数据库暂时不可用")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().UTC()})
}
