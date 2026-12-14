package api

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description,omitempty"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Language    string    `xml:"language"`
	Items       []rssItem `xml:"item"`
}

type rssDoc struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

func (s *Server) rss(c *gin.Context) {
	base := s.baseURL(c)
	items, err := s.App.PublicFeed(c.Request.Context(), 20, "")
	if err != nil {
		internal(c, err)
		return
	}
	doc := rssDoc{Version: "2.0"}
	doc.Channel = rssChannel{
		Title:       s.App.SiteName(c.Request.Context()),
		Link:        base + "/",
		Description: "最新公开稿件",
		Language:    "zh-CN",
	}
	for _, item := range items {
		link := base + "/v/" + strconv.FormatInt(item.ID, 10)
		desc := item.Title
		if item.Description != nil && strings.TrimSpace(*item.Description) != "" {
			desc = *item.Description
		}
		doc.Channel.Items = append(doc.Channel.Items, rssItem{
			Title:       item.Title,
			Link:        link,
			GUID:        link,
			PubDate:     item.CreatedAt.UTC().Format(time.RFC1123Z),
			Description: desc,
		})
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		internal(c, err)
		return
	}
	c.Header("Content-Type", "application/rss+xml; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(http.StatusOK, "application/rss+xml; charset=utf-8", append([]byte(xml.Header), body...))
}
