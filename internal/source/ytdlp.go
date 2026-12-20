package source

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	semMu     sync.Mutex
	semLimit  int
	semActive int
	semWake   chan struct{}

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
		semLimit:       concurrency,
		semWake:        make(chan struct{}),
		timeout:        timeout,
		socketTimeout:  socketTimeout.Seconds(),
		binPath:        binPath,
		bilibiliCookie: strings.TrimSpace(bilibiliCookie),
	}
}

// SetConcurrency changes the number of simultaneous resolves. Existing calls
// keep running; waiters wake and re-check the new limit.
func (y *YTDLP) SetConcurrency(concurrency int) {
	if concurrency < 1 {
		concurrency = 1
	}
	y.semMu.Lock()
	y.semLimit = concurrency
	close(y.semWake)
	y.semWake = make(chan struct{})
	y.semMu.Unlock()
}

func (y *YTDLP) Concurrency() int {
	y.semMu.Lock()
	defer y.semMu.Unlock()
	return y.semLimit
}

func (y *YTDLP) acquire(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		y.semMu.Lock()
		if y.semActive < y.semLimit {
			y.semActive++
			y.semMu.Unlock()
			return nil
		}
		wake := y.semWake
		y.semMu.Unlock()
		select {
		case <-wake:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (y *YTDLP) release() {
	y.semMu.Lock()
	if y.semActive > 0 {
		y.semActive--
	}
	close(y.semWake)
	y.semWake = make(chan struct{})
	y.semMu.Unlock()
}

// Resolve validates the target, installs the binary once, then runs yt-dlp
// with a JSON dump. Failures are not retried.
func (y *YTDLP) Resolve(ctx context.Context, rawURL string) (*Result, error) {
	if err := ValidateSourceURL(ctx, rawURL); err != nil {
		return nil, err
	}
	if err := y.acquire(ctx); err != nil {
		return nil, err
	}
	defer y.release()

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

	proxy, err := newGuardProxy(nil)
	if err != nil {
		return nil, fmt.Errorf("start parse proxy: %w", err)
	}
	defer proxy.Close()
	proxyURL := proxy.URL()

	cmd := ytdlp.New()
	if y.binPath != "" {
		cmd = cmd.SetExecutable(y.binPath)
	}
	// Do not inherit arbitrary proxy/NO_PROXY variables: all yt-dlp network
	// traffic must pass through the local guard proxy. Keep the minimal
	// environment the standalone binary needs to run Python and find temp dirs.
	cmd = cmd.SetEnvVarInherit(false)
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value := os.Getenv(key); value != "" {
			cmd = cmd.SetEnvVar(key, value)
		}
	}
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		cmd = cmd.SetEnvVar(key, proxyURL)
	}
	res, err := cmd.
		Proxy(proxyURL).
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
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 4096 {
		return ErrUnsafeURL
	}
	return netguard.ValidateURL(ctx, raw)
}
