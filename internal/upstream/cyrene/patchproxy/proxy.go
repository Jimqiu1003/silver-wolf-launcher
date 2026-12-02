//go:build windows

package patchproxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// redirectDomains lists the domain suffixes whose traffic the proxy intercepts
// and forwards to the target server. Subdomains also match.
var redirectDomains = []string{
	"hoyoverse.com",
	"mihoyo.com",
	"yuanshen.com",
	"starrails.com",
	"bhsr.com",
	"bh3.com",
	"honkaiimpact3.com",
	"zenlesszonezero.com",
}

// Proxy is a loopback forwarding proxy that the game routes its traffic through
// (configured as a named WinHTTP/WinINet/libcurl proxy by CyreneHook.dll).
//
// It behaves like a complete HTTP/HTTPS proxy — the same role Titanium.Web.Proxy
// fills in the reference C# launcher:
//
//   - Plain HTTP requests arrive in absolute form ("GET http://host/path …").
//     Requests to a redirect domain are rewritten to the target server; all
//     others are forwarded to their original destination.
//   - HTTPS arrives as CONNECT. Tunnels to a redirect domain are MITM'd (our CA
//     leaf cert presented, traffic forwarded to the target, response bodies
//     optionally patched). All other CONNECTs are tunnelled byte-for-byte.
type Proxy struct {
	target   *url.URL
	ca       *caState
	client   *http.Client
	rsaKey   string   // resolved once from opts; "" disables RSA patching
	webHosts []string // resolved once from opts; empty disables URL rewriting
	ln       net.Listener
	stopOnce sync.Once
	wg       sync.WaitGroup

	// 连接跟踪。Stop 必须能把仍然开着的连接关掉：空闲的 keep-alive 连接
	// 不会自己结束，只关监听器的话 wg.Wait() 会一直等下去。
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool

	ec2bFile string      // CyreneHook.dll hand-off: raw Ec2b blob from query_gateway ("" disables)
	ec2bDone atomic.Bool // capture is one-shot
}

// 网络超时与上限。都是「本地代理不该无限等」的边界值。
const (
	dialTimeout   = 10 * time.Second // 连上游
	headerTimeout = 20 * time.Second // 等上游响应头
	maxPatchBody  = 8 << 20          // 需要改写 body 时的缓冲上限
	stopTimeout   = 5 * time.Second  // Stop 等待在途连接收尾的上限
)

// New creates a Proxy that forwards intercepted traffic to targetURL.
// targetURL must be an absolute URL with a host (e.g. "https://server.march7th.cc").
// opts controls optional RSA key patching and webpage URL rewriting.
func New(targetURL string, opts PatchOptions) (*Proxy, error) {
	u, err := url.Parse(targetURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid target URL %q", targetURL)
	}
	ca, err := getCA()
	if err != nil {
		return nil, fmt.Errorf("CA setup: %w", err)
	}

	p := &Proxy{
		target: u,
		ca:     ca,
		client: &http.Client{
			Transport: &http.Transport{
				// The target may be a private server with a self-signed cert (or
				// plain HTTP). Upstream cert validation is not a security boundary
				// for a local redirect proxy, so skip it.
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
				// 上游可能是已关闭的私服：不设超时会让 forward 永久挂住，
				// 进而让 Stop 也等不到。
				DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   dialTimeout,
				ResponseHeaderTimeout: headerTimeout,
				ExpectContinueTimeout: time.Second,
				IdleConnTimeout:       30 * time.Second,
			},
			// Pass redirects back to the game instead of following them.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	if opts.RSAPatch {
		p.rsaKey = opts.ResolvedRSAKey()
	}
	if opts.WebRedirect {
		p.webHosts = opts.ResolvedWebHosts()
	}
	return p, nil
}

// CA exposes the proxy root CA so the caller can install it in the OS trust store.
func (p *Proxy) CA() *caState { return p.ca }

// SetEc2bFile enables capturing the Ec2b key blob from the query_gateway
// response and writing it to path, so the injected CyreneHook.dll's game relay
// can read it — the DLL's own in-process HTTP capture never sees this proxy's
// MITM'd traffic. Empty path disables capture.
func (p *Proxy) SetEc2bFile(path string) { p.ec2bFile = path }

// captureEc2b extracts the Ec2b blob from a buffered query_gateway body and
// writes it atomically (temp + rename) so the DLL never reads a partial file.
func (p *Proxy) captureEc2b(body []byte) {
	blob := extractEc2b(body)
	if blob == nil {
		return
	}
	tmp := p.ec2bFile + ".tmp"
	if os.WriteFile(tmp, blob, 0o644) != nil {
		return
	}
	if os.Rename(tmp, p.ec2bFile) != nil {
		os.Remove(tmp)
		return
	}
	p.ec2bDone.Store(true)
}

// Start begins listening and returns the bound port. preferredPort is tried
// first; if it is 0 or unavailable, a random free loopback port is used.
func (p *Proxy) Start(preferredPort int) (int, error) {
	var ln net.Listener
	var err error
	if preferredPort > 0 {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferredPort))
	}
	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, fmt.Errorf("listen: %w", err)
		}
	}
	p.ln = ln
	go p.accept()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// Stop closes the listener, closes every in-flight connection, then waits for the
// handlers to return.
//
// 为什么必须主动关连接：客户端的 keep-alive 连接与隧道连接都不会自己结束，
// 只关监听器的话 wg.Wait() 会永久阻塞，会话就卡在「正在收尾」。
//
// 等待本身也有上限：万一某个 handler 卡在不可中断的系统调用上，
// 不能让整个进程陪着一起等。
func (p *Proxy) Stop() {
	p.stopOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		if p.ln != nil {
			_ = p.ln.Close()
		}
		for c := range p.conns {
			_ = c.Close()
		}
		p.mu.Unlock()
	})

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(stopTimeout):
	}
}

func (p *Proxy) accept() {
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			return
		}

		// 登记与 wg.Add 必须和 closed 检查在同一把锁内：
		// 否则 Stop 之后仍可能有 Add，而 Add 与 Wait 并发是 WaitGroup 的误用。
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			_ = conn.Close()
			return
		}
		if p.conns == nil {
			p.conns = make(map[net.Conn]struct{})
		}
		p.conns[conn] = struct{}{}
		p.wg.Add(1)
		p.mu.Unlock()

		go func(c net.Conn) {
			defer p.wg.Done()
			defer func() {
				p.mu.Lock()
				delete(p.conns, c)
				p.mu.Unlock()
			}()
			p.handle(c)
		}(conn)
	}
}

func (p *Proxy) handle(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}

	if req.Method == http.MethodConnect {
		host := req.Host
		hostname := hostOnly(host)
		// Acknowledge the tunnel regardless — the client expects 200.
		if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			return
		}
		// Wrap so any bytes bufio already read past the CONNECT line (e.g. a
		// pipelined TLS ClientHello) are not lost by the TLS server / tunnel.
		bc := &bufferedConn{r: br, Conn: conn}
		// The client's official bootstrap keeps its end-to-end TLS connection.
		if !strings.EqualFold(hostname, "globaldp-prod-cn01.bhsr.com") && p.matchRedirect(hostname) {
			p.mitm(bc, hostname)
		} else {
			p.tunnel(bc, host)
		}
		return
	}

	// Plain HTTP through a named proxy: requests arrive in absolute form and
	// the connection may carry several of them (keep-alive).
	for {
		if !p.forward(conn, req, false, "") {
			return
		}
		req, err = http.ReadRequest(br)
		if err != nil {
			return
		}
	}
}

// mitm performs a TLS man-in-the-middle on conn for hostname, then serves the
// decrypted HTTP requests as a forwarding proxy (always to the target, since
// only redirect domains are MITM'd).
func (p *Proxy) mitm(conn net.Conn, hostname string) {
	cert, err := p.ca.leafCert(hostname)
	if err != nil {
		report(Event{
			Time: time.Now(), Method: http.MethodConnect, Host: hostname,
			Route: RouteRedirect, Upstream: p.target.Host,
			TLS: tlsFail("leafcert: " + err.Error()),
		})
		return
	}
	tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
	if err := tlsConn.Handshake(); err != nil {
		report(Event{
			Time: time.Now(), Method: http.MethodConnect, Host: hostname,
			Route: RouteRedirect, Upstream: p.target.Host,
			TLS: tlsFail(err.Error()),
		})
		tlsConn.Close()
		return
	}
	defer tlsConn.Close()

	br := bufio.NewReader(tlsConn)
	for {
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		if !p.forward(tlsConn, req, true, hostname) {
			return
		}
	}
}

// tunnel blindly copies bytes in both directions — used for CONNECT tunnels to
// domains we don't intercept.
func (p *Proxy) tunnel(conn net.Conn, addr string) {
	start := time.Now()
	hostname := hostOnly(addr)
	up, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		report(Event{
			Time: start, Method: http.MethodConnect, Host: hostname,
			Route: RouteTunnel, Upstream: addr,
			TLS: tlsFail("dial: " + err.Error()), DurMS: int64(time.Since(start).Milliseconds()),
		})
		return
	}
	defer up.Close()
	var sent atomic.Int64
	done := make(chan struct{})
	go func() {
		n, _ := io.Copy(up, conn)
		sent.Add(n)
		// 半关闭：客户端说完了要告诉上游，否则对端会一直等更多数据，
		// 两个方向就都停在这里。
		if cw, ok := up.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		close(done)
	}()
	n, _ := io.Copy(conn, up)
	sent.Add(n)
	if cw, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
	<-done

	report(Event{
		Time: start, Method: http.MethodConnect, Host: hostname,
		Route: RouteTunnel, Upstream: addr, TLS: TLSOpaque,
		Bytes: sent.Load(), DurMS: int64(time.Since(start).Milliseconds()),
	})
}

// forward sends one request upstream and writes the response back to w.
// isTLS marks a request that arrived over a MITM'd TLS connection; mitmHost is
// the SNI host for such requests (their request line is origin-form).
// It returns whether the connection should be kept alive for another request.
func (p *Proxy) forward(w io.Writer, req *http.Request, isTLS bool, mitmHost string) bool {
	host := req.Host
	if host == "" && req.URL != nil {
		host = req.URL.Host
	}
	if host == "" {
		host = mitmHost
	}
	hostname := hostOnly(host)

	scheme := "http"
	if isTLS {
		scheme = "https"
	}

	redirected := p.matchRedirect(hostname)
	outHost := host
	if redirected {
		outHost = p.target.Host
		if s := p.target.Scheme; s != "" {
			scheme = s
		}
	}

	route, tlsState := RoutePassthrough, TLSPlain
	if isTLS {
		tlsState = TLSOK
	}
	if redirected {
		route = RouteRedirect
	}
	start := time.Now()
	emit := func(status int, n int64) {
		report(Event{
			Time: start, Method: req.Method, Host: hostname, SNI: mitmHost,
			Route: route, Upstream: outHost, TLS: tlsState,
			Status: status, Bytes: n,
			DurMS: int64(time.Since(start).Milliseconds()),
		})
	}

	outURL := &url.URL{
		Scheme:   scheme,
		Host:     outHost,
		Path:     req.URL.Path,
		RawQuery: req.URL.RawQuery,
	}
	outReq := &http.Request{
		Method:        req.Method,
		URL:           outURL,
		Header:        req.Header.Clone(),
		Body:          req.Body,
		ContentLength: req.ContentLength,
		Host:          outHost,
	}
	outReq.Header.Del("Proxy-Connection")

	// When patching response bodies (or capturing the Ec2b key) drop
	// Accept-Encoding so Go's transport hands us the decompressed body.
	patching := p.rsaKey != "" || len(p.webHosts) > 0
	capture := p.ec2bFile != "" && !p.ec2bDone.Load() && isGatewayPath(req.URL.Path)
	if patching || capture {
		outReq.Header.Del("Accept-Encoding")
	}

	resp, err := p.client.Do(outReq)
	if err != nil {
		emit(0, 0)
		_, _ = io.WriteString(w,
			"HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return false
	}
	defer resp.Body.Close()

	// Buffer text/JSON responses to apply body patches (RSA key + URL rewrites),
	// and the query_gateway response to capture the Ec2b key. Other binary
	// responses pass through untouched.
	ct := resp.Header.Get("Content-Type")
	if (patching && isTextContent(ct)) || capture {
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxPatchBody+1))
		if readErr == nil && int64(len(raw)) > maxPatchBody {
			// 超过缓冲上限时不能把截断的 body 当成完整响应发回去——
			// 那会静默产出损坏的 JSON/HTML。宁可明确失败。
			emit(http.StatusBadGateway, 0)
			_, _ = io.WriteString(w,
				"HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			return false
		}
		if readErr == nil {
			if capture {
				p.captureEc2b(raw)
			}
			if patching && isTextContent(ct) {
				if p.rsaKey != "" {
					raw = patchRSAInBody(raw, ct, p.rsaKey)
				}
				if len(p.webHosts) > 0 {
					raw = patchURLsInBody(raw, ct, p.target.Scheme, p.target.Host, p.webHosts)
				}
			}
			// Body is now identity-encoded; advertise it as such.
			resp.Header.Del("Content-Encoding")
			resp.Header.Del("Content-Length")
			resp.TransferEncoding = nil
			resp.ContentLength = int64(len(raw))
			resp.Body = io.NopCloser(bytes.NewReader(raw))
		}
	}

	keepAlive := !req.Close && !resp.Close &&
		!strings.EqualFold(resp.Header.Get("Connection"), "close")
	cw := &countWriter{w: w}
	err = resp.Write(cw)
	emit(resp.StatusCode, cw.n)
	if err != nil {
		return false
	}
	return keepAlive
}

// matchRedirect reports whether hostname's traffic should be redirected to the
// target server. The target's own host is never redirected (avoids loops).
func (p *Proxy) matchRedirect(hostname string) bool {
	h := strings.ToLower(hostname)
	if h == strings.ToLower(p.target.Hostname()) {
		return false
	}
	for _, d := range redirectDomains {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// hostOnly strips an optional :port from a host[:port] string.
func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

// isTextContent reports whether the Content-Type indicates a textual payload
// (JSON, HTML, JS, plain text, …) that may be buffered for body patching.
func isTextContent(contentType string) bool {
	ct := strings.ToLower(contentType)
	return strings.Contains(ct, "json") ||
		strings.Contains(ct, "html") ||
		strings.Contains(ct, "javascript") ||
		strings.Contains(ct, "text")
}

// bufferedConn is a net.Conn whose reads are served from a bufio.Reader first
// (so bytes pre-read past a CONNECT request line are not lost), while writes go
// straight to the underlying connection.
type bufferedConn struct {
	r *bufio.Reader
	net.Conn
}

func (b *bufferedConn) Read(p []byte) (int, error) { return b.r.Read(p) }

// CloseWrite 透传半关闭：tunnel 要靠它把 EOF 传给对端。
func (b *bufferedConn) CloseWrite() error {
	if cw, ok := b.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}
