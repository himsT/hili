package source

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
)

// MPDPart is one video representation. Paths point at this server's stream
// proxy, never at the source CDN.
type MPDPart struct {
	Quality         string
	VideoPath       string
	AudioPath       string
	Width           int
	Height          int
	Bandwidth       int64
	VideoCodec      string
	AudioCodec      string
	MimeType        string
	InitRange       string
	IndexRange      string
	AudioInitRange  string
	AudioIndexRange string
}

var ErrNoRepresentations = errors.New("no video representations for manifest")

// BuildMPD writes a static MPD with one SegmentList per representation.
// dash.js reads the BaseURL underneath each Representation, so the manifest
// never exposes a source URL.
func BuildMPD(durationSeconds float64, parts []MPDPart) ([]byte, error) {
	usable := make([]MPDPart, 0, len(parts))
	var audioPath, audioCodec, mimeType string
	var audioInitRange, audioIndexRange string
	for _, p := range parts {
		if strings.TrimSpace(p.VideoPath) == "" {
			continue
		}
		if audioPath == "" {
			audioPath = p.AudioPath
			audioCodec = p.AudioCodec
			audioInitRange = p.AudioInitRange
			audioIndexRange = p.AudioIndexRange
		}
		if mimeType == "" && p.MimeType != "" {
			mimeType = p.MimeType
		}
		usable = append(usable, p)
	}
	if len(usable) == 0 {
		return nil, ErrNoRepresentations
	}

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" profiles="urn:mpeg:dash:profile:isoff-live:2011" type="static"`)
	b.WriteString(` mediaPresentationDuration="`)
	b.WriteString(isoDuration(durationSeconds))
	b.WriteString(`" minBufferTime="PT1.5S">`)
	b.WriteString(`<Period>`)
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	b.WriteString(`<AdaptationSet contentType="video" mimeType="`)
	escape(&b, mimeType)
	b.WriteString(`" segmentAlignment="true" startWithSAP="1">`)

	for _, p := range usable {
		b.WriteString(`<Representation id="`)
		escape(&b, p.Quality)
		b.WriteString(`" bandwidth="`)
		b.WriteString(strconv.FormatInt(maxInt64(p.Bandwidth, 1), 10))
		b.WriteString(`"`)
		if p.VideoCodec != "" {
			b.WriteString(` codecs="`)
			escape(&b, p.VideoCodec)
			b.WriteString(`"`)
		}
		if p.Width > 0 {
			b.WriteString(` width="`)
			b.WriteString(strconv.Itoa(p.Width))
			b.WriteString(`"`)
		}
		if p.Height > 0 {
			b.WriteString(` height="`)
			b.WriteString(strconv.Itoa(p.Height))
			b.WriteString(`"`)
		}
		b.WriteString(`>`)
		b.WriteString(`<BaseURL>`)
		escape(&b, p.VideoPath)
		b.WriteString(`</BaseURL>`)
		writeSegmentBase(&b, p.InitRange, p.IndexRange, durationSeconds)
		b.WriteString(`</Representation>`)
	}
	b.WriteString(`</AdaptationSet>`)

	if audioPath != "" {
		b.WriteString(`<AdaptationSet contentType="audio" mimeType="audio/mp4" lang="und">`)
		b.WriteString(`<Representation id="audio" bandwidth="128000"`)
		if audioCodec != "" {
			b.WriteString(` codecs="`)
			escape(&b, audioCodec)
			b.WriteString(`"`)
		}
		b.WriteString(`>`)
		b.WriteString(`<BaseURL>`)
		escape(&b, audioPath)
		b.WriteString(`</BaseURL>`)
		writeSegmentBase(&b, audioInitRange, audioIndexRange, durationSeconds)
		b.WriteString(`</Representation></AdaptationSet>`)
	}

	b.WriteString(`</Period></MPD>`)
	return b.Bytes(), nil
}

func writeSegmentBase(b *bytes.Buffer, initRange, indexRange string, durationSeconds float64) {
	if initRange == "" && indexRange == "" {
		writeSegmentList(b, durationSeconds)
		return
	}
	b.WriteString(`<SegmentBase`)
	if indexRange != "" {
		b.WriteString(` indexRange="`)
		escape(b, indexRange)
		b.WriteString(`"`)
	}
	b.WriteString(`>`)
	if initRange != "" {
		b.WriteString(`<Initialization range="`)
		escape(b, initRange)
		b.WriteString(`"/>`)
	}
	b.WriteString(`</SegmentBase>`)
}

func writeSegmentList(b *bytes.Buffer, durationSeconds float64) {
	b.WriteString(`<SegmentList`)
	if durationSeconds > 0 {
		b.WriteString(` duration="`)
		b.WriteString(strconv.FormatFloat(durationSeconds, 'f', 3, 64))
		b.WriteString(`"`)
	}
	b.WriteString(`><SegmentURL/></SegmentList>`)
}

func isoDuration(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	s := strconv.FormatFloat(seconds, 'f', 3, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return "PT" + s + "S"
}

func escape(b *bytes.Buffer, s string) {
	_ = xml.EscapeText(b, []byte(s))
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
