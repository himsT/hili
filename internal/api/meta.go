package api

import (
	"bytes"
	"html"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

var videoPath = regexp.MustCompile(`^/v/([0-9]+)$`)
var spacePath = regexp.MustCompile(`^/u/([0-9]+)$`)

func (s *Server) renderIndex(c *gin.Context, index []byte) []byte {
	out := index
	if s.assets != nil {
		if links := s.assets.preloadHTML(c.Request.URL.Path); links != "" {
			out = bytes.Replace(out, []byte("</head>"), []byte(links+"</head>"), 1)
		}
	}
	meta := &app.PageMeta{}
	switch {
	case videoPath.MatchString(c.Request.URL.Path):
		id := pathID(c.Request.URL.Path, videoPath)
		if item, err := s.App.VideoMeta(c.Request.Context(), id); err == nil {
			meta = item
		}
	case spacePath.MatchString(c.Request.URL.Path):
		uid := pathID(c.Request.URL.Path, spacePath)
		if item, err := s.App.SpaceMeta(c.Request.Context(), uid); err == nil {
			meta = item
		}
	}
	if strings.TrimSpace(meta.Title) == "" {
		return out
	}

	base := s.baseURL(c)
	return injectMeta(out, meta.Title, meta.Description, meta.Image,
		base+c.Request.URL.Path, s.App.SiteName(c.Request.Context()))
}

// injectMeta rewrites the SPA shell title and appends Open Graph tags so that
// crawlers and link previews see the concrete video or space instead of the
// generic loading placeholder. Everything is escaped because titles and bios
// are user controlled.
func injectMeta(index []byte, rawTitle, rawDesc, rawImage, rawURL, site string) []byte {
	title := html.EscapeString(clipMeta(rawTitle, 80))
	if site != "" {
		title += " · " + html.EscapeString(site)
	}
	desc := html.EscapeString(clipMeta(rawDesc, 160))
	image := html.EscapeString(rawImage)
	url := html.EscapeString(rawURL)

	var tags strings.Builder
	tags.WriteString(`<meta property="og:type" content="website" />`)
	tags.WriteString(`<meta property="og:title" content="` + title + `" />`)
	if desc != "" {
		tags.WriteString(`<meta property="og:description" content="` + desc + `" />`)
	}
	if image != "" {
		tags.WriteString(`<meta property="og:image" content="` + image + `" />`)
		tags.WriteString(`<meta name="twitter:card" content="summary_large_image" />`)
	}
	tags.WriteString(`<meta property="og:url" content="` + url + `" />`)

	out := bytes.Replace(index, []byte("<title>正在载入</title>"), []byte("<title>"+title+"</title>"), 1)
	out = bytes.Replace(out, []byte("</head>"), []byte(tags.String()+"</head>"), 1)
	return out
}

func pathID(path string, pattern *regexp.Regexp) int64 {
	match := pattern.FindStringSubmatch(path)
	if len(match) != 2 {
		return 0
	}
	var id int64
	for _, ch := range match[1] {
		id = id*10 + int64(ch-'0')
	}
	return id
}

func clipMeta(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return value
}
