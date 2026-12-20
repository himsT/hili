package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"hili/internal/source"
)

type AlternateSource struct {
	ID         int64           `json:"id"`
	Platform   string          `json:"platform"`
	VideoID    string          `json:"video_id"`
	SourceURL  string          `json:"source_url"`
	SourceData json.RawMessage `json:"-"`
}

// AddAlternateSource resolves another link for an existing video and merges its
// streams with a platform prefix so quality labels stay unique.
func (a *App) AddAlternateSource(ctx context.Context, accountID, uid int64, profileID uuid.UUID,
	videoID int64, rawURL, ip string) (*AlternateSource, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, Invalid("请填写源链接")
	}
	if a.Source == nil {
		return nil, Invalid("源解析服务未配置")
	}
	if err := a.requireParsing(ctx); err != nil {
		return nil, err
	}
	// Check ownership before spending an external parse on the URL. The scoped
	// transaction below re-checks under lock before writing.
	var preOwner int64
	var preType string
	if err := a.queryRow(ctx,
		`SELECT uploader_uid, content_type FROM videos WHERE id = $1 AND deleted_at IS NULL`,
		videoID).Scan(&preOwner, &preType); err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if preOwner != uid || preType != "video" {
		return nil, ErrNotFound
	}
	resolved, err := a.Source.Resolve(ctx, rawURL)
	if err != nil {
		return nil, Invalid("无法解析这条源链接")
	}
	if len(resolved.Streams) == 0 {
		return nil, Invalid("没有找到可播放的视频流")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var ownerUID int64
	var contentType string
	if err := tx.QueryRow(ctx,
		`SELECT uploader_uid, content_type FROM videos
		 WHERE id = $1 AND deleted_at IS NULL`, videoID).Scan(&ownerUID, &contentType); err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if ownerUID != uid || contentType != "video" {
		return nil, ErrNotFound
	}
	data, err := json.Marshal(resolved)
	if err != nil {
		return nil, err
	}
	var out AlternateSource
	var dataOut []byte
	err = tx.QueryRow(ctx,
		`INSERT INTO video_sources (video_id, source_platform, source_video_id, source_url, source_data)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, source_platform, source_video_id, source_url, source_data`,
		videoID, resolved.Platform, resolved.VideoID, resolved.SourceURL, string(data)).
		Scan(&out.ID, &out.Platform, &out.VideoID, &out.SourceURL, &dataOut)
	if err != nil {
		var pgErr *pgconn.PgError
		if isUniqueViolation(err, &pgErr) {
			return nil, Invalid("这个源已经添加过了")
		}
		return nil, err
	}
	out.SourceData = dataOut
	for _, stream := range resolved.Streams {
		headers, err := json.Marshal(nonNilHeaders(stream.Headers))
		if err != nil {
			return nil, err
		}
		audioHeaders, err := json.Marshal(nonNilHeaders(stream.AudioHeaders))
		if err != nil {
			return nil, err
		}
		var audioURL *string
		if stream.AudioURL != "" {
			audioURL = &stream.AudioURL
		}
		mode := stream.Mode
		if mode != "dash" && mode != "direct" && mode != "hls" {
			mode = "direct"
		}
		label := fmt.Sprintf("%s-%s", resolved.Platform, stream.Quality)
		if _, err := tx.Exec(ctx,
			`INSERT INTO video_streams (
			    video_id, quality_label, manifest_mode, stream_url, headers,
			    audio_url, audio_headers, height, width, bandwidth,
			    video_codec, audio_codec, mime_type,
			    init_range, index_range, audio_init_range, audio_index_range, last_refreshed
			 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now())
			 ON CONFLICT (video_id, quality_label) DO UPDATE SET
			    manifest_mode = EXCLUDED.manifest_mode, stream_url = EXCLUDED.stream_url,
			    headers = EXCLUDED.headers, audio_url = EXCLUDED.audio_url,
			    audio_headers = EXCLUDED.audio_headers, height = EXCLUDED.height,
			    width = EXCLUDED.width, bandwidth = EXCLUDED.bandwidth,
			    video_codec = EXCLUDED.video_codec, audio_codec = EXCLUDED.audio_codec,
			    mime_type = EXCLUDED.mime_type, init_range = EXCLUDED.init_range,
			    index_range = EXCLUDED.index_range, audio_init_range = EXCLUDED.audio_init_range,
			    audio_index_range = EXCLUDED.audio_index_range, is_available = true,
			    last_refreshed = now()`,
			videoID, label, mode, stream.URL, string(headers), audioURL, string(audioHeaders),
			nullInt(stream.Height), nullInt(stream.Width), nullInt64(stream.Bandwidth),
			nullable(stream.VideoCodec), nullable(stream.AudioCodec), nullable(stream.MimeType),
			nullable(stream.InitRange), nullable(stream.IndexRange),
			nullable(stream.AudioInitRange), nullable(stream.AudioIndexRange)); err != nil {
			return nil, err
		}
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "video.source_add", "video", videoID,
		map[string]any{"platform": resolved.Platform}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &out, nil
}

func isUniqueViolation(err error, target **pgconn.PgError) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	if target != nil {
		*target = pgErr
	}
	return true
}

func (a *App) ListAlternateSources(ctx context.Context, videoID int64) ([]AlternateSource, error) {
	rows, err := a.DB.App.Query(ctx,
		`SELECT id, source_platform, source_video_id, source_url, source_data
		 FROM video_sources WHERE video_id = $1 ORDER BY created_at ASC, id ASC`, videoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AlternateSource, 0, 4)
	for rows.Next() {
		var item AlternateSource
		if err := rows.Scan(&item.ID, &item.Platform, &item.VideoID, &item.SourceURL, &item.SourceData); err != nil {
			return nil, err
		}
		item.SourceURL = source.SafeExternalURL(item.SourceURL)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) DeleteAlternateSource(ctx context.Context, accountID, uid int64, profileID uuid.UUID,
	videoID, sourceID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var ownerUID int64
	if err := tx.QueryRow(ctx,
		`SELECT uploader_uid FROM videos WHERE id = $1 AND deleted_at IS NULL`, videoID).Scan(&ownerUID); err != nil {
		if isNoRows(err) {
			return ErrNotFound
		}
		return err
	}
	if ownerUID != uid {
		return ErrNotFound
	}
	var platform string
	err = tx.QueryRow(ctx,
		`DELETE FROM video_sources WHERE id = $1 AND video_id = $2
		 RETURNING source_platform`, sourceID, videoID).Scan(&platform)
	if isNoRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if platform != "" {
		if _, err := tx.Exec(ctx,
			`DELETE FROM video_streams WHERE video_id = $1 AND quality_label LIKE $2 ESCAPE '\'`,
			videoID, escapeLike(platform)+"-%"); err != nil {
			return err
		}
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "video.source_remove", "video", videoID,
		map[string]any{"platform": platform}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
