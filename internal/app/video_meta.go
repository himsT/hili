package app

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"hili/internal/source"
)

// VideoDraft is the editable metadata of a source video together with the
// source snapshot values used when an optional field is cleared.
type VideoDraft struct {
	ID                int64    `json:"id"`
	Title             string   `json:"title"`
	CoverURL          string   `json:"cover_url"`
	Description       string   `json:"description"`
	AuthorName        string   `json:"author_name"`
	Tags              []string `json:"tags"`
	SourcePlatform    string   `json:"source_platform"`
	SourceTitle       string   `json:"source_title"`
	SourceCoverURL    string   `json:"source_cover_url"`
	SourceDescription string   `json:"source_description"`
	SourceAuthorName  string   `json:"source_author_name"`
}

type VideoMetaInput struct {
	Title       string
	CoverURL    string
	Description string
	AuthorName  string
	Tags        []string
}

func (a *App) VideoDraft(ctx context.Context, uid, id int64) (*VideoDraft, error) {
	q := a.q(ctx)
	var draft VideoDraft
	err := q.QueryRow(ctx,
		`SELECT id, title, coalesce(cover_url, ''), coalesce(description, ''),
		        coalesce(author_name, ''), coalesce(tags, '{}'), coalesce(source_platform, ''),
		        coalesce(source_title, ''), coalesce(source_cover_url, ''),
		        coalesce(source_description, ''), coalesce(source_author_name, '')
		 FROM videos
		 WHERE id = $1 AND uploader_uid = $2 AND content_type = 'video' AND deleted_at IS NULL`, id, uid).
		Scan(&draft.ID, &draft.Title, &draft.CoverURL, &draft.Description, &draft.AuthorName, &draft.Tags,
			&draft.SourcePlatform, &draft.SourceTitle, &draft.SourceCoverURL,
			&draft.SourceDescription, &draft.SourceAuthorName)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sanitizeDraftURLs(&draft)
	return &draft, nil
}

func sanitizeDraftURLs(draft *VideoDraft) {
	if draft.CoverURL != "" && !validHTTPURL(draft.CoverURL, 2048) {
		draft.CoverURL = ""
	}
	draft.SourceCoverURL = source.SafeExternalURL(draft.SourceCoverURL)
}

// UpdateVideoMeta edits the uploader's override fields for a source video.
// Empty cover/description/author fields fall back to the stored source values,
// matching the publish form's override semantics.
func (a *App) UpdateVideoMeta(ctx context.Context, accountID, uid int64, profileID uuid.UUID,
	id int64, in VideoMetaInput, ip string) (*VideoDraft, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, Invalid("请填写标题")
	}
	if utf8.RuneCountInString(title) > maxVideoTitle {
		return nil, Invalid("标题过长")
	}
	cover := strings.TrimSpace(in.CoverURL)
	if cover != "" && !validHTTPURL(cover, 2048) {
		return nil, Invalid("封面需为 http 或 https 链接")
	}
	description := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(description) > maxVideoDescription {
		return nil, Invalid("简介过长")
	}
	author := strings.TrimSpace(in.AuthorName)
	if utf8.RuneCountInString(author) > maxVideoAuthor {
		return nil, Invalid("作者名过长")
	}
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var draft VideoDraft
	var sourceCover, sourceDescription, sourceAuthor *string
	err = tx.QueryRow(ctx,
		`SELECT coalesce(source_platform, ''), coalesce(source_title, ''),
		        source_cover_url, source_description, source_author_name
		 FROM videos
		 WHERE id = $1 AND uploader_uid = $2 AND content_type = 'video' AND deleted_at IS NULL
		 FOR UPDATE`, id, uid).
		Scan(&draft.SourcePlatform, &draft.SourceTitle, &sourceCover, &sourceDescription, &sourceAuthor)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	draft.ID = id
	draft.Title = title
	if cover == "" {
		fallback := strings.TrimSpace(deref(sourceCover))
		if fallback != "" && validHTTPURL(fallback, 2048) {
			cover = fallback
		}
	}
	draft.CoverURL = cover
	if description == "" {
		description = strings.TrimSpace(deref(sourceDescription))
	}
	draft.Description = description
	if author == "" {
		author = strings.TrimSpace(deref(sourceAuthor))
	}
	draft.AuthorName = author
	draft.Tags = tags

	if _, err := tx.Exec(ctx,
		`UPDATE videos
		 SET title = $1, cover_url = $2, description = $3, author_name = $4, tags = $5, updated_at = now()
		 WHERE id = $6`,
		draft.Title, nullable(draft.CoverURL), nullable(draft.Description), nullable(draft.AuthorName), draft.Tags, id); err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "video.update", "video", id,
		map[string]any{"fields": "title,cover_url,description,author_name,tags"}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	draft.SourceCoverURL = deref(sourceCover)
	draft.SourceDescription = deref(sourceDescription)
	draft.SourceAuthorName = deref(sourceAuthor)
	sanitizeDraftURLs(&draft)
	return &draft, nil
}
