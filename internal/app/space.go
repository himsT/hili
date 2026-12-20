package app

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type PublicUser struct {
	UID           int64           `json:"uid"`
	Username      string          `json:"username"`
	AvatarURL     *string         `json:"avatar_url"`
	Bio           *string         `json:"bio"`
	SpaceSettings json.RawMessage `json:"space_settings"`
	LocationCity  *string         `json:"location_city"`
	IPLocation    *string         `json:"ip_location"`
	CreatedAt     time.Time       `json:"created_at"`
}

type UserSpace struct {
	User           PublicUser  `json:"user"`
	Videos         []FeedVideo `json:"videos"`
	VideoCount     int         `json:"video_count"`
	Followers      int64       `json:"followers"`
	Following      int64       `json:"following"`
	IsFollowing    bool        `json:"is_following"`
	HasCustomSpace bool        `json:"has_custom_space"`
}

func (a *App) UserSpace(ctx context.Context, uid int64) (*UserSpace, error) {
	var out UserSpace
	var settings []byte
	err := a.queryRow(ctx,
		`SELECT uid, username, avatar_url, bio, space_settings, location_city, ip_location, created_at
		 FROM accounts WHERE uid = $1 AND disabled_at IS NULL`, uid).
		Scan(&out.User.UID, &out.User.Username, &out.User.AvatarURL, &out.User.Bio,
			&settings, &out.User.LocationCity, &out.User.IPLocation, &out.User.CreatedAt)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if len(settings) == 0 {
		settings = []byte("{}")
	}
	out.User.AvatarURL = sanitizeAvatarURL(out.User.AvatarURL)
	clean := sanitizeSpaceSettings(settings)
	out.User.SpaceSettings = clean
	out.HasCustomSpace = hasSpaceCSS(clean)
	if !out.HasCustomSpace {
		var template map[string]any
		if err := a.SiteSetting(ctx, "default_profile_template", &template); err == nil {
			if css, ok := template["custom_css"].(string); ok && strings.TrimSpace(css) != "" {
				out.HasCustomSpace = true
			}
		}
	}

	videos, err := a.publicVideos(ctx, 24, 0, "", "", "", uid, Blacklist{}, nil, false)
	if err != nil {
		return nil, err
	}
	out.Videos = videos

	if err := a.queryRow(ctx,
		`SELECT count(*) FROM videos
		 WHERE uploader_uid = $1 AND deleted_at IS NULL AND visibility = 'public'
		   AND content_type IN ('video', 'text', 'image_text')
		   AND (publish_at IS NULL OR publish_at <= now())`, uid).Scan(&out.VideoCount); err != nil {
		return nil, err
	}
	if err := a.queryRow(ctx,
		`SELECT followers, following FROM user_follow_stats($1)`, uid).
		Scan(&out.Followers, &out.Following); err != nil {
		return nil, err
	}
	_ = a.queryRow(ctx,
		`SELECT EXISTS (
		    SELECT 1 FROM follows
		    WHERE follower_profile_id = app_current_profile() AND target_uid = $1
		 )`, uid).Scan(&out.IsFollowing)
	return &out, nil
}

// UserVideos returns a page of one user's public posts. The space page uses it
// for sorting and loading past the first 24.
func (a *App) UserVideos(ctx context.Context, uid int64, sortBy string, limit, offset int) ([]FeedVideo, error) {
	if sortBy != "views" {
		sortBy = "latest"
	}
	if limit < 1 || limit > 48 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := a.q(ctx).Query(ctx,
		`SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name, v.source_platform,
		        coalesce(v.duration_seconds, 0),
		        coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0) AS views,
		        v.created_at
		 FROM videos v
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		 WHERE v.uploader_uid = $1 AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND v.content_type IN ('video', 'text', 'image_text')
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		 ORDER BY
		   CASE WHEN $2 = 'views' THEN
		     coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0)
		   ELSE 0 END DESC,
		   v.created_at DESC, v.id DESC
		 LIMIT $3 OFFSET $4`, uid, sortBy, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]FeedVideo, 0, limit)
	for rows.Next() {
		var v FeedVideo
		if err := rows.Scan(&v.ID, &v.ContentType, &v.Title, &v.CoverURL, &v.Description, &v.AuthorName,
			&v.SourcePlatform, &v.DurationSeconds, &v.Views, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func hasSpaceCSS(raw []byte) bool {
	var settings map[string]any
	if json.Unmarshal(raw, &settings) != nil {
		return false
	}
	css, ok := settings["custom_css"].(string)
	return ok && strings.TrimSpace(css) != ""
}

type SpaceInput struct {
	AvatarURL     *string
	Bio           *string
	SpaceSettings map[string]any
}

var backgroundPattern = regexp.MustCompile(
	`^(#[0-9a-fA-F]{3,8}|rgba?\([0-9.,% /]+\)|hsla?\([0-9.,% /]+\)|https?://[^\s"'()\\{};]+)$`)

// sanitizeSpaceSettings drops unknown keys and invalid legacy values before
// they reach the public space API, the editor, or the sandbox frame.
func sanitizeSpaceSettings(raw []byte) json.RawMessage {
	clean := map[string]any{}
	var stored map[string]any
	if len(raw) > 0 && json.Unmarshal(raw, &stored) == nil {
		for _, key := range []string{"upper_bg", "lower_bg", "overall_bg"} {
			value, ok := stored[key].(string)
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			if value != "" && len(value) <= 500 && backgroundPattern.MatchString(value) {
				clean[key] = value
			}
		}
		if value, ok := stored["custom_css"].(string); ok {
			if css, err := SanitizeSpaceCSS(value); err == nil && css != "" {
				clean["custom_css"] = css
			}
		}
	}
	encoded, err := json.Marshal(clean)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return encoded
}

// SanitizeSpaceCSS keeps custom space styles inside a style element. The page
// is served with a CSP that forbids scripts, and the iframe is sandboxed, so
// CSS is the only thing a visitor can inject. Reject the few sequences that
// would break out of the style block or pull in another stylesheet.
func SanitizeSpaceCSS(raw string) (string, error) {
	css := strings.TrimSpace(raw)
	if css == "" {
		return "", nil
	}
	if len(css) > 8*1024 {
		return "", Invalid("自定义 CSS 最多 8KB")
	}
	lower := strings.ToLower(css)
	switch {
	case strings.Contains(lower, "</style"):
		return "", Invalid("自定义 CSS 包含不允许的闭合标签")
	case strings.Contains(lower, "@import"):
		return "", Invalid("自定义 CSS 不能引用外部样式表")
	case strings.Contains(lower, "javascript:"):
		return "", Invalid("自定义 CSS 包含不允许的地址")
	}
	return css, nil
}

func (a *App) UpdateSpace(ctx context.Context, accountID int64, profileID uuid.UUID, in SpaceInput, ip string) (*Account, error) {
	if in.Bio != nil {
		bio := strings.TrimSpace(*in.Bio)
		if len([]rune(bio)) > 200 {
			return nil, Invalid("简介最多 200 个字符")
		}
		in.Bio = &bio
	}
	if in.AvatarURL != nil {
		avatar := strings.TrimSpace(*in.AvatarURL)
		if avatar != "" && !validHTTPURL(avatar, 500) {
			return nil, Invalid("头像需为 http 或 https 链接")
		}
		in.AvatarURL = &avatar
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var current []byte
	if err := tx.QueryRow(ctx,
		`SELECT space_settings FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&current); err != nil {
		return nil, err
	}
	merged := map[string]any{}
	if len(current) > 0 {
		_ = json.Unmarshal(sanitizeSpaceSettings(current), &merged)
	}
	if in.SpaceSettings != nil {
		for key, value := range in.SpaceSettings {
			switch key {
			case "upper_bg", "lower_bg", "overall_bg", "custom_css":
			default:
				return nil, Invalid("不支持的空间设置项：" + key)
			}
			text, ok := value.(string)
			if !ok {
				return nil, Invalid("空间设置项必须是字符串")
			}
			if key == "custom_css" {
				css, err := SanitizeSpaceCSS(text)
				if err != nil {
					return nil, err
				}
				if css == "" {
					delete(merged, key)
					continue
				}
				merged[key] = css
				continue
			}
			text = strings.TrimSpace(text)
			if text == "" {
				delete(merged, key)
				continue
			}
			if len(text) > 500 || !backgroundPattern.MatchString(text) {
				return nil, Invalid("背景需为颜色值或 http/https 图片链接")
			}
			merged[key] = text
		}
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	if len(encoded) > 12*1024 {
		return nil, Invalid("空间设置内容过大")
	}

	acc, err := scanAccount(tx.QueryRow(ctx,
		`UPDATE accounts SET
		    avatar_url = CASE WHEN $2::boolean THEN NULLIF($3,'') ELSE avatar_url END,
		    bio = CASE WHEN $4::boolean THEN NULLIF($5,'') ELSE bio END,
		    space_settings = $6, updated_at = now()
		 WHERE id = $1
		 RETURNING `+accountColumns,
		accountID, in.AvatarURL != nil, deref(in.AvatarURL), in.Bio != nil, deref(in.Bio), string(encoded)))
	if err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.space_change", "account", accountID,
		map[string]any{"keys": keysOf(in.SpaceSettings)}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	acc.PasswordHash = ""
	return acc, nil
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func sanitizeAvatarURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" || !validHTTPURL(trimmed, 500) {
		return nil
	}
	return &trimmed
}

func validHTTPURL(raw string, max int) bool {
	if len(raw) > max {
		return false
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && u.User == nil
}
