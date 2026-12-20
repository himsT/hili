// Package source turns yt-dlp JSON into the platform's own view of a video.
// It does not call yt-dlp and it does not touch the database, so the mapping
// and format selection can be tested from fixtures.
package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrPlaylist   = errors.New("source returned a playlist; only single videos are accepted")
	ErrNoFormats  = errors.New("source returned no playable formats")
	ErrBadPayload = errors.New("source payload is not valid JSON")
)

// Stats keeps every field optional. A missing key is a source that did not
// report the number, not a zero. JSON marshalling writes explicit nulls, which
// is what source_snapshots.source_stats expects.
type Stats struct {
	View     *int64 `json:"view"`
	Like     *int64 `json:"like"`
	Comment  *int64 `json:"comment"`
	Share    *int64 `json:"share"`
	Favorite *int64 `json:"favorite"`
	Coin     *int64 `json:"coin"`
}

type Stream struct {
	Quality         string            `json:"quality"`
	Mode            string            `json:"mode"` // dash, direct or hls
	URL             string            `json:"url"`
	Headers         map[string]string `json:"headers,omitempty"`
	AudioURL        string            `json:"audio_url,omitempty"`
	AudioHeaders    map[string]string `json:"audio_headers,omitempty"`
	Height          int               `json:"height,omitempty"`
	Width           int               `json:"width,omitempty"`
	Bandwidth       int64             `json:"bandwidth,omitempty"`
	VideoCodec      string            `json:"video_codec,omitempty"`
	AudioCodec      string            `json:"audio_codec,omitempty"`
	MimeType        string            `json:"mime_type,omitempty"`
	InitRange       string            `json:"init_range,omitempty"`
	IndexRange      string            `json:"index_range,omitempty"`
	AudioInitRange  string            `json:"audio_init_range,omitempty"`
	AudioIndexRange string            `json:"audio_index_range,omitempty"`
}

type Result struct {
	Platform        string   `json:"platform"`
	VideoID         string   `json:"video_id"`
	SourceURL       string   `json:"source_url"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	CoverURL        string   `json:"cover_url"`
	AuthorName      string   `json:"author_name"`
	AuthorAvatar    string   `json:"author_avatar"`
	AuthorBio       string   `json:"author_bio"`
	MusicURL        string   `json:"music_url"`
	SourceAid       int64    `json:"source_aid,omitempty"`
	SourceCid       int64    `json:"source_cid,omitempty"`
	DurationSeconds float64  `json:"duration_seconds"`
	Stats           Stats    `json:"stats"`
	Streams         []Stream `json:"streams"`
}

const (
	maxSourceURL         = 2048
	maxSourceTitle       = 200
	maxSourceDescription = 5000
	maxSourceAuthor      = 100
	maxSourceBio         = 500
	maxSourceID          = 200
	maxSourcePlatform    = 64
	maxSourceQuality     = 40
	maxSourceCodec       = 64
	maxSourceRange       = 64
	maxSourceHeaderValue = 1024
)

// SafeExternalURL keeps only absolute http/https links without embedded
// credentials. Source metadata is untrusted input even when it comes from a
// well-known extractor, and can end up in an href or img src.
func SafeExternalURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxSourceURL {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return raw
}

func cleanSourceToken(value string, max int) string {
	value = strings.TrimSpace(value)
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	if max <= 0 || len([]rune(value)) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

func clipSourceText(value string, max int) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\x00", ""))
	if max <= 0 || len([]rune(value)) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

type dump struct {
	Type                string      `json:"_type"`
	ID                  string      `json:"id"`
	Title               string      `json:"title"`
	Fulltitle           string      `json:"fulltitle"`
	Description         string      `json:"description"`
	Thumbnail           string      `json:"thumbnail"`
	WebpageURL          string      `json:"webpage_url"`
	Extractor           string      `json:"extractor"`
	ExtractorKey        string      `json:"extractor_key"`
	Uploader            string      `json:"uploader"`
	Channel             string      `json:"channel"`
	UploaderURL         string      `json:"uploader_url"`
	ChannelURL          string      `json:"channel_url"`
	UploaderThumbnail   string      `json:"uploader_thumbnail"`
	ChannelThumbnail    string      `json:"channel_thumbnail"`
	UploaderDescription string      `json:"uploader_description"`
	ChannelDescription  string      `json:"channel_description"`
	MusicURL            string      `json:"music_url"`
	Duration            *float64    `json:"duration"`
	ViewCount           *float64    `json:"view_count"`
	LikeCount           *float64    `json:"like_count"`
	CommentCount        *float64    `json:"comment_count"`
	RepostCount         *float64    `json:"repost_count"`
	SaveCount           *float64    `json:"save_count"`
	FavoriteCount       *float64    `json:"favorite_count"`
	CoinCount           *float64    `json:"coin_count"`
	Formats             []rawFormat `json:"formats"`
}

type rawFormat struct {
	URL         string            `json:"url"`
	ManifestURL string            `json:"manifest_url"`
	FormatID    string            `json:"format_id"`
	FormatNote  string            `json:"format_note"`
	VCodec      string            `json:"vcodec"`
	ACodec      string            `json:"acodec"`
	Height      *float64          `json:"height"`
	Width       *float64          `json:"width"`
	TBR         *float64          `json:"tbr"`
	ABR         *float64          `json:"abr"`
	Protocol    string            `json:"protocol"`
	Ext         string            `json:"ext"`
	HTTPHeaders map[string]string `json:"http_headers"`
}

// ParseDump maps one yt-dlp --dump-json line. sourceURL is the URL the user
// submitted; it wins over webpage_url when the extractor rewrites the address.
func ParseDump(data []byte, sourceURL string) (*Result, error) {
	var d dump
	if err := json.Unmarshal(data, &d); err != nil {
		// A noisy extractor may print a warning line before the JSON object.
		// Take the last line that parses instead of giving up.
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		ok := false
		for i := len(lines) - 1; i >= 0; i-- {
			if err := json.Unmarshal([]byte(lines[i]), &d); err == nil {
				ok = true
				break
			}
		}
		if !ok {
			return nil, ErrBadPayload
		}
	}

	switch d.Type {
	case "playlist", "multi_video":
		return nil, ErrPlaylist
	}
	if strings.TrimSpace(d.ID) == "" {
		return nil, fmt.Errorf("%w: missing id", ErrBadPayload)
	}

	sourceURL = SafeExternalURL(sourceURL)
	if sourceURL == "" {
		sourceURL = SafeExternalURL(d.WebpageURL)
	}
	title := d.Title
	if title == "" {
		title = d.Fulltitle
	}
	if title == "" {
		title = d.ID
	}
	title = clipSourceText(title, maxSourceTitle)

	streams := selectStreams(d.Formats)
	if len(streams) == 0 {
		return nil, ErrNoFormats
	}

	author := d.Uploader
	if author == "" {
		author = d.Channel
	}
	author = clipSourceText(author, maxSourceAuthor)
	avatar := d.ChannelThumbnail
	if avatar == "" {
		avatar = d.UploaderThumbnail
	}
	avatar = SafeExternalURL(avatar)
	bio := d.ChannelDescription
	if bio == "" {
		bio = d.UploaderDescription
	}
	bio = clipSourceText(bio, maxSourceBio)

	return &Result{
		Platform:        clipSourceText(normalizePlatform(d.ExtractorKey, d.Extractor, d.WebpageURL), maxSourcePlatform),
		VideoID:         clipSourceText(d.ID, maxSourceID),
		SourceURL:       sourceURL,
		Title:           title,
		Description:     clipSourceText(d.Description, maxSourceDescription),
		CoverURL:        SafeExternalURL(d.Thumbnail),
		AuthorName:      author,
		AuthorAvatar:    avatar,
		AuthorBio:       bio,
		MusicURL:        SafeExternalURL(d.MusicURL),
		DurationSeconds: number(d.Duration),
		Stats: Stats{
			View:     intPtr(d.ViewCount),
			Like:     intPtr(d.LikeCount),
			Comment:  intPtr(d.CommentCount),
			Share:    intPtr(d.RepostCount),
			Favorite: firstInt(d.FavoriteCount, d.SaveCount),
			Coin:     intPtr(d.CoinCount),
		},
		Streams: streams,
	}, nil
}

func normalizePlatform(keys ...string) string {
	for _, key := range keys {
		k := strings.ToLower(strings.TrimSpace(key))
		switch {
		case k == "":
			continue
		case strings.Contains(k, "bilibili"):
			return "bilibili"
		case strings.Contains(k, "youtube"):
			return "youtube"
		case strings.Contains(k, "vimeo"):
			return "vimeo"
		}
		if u, err := url.Parse(key); err == nil && u.Host != "" {
			return strings.TrimPrefix(u.Host, "www.")
		}
		cleaned := strings.TrimSuffix(strings.TrimSuffix(k, "ie"), ":")
		cleaned = strings.ReplaceAll(cleaned, " ", "-")
		if cleaned != "" {
			return cleaned
		}
	}
	return "unknown"
}

func selectStreams(formats []rawFormat) []Stream {
	var videos, muxed, audios, hlsFormats []rawFormat
	for _, f := range formats {
		if usableHLSURL(f) && classify(f.VCodec, f.ACodec) == "muxed" {
			hlsFormats = append(hlsFormats, f)
			continue
		}
		if !usableMediaURL(f) {
			continue
		}
		switch classify(f.VCodec, f.ACodec) {
		case "video":
			videos = append(videos, f)
		case "audio":
			audios = append(audios, f)
		case "muxed":
			muxed = append(muxed, f)
		}
	}

	videos = preferVideo(videos)
	audios = preferAudio(audios)
	bestAudio := pickAudio(audios)
	streams := make([]Stream, 0, 8)
	seen := map[string]bool{}

	add := func(s Stream) {
		key := s.Quality + "|" + s.Mode
		if seen[key] {
			return
		}
		seen[key] = true
		streams = append(streams, s)
	}

	if len(videos) > 0 && bestAudio != nil {
		sort.SliceStable(videos, func(i, j int) bool {
			return sortWeight(videos[i]) > sortWeight(videos[j])
		})
		for _, v := range videos {
			streamURL := SafeExternalURL(v.URL)
			audioURL := SafeExternalURL(bestAudio.URL)
			if streamURL == "" || audioURL == "" {
				continue
			}
			add(Stream{
				Quality:      qualityLabel(v),
				Mode:         "dash",
				URL:          streamURL,
				Headers:      safeHeaders(v.HTTPHeaders),
				AudioURL:     audioURL,
				AudioHeaders: safeHeaders(bestAudio.HTTPHeaders),
				Height:       int(number(v.Height)),
				Width:        int(number(v.Width)),
				Bandwidth:    bitrate(v.TBR),
				VideoCodec:   cleanSourceToken(v.VCodec, maxSourceCodec),
				AudioCodec:   cleanSourceToken(bestAudio.ACodec, maxSourceCodec),
				MimeType:     mimeFor(v.Ext),
			})
		}
	}

	if len(muxed) > 0 {
		sort.SliceStable(muxed, func(i, j int) bool {
			return sortWeight(muxed[i]) > sortWeight(muxed[j])
		})
		for _, m := range muxed {
			streamURL := SafeExternalURL(m.URL)
			if streamURL == "" {
				continue
			}
			add(Stream{
				Quality:    qualityLabel(m),
				Mode:       "direct",
				URL:        streamURL,
				Headers:    safeHeaders(m.HTTPHeaders),
				Height:     int(number(m.Height)),
				Width:      int(number(m.Width)),
				Bandwidth:  bitrate(m.TBR),
				VideoCodec: cleanSourceToken(m.VCodec, maxSourceCodec),
				AudioCodec: cleanSourceToken(m.ACodec, maxSourceCodec),
				MimeType:   mimeFor(m.Ext),
			})
		}
	}

	if len(hlsFormats) > 0 {
		sort.SliceStable(hlsFormats, func(i, j int) bool {
			return sortWeight(hlsFormats[i]) > sortWeight(hlsFormats[j])
		})
		for _, h := range hlsFormats {
			streamURL := SafeExternalURL(h.URL)
			if streamURL == "" {
				continue
			}
			add(Stream{
				Quality:    qualityLabel(h),
				Mode:       "hls",
				URL:        streamURL,
				Headers:    safeHeaders(h.HTTPHeaders),
				Height:     int(number(h.Height)),
				Width:      int(number(h.Width)),
				Bandwidth:  bitrate(h.TBR),
				VideoCodec: cleanSourceToken(h.VCodec, maxSourceCodec),
				AudioCodec: cleanSourceToken(h.ACodec, maxSourceCodec),
				MimeType:   "application/vnd.apple.mpegurl",
			})
		}
	}

	sort.SliceStable(streams, func(i, j int) bool {
		if streams[i].Height != streams[j].Height {
			return streams[i].Height > streams[j].Height
		}
		if streams[i].Mode != streams[j].Mode {
			return streamModeRank(streams[i].Mode) < streamModeRank(streams[j].Mode)
		}
		return streams[i].Bandwidth > streams[j].Bandwidth
	})

	if len(streams) > 10 {
		streams = streams[:10]
	}
	return streams
}

// usableMediaURL keeps only single-file or fragmented MP4/WebM URLs. HLS
// manifests, DASH manifests and storyboard images cannot be used as one
// SegmentList entry in the manifest this server builds.
func usableMediaURL(f rawFormat) bool {
	if SafeExternalURL(f.URL) == "" {
		return false
	}
	u := strings.ToLower(strings.TrimSpace(f.URL))
	p := strings.ToLower(f.Protocol)
	if strings.Contains(p, "m3u8") || strings.Contains(p, "mhtml") || strings.Contains(p, "f4m") {
		return false
	}
	for _, bad := range []string{"hls_playlist", "/manifest/", ".m3u8", ".mpd", "mhtml"} {
		if strings.Contains(u, bad) {
			return false
		}
	}
	return true
}

func usableHLSURL(f rawFormat) bool {
	if SafeExternalURL(f.URL) == "" {
		return false
	}
	u := strings.ToLower(strings.TrimSpace(f.URL))
	p := strings.ToLower(f.Protocol)
	if strings.Contains(p, "mhtml") || strings.Contains(u, "storyboard") {
		return false
	}
	return strings.Contains(p, "m3u8") || strings.Contains(u, ".m3u8") ||
		strings.Contains(u, "hls_playlist") || strings.Contains(u, "/manifest/hls")
}

func streamModeRank(mode string) int {
	switch mode {
	case "dash":
		return 0
	case "hls":
		return 1
	default:
		return 2
	}
}

func preferVideo(in []rawFormat) []rawFormat {
	families := []func(rawFormat) bool{
		func(f rawFormat) bool {
			return strings.HasPrefix(strings.ToLower(f.VCodec), "avc") &&
				(strings.EqualFold(f.Ext, "mp4") || strings.EqualFold(f.Ext, "m4s"))
		},
		func(f rawFormat) bool {
			v := strings.ToLower(f.VCodec)
			return (strings.HasPrefix(v, "vp9") || strings.HasPrefix(v, "vp09")) &&
				strings.EqualFold(f.Ext, "webm")
		},
		func(f rawFormat) bool {
			return strings.HasPrefix(strings.ToLower(f.VCodec), "av01")
		},
	}
	for _, keep := range families {
		out := make([]rawFormat, 0, len(in))
		for _, f := range in {
			if keep(f) {
				out = append(out, f)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return in
}

func preferAudio(in []rawFormat) []rawFormat {
	for _, keep := range []func(rawFormat) bool{
		func(f rawFormat) bool {
			return strings.HasPrefix(strings.ToLower(f.ACodec), "mp4a") &&
				(strings.EqualFold(f.Ext, "m4a") || strings.EqualFold(f.Ext, "mp4") || strings.EqualFold(f.Ext, "m4s"))
		},
		func(f rawFormat) bool {
			return strings.HasPrefix(strings.ToLower(f.ACodec), "opus")
		},
	} {
		out := make([]rawFormat, 0, len(in))
		for _, f := range in {
			if keep(f) {
				out = append(out, f)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return in
}

func classify(vcodec, acodec string) string {
	v := strings.ToLower(strings.TrimSpace(vcodec))
	a := strings.ToLower(strings.TrimSpace(acodec))
	vMissing := v == "" || v == "none"
	aMissing := a == "" || a == "none"
	switch {
	case !vMissing && aMissing:
		return "video"
	case vMissing && !aMissing:
		return "audio"
	case !vMissing && !aMissing:
		return "muxed"
	default:
		return "none"
	}
}

func pickAudio(audios []rawFormat) *rawFormat {
	if len(audios) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(audios); i++ {
		if audioWeight(audios[i]) > audioWeight(audios[best]) {
			best = i
		}
	}
	return &audios[best]
}

func audioWeight(f rawFormat) float64 {
	if f.ABR != nil {
		return *f.ABR
	}
	return number(f.TBR)
}

func sortWeight(f rawFormat) float64 {
	return number(f.Height)*100000 + number(f.TBR)
}

func mimeFor(ext string) string {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case "webm":
		return "video/webm"
	case "mkv":
		return "video/x-matroska"
	default:
		return "video/mp4"
	}
}

func qualityLabel(f rawFormat) string {
	if f.Height != nil && *f.Height > 0 {
		return strconv.Itoa(int(*f.Height)) + "p"
	}
	if note := cleanSourceToken(f.FormatNote, maxSourceQuality); note != "" {
		return note
	}
	if id := cleanSourceToken(f.FormatID, maxSourceQuality); id != "" {
		return id
	}
	return "auto"
}

func safeHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	allowed := map[string]string{
		"user-agent":      "User-Agent",
		"referer":         "Referer",
		"origin":          "Origin",
		"accept":          "Accept",
		"accept-language": "Accept-Language",
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if canonical, ok := allowed[strings.ToLower(k)]; ok {
			if v = cleanSourceToken(v, maxSourceHeaderValue); v != "" {
				out[canonical] = v
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func intPtr(v *float64) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v + 0.5)
	if n < 0 {
		n = 0
	}
	return &n
}

func firstInt(values ...*float64) *int64 {
	for _, v := range values {
		if v != nil {
			return intPtr(v)
		}
	}
	return nil
}

func number(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func bitrate(tbr *float64) int64 {
	if tbr == nil || *tbr <= 0 {
		return 0
	}
	return int64(*tbr * 1000)
}

// Exported for the adapter and tests.
func ClassifyFormat(vcodec, acodec string) string { return classify(vcodec, acodec) }
