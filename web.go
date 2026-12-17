package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// 网页控制台：经 fnOS 统一网关（/app/net-5ibug-mesh → target/app.sock）提供界面，
// 把操作转发给 meshnet 后台服务的本地接口（/var/run/meshnet.sock）。
//
// 访问控制：
//   - fnOS 网关在转发前校验 NAS 登录，并带上 X-Trim-Userid / X-Trim-Isadmin / X-Trim-Username；
//     没有这些请求头的请求（不是经网关来的）一律拒绝。
//   - 修改类操作要求 NAS 管理员（X-Trim-Isadmin: true），并要求带上自定义请求头 X-MeshNet-Request，
//     其他网站的页面无法在不经预检的情况下带上它（防跨站请求伪造）。

//go:embed web
var webFS embed.FS

func cmdWeb(args []string) error {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	listenFD := fs.Int("listen-fd", 0, "从这个文件描述符继承监听套接字（由 meshnet-fnos run 传入）")
	listen := fs.String("listen", "", "监听地址：以 / 开头为 Unix 套接字，否则为 TCP 地址（开发调试用）")
	prefix := fs.String("prefix", gatewayPath(appName), "fnOS 统一网关路径（与 ui/config 的 gatewayPrefix 一致）")
	sock := fs.String("meshnet-sock", "/var/run/meshnet.sock", "meshnet 本地接口")
	logPath := fs.String("log", "", "日志文件（在界面上查看）")
	noAuth := fs.Bool("insecure-no-gateway-auth", false, "不检查 fnOS 网关请求头，所有人都是管理员（仅限本机开发调试）")
	fs.Parse(args)

	var ln net.Listener
	var err error
	switch {
	case *listenFD > 0:
		ln, err = net.FileListener(os.NewFile(uintptr(*listenFD), "app.sock"))
	case strings.HasPrefix(*listen, "/"):
		os.Remove(*listen)
		ln, err = net.Listen("unix", *listen)
	case *listen != "":
		ln, err = net.Listen("tcp", *listen)
	default:
		return errors.New("需要 --listen-fd 或 --listen")
	}
	if err != nil {
		return err
	}
	ws := &webServer{prefix: strings.TrimRight(*prefix, "/"), mesh: &meshClient{sock: *sock}, logPath: *logPath, noAuth: *noAuth, lan: lanSubnets}
	srv := &http.Server{Handler: ws, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	fmt.Fprintf(os.Stderr, "网页控制台已启动（%s）\n", ws.prefix)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type webServer struct {
	prefix  string
	mesh    *meshClient
	logPath string
	noAuth  bool
	lan     func() []string
}

type gatewayUser struct {
	ID    string
	Name  string
	Admin bool
}

func (s *webServer) user(r *http.Request) (gatewayUser, bool) {
	if s.noAuth {
		return gatewayUser{ID: "0", Name: "dev", Admin: true}, true
	}
	u := gatewayUser{ID: r.Header.Get("X-Trim-Userid"), Name: r.Header.Get("X-Trim-Username"), Admin: r.Header.Get("X-Trim-Isadmin") == "true"}
	return u, u.ID != ""
}

func (s *webServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case p == s.prefix:
		p = "/"
	case strings.HasPrefix(p, s.prefix+"/"):
		p = p[len(s.prefix):]
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	u, ok := s.user(r)
	if !ok {
		writeErr(w, http.StatusForbidden, "请从 fnOS 桌面打开 MeshNet")
		return
	}

	if !strings.HasPrefix(p, "/api/") {
		s.static(w, r, p)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "不支持的请求")
			return
		}
		if r.Header.Get("X-MeshNet-Request") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeErr(w, http.StatusForbidden, "请求来源不正确")
			return
		}
		if !u.Admin {
			writeErr(w, http.StatusForbidden, "只有 NAS 管理员可以修改 MeshNet 设置")
			return
		}
	}

	switch r.Method + " " + p {
	case "GET /api/info":
		writeJSON(w, http.StatusOK, map[string]any{"admin": u.Admin, "user": u.Name, "version": version, "lan": s.lan()})
	case "GET /api/status":
		s.status(w, r)
	case "GET /api/log":
		s.log(w, u)
	case "POST /api/login":
		s.login(w, r)
	case "POST /api/up":
		s.forward(w, r, "POST", "/up", nil)
	case "POST /api/down":
		s.forward(w, r, "POST", "/down", nil)
	case "POST /api/logout":
		s.forward(w, r, "POST", "/logout", nil)
	case "POST /api/prefs":
		s.prefs(w, r)
	case "GET /api/messages":
		s.forward(w, r, "GET", "/messages", nil)
	case "POST /api/messages/read":
		s.markRead(w, r)
	case "GET /api/links":
		s.forward(w, r, "GET", "/links", nil)
	case "POST /api/ping":
		s.ping(w, r)
	default:
		writeErr(w, http.StatusNotFound, "没有这个接口")
	}
}

func (s *webServer) static(w http.ResponseWriter, r *http.Request, p string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusMethodNotAllowed, "不支持的请求")
		return
	}
	if p == "/" {
		p = "/index.html"
	}
	b, err := webFS.ReadFile("web" + p)
	if err != nil || strings.Contains(p, "..") {
		http.NotFound(w, r)
		return
	}
	if p == "/index.html" {
		// 页面里的相对地址以网关路径为基准（用户打开的是 /app/net-5ibug-mesh，不一定带结尾的 /）
		b = bytes.ReplaceAll(b, []byte("{{BASE}}"), []byte(html.EscapeString(s.prefix+"/")))
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'self'")
	}
	switch {
	case strings.HasSuffix(p, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(p, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(p, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(p, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

func (s *webServer) status(w http.ResponseWriter, r *http.Request) {
	code, body, err := s.mesh.do(r.Context(), "GET", "/status", nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"state": "service_down", "error": err.Error()})
		return
	}
	writeRaw(w, code, body)
}

func (s *webServer) log(w http.ResponseWriter, u gatewayUser) {
	if !u.Admin {
		writeErr(w, http.StatusForbidden, "只有 NAS 管理员可以查看日志")
		return
	}
	if s.logPath == "" {
		writeErr(w, http.StatusNotFound, "没有日志")
		return
	}
	lines, err := tailFile(s.logPath, 300)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取日志失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
}

func (s *webServer) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Server string `json:"server"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Server = strings.TrimSpace(req.Server)
	if req.Server != "" {
		if !strings.Contains(req.Server, "://") {
			req.Server = "https://" + req.Server
		}
		u, err := url.Parse(req.Server)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			writeErr(w, http.StatusBadRequest, "服务器地址不正确，例如 https://mesh.5ibug.net")
			return
		}
		req.Server = strings.TrimRight(u.String(), "/")
	}
	s.forward(w, r, "POST", "/login", map[string]string{"server": req.Server})
}

func (s *webServer) prefs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AdvertiseRoutes *[]string `json:"advertise_routes"`
		AcceptRoutes    *bool     `json:"accept_routes"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out := map[string]any{}
	if req.AdvertiseRoutes != nil {
		routes, err := parseRoutes(*req.AdvertiseRoutes)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		out["advertise_routes"] = routes
	}
	if req.AcceptRoutes != nil {
		out["accept_routes"] = *req.AcceptRoutes
	}
	if len(out) == 0 {
		writeErr(w, http.StatusBadRequest, "没有要修改的设置")
		return
	}
	s.forward(w, r, "POST", "/prefs", out)
}

// markRead 标记消息已读。必须给出具体的消息 ID：后台服务把空列表当成“全部已读”，
// 会连同还没弹出的强制公告一起标记，所以这里不允许。
func (s *webServer) markRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 500 {
		writeErr(w, http.StatusBadRequest, "请指定要标记的消息")
		return
	}
	s.forward(w, r, "POST", "/messages/read", map[string]any{"ids": req.IDs})
}

// ping 检测本机到一台设备的延迟（对端用虚拟 IP 指定）。
func (s *webServer) ping(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Peer  string `json:"peer"`
		Count int    `json:"count"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(req.Peer))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "请用虚拟 IP 指定要检测的设备")
		return
	}
	if req.Count <= 0 {
		req.Count = 5
	}
	req.Count = min(req.Count, 10)
	s.forward(w, r, "POST", "/ping", map[string]any{"peer": ip.String(), "count": req.Count})
}

// parseRoutes 检查网段格式（如 192.168.1.0/24），去掉重复；返回非 nil 切片（编码为 []，表示清空）。
func parseRoutes(in []string) ([]string, error) {
	out := []string{}
	seen := map[netip.Prefix]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, fmt.Errorf("%q 不是网段，应写成 192.168.1.0/24 这样的格式", s)
		}
		if m := p.Masked(); m != p {
			return nil, fmt.Errorf("%s 不是网段的起始地址，应为 %s", s, m)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p.String())
		}
	}
	return out, nil
}

// forward 把请求转发给 meshnet 本地接口，原样返回结果。
func (s *webServer) forward(w http.ResponseWriter, r *http.Request, method, path string, body any) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	code, resp, err := s.mesh.do(r.Context(), method, path, rd)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if code == http.StatusForbidden {
		writeErr(w, http.StatusBadGateway, "网页控制台没有权限控制 MeshNet 后台服务，请在应用中心停止并重新启动 MeshNet")
		return
	}
	if code == http.StatusNoContent || len(resp) == 0 {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeRaw(w, code, resp)
}

func decodeBody(r *http.Request, v any) error {
	if r.ContentLength == 0 {
		return nil
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("请求格式错误")
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return errors.New("请求格式错误")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, _ := json.Marshal(v)
	writeRaw(w, code, b)
}

func writeRaw(w http.ResponseWriter, code int, b []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(b)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// meshClient 访问 meshnet 后台服务的本地接口（Unix 套接字，HTTP）。
type meshClient struct {
	sock string
}

var errNotRunning = errors.New("MeshNet 后台服务没有运行")

func (c *meshClient) do(ctx context.Context, method, path string, body io.Reader) (int, []byte, error) {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", c.sock)
	}}
	defer tr.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://meshnet"+path, body)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		var oe *net.OpError
		if errors.As(err, &oe) && oe.Op == "dial" {
			return 0, nil, errNotRunning
		}
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return 0, nil, err
	}
	return res.StatusCode, b, nil
}

// lanSubnets 返回本机所在的局域网网段（私有 IPv4 地址），作为子网路由的建议值。
// 跳过虚拟网卡（MeshNet 自己、Docker、虚拟机网桥、其他 VPN）。
func lanSubnets() []string {
	ifs, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	skip := []string{"lo", "meshnet", "docker", "veth", "br-", "virbr", "vnet", "tun", "tap", "wg", "tailscale", "zt", "cni", "flannel", "kube", "lxc", "incus"}
	out := []string{}
	seen := map[netip.Prefix]bool{}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || hasAnyPrefix(ifc.Name, skip) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if !ok {
				continue
			}
			ip = ip.Unmap()
			if !ip.Is4() || !ip.IsPrivate() {
				continue
			}
			bits, _ := ipn.Mask.Size()
			if bits > 30 || bits < 8 {
				continue
			}
			p := netip.PrefixFrom(ip, bits).Masked()
			if !seen[p] {
				seen[p] = true
				out = append(out, p.String())
			}
		}
	}
	return out
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
