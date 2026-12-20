package source

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

const fixture = `{
  "_type": "video",
  "id": "BV1xx411c7mD",
  "title": "测试视频",
  "description": "简介",
  "thumbnail": "https://i0.hdslb.com/cover.jpg",
  "webpage_url": "https://www.bilibili.com/video/BV1xx411c7mD",
  "extractor": "bilibili",
  "extractor_key": "BiliBili",
  "uploader": "作者",
  "channel": "频道",
  "channel_thumbnail": "https://i0.hdslb.com/avatar.jpg",
  "channel_description": "作者简介",
  "duration": 123.5,
  "view_count": 1000,
  "like_count": 200,
  "comment_count": 30,
  "repost_count": 4,
  "save_count": 50,
  "formats": [
    {
      "url": "https://cdn.example/1080.m4s",
      "format_id": "80",
      "vcodec": "avc1.640028",
      "acodec": "none",
      "height": 1080,
      "width": 1920,
      "tbr": 3000,
      "http_headers": {"User-Agent": "UA", "Referer": "https://www.bilibili.com", "Cookie": "secret", "Authorization": "secret"}
    },
    {
      "url": "https://cdn.example/720.m4s",
      "format_id": "64",
      "vcodec": "avc1.4d401f",
      "acodec": "none",
      "height": 720,
      "width": 1280,
      "tbr": 1500
    },
    {
      "url": "https://cdn.example/audio.m4s",
      "format_id": "30280",
      "vcodec": "none",
      "acodec": "mp4a.40.2",
      "abr": 128
    },
    {
      "url": "https://manifest.googlevideo.com/api/manifest/hls_playlist/expire/1",
      "format_id": "hls-2160",
      "vcodec": "avc1.640033",
      "acodec": "none",
      "height": 2160,
      "tbr": 9000,
      "protocol": "https"
    },
    {
      "url": "https://cdn.example/360.mp4",
      "format_id": "18",
      "vcodec": "avc1.42001e",
      "acodec": "mp4a.40.2",
      "height": 360,
      "width": 640,
      "tbr": 500
    }
  ]
}`

func TestParseDump(t *testing.T) {
	r, err := ParseDump([]byte(fixture), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Platform != "bilibili" {
		t.Fatalf("platform = %q", r.Platform)
	}
	if r.VideoID != "BV1xx411c7mD" || r.Title != "测试视频" {
		t.Fatalf("id/title mismatch: %q %q", r.VideoID, r.Title)
	}
	if r.SourceURL != "https://www.bilibili.com/video/BV1xx411c7mD" {
		t.Fatalf("source url = %q", r.SourceURL)
	}
	if r.AuthorName != "作者" || r.AuthorAvatar == "" || r.AuthorBio != "作者简介" {
		t.Fatalf("author mapping wrong: %+v", r)
	}
	if r.Stats.View == nil || *r.Stats.View != 1000 {
		t.Fatalf("view = %v", r.Stats.View)
	}
	if r.Stats.Favorite == nil || *r.Stats.Favorite != 50 {
		t.Fatalf("favorite should fall back to save_count: %v", r.Stats.Favorite)
	}
	if r.Stats.Coin != nil {
		t.Fatalf("coin should be nil when the source does not report it")
	}
	if r.Stats.Comment == nil || *r.Stats.Comment != 30 {
		t.Fatalf("comment = %v", r.Stats.Comment)
	}

	if len(r.Streams) != 3 {
		t.Fatalf("streams = %d, want 3", len(r.Streams))
	}
	if strings.HasPrefix(r.Streams[0].Quality, "2160") {
		t.Fatalf("HLS manifest was selected as a direct stream: %+v", r.Streams[0])
	}
	first := r.Streams[0]
	if first.Quality != "1080p" || first.Mode != "dash" {
		t.Fatalf("first stream = %+v", first)
	}
	if first.AudioURL != "https://cdn.example/audio.m4s" {
		t.Fatalf("audio not paired: %q", first.AudioURL)
	}
	if _, ok := first.Headers["Cookie"]; ok {
		t.Fatal("cookie header must not be kept")
	}
	if first.Headers["User-Agent"] != "UA" {
		t.Fatalf("user agent missing: %+v", first.Headers)
	}
	if first.VideoCodec != "avc1.640028" || first.AudioCodec != "mp4a.40.2" {
		t.Fatalf("codecs = %q / %q", first.VideoCodec, first.AudioCodec)
	}
	if first.MimeType != "video/mp4" {
		t.Fatalf("mime = %q", first.MimeType)
	}
	if r.Streams[2].Mode != "direct" {
		t.Fatalf("muxed format should be direct: %+v", r.Streams[2])
	}
}

func TestParseDumpRejectsPlaylist(t *testing.T) {
	_, err := ParseDump([]byte(`{"_type":"playlist","id":"x","formats":[]}`), "")
	if !errors.Is(err, ErrPlaylist) {
		t.Fatalf("err = %v, want ErrPlaylist", err)
	}
}

func TestParseDumpNoFormats(t *testing.T) {
	_, err := ParseDump([]byte(`{"_type":"video","id":"x","title":"t","formats":[]}`), "")
	if !errors.Is(err, ErrNoFormats) {
		t.Fatalf("err = %v, want ErrNoFormats", err)
	}
}

func TestParseDumpBadPayload(t *testing.T) {
	if _, err := ParseDump([]byte("not json"), ""); !errors.Is(err, ErrBadPayload) {
		t.Fatalf("err = %v, want ErrBadPayload", err)
	}
}

func TestClassifyFormat(t *testing.T) {
	cases := []struct {
		v, a string
		want string
	}{
		{"avc1", "none", "video"},
		{"none", "mp4a", "audio"},
		{"avc1", "mp4a", "muxed"},
		{"none", "none", "none"},
		{"", "mp4a", "audio"},
		{"avc1", "", "video"},
	}
	for _, c := range cases {
		if got := ClassifyFormat(c.v, c.a); got != c.want {
			t.Errorf("ClassifyFormat(%q,%q) = %q, want %q", c.v, c.a, got, c.want)
		}
	}
}

func TestBuildMPD(t *testing.T) {
	data, err := BuildMPD(123.5, []MPDPart{
		{Quality: "1080p", VideoPath: "/api/stream/1/1080p/video?a=1&b=2", AudioPath: "/api/stream/1/1080p/audio", Width: 1920, Height: 1080, Bandwidth: 3000000, VideoCodec: "avc1.640028", AudioCodec: "mp4a.40.2", InitRange: "0-935", IndexRange: "936-1215", AudioInitRange: "0-800", AudioIndexRange: "801-900"},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "PT123.5S") {
		t.Fatalf("duration missing: %s", text)
	}
	if !strings.Contains(text, "a=1&amp;b=2") {
		t.Fatalf("ampersand not escaped: %s", text)
	}
	if !strings.Contains(text, `<Representation id="1080p"`) {
		t.Fatalf("representation missing: %s", text)
	}
	if !strings.Contains(text, "/api/stream/1/1080p/audio") {
		t.Fatalf("audio base missing: %s", text)
	}
	if !strings.Contains(text, `codecs="avc1.640028"`) || !strings.Contains(text, `codecs="mp4a.40.2"`) {
		t.Fatalf("codecs missing: %s", text)
	}
	if !strings.Contains(text, `<SegmentBase indexRange="936-1215">`) || !strings.Contains(text, `<Initialization range="0-935"/>`) {
		t.Fatalf("segment base missing: %s", text)
	}

	var doc struct {
		XMLName xml.Name
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("manifest is not well-formed XML: %v", err)
	}
}

func TestBuildMPDRejectsEmpty(t *testing.T) {
	if _, err := BuildMPD(10, nil); !errors.Is(err, ErrNoRepresentations) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseDumpKeepsMuxedHLS(t *testing.T) {
	data := []byte(`{
	  "_type": "video",
	  "id": "hls1",
	  "title": "HLS 视频",
	  "webpage_url": "https://example.com/watch/hls1",
	  "formats": [
	    {
	      "url": "https://cdn.example/master.m3u8",
	      "format_id": "hls-720",
	      "protocol": "m3u8_native",
	      "vcodec": "avc1.4d401f",
	      "acodec": "mp4a.40.2",
	      "height": 720,
	      "width": 1280,
	      "tbr": 1800
	    }
	  ]
	}`)
	r, err := ParseDump(data, "")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(r.Streams) != 1 {
		t.Fatalf("streams = %+v", r.Streams)
	}
	s := r.Streams[0]
	if s.Mode != "hls" || s.URL != "https://cdn.example/master.m3u8" || s.Quality != "720p" {
		t.Fatalf("hls stream = %+v", s)
	}
	if s.MimeType != "application/vnd.apple.mpegurl" {
		t.Fatalf("mime = %q", s.MimeType)
	}
}

func TestParseDumpSanitizesUntrustedMetadataURLsAndLengths(t *testing.T) {
	longTitle := strings.Repeat("标", 260)
	longDesc := strings.Repeat("简", 6000)
	data, err := json.Marshal(map[string]any{
		"_type":               "video",
		"id":                  "safe-id",
		"title":               longTitle,
		"description":         longDesc,
		"thumbnail":           "javascript:alert(1)",
		"webpage_url":         "javascript:alert(2)",
		"extractor_key":       "Example",
		"uploader":            strings.Repeat("作", 130),
		"uploader_thumbnail":  "data:image/svg+xml,<svg onload=alert(1)>",
		"channel_thumbnail":   "http://user:pass@example.test/a.png",
		"music_url":           "javascript:alert(3)",
		"channel_description": strings.Repeat("介", 600),
		"duration":            10,
		"formats": []map[string]any{
			{"url": "file:///etc/passwd", "vcodec": "avc1", "acodec": "mp4a", "format_id": "bad-file"},
			{"url": "javascript:alert(1)", "vcodec": "avc1", "acodec": "none", "format_id": "bad-js"},
			{"url": "https://user:pass@cdn.example/v.mp4", "vcodec": "avc1", "acodec": "mp4a", "height": 720},
			{"url": "https://cdn.example/ok.mp4", "vcodec": "avc1", "acodec": "mp4a", "height": 480},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseDump(data, "https://example.test/watch?v=1")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len([]rune(r.Title)) != 200 || len([]rune(r.Description)) != 5000 {
		t.Fatalf("lengths title=%d desc=%d", len([]rune(r.Title)), len([]rune(r.Description)))
	}
	if len([]rune(r.AuthorName)) != 100 || len([]rune(r.AuthorBio)) != 500 {
		t.Fatalf("author lengths = %d/%d", len([]rune(r.AuthorName)), len([]rune(r.AuthorBio)))
	}
	for name, value := range map[string]string{
		"source_url": r.SourceURL, "cover": r.CoverURL, "avatar": r.AuthorAvatar, "music": r.MusicURL,
	} {
		if value != "https://example.test/watch?v=1" && name == "source_url" {
			t.Fatalf("source_url = %q", value)
		}
		if name != "source_url" && value != "" {
			t.Fatalf("%s survived unsafe URL: %q", name, value)
		}
	}
	if len(r.Streams) != 1 || r.Streams[0].URL != "https://cdn.example/ok.mp4" || r.Streams[0].Quality != "480p" {
		t.Fatalf("streams = %+v", r.Streams)
	}
}

func TestParseDumpClipsHeaderValuesAndLabels(t *testing.T) {
	longNote := "自定义\n清晰度" + strings.Repeat("x", 100)
	header := "UA\r\nInjected: yes\x00" + strings.Repeat("a", 2000)
	data, err := json.Marshal(map[string]any{
		"_type": "video", "id": "clip1", "title": "t",
		"formats": []map[string]any{{
			"url": "https://cdn.example/v.mp4", "format_id": "id",
			"format_note": longNote, "vcodec": "avc1.4d401f\nX", "acodec": "mp4a.40.2",
			"protocol": "https", "http_headers": map[string]string{"User-Agent": header},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseDump(data, "")
	if err != nil {
		t.Fatal(err)
	}
	s := r.Streams[0]
	if strings.ContainsAny(s.Quality, "\n\r") || len([]rune(s.Quality)) > maxSourceQuality {
		t.Fatalf("quality not sanitized: %q", s.Quality)
	}
	if strings.Contains(s.VideoCodec, "\n") || len(s.VideoCodec) > maxSourceCodec {
		t.Fatalf("codec not sanitized: %q", s.VideoCodec)
	}
	ua := s.Headers["User-Agent"]
	if strings.ContainsAny(ua, "\r\n\x00") || len(ua) > maxSourceHeaderValue || !strings.HasPrefix(ua, "UAInjected: yes") {
		t.Fatalf("header not sanitized: %q", ua)
	}
}

func TestParseDumpStripsNULFromText(t *testing.T) {
	data := []byte(`{"_type":"video","id":"nul\u0000id","title":"a\u0000b","description":"c\u0000d","uploader":"u\u0000v","formats":[{"url":"https://cdn.example/v.mp4","vcodec":"avc1","acodec":"mp4a"}]}`)
	r, err := ParseDump(data, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"id": r.VideoID, "title": r.Title, "description": r.Description, "author": r.AuthorName,
	} {
		if strings.ContainsRune(value, 0) {
			t.Fatalf("%s still contains NUL: %q", name, value)
		}
	}
}
