package media

import (
	"net/url"
	"strconv"
)

// StreamPath is the only address a manifest may point at. quality is escaped,
// so a label with a slash cannot climb out of the route.
func StreamPath(videoID int64, quality, kind string) string {
	return "/api/stream/" + strconv.FormatInt(videoID, 10) + "/" +
		url.PathEscape(quality) + "/" + url.PathEscape(kind)
}
