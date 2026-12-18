// Package markdown renders user submissions to HTML.
//
// Rendering and sanitizing both happen on the server. The browser receives a
// finished fragment, so the frontend never needs a markdown parser. The
// allowlist follows the same idea as rehype-sanitize: raw HTML is dropped,
// links get rel="nofollow noopener", and only http, https and mailto URLs
// survive.
package markdown

import (
	"bytes"
	"regexp"
	"sync"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var colspan = regexp.MustCompile(`^[1-9][0-9]{0,2}$`)

var (
	engine = goldmark.New(goldmark.WithExtensions(extension.GFM))

	policyOnce sync.Once
	policy     *bluemonday.Policy
)

func ugcPolicy() *bluemonday.Policy {
	policyOnce.Do(func() {
		p := bluemonday.UGCPolicy()
		p.RequireNoFollowOnLinks(true)
		p.RequireNoReferrerOnLinks(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		p.RequireCrossOriginAnonymous(true)

		// GitHub Flavored Markdown tables and task lists.
		p.AllowElements("table", "thead", "tbody", "tfoot", "tr", "th", "td")
		p.AllowAttrs("colspan", "rowspan").Matching(colspan).OnElements("td", "th")
		p.AllowAttrs("checked", "disabled", "type").OnElements("input")
		policy = p
	})
	return policy
}

// Render converts Markdown to a sanitized HTML fragment.
//
// goldmark runs without WithUnsafe, so raw HTML in the source is escaped
// instead of passed through. bluemonday then removes anything the source did
// not ask for but goldmark emitted anyway (for example autolinks with odd
// schemes).
func Render(source string) string {
	if source == "" {
		return ""
	}
	var out bytes.Buffer
	if err := engine.Convert([]byte(source), &out); err != nil {
		return ""
	}
	return string(ugcPolicy().SanitizeBytes(out.Bytes()))
}

var imgTagPattern = regexp.MustCompile(`(?i)<img\b`)

func CountImages(html string) int {
	return len(imgTagPattern.FindAllStringIndex(html, -1))
}
