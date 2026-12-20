package app

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"hili/internal/markdown"

	"github.com/google/uuid"
)

// PostInput is an original submission that does not come from a source link.
// Texts and image posts keep their body as Markdown and are rendered when the
// detail page is read.
type PostInput struct {
	ContentType string
	Title       string
	BodyMD      string
	CoverURL    string
	Description string
	Tags        []string
	PublishAt   *time.Time
}

const (
	maxPostTitle = 120
	maxPostBody  = 100 * 1024
)

// PublishPost stores a text or image_text submission. Unlike video publishing
// there is nothing to resolve, so validation and the insert happen in one
// scoped transaction together with the audit row.
func (a *App) PublishPost(ctx context.Context, accountID, uid int64, profileID uuid.UUID,
	in PostInput, ip string) (*Video, error) {
	normalized, err := normalizePostInput(in.ContentType, in)
	if err != nil {
		return nil, err
	}
	contentType, title, body := normalized.ContentType, normalized.Title, normalized.BodyMD
	cover, description := normalized.CoverURL, normalized.Description
	tags := normalized.Tags

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var username string
	if err := tx.QueryRow(ctx, `SELECT username FROM accounts WHERE id = $1`, accountID).Scan(&username); err != nil {
		return nil, err
	}

	var video Video
	err = tx.QueryRow(ctx,
		`INSERT INTO videos (
		    uploader_uid, content_type, title, cover_url, description, author_name, tags, body_md, publish_at
		 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 RETURNING id, created_at`,
		uid, contentType, title, nullable(cover), nullable(description), username, tags, body, in.PublishAt).
		Scan(&video.ID, &video.CreatedAt)
	if err != nil {
		return nil, err
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "post.publish", "video", video.ID,
		map[string]any{"content_type": contentType, "bytes": len(body)}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	video.UploaderUID = uid
	video.ContentType = contentType
	video.Title = title
	video.CoverURL = nullable(cover)
	video.Description = nullable(description)
	video.AuthorName = &username
	video.Tags = tags
	video.PublishAt = in.PublishAt
	return &video, nil
}

// PostPreview is the sanitized HTML rendered for the Markdown editor preview.
type PostPreview struct {
	HTML       string `json:"html"`
	ImageCount int    `json:"image_count"`
}

// PreviewPostMarkdown renders a draft through the same sanitizer used when a
// post is saved, so the editor preview cannot show markup that publishing would
// strip. Nothing is persisted.
func PreviewPostMarkdown(bodyMD string) (*PostPreview, error) {
	if len(bodyMD) > maxPostBody {
		return nil, Invalid("正文不能超过 100KB")
	}
	html := markdown.Render(bodyMD)
	return &PostPreview{HTML: html, ImageCount: markdown.CountImages(html)}, nil
}

// normalizePostInput trims and validates the user supplied fields. It is
// shared by publishing and editing so both paths enforce the same limits.
func normalizePostInput(contentType string, in PostInput) (PostInput, error) {
	contentType = strings.TrimSpace(contentType)
	if contentType != "text" && contentType != "image_text" {
		return in, Invalid("内容类型只能是文字或图文")
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return in, Invalid("请填写标题")
	}
	if utf8.RuneCountInString(title) > maxPostTitle {
		return in, Invalid("标题过长")
	}

	body := strings.TrimSpace(in.BodyMD)
	if body == "" {
		return in, Invalid("正文不能为空")
	}
	if len(body) > maxPostBody {
		return in, Invalid("正文不能超过 100KB")
	}

	cover := strings.TrimSpace(in.CoverURL)
	if cover != "" && !validHTTPURL(cover, 2048) {
		return in, Invalid("封面需为 http 或 https 链接")
	}
	if contentType == "image_text" && cover == "" {
		return in, Invalid("图文稿需要设置封面")
	}

	description := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(description) > 300 {
		return in, Invalid("简介过长")
	}

	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return in, err
	}

	return PostInput{
		ContentType: contentType,
		Title:       title,
		BodyMD:      body,
		CoverURL:    cover,
		Description: description,
		Tags:        tags,
		PublishAt:   in.PublishAt,
	}, nil
}

// PostDraft is the editable view of an original post. It is only returned to
// the uploader and includes the Markdown source.
type PostDraft struct {
	ID          int64      `json:"id"`
	ContentType string     `json:"content_type"`
	Title       string     `json:"title"`
	BodyMD      string     `json:"body_md"`
	CoverURL    string     `json:"cover_url"`
	Description string     `json:"description"`
	Tags        []string   `json:"tags"`
	PublishAt   *time.Time `json:"publish_at"`
}

func (a *App) PostDraft(ctx context.Context, uid, id int64) (*PostDraft, error) {
	var draft PostDraft
	var body, cover, desc *string
	err := a.q(ctx).QueryRow(ctx,
		`SELECT id, content_type, title, body_md, cover_url, description, coalesce(tags, '{}'), publish_at
		 FROM videos
		 WHERE id = $1 AND uploader_uid = $2 AND deleted_at IS NULL
		   AND content_type IN ('text','image_text')`, id, uid).
		Scan(&draft.ID, &draft.ContentType, &draft.Title, &body, &cover, &desc, &draft.Tags, &draft.PublishAt)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if body != nil {
		draft.BodyMD = *body
	}
	if cover != nil {
		draft.CoverURL = *cover
	}
	if desc != nil {
		draft.Description = *desc
	}
	return &draft, nil
}

// UpdatePost edits an existing text or image post. Source videos are not
// editable here because their title and cover come from the source platform.
func (a *App) UpdatePost(ctx context.Context, accountID, uid int64, profileID uuid.UUID,
	id int64, in PostInput, ip string) (*Video, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var contentType string
	var createdAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT content_type, created_at FROM videos
		 WHERE id = $1 AND uploader_uid = $2 AND deleted_at IS NULL`, id, uid).
		Scan(&contentType, &createdAt)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if contentType != "text" && contentType != "image_text" {
		return nil, Invalid("只有文字稿可以编辑")
	}

	normalized, err := normalizePostInput(contentType, in)
	if err != nil {
		return nil, err
	}

	tag, err := tx.Exec(ctx,
		`UPDATE videos
		 SET title = $1, cover_url = $2, description = $3, body_md = $4,
		     tags = $5, publish_at = $6, updated_at = now()
		 WHERE id = $7`,
		normalized.Title, nullable(normalized.CoverURL), nullable(normalized.Description),
		normalized.BodyMD, normalized.Tags, normalized.PublishAt, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "post.update", "video", id,
		map[string]any{"content_type": contentType, "bytes": len(normalized.BodyMD)}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &Video{
		ID:          id,
		UploaderUID: uid,
		ContentType: contentType,
		Title:       normalized.Title,
		CoverURL:    nullable(normalized.CoverURL),
		Description: nullable(normalized.Description),
		Tags:        normalized.Tags,
		PublishAt:   normalized.PublishAt,
		CreatedAt:   createdAt,
	}, nil
}
