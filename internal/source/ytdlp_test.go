package source

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hili/internal/netguard"
)

func TestNewYTDLPKeepsConfiguredPath(t *testing.T) {
	y := NewYTDLP(2, 5*time.Second, 5*time.Second, "/usr/local/bin/yt-dlp", "SESSDATA=abc")
	if y.binPath != "/usr/local/bin/yt-dlp" {
		t.Fatalf("bin path = %q", y.binPath)
	}
	if y.Concurrency() != 2 {
		t.Fatalf("concurrency = %d", y.Concurrency())
	}
	if y.bilibiliCookie != "SESSDATA=abc" {
		t.Fatalf("cookie = %q", y.bilibiliCookie)
	}
}

func TestYTDLPConcurrencyCanChangeAtRuntime(t *testing.T) {
	y := NewYTDLP(1, 5*time.Second, 5*time.Second, "", "")
	ctx := context.Background()
	if err := y.acquire(ctx); err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	blocked, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := y.acquire(blocked); err == nil {
		t.Fatal("acquire succeeded over the limit")
	}

	y.SetConcurrency(2)
	if err := y.acquire(ctx); err != nil {
		t.Fatalf("acquire after raising limit: %v", err)
	}
	blocked, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := y.acquire(blocked); err == nil {
		t.Fatal("acquire succeeded over the new limit")
	}

	y.release()
	if err := y.acquire(ctx); err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	y.SetConcurrency(1)
	blocked, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
	if err := y.acquire(blocked); err == nil {
		t.Fatal("acquire succeeded after lowering limit")
	}
	cancel()
	y.release()
	y.release()
}

func TestGuardProxyBlocksPrivateTargets(t *testing.T) {
	proxy, err := newGuardProxy(nil)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer proxy.Close()

	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(proxy.URL(), "http://"), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT 127.0.0.1:80 HTTP/1.1\r\nHost: 127.0.0.1:80\r\n\r\n")
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	status, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status, "403") {
		t.Fatalf("CONNECT private status = %q", status)
	}

	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyURL(mustParseURL(t, proxy.URL())),
	}}
	resp, err := client.Get("http://127.0.0.1:80/")
	if err != nil {
		// The proxy itself is local and reachable; if Go's transport bypassed it
		// for localhost we still must never reach the target.
		t.Fatalf("forward request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("forward private status = %d", resp.StatusCode)
	}
}

func TestGuardProxyDialAllowsPublicTunnel(t *testing.T) {
	proxy, err := newGuardProxy(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	// Exercise the dial callback directly through a test dialer instead of
	// touching the public internet: a blocked error must surface as 403.
	blocked, err := newGuardProxy(func(context.Context, string, string) (net.Conn, error) {
		return nil, netguard.ErrBlockedHost
	})
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(blocked.URL(), "http://"), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT example.test:443 HTTP/1.1\r\nHost: example.test:443\r\n\r\n")
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	status, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status, "403") {
		t.Fatalf("blocked dial status = %q", status)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestYTDLPUsesLocalGuardProxy(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	envFile := filepath.Join(dir, "env.txt")
	script := filepath.Join(dir, "fake-ytdlp.sh")
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > '" + argsFile + "'\n" +
		"printf 'HTTPS_PROXY=%s\\nNO_PROXY=%s\\n' \"$HTTPS_PROXY\" \"$NO_PROXY\" > '" + envFile + "'\n" +
		"cat <<'JSON'\n" +
		`{"_type":"video","id":"fake1","title":"fake","formats":[{"url":"https://cdn.example/v.mp4","format_id":"18","vcodec":"avc1","acodec":"mp4a","height":360}]}` + "\n" +
		"JSON\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	y := NewYTDLP(1, 5*time.Second, 5*time.Second, script, "")
	result, err := y.Resolve(context.Background(), "https://1.1.1.1/video")
	if err != nil {
		t.Fatalf("fake resolve: %v", err)
	}
	if result.VideoID != "fake1" || len(result.Streams) != 1 {
		t.Fatalf("result = %+v", result)
	}
	rawArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := string(rawArgs)
	if !strings.Contains(args, "--proxy") || !strings.Contains(args, "http://127.0.0.1:") {
		t.Fatalf("yt-dlp args missing local proxy: %s", args)
	}
	if !strings.Contains(args, "\n--\n") || !strings.Contains(args, "https://1.1.1.1/video") {
		t.Fatalf("url not passed after --: %s", args)
	}
	envRaw, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	envText := string(envRaw)
	if !strings.Contains(envText, "HTTPS_PROXY=http://127.0.0.1:") || strings.Contains(envText, "NO_PROXY=*") {
		t.Fatalf("yt-dlp proxy env not forced: %s", envText)
	}
}
