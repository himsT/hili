package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"hili/internal/netguard"
)

// guardProxy is a tiny local HTTP proxy used as the only network exit for the
// yt-dlp subprocess. Every CONNECT target and HTTP request is dialed through
// netguard.SafeDialContext, so DNS rebinding and redirects inside yt-dlp cannot
// reach loopback, private or reserved addresses.
type guardProxy struct {
	listener net.Listener
	server   *http.Server
	client   *http.Client
	dial     func(context.Context, string, string) (net.Conn, error)
}

type guardProxyDialer func(context.Context, string, string) (net.Conn, error)

func newGuardProxy(dial guardProxyDialer) (*guardProxy, error) {
	if dial == nil {
		dial = netguard.SafeDialContext
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &guardProxy{listener: ln, dial: dial}
	p.client = &http.Client{
		Timeout: 40 * time.Second,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dial,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
			DisableCompression:    true,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return netguard.ValidateURL(req.Context(), req.URL.String())
		},
	}
	p.server = &http.Server{
		Handler:           http.HandlerFunc(p.handle),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	go func() { _ = p.server.Serve(ln) }()
	return p, nil
}

func (p *guardProxy) URL() string {
	return "http://" + p.listener.Addr().String()
}

func (p *guardProxy) Close() {
	_ = p.server.Close()
	_ = p.listener.Close()
}

func (p *guardProxy) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleConnect(w, r)
		return
	}
	p.handleForward(w, r)
}

func (p *guardProxy) handleConnect(w http.ResponseWriter, r *http.Request) {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || host == "" || port == "" {
		http.Error(w, "bad connect target", http.StatusBadRequest)
		return
	}
	if ip := net.ParseIP(host); ip != nil && netguard.IsBlocked(ip) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	upstream, err := p.dial(r.Context(), "tcp", net.JoinHostPort(host, port))
	if err != nil {
		if errors.Is(err, netguard.ErrBlockedHost) || errors.Is(err, netguard.ErrBlockedURL) {
			http.Error(w, "forbidden", http.StatusForbidden)
		} else {
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "proxy unavailable", http.StatusInternalServerError)
		return
	}
	clientConn, buf, err := hijacker.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	_, _ = fmt.Fprint(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n")

	done := make(chan struct{}, 2)
	go func() {
		var src io.Reader = clientConn
		if buf != nil && buf.Reader.Buffered() > 0 {
			src = io.MultiReader(io.LimitReader(buf.Reader, int64(buf.Reader.Buffered())), clientConn)
		}
		_, _ = io.Copy(upstream, src)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(clientConn, upstream)
		done <- struct{}{}
	}()
	<-done
	_ = clientConn.Close()
	_ = upstream.Close()
	<-done
}

func (p *guardProxy) handleForward(w http.ResponseWriter, r *http.Request) {
	if r.URL == nil || !r.URL.IsAbs() {
		http.Error(w, "absolute URL required", http.StatusBadRequest)
		return
	}
	if err := netguard.ValidateURL(r.Context(), r.URL.String()); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	outReq.Header = r.Header.Clone()
	for _, key := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Keep-Alive", "TE", "Trailer", "Transfer-Encoding", "Upgrade"} {
		outReq.Header.Del(key)
	}
	resp, err := p.client.Do(outReq)
	if err != nil {
		if errors.Is(err, netguard.ErrBlockedHost) || errors.Is(err, netguard.ErrBlockedURL) ||
			strings.Contains(strings.ToLower(err.Error()), "not allowed") {
			http.Error(w, "forbidden", http.StatusForbidden)
		} else {
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}
		return
	}
	defer resp.Body.Close()
	for key, values := range resp.Header {
		lower := strings.ToLower(key)
		if lower == "connection" || lower == "proxy-connection" || lower == "transfer-encoding" || lower == "keep-alive" || lower == "upgrade" {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
