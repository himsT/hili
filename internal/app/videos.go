package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"hili/internal/markdown"
	"hili/internal/media"
	"hili/internal/source"
)

var ErrAlreadyPublished = errors.New("video already published")

type AlreadyPublishedError struct {
	VideoID int64
}

func (e *AlreadyPublishedError) Error() string { return "video already published" }

type PublishVideoInput struct {
	URL         string
	Title       *string
	CoverURL    *string
	Description *string
	AuthorName  *string
	Tags        []string
	PublishAt   *time.Time
}

type Video struct {
	ID              int64      `json:"id"`
	UploaderUID     int64      `json:"uploader_uid"`
	ContentType     string     `json:"content_type"`
	Title           string     `json:"title"`
	CoverURL        *string    `json:"cover_url"`
	Description     *string    `json:"description"`
	AuthorName      *string    `json:"author_name"`
	Tags            []string   `json:"tags"`
	SourcePlatform  *string    `json:"source_platform"`
	SourceVideoID   *string    `json:"source_video_id"`
	SourceURL       *string    `json:"source_url"`
	SourceTitle     *string    `json:"source_title"`
	SourceCoverURL  *string    `json:"source_cover_url"`
	SourceAuthor    *string    `json:"source_author_name"`
	SourceDesc      *string    `json:"source_description"`
	DurationSeconds float64    `json:"duration_seconds"`
	PublishAt       *time.Time `json:"publish_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type LocalStats struct {
	Likes     int64 `json:"likes"`
	Comments  int64 `json:"comments"`
	Favorites int64 `json:"favorites"`
	Coins     int64 `json:"coins"`
	Shares    int64 `json:"shares"`
	Views     int64 `json:"views"`
}

type SourceInfo struct {
	Stats        json.RawMessage `json:"stats"`
	FetchedAt    time.Time       `json:"fetched_at"`
	Status       string          `json:"status"`
	AuthorAvatar string          `json:"author_avatar,omitempty"`
	AuthorBio    string          `json:"author_bio,omitempty"`
	MusicURL     string          `json:"music_url,omitempty"`
}

type StreamInfo struct {
	Quality   string `json:"quality"`
	Mode      string `json:"mode"`
	Available bool   `json:"available"`
	HasAudio  bool   `json:"has_audio"`
	Height    int    `json:"height,omitempty"`
	Width     int    `json:"width,omitempty"`
	Bandwidth int64  `json:"bandwidth,omitempty"`
}

type VideoDetail struct {
	Video      Video             `json:"video"`
	Source     SourceInfo        `json:"source"`
	Local      LocalStats        `json:"local"`
	Combined   LocalStats        `json:"combined"`
	Streams    []StreamInfo      `json:"streams"`
	BodyHTML   string            `json:"body_html,omitempty"`
	ImageCount int               `json:"image_count,omitempty"`
	Alternates []AlternateSource `json:"alternate_sources,omitempty"`
}

type StreamSource struct {
	RowID    int64
	ManiMode string
	URL      string
	Headers  map[string]string
}

// PublishVideo resolves the link before opening a database transaction, so a
// slow source never holds a pooled connection. The insert and the audit row
// share one transaction.
const (
	maxVideoTitle       = 200
	maxVideoDescription = 5000
	maxVideoAuthor      = 100
)

// normalizePublishOverrides trims and validates the fields the uploader can
// override on top of the resolved source. Empty overrides fall back to the
// source value, matching the two-step publish form.
func normalizePublishOverrides(in PublishVideoInput) (PublishVideoInput, error) {
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if utf8.RuneCountInString(title) > maxVideoTitle {
			return in, Invalid("标题过长")
		}
		if title == "" {
			in.Title = nil
		} else {
			in.Title = &title
		}
	}
	if in.CoverURL != nil {
		cover := strings.TrimSpace(*in.CoverURL)
		if cover != "" && !validHTTPURL(cover, 2048) {
			return in, Invalid("封面需为 http 或 https 链接")
		}
		if cover == "" {
			in.CoverURL = nil
		} else {
			in.CoverURL = &cover
		}
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > maxVideoDescription {
			return in, Invalid("简介过长")
		}
		if desc == "" {
			in.Description = nil
		} else {
			in.Description = &desc
		}
	}
	if in.AuthorName != nil {
		author := strings.TrimSpace(*in.AuthorName)
		if utf8.RuneCountInString(author) > maxVideoAuthor {
			return in, Invalid("作者名过长")
		}
		if author == "" {
			in.AuthorName = nil
		} else {
			in.AuthorName = &author
		}
	}
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return in, err
	}
	in.Tags = tags
	return in, nil
}

func (a *App) PublishVideo(ctx context.Context, accountID, uid int64, profileID uuid.UUID, in PublishVideoInput, ip string) (*Video, error) {
	in.URL = strings.TrimSpace(in.URL)
	if in.URL == "" {
		return nil, Invalid("请填写源链接")
	}
	var err error
	if in, err = normalizePublishOverrides(in); err != nil {
		return nil, err
	}
	if a.Source == nil {
		return nil, errors.New("源解析服务未配置")
	}
	if err := a.requireParsing(ctx); err != nil {
		return nil, err
	}

	resolved, err := a.Source.Resolve(ctx, in.URL)
	if err != nil {
		switch {
		case errors.Is(err, source.ErrUnsafeURL):
			return nil, Invalid("这个链接不允许解析")
		case errors.Is(err, source.ErrPlaylist):
			return nil, Invalid("暂不支持播放列表链接")
		case errors.Is(err, source.ErrNoFormats):
			return nil, Invalid("没有找到可播放的视频流")
		case errors.Is(err, source.ErrTimeout):
			return nil, Invalid("源站响应超时")
		default:
			return nil, err
		}
	}

	return a.PublishParsed(ctx, accountID, uid, profileID, resolved, in, ip)
}

// PublishParsed stores an already resolved source. The parse preview endpoint
// hands its one-time token here so editing fields does not fetch the source a
// second time.
func (a *App) PublishParsed(ctx context.Context, accountID, uid int64, profileID uuid.UUID, resolved *source.Result, in PublishVideoInput, ip string) (*Video, error) {
	if err := a.requireParsing(ctx); err != nil {
		return nil, err
	}
	if in.URL == "" {
		in.URL = resolved.SourceURL
	}
	var err error
	if in, err = normalizePublishOverrides(in); err != nil {
		return nil, err
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var existing int64
	err = tx.QueryRow(ctx,
		`SELECT id FROM videos
		 WHERE source_platform = $1 AND source_video_id = $2 AND deleted_at IS NULL`,
		resolved.Platform, resolved.VideoID).Scan(&existing)
	if err == nil {
		return nil, &AlreadyPublishedError{VideoID: existing}
	}
	if !isNoRows(err) {
		return nil, err
	}

	title := pick(in.Title, resolved.Title)
	cover := pick(in.CoverURL, resolved.CoverURL)
	description := pick(in.Description, resolved.Description)
	author := pick(in.AuthorName, resolved.AuthorName)

	var video Video
	err = tx.QueryRow(ctx,
		`INSERT INTO videos (
		    uploader_uid, content_type, title, cover_url, description, author_name, tags,
		    source_platform, source_video_id, source_url,
		    source_title, source_cover_url, source_description, source_author_name,
		    duration_seconds, publish_at
		 ) VALUES ($1,'video',$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		 RETURNING id, created_at`,
		uid, title, nullable(cover), nullable(description), nullable(author), in.Tags,
		resolved.Platform, resolved.VideoID, resolved.SourceURL,
		resolved.Title, resolved.CoverURL, resolved.Description, resolved.AuthorName,
		resolved.DurationSeconds, in.PublishAt,
	).Scan(&video.ID, &video.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			var existing int64
			if qerr := tx.QueryRow(ctx,
				`SELECT id FROM videos WHERE source_platform = $1 AND source_video_id = $2 AND deleted_at IS NULL`,
				resolved.Platform, resolved.VideoID).Scan(&existing); qerr == nil {
				return nil, &AlreadyPublishedError{VideoID: existing}
			}
		}
		return nil, err
	}

	data, err := json.Marshal(resolved)
	if err != nil {
		return nil, err
	}
	stats, err := json.Marshal(resolved.Stats)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO source_snapshots (video_id, source_platform, source_data, source_stats, fetched_at, fetch_status)
		 VALUES ($1, $2, $3, $4, now(), 'ok')`,
		video.ID, resolved.Platform, string(data), string(stats)); err != nil {
		return nil, err
	}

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
		if _, err := tx.Exec(ctx,
			`INSERT INTO video_streams (
			    video_id, quality_label, manifest_mode, stream_url, headers,
			    audio_url, audio_headers, height, width, bandwidth,
			    video_codec, audio_codec, mime_type,
			    init_range, index_range, audio_init_range, audio_index_range, last_refreshed
			 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now())`,
			video.ID, stream.Quality, mode, stream.URL, string(headers),
			audioURL, string(audioHeaders), nullInt(stream.Height), nullInt(stream.Width), nullInt64(stream.Bandwidth),
			nullable(stream.VideoCodec), nullable(stream.AudioCodec), nullable(stream.MimeType),
			nullable(stream.InitRange), nullable(stream.IndexRange),
			nullable(stream.AudioInitRange), nullable(stream.AudioIndexRange),
		); err != nil {
			return nil, err
		}
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "video.publish", "video", video.ID,
		map[string]any{"platform": resolved.Platform, "source_id": resolved.VideoID}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	video.UploaderUID = uid
	video.ContentType = "video"
	video.Title = title
	video.CoverURL = nullable(cover)
	video.Description = nullable(description)
	video.AuthorName = nullable(author)
	video.Tags = in.Tags
	video.SourcePlatform = &resolved.Platform
	video.SourceVideoID = &resolved.VideoID
	video.SourceURL = &resolved.SourceURL
	video.SourceTitle = &resolved.Title
	video.SourceCoverURL = &resolved.CoverURL
	video.SourceAuthor = &resolved.AuthorName
	video.SourceDesc = &resolved.Description
	video.DurationSeconds = resolved.DurationSeconds
	video.PublishAt = in.PublishAt
	return &video, nil
}

func (a *App) PublicVideo(ctx context.Context, id int64) (*VideoDetail, error) {
	var detail VideoDetail
	// Keep the JSON shape stable: text posts have no streams but clients still
	// expect an array, not null.
	detail.Streams = []StreamInfo{}
	var cover, desc, author, platform, sourceID, sourceURL, sourceTitle, sourceCover, sourceAuthor, sourceDesc, bodyMD *string
	var duration *float64
	err := a.DB.App.QueryRow(ctx,
		`SELECT id, uploader_uid, content_type, title, cover_url, description, author_name, tags,
		        source_platform, source_video_id, source_url, source_title, source_cover_url,
		        source_description, source_author_name, duration_seconds, publish_at, created_at, body_md
		 FROM videos
		 WHERE id = $1 AND deleted_at IS NULL AND visibility = 'public'
		   AND (publish_at IS NULL OR publish_at <= now())`, id).
		Scan(&detail.Video.ID, &detail.Video.UploaderUID, &detail.Video.ContentType,
			&detail.Video.Title, &cover, &desc, &author, &detail.Video.Tags, &platform, &sourceID, &sourceURL,
			&sourceTitle, &sourceCover, &sourceDesc, &sourceAuthor, &duration,
			&detail.Video.PublishAt, &detail.Video.CreatedAt, &bodyMD)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if cover != nil {
		if clean := source.SafeExternalURL(*cover); clean != "" {
			detail.Video.CoverURL = &clean
		}
	}
	detail.Video.Description = desc
	detail.Video.AuthorName = author
	detail.Video.SourcePlatform = platform
	detail.Video.SourceVideoID = sourceID
	if sourceURL != nil {
		if clean := source.SafeExternalURL(*sourceURL); clean != "" {
			detail.Video.SourceURL = &clean
		}
	}
	detail.Video.SourceTitle = sourceTitle
	if sourceCover != nil {
		if clean := source.SafeExternalURL(*sourceCover); clean != "" {
			detail.Video.SourceCoverURL = &clean
		}
	}
	detail.Video.SourceDesc = sourceDesc
	detail.Video.SourceAuthor = sourceAuthor
	if duration != nil {
		detail.Video.DurationSeconds = *duration
	}
	if bodyMD != nil {
		detail.BodyHTML = markdown.Render(*bodyMD)
		detail.ImageCount = markdown.CountImages(detail.BodyHTML)
	}
	if alternates, err := a.ListAlternateSources(ctx, id); err == nil {
		detail.Alternates = alternates
	}

	var sourceStats, sourceData []byte
	_ = a.DB.App.QueryRow(ctx,
		`SELECT source_data, source_stats, fetched_at, fetch_status FROM source_snapshots WHERE video_id = $1`, id).
		Scan(&sourceData, &sourceStats, &detail.Source.FetchedAt, &detail.Source.Status)
	detail.Source.Stats = sourceStats
	if len(sourceData) > 0 {
		var meta source.Result
		if json.Unmarshal(sourceData, &meta) == nil {
			detail.Source.AuthorAvatar = source.SafeExternalURL(meta.AuthorAvatar)
			detail.Source.AuthorBio = meta.AuthorBio
			detail.Source.MusicURL = source.SafeExternalURL(meta.MusicURL)
		}
	}

	if err := a.DB.App.QueryRow(ctx,
		`SELECT likes, comments, favorites, coins, shares, views FROM video_local_stats($1)`, id).
		Scan(&detail.Local.Likes, &detail.Local.Comments, &detail.Local.Favorites,
			&detail.Local.Coins, &detail.Local.Shares, &detail.Local.Views); err != nil {
		return nil, err
	}
	detail.Combined = combineStats(detail.Local, detail.Source.Stats)

	rows, err := a.DB.App.Query(ctx,
		`SELECT quality_label, manifest_mode, is_available, audio_url IS NOT NULL,
		        coalesce(height,0), coalesce(width,0), coalesce(bandwidth,0)
		 FROM video_streams WHERE video_id = $1
		 ORDER BY height DESC NULLS LAST, bandwidth DESC NULLS LAST`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s StreamInfo
		if err := rows.Scan(&s.Quality, &s.Mode, &s.Available, &s.HasAudio, &s.Height, &s.Width, &s.Bandwidth); err != nil {
			return nil, err
		}
		detail.Streams = append(detail.Streams, s)
	}
	return &detail, rows.Err()
}

// ManifestParts builds the MPD inputs. Only public, released videos are
// visible; the paths point at the proxy, never at the source.
func (a *App) ManifestParts(ctx context.Context, id int64) (float64, []source.MPDPart, error) {
	var duration *float64
	err := a.DB.App.QueryRow(ctx,
		`SELECT duration_seconds FROM videos
		 WHERE id = $1 AND deleted_at IS NULL AND visibility = 'public'
		   AND content_type = 'video'
		   AND (publish_at IS NULL OR publish_at <= now())`, id).Scan(&duration)
	if isNoRows(err) {
		return 0, nil, ErrNotFound
	}
	if err != nil {
		return 0, nil, err
	}

	rows, err := a.DB.App.Query(ctx,
		`SELECT quality_label, audio_url IS NOT NULL, coalesce(height,0), coalesce(width,0), coalesce(bandwidth,0),
		        coalesce(video_codec,''), coalesce(audio_codec,''), coalesce(mime_type,''),
		        coalesce(init_range,''), coalesce(index_range,''),
		        coalesce(audio_init_range,''), coalesce(audio_index_range,'')
		 FROM video_streams WHERE video_id = $1 AND is_available
		 ORDER BY height DESC NULLS LAST, bandwidth DESC NULLS LAST`, id)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()

	parts := make([]source.MPDPart, 0, 8)
	for rows.Next() {
		var quality string
		var hasAudio bool
		var height, width int
		var bandwidth int64
		var videoCodec, audioCodec, mimeType string
		var initRange, indexRange, audioInitRange, audioIndexRange string
		if err := rows.Scan(&quality, &hasAudio, &height, &width, &bandwidth,
			&videoCodec, &audioCodec, &mimeType,
			&initRange, &indexRange, &audioInitRange, &audioIndexRange); err != nil {
			return 0, nil, err
		}
		part := source.MPDPart{
			Quality:         quality,
			VideoPath:       media.StreamPath(id, quality, "video"),
			Width:           width,
			Height:          height,
			Bandwidth:       bandwidth,
			VideoCodec:      videoCodec,
			AudioCodec:      audioCodec,
			MimeType:        mimeType,
			InitRange:       initRange,
			IndexRange:      indexRange,
			AudioInitRange:  audioInitRange,
			AudioIndexRange: audioIndexRange,
		}
		if hasAudio {
			part.AudioPath = media.StreamPath(id, quality, "audio")
		}
		parts = append(parts, part)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	if len(parts) == 0 {
		return 0, nil, ErrNotFound
	}
	d := 0.0
	if duration != nil {
		d = *duration
	}
	return d, parts, nil
}

func (a *App) StreamSource(ctx context.Context, id int64, quality, kind string) (*StreamSource, error) {
	if kind != "video" && kind != "audio" {
		return nil, ErrNotFound
	}
	var rowID int64
	var maniMode string
	var videoURL string
	var videoHeaders, audioHeaders []byte
	var audioURL *string
	err := a.DB.App.QueryRow(ctx,
		`SELECT vs.id, vs.manifest_mode, vs.stream_url, vs.headers, vs.audio_url, vs.audio_headers
		 FROM video_streams vs
		 JOIN videos v ON v.id = vs.video_id
		 WHERE vs.video_id = $1 AND vs.quality_label = $2 AND vs.is_available
		   AND v.visibility = 'public' AND v.deleted_at IS NULL
		   AND (v.publish_at IS NULL OR v.publish_at <= now())`,
		id, quality).Scan(&rowID, &maniMode, &videoURL, &videoHeaders, &audioURL, &audioHeaders)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	out := &StreamSource{RowID: rowID, ManiMode: maniMode, URL: videoURL}
	headers := videoHeaders
	if kind == "audio" {
		if audioURL == nil || *audioURL == "" {
			return nil, ErrNotFound
		}
		out.URL = *audioURL
		headers = audioHeaders
	}
	if len(headers) > 0 {
		_ = json.Unmarshal(headers, &out.Headers)
	}
	return out, nil
}

func (a *App) MarkStreamBlocked(ctx context.Context, streamID int64) {
	videoID, shouldRefresh, err := a.recordStreamBlocked(context.WithoutCancel(ctx), streamID)
	if err != nil || !shouldRefresh || videoID == 0 {
		return
	}
	a.startStreamRefresh(videoID)
}

func combineStats(local LocalStats, sourceStats []byte) LocalStats {
	out := local
	if len(sourceStats) == 0 {
		return out
	}
	var s source.Stats
	if err := json.Unmarshal(sourceStats, &s); err != nil {
		return out
	}
	add := func(v *int64, dst *int64) {
		if v != nil {
			*dst += *v
		}
	}
	add(s.Like, &out.Likes)
	add(s.Comment, &out.Comments)
	add(s.Favorite, &out.Favorites)
	add(s.Coin, &out.Coins)
	add(s.Share, &out.Shares)
	add(s.View, &out.Views)
	return out
}

func pick(override *string, fallback string) string {
	if override != nil && strings.TrimSpace(*override) != "" {
		return strings.TrimSpace(*override)
	}
	return fallback
}

func nullable(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func nonNilHeaders(h map[string]string) map[string]string {
	if h == nil {
		return map[string]string{}
	}
	return h
}

func nullInt(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

func nullInt64(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}
