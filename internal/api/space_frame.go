package api

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

// The frame is a separate document so the visitor's custom CSS cannot reach
// the main page. It runs without allow-same-origin and the response CSP has no
// script source, so the document is markup, styles and images only.
const spaceFrameHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light">
<title>{{.User.Username}}</title>
<style>
  :root { color-scheme: light; }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    background: #fff;
    color: #0f0f10;
    font-family: "Noto Sans SC", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif;
  }
  a { color: inherit; }
  .space { max-width: 1080px; margin: 0 auto; padding: 32px 20px 64px; }
  .header { display: flex; align-items: center; gap: 18px; padding-bottom: 18px; border-bottom: 1px solid #e8e8ec; }
  .avatar { width: 72px; height: 72px; flex: none; border-radius: 50%; object-fit: cover; background: #f0f0f2; }
  .avatar-fallback { display: grid; place-items: center; color: #5f5f68; font-size: 26px; font-weight: 600; }
  .name { margin: 0; font-size: 22px; font-weight: 700; letter-spacing: -0.02em; }
  .bio { margin: 6px 0 0; color: #5f5f68; font-size: 13px; line-height: 1.6; }
  .stats { display: flex; gap: 16px; margin-top: 8px; color: #8d8d95; font-size: 12px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 18px; margin-top: 24px; }
  .card { display: block; color: inherit; text-decoration: none; }
  .cover { aspect-ratio: 16 / 9; overflow: hidden; border-radius: 8px; background: #f0f0f2; }
  .cover img { display: block; width: 100%; height: 100%; object-fit: cover; }
  .cover-empty { display: grid; place-items: center; width: 100%; height: 100%; color: #8d8d95; font-size: 12px; }
  .title { margin: 8px 0 2px; font-size: 13px; font-weight: 500; line-height: 1.45; }
  .meta { margin: 0; color: #8d8d95; font-size: 11px; }
  .empty { margin-top: 32px; color: #8d8d95; font-size: 13px; }
  {{.CSS}}
</style>
</head>
<body>
<main class="space">
  <header class="header">
    {{if .User.AvatarURL}}
    <img class="avatar" src="{{.User.AvatarURL}}" alt="" referrerpolicy="no-referrer">
    {{else}}
    <span class="avatar avatar-fallback">{{.Initial}}</span>
    {{end}}
    <div>
      <h1 class="name">{{.User.Username}}</h1>
      {{if .User.Bio}}<p class="bio">{{.User.Bio}}</p>{{end}}
      <div class="stats">
        <span>{{.VideoCount}} 条投稿</span>
        <span>{{.Followers}} 粉丝</span>
        <span>{{.Following}} 关注</span>
      </div>
    </div>
  </header>
  {{if .Videos}}
  <section class="grid">
    {{range .Videos}}
    <a class="card" href="/v/{{.ID}}" target="_top">
      <div class="cover">
        {{if .CoverURL}}
        <img src="{{.CoverURL}}" alt="" loading="lazy" referrerpolicy="no-referrer">
        {{else}}
        <span class="cover-empty">文字稿</span>
        {{end}}
      </div>
      <h2 class="title">{{.Title}}</h2>
      <p class="meta">{{if .AuthorName}}{{.AuthorName}} · {{end}}{{.Views}} 次播放</p>
    </a>
    {{end}}
  </section>
  {{else}}
  <p class="empty">还没有投稿。</p>
  {{end}}
</main>
</body>
</html>`

var spaceFrameTemplate = template.Must(template.New("space-frame").Parse(spaceFrameHTML))

type spaceFrameView struct {
	User       app.PublicUser
	Videos     []app.FeedVideo
	VideoCount int
	Followers  int64
	Following  int64
	Initial    string
	CSS        template.CSS
}

func (s *Server) spaceFrame(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("uid"), 10, 64)
	if err != nil || uid <= 0 {
		fail(c, http.StatusBadRequest, "invalid_uid", "User id is not valid")
		return
	}
	space, err := s.App.UserSpace(c.Request.Context(), uid)
	if err != nil {
		handleErr(c, err)
		return
	}

	var settings map[string]any
	_ = json.Unmarshal(space.User.SpaceSettings, &settings)
	css, _ := settings["custom_css"].(string)
	if strings.TrimSpace(css) == "" {
		var template map[string]any
		if err := s.App.SiteSetting(c.Request.Context(), "default_profile_template", &template); err == nil {
			css, _ = template["custom_css"].(string)
		}
	}
	if cleaned, err := app.SanitizeSpaceCSS(css); err == nil {
		css = cleaned
	} else {
		css = ""
	}

	view := spaceFrameView{
		User:       space.User,
		Videos:     space.Videos,
		VideoCount: space.VideoCount,
		Followers:  space.Followers,
		Following:  space.Following,
		Initial:    firstLetter(space.User.Username),
		CSS:        template.CSS(css),
	}

	var buf bytes.Buffer
	if err := spaceFrameTemplate.Execute(&buf, view); err != nil {
		internal(c, err)
		return
	}

	c.Header("Content-Security-Policy",
		"default-src 'none'; img-src http: https: data:; style-src 'unsafe-inline'; font-src http: https: data:; media-src http: https:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'")
	c.Header("X-Frame-Options", "SAMEORIGIN")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "public, max-age=30")
	c.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
}

func firstLetter(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return "?"
	}
	return strings.ToUpper(string(runes[0]))
}
