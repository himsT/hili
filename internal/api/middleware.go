package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hili/internal/app"
	"hili/internal/auth"
	"hili/internal/database"
)

type ctxKey string

const (
	ctxAccount ctxKey = "account"
	ctxProfile ctxKey = "profile"
	ctxSession ctxKey = "session"
)

func currentAccount(c *gin.Context) *app.Account {
	v, _ := c.Request.Context().Value(ctxAccount).(*app.Account)
	return v
}

func currentProfile(c *gin.Context) uuid.UUID {
	v, _ := c.Request.Context().Value(ctxProfile).(uuid.UUID)
	return v
}

func currentSession(c *gin.Context) uuid.UUID {
	v, _ := c.Request.Context().Value(ctxSession).(uuid.UUID)
	return v
}

func (s *Server) tokenSessionValid(ctx context.Context, claims *auth.Claims, accountID int64) (uuid.UUID, bool) {
	sid, err := uuid.Parse(claims.SessionID)
	if err != nil || sid == uuid.Nil {
		return uuid.Nil, false
	}
	ok, err := s.App.SessionValid(ctx, sid, accountID, claims.TokenVersion)
	if err != nil || !ok {
		return uuid.Nil, false
	}
	return sid, true
}

func requestTx(c *gin.Context) pgx.Tx {
	tx, _ := database.Tx(c.Request.Context())
	return tx
}

func noStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Next()
	}
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := bearer(c.GetHeader("Authorization"))
		if raw == "" {
			unauthorized(c)
			return
		}
		claims, err := auth.ParseToken(s.Cfg.Auth.JWTSecret, raw)
		if err != nil {
			unauthorized(c)
			return
		}
		accountID, err := auth.AccountID(claims)
		if err != nil {
			unauthorized(c)
			return
		}
		acc, err := s.App.AccountByID(c.Request.Context(), accountID)
		if err != nil || acc.DisabledAt != nil || acc.TokenVersion != claims.TokenVersion {
			unauthorized(c)
			return
		}
		sessionID, ok := s.tokenSessionValid(c.Request.Context(), claims, accountID)
		if !ok {
			unauthorized(c)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		ctx := contextWithAccountValue(c.Request.Context(), acc)
		ctx = context.WithValue(ctx, ctxSession, sessionID)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func contextWithAccountValue(ctx context.Context, acc *app.Account) context.Context {
	return context.WithValue(ctx, ctxAccount, acc)
}

func contextWithProfile(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, ctxProfile, id)
}

func bearer(header string) string {
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

// optionalAuth attaches an account when a valid token is present and otherwise
// lets the public request through. Used by comment listing so the visitor can
// see which comments are theirs without making the page login-only.
func (s *Server) optionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := bearer(c.GetHeader("Authorization"))
		if raw == "" {
			c.Next()
			return
		}
		claims, err := auth.ParseToken(s.Cfg.Auth.JWTSecret, raw)
		if err != nil {
			c.Next()
			return
		}
		accountID, err := auth.AccountID(claims)
		if err != nil {
			c.Next()
			return
		}
		acc, err := s.App.AccountByID(c.Request.Context(), accountID)
		if err != nil || acc.DisabledAt != nil || acc.TokenVersion != claims.TokenVersion {
			c.Next()
			return
		}
		sessionID, ok := s.tokenSessionValid(c.Request.Context(), claims, accountID)
		if !ok {
			c.Next()
			return
		}
		c.Header("Cache-Control", "private, no-store")
		ctx := contextWithAccountValue(c.Request.Context(), acc)
		ctx = context.WithValue(ctx, ctxSession, sessionID)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func (s *Server) optionalProfileScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		acc := currentAccount(c)
		if acc == nil {
			c.Next()
			return
		}
		ctx := c.Request.Context()
		profileID, err := s.App.ResolveProfile(ctx, acc.ID, c.GetHeader("X-Profile-Id"))
		if err != nil {
			c.Next()
			return
		}
		tx, err := s.App.DB.BeginScoped(ctx, acc.ID, profileID)
		if err != nil {
			c.Next()
			return
		}
		c.Request = c.Request.WithContext(database.WithTx(
			contextWithProfile(ctx, profileID), tx))
		committed := false
		defer func() {
			if !committed {
				_ = tx.Rollback(context.Background())
			}
		}()
		c.Next()
		if c.Writer.Status() >= http.StatusBadRequest {
			return
		}
		if err := tx.Commit(context.Background()); err != nil {
			log.Printf("commit optional profile tx: %v", err)
			return
		}
		committed = true
	}
}

func (s *Server) requireVerifiedEmail() gin.HandlerFunc {
	return func(c *gin.Context) {
		acc := currentAccount(c)
		if acc == nil {
			unauthorized(c)
			return
		}
		var enabled bool
		if err := s.App.SiteSetting(c.Request.Context(), "email_verification_enabled", &enabled); err != nil {
			internal(c, err)
			return
		}
		if enabled && acc.EmailVerifiedAt == nil {
			fail(c, http.StatusForbidden, "email_unverified", "请先验证邮箱后再发布或互动")
			return
		}
		c.Next()
	}
}

func (s *Server) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		acc := currentAccount(c)
		if acc == nil || !acc.IsAdmin {
			forbidden(c)
			return
		}
		c.Next()
	}
}

// profileScope opens one transaction and pins the RLS identity for the whole
// request. Handlers must use requestTx. A handler that returns an error status
// rolls the transaction back, so a partial write never survives a failed call.
func (s *Server) profileScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		acc := currentAccount(c)
		if acc == nil {
			unauthorized(c)
			return
		}
		ctx := c.Request.Context()
		profileID, err := s.App.ResolveProfile(ctx, acc.ID, c.GetHeader("X-Profile-Id"))
		if err != nil {
			if errors.Is(err, app.ErrForbidden) || errors.Is(err, app.ErrNotFound) {
				fail(c, http.StatusForbidden, "profile_not_found", "画像不存在")
				return
			}
			internal(c, err)
			return
		}
		tx, err := s.App.DB.BeginScoped(ctx, acc.ID, profileID)
		if err != nil {
			internal(c, err)
			return
		}

		c.Request = c.Request.WithContext(database.WithTx(
			contextWithProfile(ctx, profileID), tx))

		committed := false
		defer func() {
			if !committed {
				_ = tx.Rollback(context.Background())
			}
		}()

		c.Next()

		if c.Writer.Status() >= http.StatusBadRequest {
			return
		}
		if err := tx.Commit(context.Background()); err != nil {
			log.Printf("commit request tx: %v", err)
			return
		}
		committed = true
	}
}

func (s *Server) apiKeyScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, err := auth.Atoi64(c.GetHeader("X-Uid"))
		if err != nil || uid <= 0 {
			unauthorized(c)
			return
		}
		if s.apiKeyFailures.blocked(c.ClientIP(), time.Now()) {
			c.Header("Retry-After", "60")
			fail(c, http.StatusTooManyRequests, "rate_limited", "密钥尝试失败次数过多，请一分钟后再试")
			c.Abort()
			return
		}
		acc, err := s.App.AuthenticateKeys(c.Request.Context(), uid,
			c.GetHeader("X-Api-Key"), c.GetHeader("X-Api-Key2"))
		if err != nil {
			s.apiKeyFailures.allow(c.ClientIP(), time.Now())
			unauthorized(c)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		ctx := contextWithAccountValue(c.Request.Context(), acc)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// limiters is a small in-memory sliding window. One process only; a multi-node
// deployment should move this to Redis.
type limiters struct {
	mu      sync.Mutex
	hits    map[string][]time.Time
	limit   int
	maxKeys int
}

const defaultLimiterKeys = 10000

func newLimiters(perMinute int) *limiters {
	l := &limiters{hits: map[string][]time.Time{}, limit: perMinute, maxKeys: defaultLimiterKeys}
	go l.janitor()
	return l
}

func (l *limiters) pruneLocked(now time.Time) {
	cutoff := now.Add(-time.Minute)
	for key, times := range l.hits {
		kept := times[:0]
		for _, t := range times {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.hits, key)
		} else {
			l.hits[key] = kept
		}
	}
}

func (l *limiters) setLimit(perMinute int) {
	if perMinute < 1 {
		perMinute = 1
	}
	l.mu.Lock()
	l.limit = perMinute
	l.mu.Unlock()
}

func (l *limiters) blocked(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	times := l.hits[key]
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	l.hits[key] = kept
	return len(kept) >= l.limit
}

func (l *limiters) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	times := l.hits[key]
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	if _, exists := l.hits[key]; !exists && l.maxKeys > 0 && len(l.hits) >= l.maxKeys {
		// The IP is not trusted from proxy headers, but a flood of real peers
		// must not grow this map without bound. Prune expired keys first, then
		// evict arbitrary entries to make room.
		l.pruneLocked(now)
		for len(l.hits) >= l.maxKeys {
			for victim := range l.hits {
				delete(l.hits, victim)
				break
			}
		}
	}
	l.hits[key] = append(kept, now)
	return true
}

func (l *limiters) janitor() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		l.mu.Lock()
		l.pruneLocked(now)
		l.mu.Unlock()
	}
}

func (s *Server) rateLimit(kind string, perMinute int) gin.HandlerFunc {
	l := newLimiters(perMinute)
	return func(c *gin.Context) {
		if !l.allow(kind+":"+c.ClientIP(), time.Now()) {
			c.Header("Retry-After", "60")
			fail(c, http.StatusTooManyRequests, "rate_limited", "请求过于频繁，请一分钟后再试")
			c.Abort()
			return
		}
		c.Next()
	}
}

// rateLimitSetting reads the limit from site settings on each request. The
// settings cache makes that cheap and invalidation makes admin changes visible
// on the next request.
func (s *Server) rateLimitSetting(kind, setting string, fallback int) gin.HandlerFunc {
	if fallback < 1 {
		fallback = 3
	}
	l := newLimiters(fallback)
	return func(c *gin.Context) {
		limit := fallback
		if err := s.App.SiteSetting(c.Request.Context(), setting, &limit); err != nil || limit < 1 || limit > 10000 {
			limit = fallback
		}
		l.setLimit(limit)
		if !l.allow(kind+":"+c.ClientIP(), time.Now()) {
			c.Header("Retry-After", "60")
			fail(c, http.StatusTooManyRequests, "rate_limited", "请求过于频繁，请一分钟后再试")
			c.Abort()
			return
		}
		c.Next()
	}
}

// accountRateLimit is a sliding-window limiter keyed by authenticated account
// UID rather than IP, so users behind a shared NAT do not interfere and one
// account cannot hammer expensive or write endpoints.
func (s *Server) accountRateLimit(kind string, perMinute int) gin.HandlerFunc {
	l := newLimiters(perMinute)
	return func(c *gin.Context) {
		acc := currentAccount(c)
		if acc == nil {
			unauthorized(c)
			return
		}
		if !l.allow(kind+":"+strconv.FormatInt(acc.UID, 10), time.Now()) {
			c.Header("Retry-After", "60")
			fail(c, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
			c.Abort()
			return
		}
		c.Next()
	}
}

// accountWriteRateLimit is a broad backstop for low-cost write endpoints. It
// ignores safe read methods and caps all unsafe methods per account UID, while
// route-specific limiters still enforce stricter limits on expensive actions.
func (s *Server) accountWriteRateLimit(kind string, perMinute int) gin.HandlerFunc {
	l := newLimiters(perMinute)
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		acc := currentAccount(c)
		if acc == nil {
			unauthorized(c)
			return
		}
		if !l.allow(kind+":"+strconv.FormatInt(acc.UID, 10), time.Now()) {
			c.Header("Retry-After", "60")
			fail(c, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
			c.Abort()
			return
		}
		c.Next()
	}
}
