package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hili/internal/source"
)

type SourceComment struct {
	ID        int64     `json:"id"`
	Author    string    `json:"author"`
	Avatar    string    `json:"avatar"`
	Content   string    `json:"content"`
	Likes     int       `json:"likes"`
	CreatedAt time.Time `json:"created_at"`
}

type SourceDanmaku struct {
	TimeSeconds float64 `json:"time_seconds"`
	Mode        string  `json:"mode"`
	Color       string  `json:"color"`
	Content     string  `json:"content"`
}

type sourceCacheEntry struct {
	value   any
	expires time.Time
	size    int64
}

func (a *App) sourceCacheGet(key string) (any, bool) {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	entry, ok := a.sourceCache[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expires) {
		delete(a.sourceCache, key)
		a.sourceCacheBytes -= entry.size
		if a.sourceCacheBytes < 0 {
			a.sourceCacheBytes = 0
		}
		return nil, false
	}
	return entry.value, true
}

const (
	maxSourceCacheEntries       = 256
	maxSourceCacheBytes   int64 = 16 << 20
)

func sourceCacheValueSize(value any) int64 {
	raw, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return int64(len(raw))
}

func (a *App) sourceCacheSet(key string, value any) {
	now := time.Now()
	size := sourceCacheValueSize(value)
	if size > maxSourceCacheBytes {
		return
	}
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	if old, exists := a.sourceCache[key]; exists {
		a.sourceCacheBytes -= old.size
		delete(a.sourceCache, key)
	}
	for k, v := range a.sourceCache {
		if now.After(v.expires) {
			a.sourceCacheBytes -= v.size
			delete(a.sourceCache, k)
		}
	}
	for len(a.sourceCache) >= maxSourceCacheEntries || a.sourceCacheBytes+size > maxSourceCacheBytes {
		var victim string
		var oldest time.Time
		for k, v := range a.sourceCache {
			if victim == "" || v.expires.Before(oldest) {
				victim, oldest = k, v.expires
			}
		}
		if victim == "" {
			break
		}
		a.sourceCacheBytes -= a.sourceCache[victim].size
		delete(a.sourceCache, victim)
	}
	if a.sourceCacheBytes < 0 {
		a.sourceCacheBytes = 0
	}
	a.sourceCache[key] = sourceCacheEntry{value: value, expires: now.Add(10 * time.Minute), size: size}
	a.sourceCacheBytes += size
}

func (a *App) sourceIDs(ctx context.Context, videoID int64) (aid, cid int64, bilibili bool, err error) {
	var platform *string
	var data []byte
	err = a.DB.App.QueryRow(ctx,
		`SELECT v.source_platform, s.source_data
		 FROM videos v
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 WHERE v.id = $1 AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())`, videoID).
		Scan(&platform, &data)
	if isNoRows(err) {
		return 0, 0, false, ErrNotFound
	}
	if err != nil {
		return 0, 0, false, err
	}
	if platform == nil || *platform != "bilibili" {
		return 0, 0, false, nil
	}
	var snapshot source.Result
	if len(data) > 0 {
		_ = json.Unmarshal(data, &snapshot)
	}
	return snapshot.SourceAid, snapshot.SourceCid, true, nil
}

func (a *App) SourceComments(ctx context.Context, videoID int64, page int) ([]SourceComment, error) {
	if page < 1 || page > 100 {
		page = 1
	}
	aid, _, bilibili, err := a.sourceIDs(ctx, videoID)
	if err != nil {
		return nil, err
	}
	if !bilibili || aid <= 0 {
		return []SourceComment{}, nil
	}
	key := fmt.Sprintf("comments:%d:%d", videoID, page)
	if cached, ok := a.sourceCacheGet(key); ok {
		return cached.([]SourceComment), nil
	}
	replies, err := source.FetchBilibiliReplies(ctx, aid, page, a.Cfg.Parsing.BilibiliCookie)
	if err != nil {
		return nil, err
	}
	out := make([]SourceComment, 0, len(replies))
	for _, r := range replies {
		out = append(out, SourceComment{
			ID: r.ID, Author: r.Author, Avatar: r.Avatar,
			Content: r.Message, Likes: r.Likes, CreatedAt: r.CreatedAt,
		})
	}
	a.sourceCacheSet(key, out)
	return out, nil
}

func (a *App) SourceDanmaku(ctx context.Context, videoID int64) ([]SourceDanmaku, error) {
	_, cid, bilibili, err := a.sourceIDs(ctx, videoID)
	if err != nil {
		return nil, err
	}
	if !bilibili || cid <= 0 {
		return []SourceDanmaku{}, nil
	}
	key := fmt.Sprintf("danmaku:%d", videoID)
	if cached, ok := a.sourceCacheGet(key); ok {
		return cached.([]SourceDanmaku), nil
	}
	items, err := source.FetchBilibiliDanmaku(ctx, cid, a.Cfg.Parsing.BilibiliCookie)
	if err != nil {
		return nil, err
	}
	out := make([]SourceDanmaku, 0, len(items))
	for _, item := range items {
		out = append(out, SourceDanmaku{
			TimeSeconds: item.Time, Mode: item.Mode, Color: item.Color, Content: item.Content,
		})
	}
	a.sourceCacheSet(key, out)
	return out, nil
}
