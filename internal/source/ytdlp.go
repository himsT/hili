package source

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lrstanley/go-ytdlp"

	"hili/internal/netguard"
)

var (
	ErrUnsafeURL = netguard.ErrBlockedURL
	ErrTimeout   = errors.New("source parse timed out")
)

// YTDLP calls the yt-dlp binary above a fixed concurrency ceiling. It never
// forwards user input as a flag: Run passes the URL after "--".
type YTDLP struct {
	sem            chan struct{}
	timeout        time.Duration
	socketTimeout  float64
	binPath        string
	bilibiliCookie string

	installOnce sync.Once
	installErr  error
}

func NewYTDLP(concurrency int, timeout, socketTimeout time.Duration, binPath, bilibiliCookie string) *YTDLP {
	if concurrency < 1 {
		concurrency = 1
	}
	return &YTDLP{
		sem:            make(chan struct{}, concurrency),
		timeout:        timeout,
		socketTimeout:  socketTimeout.Seconds(),
		binPath:        binPath,
		bilibiliCookie: strings.TrimSpace(bilibiliCookie),
	}
}

// Resolve validates the target, installs the binary once, then runs yt-dlp
// with a JSON dump. Failures are not retried.
func (y *YTDLP) Resolve(ctx context.Context, rawURL string) (*Result, error) {
	if err := ValidateSourceURL(ctx, rawURL); err != nil {
		return nil, err
	}
	select {
	case y.sem <- struct{}{}:
		defer func() { <-y.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// The Bilibili video page often returns 412 to server IPs, but its public
	// API is reachable. Use it before touching yt-dlp.
	if isBilibiliURL(rawURL) {
		return ResolveBilibiliWithCookie(ctx, rawURL, y.bilibiliCookie)
	}
	if y.binPath == "" {
		if err := y.install(ctx); err != nil {
			return nil, fmt.Errorf("install yt-dlp: %w", err)
		}
	}

	parseCtx, cancel := context.WithTimeout(ctx, y.timeout)
	defer cancel()

	cmd := ytdlp.New()
	if y.binPath != "" {
		cmd = cmd.SetExecutable(y.binPath)
	}
	res, err := cmd.
		DumpJSON().
		NoPlaylist().
		NoWarnings().
		SocketTimeout(y.socketTimeout).
		Run(parseCtx, rawURL)
	if err != nil {
		if errors.Is(parseCtx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, fmt.Errorf("yt-dlp: %w", err)
	}
	if len(res.Stdout) > 8<<20 {
		return nil, ErrBadPayload
	}
	return ParseDump([]byte(res.Stdout), rawURL)
}

func (y *YTDLP) install(ctx context.Context) error {
	y.installOnce.Do(func() {
		// Installing is a one-time network fetch. Give it its own budget so a
		// short per-request deadline cannot leave a half-installed binary.
		installCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
		defer cancel()
		_, y.installErr = ytdlp.Install(installCtx, nil)
	})
	return y.installErr
}

// ValidateSourceURL blocks loopback, private, link-local and credential-bearing
// targets before yt-dlp sees them. yt-dlp resolves DNS again, so this is not a
// complete SSRF defence; the stream proxy uses netguard.SafeDialContext as well.
func ValidateSourceURL(ctx context.Context, raw string) error {
	return netguard.ValidateURL(ctx, raw)
}
