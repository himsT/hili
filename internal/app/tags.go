package app

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxVideoTags     = 10
	maxVideoTagRunes = 24
	maxTagCloud      = 50
)

// normalizeTags trims, lowercases and deduplicates user supplied tags. Tags
// are stored as a text array and compared literally, so keeping one canonical
// form avoids near-duplicate filters. An empty input is a valid empty array.
func normalizeTags(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		tag := strings.TrimSpace(item)
		tag = strings.TrimPrefix(tag, "#")
		tag = strings.ToLower(tag)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > maxVideoTagRunes {
			return nil, Invalid("标签需为 1 到 24 个字符")
		}
		for _, r := range tag {
			if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				return nil, Invalid("标签不能包含空白或控制字符")
			}
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
		if len(out) > maxVideoTags {
			return nil, Invalid("最多添加 10 个标签")
		}
	}
	return out, nil
}

// NormalizeTagFilter validates a single tag query value for the feed. It
// returns false when the value cannot be a stored tag instead of silently
// ignoring it, so malformed filters do not look like empty result sets.
func NormalizeTagFilter(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	tags, err := normalizeTags([]string{raw})
	if err != nil || len(tags) != 1 {
		return "", false
	}
	return tags[0], true
}

type TagCount struct {
	Tag   string `json:"tag"`
	Count int64  `json:"count"`
}

// PopularTags returns the most used public tags. It is used by the home page
// filter chips and needs no account context.
func (a *App) PopularTags(ctx context.Context, limit int) ([]TagCount, error) {
	if limit < 1 || limit > maxTagCloud {
		limit = 20
	}
	rows, err := a.q(ctx).Query(ctx,
		`SELECT tag, count(*)::bigint
		 FROM videos v, unnest(v.tags) AS tag
		 WHERE v.deleted_at IS NULL AND v.visibility = 'public'
		   AND v.content_type IN ('video', 'text', 'image_text')
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		 GROUP BY tag
		 ORDER BY count DESC, tag ASC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TagCount, 0, limit)
	for rows.Next() {
		var item TagCount
		if err := rows.Scan(&item.Tag, &item.Count); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
