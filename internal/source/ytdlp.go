package source

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/lrstanley/go-ytdlp"
)

var (
	ErrUnsafeURL = errors.New("source URL is not allowed")
	ErrTimeout   = errors.New("source parse timed out")
)

// YTDLP calls the yt-dlp binary above a fixed concurrency ceiling. It never
// forwards user input as a flag: Run passes the URL after "--".
type YTDLP struct {
	sem           chan struct{}
	timeout       time.Duration
	socketTimeout float64

	installOnce sync.Once
	installErr  error
}

func NewYTDLP(concurrency int, timeout, socketTimeout time.Duration) *YTDLP {
	if concurrency < 1 {
		concurrency = 1
	}
	return &YTDLP{
		sem:           make(chan struct{}, concurrency),
		timeout:       timeout,
		socketTimeout: socketTimeout.Seconds(),
	}
}

// Resolve validates the target, installs the binary once, then runs yt-dlp
// with a JSON dump. Failures are not retried.
func (y *YTDLP) Resolve(ctx context.Context, rawURL string) (*Result, error) {
	if err := ValidateSourceURL(ctx, rawURL); err != nil {
		return nil, err
	}
	if err := y.install(ctx); err != nil {
		return nil, fmt.Errorf("install yt-dlp: %w", err)
	}

	select {
	case y.sem <- struct{}{}:
		defer func() { <-y.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	parseCtx, cancel := context.WithTimeout(ctx, y.timeout)
	defer cancel()

	res, err := ytdlp.New().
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
// complete SSRF defence; the stream proxy needs its own allow-list as well.
func ValidateSourceURL(ctx context.Context, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ErrUnsafeURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ErrUnsafeURL
	}
	if u.User != nil {
		return ErrUnsafeURL
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") {
		return ErrUnsafeURL
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("%w: cannot resolve host", ErrUnsafeURL)
	}
	for _, addr := range ips {
		if unsafeIP(addr.IP) {
			return ErrUnsafeURL
		}
	}
	return nil
}

func unsafeIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}
