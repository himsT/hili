package api

import (
	"encoding/xml"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func validRequestHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	u, err := url.Parse("http://" + host)
	if err != nil || u.Host != host || u.Hostname() == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return true
}

func (s *Server) baseURL(c *gin.Context) string {
	if base := strings.TrimRight(s.Cfg.Server.BaseURL, "/"); base != "" {
		return base
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	if !validRequestHost(host) {
		host = "localhost"
	}
	return scheme + "://" + host
}

func (s *Server) robots(c *gin.Context) {
	base := s.baseURL(c)
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=3600")
	c.String(http.StatusOK, "User-agent: *\nDisallow: /admin\nDisallow: /api/\nSitemap: %s/sitemap.xml\n", base)
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapDoc struct {
	XMLName xml.Name     `xml:"urlset"`
	NS      string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func (s *Server) sitemap(c *gin.Context) {
	base := s.baseURL(c)
	entries, err := s.App.SitemapEntries(c.Request.Context(), 500)
	if err != nil {
		internal(c, err)
		return
	}
	doc := sitemapDoc{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	doc.URLs = append(doc.URLs, sitemapURL{Loc: base + "/"})
	for _, entry := range entries {
		doc.URLs = append(doc.URLs, sitemapURL{
			Loc:     base + "/v/" + strconv.FormatInt(entry.ID, 10),
			LastMod: entry.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		internal(c, err)
		return
	}
	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=600")
	c.Data(http.StatusOK, "application/xml; charset=utf-8", append([]byte(xml.Header), body...))
}
