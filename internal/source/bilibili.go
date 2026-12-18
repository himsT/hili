package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	"hili/internal/netguard"
)

var bvPattern = regexp.MustCompile(`BV[0-9A-Za-z]{10}`)

var biliUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func isBilibiliURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "bilibili.com" || strings.HasSuffix(host, ".bilibili.com") ||
		host == "b23.tv" || strings.HasSuffix(host, ".b23.tv")
}

// ResolveBilibili uses the public web API instead of the video page. The page
// often answers 412 to datacenter addresses, while the API stays available.
func ResolveBilibili(ctx context.Context, rawURL string) (*Result, error) {
	return ResolveBilibiliWithCookie(ctx, rawURL, "")
}

// ResolveBilibiliWithCookie passes an optional deployment-level Cookie header
// to the public API calls. It is never written to the database or logs.
func ResolveBilibiliWithCookie(ctx context.Context, rawURL, cookie string) (*Result, error) {
	client := &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			DialContext:           netguard.SafeDialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
			DisableCompression:    true,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return netguard.ValidateURL(req.Context(), req.URL.String())
		},
	}

	bv := bvPattern.FindString(rawURL)
	if bv == "" && (strings.Contains(rawURL, "b23.tv") || strings.Contains(rawURL, "bili2233.cn")) {
		final, err := resolveShortLink(ctx, client, rawURL)
		if err != nil {
			return nil, err
		}
		bv = bvPattern.FindString(final)
	}
	if bv == "" {
		return nil, fmt.Errorf("%w: no BV id in link", ErrBadPayload)
	}

	view, err := fetchBiliView(ctx, client, bv, cookie)
	if err != nil {
		return nil, err
	}
	cid := view.Data.Cid
	if cid == 0 && len(view.Data.Pages) > 0 {
		cid = view.Data.Pages[0].Cid
	}
	if cid == 0 {
		return nil, errors.New("bilibili response has no cid")
	}

	play, err := fetchBiliPlay(ctx, client, bv, cid, cookie)
	if err != nil {
		return nil, err
	}
	streams, err := biliStreams(play)
	if err != nil {
		return nil, err
	}

	owner := view.Data.Owner
	return &Result{
		Platform:        "bilibili",
		VideoID:         view.Data.Bvid,
		SourceURL:       rawURL,
		Title:           view.Data.Title,
		Description:     view.Data.Desc,
		CoverURL:        httpsURL(view.Data.Pic),
		AuthorName:      owner.Name,
		AuthorAvatar:    httpsURL(owner.Face),
		AuthorBio:       owner.Sign,
		DurationSeconds: float64(view.Data.Duration),
		Stats: Stats{
			View:     int64Ptr(view.Data.Stat.View),
			Like:     int64Ptr(view.Data.Stat.Like),
			Comment:  int64Ptr(view.Data.Stat.Reply),
			Share:    int64Ptr(view.Data.Stat.Share),
			Favorite: int64Ptr(view.Data.Stat.Favorite),
			Coin:     int64Ptr(view.Data.Stat.Coin),
		},
		Streams: streams,
	}, nil
}

type biliOwner struct {
	Name string `json:"name"`
	Face string `json:"face"`
	Sign string `json:"sign"`
}

type biliStat struct {
	View     int64 `json:"view"`
	Like     int64 `json:"like"`
	Reply    int64 `json:"reply"`
	Share    int64 `json:"share"`
	Favorite int64 `json:"favorite"`
	Coin     int64 `json:"coin"`
}

type biliView struct {
	Code int `json:"code"`
	Data struct {
		Bvid     string    `json:"bvid"`
		Cid      int64     `json:"cid"`
		Pic      string    `json:"pic"`
		Title    string    `json:"title"`
		Desc     string    `json:"desc"`
		Duration int       `json:"duration"`
		Owner    biliOwner `json:"owner"`
		Stat     biliStat  `json:"stat"`
		Pages    []struct {
			Cid int64 `json:"cid"`
		} `json:"pages"`
	} `json:"data"`
}

type biliDash struct {
	ID          int    `json:"id"`
	BaseURL     string `json:"baseUrl"`
	BaseURL2    string `json:"base_url"`
	Codecs      string `json:"codecs"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Bandwidth   int64  `json:"bandwidth"`
	MimeType    string `json:"mimeType"`
	SegmentBase struct {
		Initialization string `json:"initialization"`
		IndexRange     string `json:"index_range"`
	} `json:"segment_base"`
}

type biliPlay struct {
	Code int `json:"code"`
	Data struct {
		Dash *struct {
			Video []biliDash `json:"video"`
			Audio []biliDash `json:"audio"`
		} `json:"dash"`
	} `json:"data"`
}

func fetchBiliView(ctx context.Context, client *http.Client, bv, cookie string) (*biliView, error) {
	var out biliView
	if err := biliGet(ctx, client, "https://api.bilibili.com/x/web-interface/view", url.Values{"bvid": {bv}}, cookie, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("bilibili view: code %d", out.Code)
	}
	if out.Data.Bvid == "" {
		return nil, errors.New("bilibili view: empty payload")
	}
	return &out, nil
}

func fetchBiliPlay(ctx context.Context, client *http.Client, bv string, cid int64, cookie string) (*biliPlay, error) {
	query := url.Values{
		"bvid":  {bv},
		"cid":   {fmt.Sprintf("%d", cid)},
		"qn":    {"120"},
		"fnval": {"4048"},
		"fourk": {"1"},
	}
	var out biliPlay
	if err := biliGet(ctx, client, "https://api.bilibili.com/x/player/playurl", query, cookie, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("bilibili playurl: code %d", out.Code)
	}
	if out.Data.Dash == nil {
		return nil, ErrNoFormats
	}
	return &out, nil
}

func biliGet(ctx context.Context, client *http.Client, endpoint string, query url.Values, cookie string, dst any) error {
	full := endpoint + "?" + query.Encode()
	cookie = strings.TrimSpace(cookie)

	// Bilibili's edge rejects Go's TLS fingerprint with 412, while curl's
	// OpenSSL handshake is accepted. Use curl when it is present and fall back
	// to the Go client on hosts without it.
	if path, err := exec.LookPath("curl"); err == nil {
		args := []string{
			"-sS", "--max-time", "20",
			"-A", biliUA,
			"-H", "Referer: https://www.bilibili.com/",
			"-H", "Accept: application/json",
		}
		if cookie != "" {
			args = append(args, "-H", "Cookie: "+cookie)
		}
		args = append(args, full)
		cmd := exec.CommandContext(ctx, path, args...)
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			if err := json.Unmarshal(out, dst); err == nil {
				return nil
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", biliUA)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("Accept", "application/json")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bilibili api: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("bilibili api: %w", err)
	}
	return nil
}

func biliStreams(play *biliPlay) ([]Stream, error) {
	dash := play.Data.Dash
	if dash == nil || len(dash.Video) == 0 {
		return nil, ErrNoFormats
	}

	videos := dash.Video
	for _, family := range []string{"avc1", "hvc1", "hev1", "av01"} {
		filtered := make([]biliDash, 0, len(videos))
		for _, v := range videos {
			if strings.HasPrefix(strings.ToLower(v.Codecs), family) {
				filtered = append(filtered, v)
			}
		}
		if len(filtered) > 0 {
			videos = filtered
			break
		}
	}

	byHeight := map[int]biliDash{}
	for _, v := range videos {
		if v.Height <= 0 || v.Bandwidth <= 0 {
			continue
		}
		if old, ok := byHeight[v.Height]; !ok || v.Bandwidth > old.Bandwidth {
			byHeight[v.Height] = v
		}
	}
	if len(byHeight) == 0 {
		return nil, ErrNoFormats
	}

	bestAudio := biliBestAudio(dash.Audio)
	headers := map[string]string{
		"User-Agent": biliUA,
		"Referer":    "https://www.bilibili.com/",
	}

	pieces := make([]biliDash, 0, len(byHeight))
	for _, v := range byHeight {
		pieces = append(pieces, v)
	}
	sort.SliceStable(pieces, func(i, j int) bool { return pieces[i].Height > pieces[j].Height })

	out := make([]Stream, 0, len(pieces))
	for _, v := range pieces {
		stream := Stream{
			Quality:    fmt.Sprintf("%dp", v.Height),
			Mode:       "dash",
			URL:        firstNonEmpty(v.BaseURL, v.BaseURL2),
			Headers:    headers,
			Height:     v.Height,
			Width:      v.Width,
			Bandwidth:  v.Bandwidth,
			VideoCodec: v.Codecs,
			MimeType:   "video/mp4",
			InitRange:  v.SegmentBase.Initialization,
			IndexRange: v.SegmentBase.IndexRange,
		}
		if bestAudio != nil {
			stream.AudioURL = firstNonEmpty(bestAudio.BaseURL, bestAudio.BaseURL2)
			stream.AudioHeaders = headers
			stream.AudioCodec = bestAudio.Codecs
			stream.AudioInitRange = bestAudio.SegmentBase.Initialization
			stream.AudioIndexRange = bestAudio.SegmentBase.IndexRange
		}
		if stream.URL == "" {
			continue
		}
		out = append(out, stream)
	}
	if len(out) == 0 {
		return nil, ErrNoFormats
	}
	if len(out) > 10 {
		out = out[:10]
	}
	return out, nil
}

func biliBestAudio(audio []biliDash) *biliDash {
	if len(audio) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(audio); i++ {
		if audio[i].Bandwidth > audio[best].Bandwidth {
			best = i
		}
	}
	return &audio[best]
}

func resolveShortLink(ctx context.Context, client *http.Client, raw string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, raw, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", biliUA)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil {
		return resp.Request.URL.String(), nil
	}
	return "", errors.New("short link did not redirect")
}

func httpsURL(raw string) string {
	if strings.HasPrefix(raw, "http://") {
		return "https://" + strings.TrimPrefix(raw, "http://")
	}
	return raw
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func int64Ptr(v int64) *int64 { return &v }
