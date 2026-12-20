package app

import (
	"context"

	"hili/internal/source"
)

type PageMeta struct {
	Title       string
	Description string
	Image       string
}

func (a *App) VideoMeta(ctx context.Context, id int64) (*PageMeta, error) {
	var title string
	var desc, cover, author *string
	err := a.DB.App.QueryRow(ctx,
		`SELECT title, description, cover_url, author_name FROM videos
		 WHERE id = $1 AND deleted_at IS NULL AND visibility = 'public'
		   AND (publish_at IS NULL OR publish_at <= now())`, id).
		Scan(&title, &desc, &cover, &author)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	meta := &PageMeta{Title: title}
	if desc != nil {
		meta.Description = *desc
	}
	if cover != nil {
		meta.Image = source.SafeExternalURL(*cover)
	}
	if meta.Description == "" && author != nil {
		meta.Description = *author
	}
	return meta, nil
}

func (a *App) SpaceMeta(ctx context.Context, uid int64) (*PageMeta, error) {
	var username string
	var bio, avatar *string
	err := a.DB.App.QueryRow(ctx,
		`SELECT username, bio, avatar_url FROM accounts
		 WHERE uid = $1 AND disabled_at IS NULL`, uid).Scan(&username, &bio, &avatar)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	meta := &PageMeta{Title: username + " 的空间"}
	if bio != nil {
		meta.Description = *bio
	}
	if avatar != nil {
		meta.Image = source.SafeExternalURL(*avatar)
	}
	return meta, nil
}
