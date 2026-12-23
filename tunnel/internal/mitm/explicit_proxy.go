package mitm

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type WebPolicy interface {
	BypassWebFiltering(clientAddr string) bool
}

type WebStats struct {
	Requests int64 `json:"requests"`
	Blocked  int64 `json:"blocked"`
	Received int64 `json:"received"`
}

type ExplicitProxy struct {
	live      atomic.Bool
	cert      *CertManager
	filter    *MitmFilter
	blocker   AdBlockChecker
	policy    WebPolicy
	https     bool
	transport *http.Transport
	server    *http.Server
	mu        sync.Mutex
	conns     map[net.Conn]struct{}
	closed    bool
	requests  atomic.Int64
	blocked   atomic.Int64
	received  atomic.Int64
}

func NewExplicitProxy(cert *CertManager, filter *MitmFilter, blocker AdBlockChecker, https bool, policy WebPolicy) *ExplicitProxy {
	p := &ExplicitProxy{cert: cert, filter: filter, blocker: blocker, policy: policy, https: https, conns: make(map[net.Conn]struct{})}
	p.transport = &http.Transport{Proxy: nil, DialContext: p.dial, ForceAttemptHTTP2: true, MaxIdleConns: 64, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 * 1024}
	return p
}

func (p *ExplicitProxy) Start(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("invalid web proxy port")
	}
	l, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	p.live.Store(true)
	go func() { _ = p.server.Serve(l); p.live.Store(false) }()
	return nil
}

func (p *ExplicitProxy) IsRunning() bool { return p.live.Load() }

func (p *ExplicitProxy) Stop() {
	p.live.Store(false)
	p.mu.Lock()
	p.closed = true
	for conn := range p.conns {
		_ = conn.Close()
	}
	p.mu.Unlock()
	_ = p.server.Close()
	p.transport.CloseIdleConnections()
}

func (p *ExplicitProxy) StatsJSON() string {
	b, _ := json.Marshal(WebStats{p.requests.Load(), p.blocked.Load(), p.received.Load()})
	return string(b)
}

func (p *ExplicitProxy) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(host) == nil && !strings.EqualFold(host, "localhost") && p.blocker != nil {
		ip, err := p.blocker.LookupIP(host)
		if err != nil {
			return nil, err
		}
		if ip == nil || ip.IsUnspecified() {
			return nil, errors.New("host has no usable address")
		}
		addr = net.JoinHostPort(ip.String(), port)
	}
	return (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, addr)
}

func (p *ExplicitProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		http.Error(w, "loopback only", 403)
		return
	}
	bypass := p.policy != nil && p.policy.BypassWebFiltering(r.RemoteAddr)
	if r.Method == http.MethodConnect {
		p.connect(w, r, bypass)
		return
	}
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "absolute HTTP URL required", 400)
		return
	}
	resp, err := p.roundTrip(r, !bypass)
	if err != nil {
		http.Error(w, "upstream unavailable", 502)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusSwitchingProtocols {
		p.upgrade(w, r, resp)
		return
	}
	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	n, _ := io.Copy(w, resp.Body)
	p.received.Add(n)
}

func (p *ExplicitProxy) roundTrip(r *http.Request, filter bool) (*http.Response, error) {
	p.requests.Add(1)
	host := strings.ToLower(r.URL.Hostname())
	// Never let an injected diagnostic endpoint leave the local proxy.
	if filter && r.URL.Path == "/__blockads_log__" {
		return handleBlockAdsLogBeacon(r, host), nil
	}
	flow := proxyRequestFlow(r)
	if filter && IsLocalAssetHost(host) {
		return ServeLocalAsset(r), nil
	}
	if filter && isDomainWhitelisted(p.blocker, host) {
		filter = false
	}
	if blocked, reason := checkDomainBlock(p.blocker, host); filter && blocked {
		logMitmQuery(p.blocker, flow, host, true, reason, 65)
		p.blocked.Add(1)
		return proxyResponse(r, 403, "Blocked by BlockAds"), nil
	}
	req := r.Clone(r.Context())
	req.RequestURI = ""
	stripProxyHeaders(req.Header)
	if filter {
		if handled, resp := buildFlowPipeline(host, p.filter, p.blocker, flow).ExecuteRequest(host, req); handled && resp != nil {
			p.blocked.Add(1)
			return resp, nil
		}
		SanitizeRequest(req, host)
		if requestAcceptsHTML(req) {
			req.Header.Del("Accept-Encoding")
		} else if req.Header.Get("Accept-Encoding") != "" {
			req.Header.Set("Accept-Encoding", "gzip, deflate")
		}
	}
	resp, err := p.transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if filter && resp.StatusCode != http.StatusSwitchingProtocols {
		if IsYouTubeHost(host) {
			FilterYouTubeResponse(req, resp)
		}
		if ShouldInjectHTML(resp.Header.Get("Content-Type")) && canInjectResponse(req, resp) {
			wrapResponseForInjection(resp)
		}
	}
	stripProxyHeaders(resp.Header)
	return resp, nil
}

func (p *ExplicitProxy) connect(w http.ResponseWriter, r *http.Request, bypass bool) {
	host, port, err := net.SplitHostPort(r.Host)
	num, perr := strconv.Atoi(port)
	if err != nil || perr != nil || num < 1 || num > 65535 {
		http.Error(w, "unsupported CONNECT target", 400)
		return
	}
	if isDomainWhitelisted(p.blocker, host) {
		bypass = true
	}
	if blocked, reason := checkDomainBlock(p.blocker, host); !bypass && !IsLocalAssetHost(host) && blocked {
		logMitmQuery(p.blocker, proxyRequestFlow(r), host, true, reason, 65)
		p.requests.Add(1)
		p.blocked.Add(1)
		http.Error(w, "Blocked by BlockAds", 403)
		return
	}
	intercept := p.https && !bypass && p.cert != nil && (IsLocalAssetHost(host) || (!isLoopbackOrInternal(host) && p.filter.IsInterceptionAllowed(host)))
	var upstream net.Conn
	if !intercept {
		upstream, err = p.dial(r.Context(), "tcp", r.Host)
		if err != nil {
			http.Error(w, "upstream unavailable", 502)
			return
		}
		defer upstream.Close()
	}
	conn, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	if !p.track(conn) {
		_ = conn.Close()
		return
	}
	defer p.untrack(conn)
	defer conn.Close()
	_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
	if err = rw.Flush(); err != nil {
		return
	}
	client := &peekReplayConn{Conn: conn, r: rw.Reader}
	if !intercept {
		p.requests.Add(1)
		relayUpgrade(client, upstream)
		return
	}
	secured := tls.Server(client, p.cert.GetDynamicTLSConfigForHost(host))
	_ = secured.SetDeadline(time.Now().Add(10 * time.Second))
	if err = secured.Handshake(); err != nil {
		text := err.Error()
		if strings.Contains(text, "bad certificate") || strings.Contains(text, "unknown certificate") || strings.Contains(text, "certificate unknown") || strings.Contains(text, "handshake failure") {
			p.filter.BlacklistDomain(host)
		}
		return
	}
	_ = secured.SetDeadline(time.Time{})
	defer secured.Close()
	reader := bufio.NewReader(secured)
	for {
		_ = secured.SetReadDeadline(time.Now().Add(90 * time.Second))
		req, err := http.ReadRequest(reader)
		if err != nil {
			return
		}
		req.RemoteAddr = r.RemoteAddr
		req.URL.Scheme = "https"
		req.URL.Host = r.Host
		if !strings.EqualFold(req.Host, r.Host) && !strings.EqualFold(req.Host, host) {
			_ = req.Body.Close()
			return
		}
		resp, err := p.roundTrip(req, true)
		if err != nil {
			_ = proxyResponse(req, 502, "upstream unavailable").Write(secured)
			return
		}
		if resp.StatusCode == 101 {
			_, _ = fmt.Fprintf(secured, "HTTP/1.1 101 Switching Protocols\r\n")
			_ = resp.Header.Write(secured)
			_, _ = io.WriteString(secured, "\r\n")
			if remote, ok := resp.Body.(io.ReadWriteCloser); ok {
				relayUpgrade(&peekReplayConn{Conn: secured, r: reader}, remote)
			}
			_ = resp.Body.Close()
			return
		}
		counter := &countReader{ReadCloser: resp.Body, count: &p.received}
		resp.Body = counter
		// The intercepted client negotiated HTTP/1.1. The upstream
		// transport may negotiate HTTP/2, but Response.Write serializes
		// HTTP/1.x text, not HTTP/2 frames. Convert the downstream version
		// before writing, preserving HTTP/2 performance upstream.
		resp.Proto = "HTTP/1.1"
		resp.ProtoMajor, resp.ProtoMinor = 1, 1
		err = resp.Write(secured)
		_ = resp.Body.Close()
		_ = req.Body.Close()
		if err != nil || req.Close || resp.Close {
			return
		}
	}
}

func (p *ExplicitProxy) track(conn net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.conns[conn] = struct{}{}
	return true
}

func (p *ExplicitProxy) untrack(conn net.Conn) { p.mu.Lock(); delete(p.conns, conn); p.mu.Unlock() }

func proxyResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), ProtoMajor: 1, ProtoMinor: 1, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: req}
}

func stripProxyHeaders(h http.Header) {
	h.Del("Proxy-Authorization")
	h.Del("Proxy-Authenticate")
	h.Del("Proxy-Connection")
	if !strings.EqualFold(h.Get("Upgrade"), "websocket") {
		for _, key := range strings.Split(h.Get("Connection"), ",") {
			h.Del(strings.TrimSpace(key))
		}
		h.Del("Connection")
		h.Del("Keep-Alive")
		h.Del("TE")
		h.Del("Trailer")
		h.Del("Transfer-Encoding")
	}
}

func copyHeaders(dst, src http.Header) {
	for k, vs := range src {
		for _, v := range vs {
			dst.Add(k, v)
		}
	}
}

type countReader struct {
	io.ReadCloser
	count *atomic.Int64
}

func (c *countReader) Read(b []byte) (int, error) {
	n, err := c.ReadCloser.Read(b)
	c.count.Add(int64(n))
	return n, err
}

func relayUpgrade(client net.Conn, remote io.ReadWriteCloser) {
	defer remote.Close()
	done := make(chan struct{})
	go func() { _, _ = io.Copy(remote, client); _ = remote.Close(); close(done) }()
	_, _ = io.Copy(client, remote)
	_ = client.Close()
	<-done
}

func (p *ExplicitProxy) upgrade(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	remote, ok := resp.Body.(io.ReadWriteCloser)
	if !ok {
		http.Error(w, "upgrade unavailable", 502)
		return
	}
	conn, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	if !p.track(conn) {
		_ = conn.Close()
		return
	}
	defer p.untrack(conn)
	defer conn.Close()
	_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	_ = resp.Header.Write(rw)
	_, _ = rw.WriteString("\r\n")
	_ = rw.Flush()
	relayUpgrade(&peekReplayConn{Conn: conn, r: rw.Reader}, remote)
}

// proxyRequestFlow identifies the loopback client for upstream MITM log deduplication.
func proxyRequestFlow(req *http.Request) FlowID {
	host, portString, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return FlowID{}
	}
	port, _ := strconv.Atoi(portString)
	return FlowID{clientIP: net.ParseIP(host), clientPort: uint16(port)}
}
