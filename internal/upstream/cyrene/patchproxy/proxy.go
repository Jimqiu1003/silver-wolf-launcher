//go:build windows

package patchproxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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

	// securityCacheDir 是 security_file 的磁盘缓存目录。
	// 命中时直接重放；未命中时转发上游，成功后自动落盘（见 storeSecurityBody）。
	securityCacheDir string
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
		if p.matchRedirect(hostname) && !tunnelOnly(hostname) {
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
	details := &TunnelEvent{ClientAddr: conn.RemoteAddr().String()}
	up, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		report(Event{
			Time: start, Method: http.MethodConnect, Host: hostname,
			Route: RouteTunnel, Upstream: addr,
			TLS: tlsFail("dial: " + err.Error()), DurMS: int64(time.Since(start).Milliseconds()),
			Tunnel: details,
		})
		return
	}
	defer up.Close()
	details.UpstreamAddr = up.RemoteAddr().String()
	// Record the first copy to end before signaling EOF to the other peer.
	copyEnded := make(chan string, 2)
	done := make(chan struct{})
	go func() {
		n, err := io.Copy(up, conn)
		copyEnded <- "client_to_upstream"
		details.ClientToUpstream = n
		if err != nil {
			details.ClientCopyError = err.Error()
		}
		// 半关闭：客户端说完了要告诉上游，否则对端会一直等更多数据，
		// 两个方向就都停在这里。
		if cw, ok := up.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		close(done)
	}()
	n, err := io.Copy(conn, up)
	copyEnded <- "upstream_to_client"
	details.UpstreamToClient = n
	if err != nil {
		details.UpstreamCopyError = err.Error()
	}
	if cw, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
	<-done
	details.FirstCopyEnd = <-copyEnded

	report(Event{
		Time: start, Method: http.MethodConnect, Host: hostname,
		Route: RouteTunnel, Upstream: addr, TLS: TLSOpaque,
		Bytes: details.ClientToUpstream + details.UpstreamToClient,
		DurMS: int64(time.Since(start).Milliseconds()), Tunnel: details,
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

	// exempt：host 命中劫持，但这个路径必须放过（见 pathPassthrough 的说明）。
	// 放过时 outHost 保持原 host、scheme 保持 https，于是请求去到真官方。
	exempt := pathExempt(req.URL.Path)
	redirected := p.matchRedirect(hostname) && !exempt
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
	var loginRetcode *int
	emit := func(status int, n int64) {
		report(Event{
			Time: start, Method: req.Method, Host: hostname, SNI: mitmHost,
			Path: req.URL.Path, Query: req.URL.RawQuery,
			Route: route, Upstream: outHost, TLS: tlsState,
			Status: status, Bytes: n, LoginRetcode: loginRetcode,
			DurMS: int64(time.Since(start).Milliseconds()),
		})
	}

	// 本地应答：豁免路径 + 调用方提供了内容时，直接回，不去访问上游。
	//
	// 这是给"官方地址不可达"准备的降级通道（实测本机 Go/PowerShell/curl
	// 请求该接口全部被 RST 或 TLS 拒绝）。它由调用方显式注册才生效，
	// 默认关闭——默认行为仍然是"放过到官方"。
	if exempt && localReplyFor != nil {
		if lr, ok := localReplyFor(req.URL.Path); ok {
			ct := lr.ContentType
			if ct == "" {
				ct = "text/plain; charset=utf-8"
			}
			fmt.Fprintf(w, "HTTP/1.1 200 OK\r\nContent-Type: %s\r\nContent-Length: %d\r\nConnection: keep-alive\r\n\r\n",
				ct, len(lr.Body))
			_, _ = w.Write(lr.Body)
			emit(http.StatusOK, int64(len(lr.Body)))
			return true
		}
	}

	// security_file 缓存命中：直接重放，不访问上游。
	//
	// 只有豁免路径才走这里，所以 dispatch / gateway 不受影响——这与
	// tunnelOnlyHosts 那类"整主机透传"的做法有本质区别：那种做法会把
	// dispatch 一起送去官方，客户端于是拿到官方 gateway 并进入官服。
	if exempt {
		if v, ok := securityBodies.Load(req.URL.Query().Get("file_key")); ok {
			body := v.([]byte)
			fmt.Fprintf(w, "HTTP/1.1 200 OK\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: keep-alive\r\n\r\n", len(body))
			_, _ = w.Write(body)
			emit(http.StatusOK, int64(len(body)))
			return true
		}
	}

	outURL := &url.URL{
		Scheme:   scheme,
		Host:     outHost,
		Path:     req.URL.Path,
		RawQuery: req.URL.RawQuery,
	}
	// 注意：HEAD 一律原样转发，**不做 HEAD→GET 补偿**。
	//
	// 2026-12-02 曾在这里把 HEAD 改写成 GET 发出去，理由是「MapGet 不映射
	// HEAD，405 会被客户端读成服务不可用」。这个判断是错的，实测反证：
	//
	// 回滚到 11-30 的版本（`175aa47`，无任何 HEAD 处理）用**同一份客户端、
	// 同一份服务端**启动私服，服务端日志走完了全部七个环节
	// （dispatch → ComboLoginV2 → gateway → handshake → PlayerGetToken →
	// key exchange → DailyActive）；而带补偿的版本停在第 3 环节，gateway
	// 只收到一次 version 为空的 HEAD，ComboLogin 完全没有出现。
	//
	// 即：客户端把 405 当作「HEAD 不支持，请走正式 GET」的信号，随后发出
	// 带 version 的正式请求；我们把它变成 200 之后，客户端认为探活已经拿到
	// 结果，不再发正式 GET，于是拿不到 gateway 数据、不发起 UDP 握手。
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
	// exempt 的响应必须原样透传：security_file 是客户端用来校验文件完整性的
	// 清单，改写里面的 URL 会让校验失败——那正是我们要避免的结果。
	patching := (p.rsaKey != "" || len(p.webHosts) > 0) && !exempt
	capture := p.ec2bFile != "" && !p.ec2bDone.Load() && isGatewayPath(req.URL.Path)
	// security_file 缓存透写：命中已在上面直接返回，这里处理 MISS——
	// 转发成功后把响应体落盘，下次同一 file_key 就能直接重放。
	cacheThrough := exempt && p.securityCacheDir != ""
	if patching || capture || cacheThrough {
		outReq.Header.Del("Accept-Encoding")
	}

	resp, err := p.client.Do(outReq)
	if err != nil {
		// 关键：把失败原因写进事件。只留一个 status=0 的话，
		// 现场只能看到"没通"，看不出是解析、连接还是 TLS 哪一层断的。
		report(Event{
			Time: start, Method: req.Method, Host: hostname, SNI: mitmHost,
			Path: req.URL.Path, Query: req.URL.RawQuery,
			Route: route, Upstream: outHost, TLS: tlsState,
			Error: err.Error(),
			DurMS: int64(time.Since(start).Milliseconds()),
		})
		_, _ = io.WriteString(w,
			"HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return false
	}
	defer resp.Body.Close()

	// Buffer text/JSON responses to apply body patches (RSA key + URL rewrites),
	// and the query_gateway response to capture the Ec2b key, and the
	// security_file response to write it into the cache (cache-through).
	// Other binary responses pass through untouched.
	ct := resp.Header.Get("Content-Type")
	if (patching && isTextContent(ct)) || capture || cacheThrough {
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
			if redirected && req.Method == http.MethodPost && req.URL.Path == "/account/ma-cn-passport/app/loginByPassword" {
				var result struct {
					Retcode *int
				}
				if json.Unmarshal(raw, &result) == nil {
					loginRetcode = result.Retcode
				}
			}
			if capture {
				p.captureEc2b(raw)
			}
			if cacheThrough && resp.StatusCode == http.StatusOK {
				// 只缓存 200：错误页/重定向落盘会让下一次启动拿着假内容
				// 当成真清单重放，比没有缓存更糟。
				p.storeSecurityBody(req.URL.Query().Get("file_key"), raw)
			}
			if exempt {
				p.cacheLog("forward exempt path=%s key=%q dir=%q cacheThrough=%v status=%d readErr=%v len=%d",
					req.URL.Path, req.URL.Query().Get("file_key"), p.securityCacheDir,
					cacheThrough, resp.StatusCode, readErr, len(raw))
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

// tunnelOnlyHosts 是"命中劫持域名，但绝不能 MITM，只能原样隧道透传"的 host。
//
// globaldp 透传让 4.7 客户端保留与官方启动端点的 TLS 会话。
// 2026-12-02 校园网直连被重置，切换热点后独立 HTTPS 探测可完成 TLS。
// 热点实机测试中，客户端到达进入界面，本地只收到 prod-gf 的
// HEAD /query_gateway，用户随后确认进入官服。正式私服 Gateway
// 和游戏连接需要独立验证。透传日志仅记录连接元数据。
// ── 2026-12-02 17:5x 更正：列表已清空 ──────────────────────────
//
// 之前这里放的是 globaldp-prod-cn01.bhsr.com，动机是"代理代客户端取
// /query_security_file 会被官方拒绝，只有客户端自己的 TLS 能拿到"。
//
// 那个前提是**错的**：拒绝来自本机的 Clash（clash-verge），它把系统代理
// 指向 127.0.0.1:7897 并以 TUN 方式接管出站。关闭 Clash 的系统代理后，
// 代理自己的 Go 客户端直接拿到 `HTTP/1.1 200 OK`（实测见 liveprobe）。
//
// 而让整个 globaldp 透传是危险的：dispatch 与 security_file 同主机，
// 透传会把 dispatch 也送去官方，客户端于是拿到官方 gateway 并进入官服。
// 正确做法是保留 MITM、只用 pathPassthrough 放行 security_file 一个路径。
var tunnelOnlyHosts = []string{}

// tunnelOnly reports whether hostname must bypass MITM entirely.
func tunnelOnly(hostname string) bool {
	h := strings.ToLower(hostname)
	for _, x := range tunnelOnlyHosts {
		if h == x {
			return true
		}
	}
	return false
}

// pathPassthrough 是"即使 host 命中劫持，也必须放过"的路径。
//
// ── 为什么需要它（2026-12-01 真机定位结果）──────────────────────
//
// 客户端 4.7.0 在正式 dispatch 之前会先请求
//
//	GET https://globaldp-prod-cn01.bhsr.com/query_security_file?file_key=CNPRODWin4.7.0
//
// 官方对这个请求返回 200 + 约 30 KB 的 text（客户端完整性校验清单）。
// 而 March7thHoney 4.7.0 服务端**没有实现这个路由**（源码里 MapGet 只有
// /query_dispatch、/query_gateway 等，没有 security_file），于是本地回 404。
//
// 客户端拿到 404 之后就放弃这条私服链路：它只再发两个 HEAD 探活
// （dispatch / gateway 各一次），然后回落到内置的官方地址。
// 官服走 UDP，不经过本代理，所以拦不住——用户看到的就是
// "私服起来了，但游戏进了官服"。
//
// 2026-12-02 进一步确认：客户端拿不到这个文件时，**后续连 SDK 登录页都不会请求**
// （代理日志里 webstatic / hkrpg-sdk / login-platform 一个都没有），
// 前端直接显示"网络连接错误"。所以它确实是硬前置。
//
// 这个清单不是私服需要的数据（它是客户端校验文件是否被篡改用的），
// 因此正确做法是**只放过这一个请求**，让它去真官方取真文件；
// dispatch / gateway 仍然照常重定向到本地私服。
var pathPassthrough = []string{
	"/query_security_file",
}

// LocalReply 让调用方为某个豁免路径提供本地应答，替代真正访问上游。
//
// 用途：官方地址在部分网络下不可达（实测 Go/PowerShell/curl 均被 RST 或
// TLS 拒绝），这时需要一个可回退的手段来验证"客户端到底只需 200，还是
// 必须校验文件内容"。返回 body 与 ok；ok=false 表示不接管、照常转发。
type LocalReply struct {
	Body        []byte
	ContentType string
}

var localReplyFor func(path string) (LocalReply, bool)

// securityBodies 缓存 /query_security_file 的响应体，键为 URL 里的 file_key。
//
// ── 为什么可以缓存（2026-12-02 实测）──────────────────────────────
//
// 对同一个 file_key 连续请求三次，返回字节完全一致：
//
//	len=30021  sha256=84A5EECC2BEEC328FD58527DF64C113D...
//	len=30021  sha256=84A5EECC2BEEC328FD58527DF64C113D...
//	len=30021  sha256=84A5EECC2BEEC328FD58527DF64C113D...
//
// 即它是按客户端版本固定的签名 blob，不带 nonce，可以安全重放。
//
// ── 为什么必须缓存 ────────────────────────────────────────────────
//
// 客户端 4.7.0 在 query_dispatch 之前必须先拿到它，拿不到就中止整条登录
// 流程（连 SDK 登录页都不请求，前端直接显示"网络连接错误"）；而
// March7thHoney 4.7.0 没有这个路由，只能回 404。
//
// 放行到官方看似可行，但实测该请求能否到达官方取决于本机代理软件状态：
// Clash 打开系统代理时，连代理自己的 Go 客户端都会收到连接重置；关闭后
// 立刻恢复 200。把内容缓存下来，启动私服就不再依赖这个外部前提。
var securityBodies sync.Map

// SetSecurityBody 预置某个 file_key 的 security_file 响应体。
// fileKey 为空或 body 为空时忽略，避免用空缓存盖掉真实响应。
func SetSecurityBody(fileKey string, body []byte) {
	if fileKey == "" || len(body) == 0 {
		return
	}
	securityBodies.Store(fileKey, body)
}

// SetSecurityCacheDir 设置 security_file 的磁盘缓存目录；空字符串表示只走内存。
//
// 有了它就不必猜 file_key 的命名规则（前缀可能随渠道变化）：客户端升级后
// 新 key 的第一次请求 MISS，转发成功后会被自动落盘，之后再命中。
func (p *Proxy) SetSecurityCacheDir(dir string) { p.securityCacheDir = dir }

// safeCacheKey 只允许字母、数字、点、下划线与连字符，且不得以点开头。
//
// file_key 直接来自 URL 查询串，允许 "../" 之类的字符会让缓存写到目录外；
// 以点开头没有任何合法用途（真实的 key 形如 CNPRODWin4.7.0），一并拒掉。
func safeCacheKey(k string) bool {
	if k == "" || strings.HasPrefix(k, ".") {
		return false
	}
	for _, r := range k {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

// cacheLog 把缓存动作追加到缓存目录下的 _debug.log。
//
// 写文件而不是 stderr：启动器会提权重启子进程，GUI 构建下更是没有控制台，
// stderr 在现场基本拿不到。缓存目录是唯一稳定可写的位置。
func (p *Proxy) cacheLog(format string, args ...any) {
	dir := p.securityCacheDir
	if dir == "" {
		// 目录没设也得有地方记录，否则"为什么没缓存"永远查不到。
		dir = os.TempDir()
	}
	f, err := os.OpenFile(filepath.Join(dir, "silverwolf-security-cache.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, time.Now().Format("2006-01-02 15:04:05.000")+" "+format+"\n", args...)
}

// storeSecurityBody 把一次成功抓取的 security_file 响应写入内存表与磁盘缓存。
// 任何一步失败都只是"这次没缓存上"，不影响把响应正常返回给客户端。
func (p *Proxy) storeSecurityBody(fileKey string, body []byte) {
	if !safeCacheKey(fileKey) || len(body) == 0 {
		p.cacheLog("skip key=%q len=%d", fileKey, len(body))
		return
	}
	securityBodies.Store(fileKey, body)
	if p.securityCacheDir == "" {
		p.cacheLog("skip key=%q: cache dir not set", fileKey)
		return
	}
	if err := os.MkdirAll(p.securityCacheDir, 0o755); err != nil {
		p.cacheLog("mkdir %s: %v", p.securityCacheDir, err)
		return
	}
	dst := filepath.Join(p.securityCacheDir, fileKey+".json")
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		p.cacheLog("write %s: %v", tmp, err)
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		p.cacheLog("rename %s: %v", dst, err)
		return
	}
	p.cacheLog("stored key=%q bytes=%d path=%s", fileKey, len(body), dst)
}

// SetLocalReply 注册本地应答回调，传 nil 关闭。
//
// 回调在代理 goroutine 中同步执行，必须并发安全且不阻塞。
func SetLocalReply(f func(path string) (LocalReply, bool)) { localReplyFor = f }

// pathExempt 判断某个请求路径是否要从劫持中豁免。
//
// 去掉尾部斜杠再比：客户端不同版本对同一个接口可能写成 /query_security_file
// 或 /query_security_file/，两种都必须放过，否则其中一种客户端又会被 404 挡住。
func pathExempt(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	for _, p := range pathPassthrough {
		if trimmed == p {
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
