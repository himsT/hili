package source

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"hili/internal/netguard"
)

var bvPattern = regexp.MustCompile(`BV[0-9A-Za-z]{10}`)

const (
	maxBiliResponseBytes = 8 << 20
	maxBiliRepliesParsed = 200
)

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
func newBiliClient(disableCompression bool) *http.Client {
	return &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			DialContext:           netguard.SafeDialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
			DisableCompression:    disableCompression,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return netguard.ValidateURL(req.Context(), req.URL.String())
		},
	}
}

func ResolveBilibiliWithCookie(ctx context.Context, rawURL, cookie string) (*Result, error) {
	if !isBilibiliURL(rawURL) {
		return nil, ErrUnsafeURL
	}
	client := newBiliClient(true)

	bv := bvPattern.FindString(rawURL)
	if bv == "" && (strings.Contains(rawURL, "b23.tv") || strings.Contains(rawURL, "bili2233.cn")) {
		if err := netguard.ValidateURL(ctx, rawURL); err != nil {
			return nil, err
		}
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
	videoID := clipSourceText(view.Data.Bvid, maxSourceID)
	if videoID == "" {
		videoID = bv
	}
	sourceURL := SafeExternalURL(rawURL)
	if sourceURL == "" {
		sourceURL = "https://www.bilibili.com/video/" + videoID
	}
	return &Result{
		Platform:        "bilibili",
		VideoID:         videoID,
		SourceURL:       sourceURL,
		Title:           clipSourceText(view.Data.Title, maxSourceTitle),
		Description:     clipSourceText(view.Data.Desc, maxSourceDescription),
		CoverURL:        httpsURL(view.Data.Pic),
		AuthorName:      clipSourceText(owner.Name, maxSourceAuthor),
		AuthorAvatar:    httpsURL(owner.Face),
		AuthorBio:       clipSourceText(owner.Sign, maxSourceBio),
		SourceAid:       view.Data.Aid,
		SourceCid:       view.Data.Cid,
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
		Aid      int64     `json:"aid"`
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
		args, cfg := curlRequestArgs("20", cookie,
			"-A", biliUA,
			"-H", "Referer: https://www.bilibili.com/",
			"-H", "Accept: application/json")
		args = append(args, "--", full)
		if out, err := runCurlLimited(ctx, path, args, cfg, maxBiliResponseBytes); err == nil && len(out) > 0 {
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
	body, err := readLimited(resp.Body, maxBiliResponseBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("bilibili api: %w", err)
	}
	return nil
}

// curlRequestArgs builds a locked-down curl invocation. API endpoints are
// fixed HTTPS URLs; redirects are disabled, options are terminated with "--"
// and cookies are supplied through stdin config so they never appear in the
// process argument list.
func curlRequestArgs(maxTime, cookie string, headers ...string) ([]string, string) {
	args := []string{"-sS", "--max-time", maxTime, "--proto", "=https", "--max-redirs", "0"}
	args = append(args, headers...)
	cfg := ""
	if cookie = strings.TrimSpace(cookie); cookie != "" {
		args = append(args, "-K", "-")
		cfg = curlConfigHeader("Cookie", cookie)
	}
	return args, cfg
}

func curlConfigHeader(name, value string) string {
	value = strings.NewReplacer("\r", "", "\n", "").Replace(value)
	value = strings.NewReplacer("\\", "\\\\", `"`, `\"`).Replace(value)
	return fmt.Sprintf("header = \"%s: %s\"\n", name, value)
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
	bestAudioURL := ""
	if bestAudio != nil {
		bestAudioURL = SafeExternalURL(firstNonEmpty(bestAudio.BaseURL, bestAudio.BaseURL2))
	}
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
		streamURL := SafeExternalURL(firstNonEmpty(v.BaseURL, v.BaseURL2))
		if streamURL == "" {
			continue
		}
		stream := Stream{
			Quality:    fmt.Sprintf("%dp", v.Height),
			Mode:       "dash",
			URL:        streamURL,
			Headers:    headers,
			Height:     v.Height,
			Width:      v.Width,
			Bandwidth:  v.Bandwidth,
			VideoCodec: cleanSourceToken(v.Codecs, maxSourceCodec),
			MimeType:   "video/mp4",
			InitRange:  cleanSourceToken(v.SegmentBase.Initialization, maxSourceRange),
			IndexRange: cleanSourceToken(v.SegmentBase.IndexRange, maxSourceRange),
		}
		if bestAudio != nil && bestAudioURL != "" {
			stream.AudioURL = bestAudioURL
			stream.AudioHeaders = headers
			stream.AudioCodec = cleanSourceToken(bestAudio.Codecs, maxSourceCodec)
			stream.AudioInitRange = cleanSourceToken(bestAudio.SegmentBase.Initialization, maxSourceRange)
			stream.AudioIndexRange = cleanSourceToken(bestAudio.SegmentBase.IndexRange, maxSourceRange)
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
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	if strings.HasPrefix(raw, "http://") {
		raw = "https://" + strings.TrimPrefix(raw, "http://")
	}
	return SafeExternalURL(raw)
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

type BiliReply struct {
	ID        int64
	Author    string
	Avatar    string
	Message   string
	Likes     int
	CreatedAt time.Time
}

type BiliDanmaku struct {
	Time    float64
	Mode    string
	Color   string
	Content string
}

type biliReplyResponse struct {
	Code int `json:"code"`
	Data struct {
		Replies []struct {
			Rpid    int64 `json:"rpid"`
			Like    int   `json:"like"`
			Ctime   int64 `json:"ctime"`
			Content struct {
				Message string `json:"message"`
			} `json:"content"`
			Member struct {
				Uname  string `json:"uname"`
				Avatar string `json:"avatar"`
			} `json:"member"`
		} `json:"replies"`
	} `json:"data"`
}

func parseBiliReplies(data []byte) ([]BiliReply, error) {
	var resp biliReplyResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("bilibili replies: %w", err)
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("bilibili replies: code %d", resp.Code)
	}
	out := make([]BiliReply, 0, min(len(resp.Data.Replies), maxBiliRepliesParsed))
	for _, r := range resp.Data.Replies {
		if len(out) >= maxBiliRepliesParsed {
			break
		}
		message := strings.TrimSpace(r.Content.Message)
		if message == "" {
			continue
		}
		out = append(out, BiliReply{
			ID: r.Rpid, Author: clipSourceText(r.Member.Uname, maxSourceAuthor), Avatar: httpsURL(r.Member.Avatar),
			Message: clipSourceText(message, 2000), Likes: r.Like, CreatedAt: time.Unix(r.Ctime, 0).UTC(),
		})
	}
	return out, nil
}

func FetchBilibiliReplies(ctx context.Context, aid int64, page int, cookie string) ([]BiliReply, error) {
	if aid <= 0 {
		return nil, nil
	}
	if page < 1 || page > 100 {
		page = 1
	}
	query := url.Values{
		"type": {"1"},
		"oid":  {fmt.Sprintf("%d", aid)},
		"sort": {"2"},
		"ps":   {"20"},
		"pn":   {fmt.Sprintf("%d", page)},
	}
	client := newBiliClient(true)
	full := "https://api.bilibili.com/x/v2/reply?" + query.Encode()
	body, err := biliRaw(ctx, client, full, cookie)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		return nil, errors.New("bilibili replies returned a non-JSON response")
	}
	return parseBiliReplies(body)
}

func biliRaw(ctx context.Context, client *http.Client, full, cookie string) ([]byte, error) {
	cookie = strings.TrimSpace(cookie)
	if path, err := exec.LookPath("curl"); err == nil {
		args, cfg := curlRequestArgs("20", cookie,
			"-A", biliUA,
			"-H", "Referer: https://www.bilibili.com/",
			"-H", "Accept: application/json, text/plain, */*")
		args = append(args, "--", full)
		if out, err := runCurlLimited(ctx, path, args, cfg, maxBiliResponseBytes); err == nil && len(out) > 0 {
			return out, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", biliUA)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bilibili: HTTP %d", resp.StatusCode)
	}
	return readLimited(resp.Body, maxBiliResponseBytes)
}

func readLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	out, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > maxBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", maxBytes)
	}
	return out, nil
}

func runCurlLimited(ctx context.Context, path string, args []string, cfg string, maxBytes int64) ([]byte, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(runCtx, path, args...)
	if cfg != "" {
		cmd.Stdin = strings.NewReader(cfg)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxBytes+1))
	if readErr != nil {
		cancel()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, readErr
	}
	if int64(len(out)) > maxBytes {
		cancel()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("curl output exceeds %d bytes", maxBytes)
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseBiliDanmaku(data []byte) ([]BiliDanmaku, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	out := make([]BiliDanmaku, 0, 128)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("bilibili danmaku XML: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "d" {
			continue
		}
		var pAttr string
		for _, attr := range start.Attr {
			if attr.Name.Local == "p" {
				pAttr = attr.Value
				break
			}
		}
		var content string
		if err := dec.DecodeElement(&content, &start); err != nil {
			return nil, err
		}
		parts := strings.Split(pAttr, ",")
		if len(parts) < 4 {
			continue
		}
		seconds, err := strconv.ParseFloat(parts[0], 64)
		if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > 86400 {
			continue
		}
		modeNum, _ := strconv.Atoi(parts[1])
		colorNum, _ := strconv.ParseInt(parts[3], 10, 64)
		mode := "scroll"
		switch modeNum {
		case 4:
			mode = "bottom"
		case 5:
			mode = "top"
		}
		text := strings.TrimSpace(content)
		if text == "" {
			continue
		}
		out = append(out, BiliDanmaku{
			Time: seconds, Mode: mode,
			Color:   fmt.Sprintf("#%06x", colorNum&0xffffff),
			Content: clipSourceText(text, 200),
		})
		if len(out) >= 3000 {
			break
		}
	}
	return out, nil
}

func FetchBilibiliDanmaku(ctx context.Context, cid int64, cookie string) ([]BiliDanmaku, error) {
	if cid <= 0 {
		return nil, nil
	}
	client := newBiliClient(false)
	full := fmt.Sprintf("https://api.bilibili.com/x/v1/dm/list.so?oid=%d", cid)
	body, err := biliRaw(ctx, client, full, cookie)
	if err != nil {
		return nil, err
	}
	return parseBiliDanmaku(body)
}
