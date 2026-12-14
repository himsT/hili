package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"

	"hili/internal/source"
)

const parseTTL = 10 * time.Minute
const parseCacheLimit = 256

type parsedEntry struct {
	accountID int64
	result    *source.Result
	expiresAt time.Time
}

type parseCache struct {
	mu      sync.Mutex
	entries map[string]parsedEntry
}

func newParseCache() *parseCache {
	return &parseCache{entries: make(map[string]parsedEntry)}
}

func (c *parseCache) put(accountID int64, result *source.Result) (string, time.Time, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	expires := time.Now().Add(parseTTL)

	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for key, entry := range c.entries {
		if now.After(entry.expiresAt) {
			delete(c.entries, key)
		}
	}
	if len(c.entries) >= parseCacheLimit {
		var oldestKey string
		var oldest time.Time
		for key, entry := range c.entries {
			if oldestKey == "" || entry.expiresAt.Before(oldest) {
				oldestKey, oldest = key, entry.expiresAt
			}
		}
		if oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.entries[token] = parsedEntry{accountID: accountID, result: result, expiresAt: expires}
	return token, expires, nil
}

func (c *parseCache) take(accountID int64, token string) (*source.Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[token]
	if !ok {
		return nil, Invalid("解析结果已过期，请重新解析")
	}
	delete(c.entries, token)
	if entry.accountID != accountID {
		return nil, ErrForbidden
	}
	if time.Now().After(entry.expiresAt) {
		return nil, Invalid("解析结果已过期，请重新解析")
	}
	return entry.result, nil
}

type SourcePreview struct {
	Platform        string          `json:"platform"`
	VideoID         string          `json:"video_id"`
	SourceURL       string          `json:"source_url"`
	Title           string          `json:"title"`
	Description     string          `json:"description"`
	CoverURL        string          `json:"cover_url"`
	AuthorName      string          `json:"author_name"`
	AuthorAvatar    string          `json:"author_avatar"`
	AuthorBio       string          `json:"author_bio"`
	DurationSeconds float64         `json:"duration_seconds"`
	Stats           source.Stats    `json:"stats"`
	Streams         []StreamPreview `json:"streams"`
	ExpiresAt       time.Time       `json:"expires_at"`
	ParseID         string          `json:"parse_id"`
}

type StreamPreview struct {
	Quality   string `json:"quality"`
	Mode      string `json:"mode"`
	Height    int    `json:"height,omitempty"`
	Width     int    `json:"width,omitempty"`
	Bandwidth int64  `json:"bandwidth,omitempty"`
	HasAudio  bool   `json:"has_audio"`
}

// PrepareParse resolves a link without writing anything. The caller gets a
// one-time token that PublishParsed can use, so the source is not fetched
// twice while the user edits the fields.
func (a *App) PrepareParse(ctx context.Context, accountID int64, rawURL string) (*SourcePreview, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, Invalid("a source link is required")
	}
	if a.Source == nil {
		return nil, Invalid("source resolver is not configured")
	}
	resolved, err := a.Source.Resolve(ctx, rawURL)
	if err != nil {
		switch {
		case errors.Is(err, source.ErrUnsafeURL):
			return nil, InvalidCode("unsafe_url", "this link is not allowed")
		case errors.Is(err, source.ErrPlaylist):
			return nil, InvalidCode("playlist", "playlists are not supported yet")
		case errors.Is(err, source.ErrNoFormats):
			return nil, InvalidCode("no_formats", "no playable stream was found")
		case errors.Is(err, source.ErrTimeout):
			return nil, InvalidCode("parse_timeout", "the source took too long to answer")
		default:
			return nil, err
		}
	}

	token, expires, err := a.parsed.put(accountID, resolved)
	if err != nil {
		return nil, err
	}

	streams := make([]StreamPreview, 0, len(resolved.Streams))
	for _, s := range resolved.Streams {
		streams = append(streams, StreamPreview{
			Quality:   s.Quality,
			Mode:      s.Mode,
			Height:    s.Height,
			Width:     s.Width,
			Bandwidth: s.Bandwidth,
			HasAudio:  s.AudioURL != "",
		})
	}
	return &SourcePreview{
		Platform:        resolved.Platform,
		VideoID:         resolved.VideoID,
		SourceURL:       resolved.SourceURL,
		Title:           resolved.Title,
		Description:     resolved.Description,
		CoverURL:        resolved.CoverURL,
		AuthorName:      resolved.AuthorName,
		AuthorAvatar:    resolved.AuthorAvatar,
		AuthorBio:       resolved.AuthorBio,
		DurationSeconds: resolved.DurationSeconds,
		Stats:           resolved.Stats,
		Streams:         streams,
		ExpiresAt:       expires,
		ParseID:         token,
	}, nil
}

func (a *App) TakeParse(accountID int64, token string) (*source.Result, error) {
	return a.parsed.take(accountID, token)
}
