package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

func publicQueryInt(c *gin.Context, key string, fallback, min, max int, message string) (int, bool) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		fail(c, http.StatusBadRequest, "invalid_"+key, message)
		return 0, false
	}
	return value, true
}

// publicV1Videos is the stable anonymous list/search endpoint. It never uses
// viewer blacklists or personalization because no account is attached.
func (s *Server) publicV1Videos(c *gin.Context) {
	limit, ok := publicQueryInt(c, "limit", 24, 1, 48, "limit 需为 1 到 48 的整数")
	if !ok {
		return
	}
	offset, ok := publicQueryInt(c, "offset", 0, 0, 10000, "offset 需为 0 到 10000 的整数")
	if !ok {
		return
	}
	query := strings.TrimSpace(c.Query("q"))
	contentType := c.Query("type")
	switch contentType {
	case "", "video", "text", "image_text":
	default:
		fail(c, http.StatusBadRequest, "invalid_type", "内容类型无效")
		return
	}
	tag, ok := app.NormalizeTagFilter(c.Query("tag"))
	if !ok {
		fail(c, http.StatusBadRequest, "invalid_tag", "标签最多 24 个字符，不能包含空白")
		return
	}
	items, err := s.App.PublicFeedPageTag(c.Request.Context(), limit, offset, query, contentType, tag, app.Blacklist{}, nil)
	if err != nil {
		handleErr(c, err)
		return
	}
	var nextOffset *int
	if len(items) == limit {
		next := offset + limit
		nextOffset = &next
	}
	c.Header("Cache-Control", "public, max-age=10")
	c.JSON(http.StatusOK, gin.H{
		"items":       items,
		"limit":       limit,
		"offset":      offset,
		"next_offset": nextOffset,
	})
}

func (s *Server) publicV1Comments(c *gin.Context) {
	id, ok := parseVideoID(c)
	if !ok {
		return
	}
	pageSize, ok := publicQueryInt(c, "page_size", 20, 1, 100, "page_size 需为 1 到 100 的整数")
	if !ok {
		return
	}
	page, ok := publicQueryInt(c, "page", 1, 1, 10000, "page 需为 1 到 10000 的整数")
	if !ok {
		return
	}
	sortBy := c.DefaultQuery("sort", "new")
	if sortBy != "new" && sortBy != "hot" {
		fail(c, http.StatusBadRequest, "invalid_sort", "评论排序只能是 new 或 hot")
		return
	}
	items, total, err := s.App.CommentsPage(c.Request.Context(), id, pageSize, (page-1)*pageSize, sortBy, app.Blacklist{})
	if err != nil {
		handleErr(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=10")
	c.JSON(http.StatusOK, gin.H{
		"comments":  items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}
