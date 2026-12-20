package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"hili/internal/source"
)

// recordStreamBlocked counts a 403/410 in the current five-minute window. When
// two failures land in that window and the video has not been refreshed for
// twenty minutes, claim the refresh by bumping last_refreshed atomically.
func (a *App) recordStreamBlocked(ctx context.Context, streamID int64) (int64, bool, error) {
	var videoID int64
	var windowCount int
	err := a.DB.App.QueryRow(ctx,
		`UPDATE video_streams
		 SET blocked_count = blocked_count + 1,
		     blocked_window_count = CASE
		         WHEN blocked_window_start IS NULL OR blocked_window_start < now() - interval '5 minutes'
		         THEN 1 ELSE blocked_window_count + 1 END,
		     blocked_window_start = CASE
		         WHEN blocked_window_start IS NULL OR blocked_window_start < now() - interval '5 minutes'
		         THEN now() ELSE blocked_window_start END
		 WHERE id = $1
		 RETURNING video_id, blocked_window_count`, streamID).Scan(&videoID, &windowCount)
	if isNoRows(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if windowCount < 2 {
		return videoID, false, nil
	}
	tag, err := a.DB.App.Exec(ctx,
		`UPDATE video_streams SET last_refreshed = now()
		 WHERE video_id = $1 AND last_refreshed <= now() - interval '20 minutes'`, videoID)
	if err != nil {
		return videoID, false, err
	}
	return videoID, tag.RowsAffected() > 0, nil
}

func (a *App) startStreamRefresh(videoID int64) {
	a.refreshMu.Lock()
	if a.refreshing[videoID] {
		a.refreshMu.Unlock()
		return
	}
	a.refreshing[videoID] = true
	a.refreshMu.Unlock()
	go func() {
		defer func() {
			a.refreshMu.Lock()
			delete(a.refreshing, videoID)
			a.refreshMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := a.RefreshVideoStreams(ctx, videoID); err != nil {
			log.Printf("refresh streams for video %d: %v", videoID, err)
		}
	}()
}

// RefreshVideoStreams re-resolves the original source link and replaces stream
// URLs while keeping the video row and its history intact.
func (a *App) RefreshVideoStreams(ctx context.Context, videoID int64) error {
	if a.Source == nil {
		return fmt.Errorf("source resolver is not configured")
	}
	if err := a.requireParsing(ctx); err != nil {
		return err
	}
	var sourceURL, platform, sourceVideoID *string
	var uploaderUID int64
	err := a.DB.App.QueryRow(ctx,
		`SELECT source_url, source_platform, source_video_id, uploader_uid
		 FROM videos WHERE id = $1 AND deleted_at IS NULL`, videoID).
		Scan(&sourceURL, &platform, &sourceVideoID, &uploaderUID)
	if isNoRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if sourceURL == nil || *sourceURL == "" {
		return fmt.Errorf("video %d has no source link", videoID)
	}
	resolved, err := a.Source.Resolve(ctx, *sourceURL)
	if err != nil {
		a.DB.App.Exec(ctx,
			`UPDATE source_snapshots SET fetch_status = 'error' WHERE video_id = $1`, videoID)
		return err
	}
	if len(resolved.Streams) == 0 {
		return source.ErrNoFormats
	}

	tx, err := a.DB.App.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	qualities := make([]string, 0, len(resolved.Streams))
	for _, stream := range resolved.Streams {
		headers, err := json.Marshal(nonNilHeaders(stream.Headers))
		if err != nil {
			return err
		}
		audioHeaders, err := json.Marshal(nonNilHeaders(stream.AudioHeaders))
		if err != nil {
			return err
		}
		var audioURL *string
		if stream.AudioURL != "" {
			audioURL = &stream.AudioURL
		}
		mode := stream.Mode
		if mode != "dash" && mode != "direct" && mode != "hls" {
			mode = "direct"
		}
		qualities = append(qualities, stream.Quality)
		if _, err := tx.Exec(ctx,
			`INSERT INTO video_streams (
			    video_id, quality_label, manifest_mode, stream_url, headers,
			    audio_url, audio_headers, height, width, bandwidth,
			    video_codec, audio_codec, mime_type,
			    init_range, index_range, audio_init_range, audio_index_range,
			    is_available, last_refreshed, blocked_window_start, blocked_window_count
			 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,true,now(),NULL,0)
			 ON CONFLICT (video_id, quality_label) DO UPDATE SET
			    manifest_mode = EXCLUDED.manifest_mode,
			    stream_url = EXCLUDED.stream_url,
			    headers = EXCLUDED.headers,
			    audio_url = EXCLUDED.audio_url,
			    audio_headers = EXCLUDED.audio_headers,
			    height = EXCLUDED.height,
			    width = EXCLUDED.width,
			    bandwidth = EXCLUDED.bandwidth,
			    video_codec = EXCLUDED.video_codec,
			    audio_codec = EXCLUDED.audio_codec,
			    mime_type = EXCLUDED.mime_type,
			    init_range = EXCLUDED.init_range,
			    index_range = EXCLUDED.index_range,
			    audio_init_range = EXCLUDED.audio_init_range,
			    audio_index_range = EXCLUDED.audio_index_range,
			    is_available = true,
			    last_refreshed = now(),
			    blocked_window_start = NULL,
			    blocked_window_count = 0`,
			videoID, stream.Quality, mode, stream.URL, string(headers),
			audioURL, string(audioHeaders), nullInt(stream.Height), nullInt(stream.Width), nullInt64(stream.Bandwidth),
			nullable(stream.VideoCodec), nullable(stream.AudioCodec), nullable(stream.MimeType),
			nullable(stream.InitRange), nullable(stream.IndexRange),
			nullable(stream.AudioInitRange), nullable(stream.AudioIndexRange),
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE video_streams SET is_available = false
		 WHERE video_id = $1 AND NOT (quality_label = ANY($2))`,
		videoID, qualities); err != nil {
		return err
	}
	data, err := json.Marshal(resolved)
	if err != nil {
		return err
	}
	stats, err := json.Marshal(resolved.Stats)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE source_snapshots
		 SET source_data = $2, source_stats = $3, fetched_at = now(), fetch_status = 'ok'
		 WHERE video_id = $1`, videoID, string(data), string(stats)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	var accountID int64
	var profileID uuid.UUID
	if err := a.DB.Admin.QueryRow(ctx,
		`SELECT a.id, p.id
		 FROM accounts a
		 JOIN profiles p ON p.account_id = a.id AND p.is_default AND p.deleted_at IS NULL
		 WHERE a.uid = $1`, uploaderUID).Scan(&accountID, &profileID); err == nil {
		_ = a.LogAdmin(ctx, accountID, profileID, "video.stream_refresh", "video", videoID,
			map[string]any{"streams": len(resolved.Streams)}, "")
	}
	return nil
}
