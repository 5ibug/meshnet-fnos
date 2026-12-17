package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeMeshnet 在 Unix 套接字上模拟 meshnet 本地接口，记录收到的请求。
type fakeMeshnet struct {
	sock string
	reqs []string
	body map[string]string
	code int // 修改类请求返回的状态码（默认 204）
}

func newFakeMeshnet(t *testing.T) *fakeMeshnet {
	dir, err := os.MkdirTemp("/tmp", "mf") // macOS 的 Unix 套接字路径不能太长
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := &fakeMeshnet{sock: filepath.Join(dir, "m.sock"), body: map[string]string{}}
	ln, err := net.Listen("unix", f.sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden", 403) // 与 meshnet 一致：拒绝浏览器请求
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
		f.body[r.URL.Path] = string(b)
		switch r.URL.Path {
		case "/status":
			w.Write([]byte(`{"state":"running","version":"0.7.0"}`))
		case "/login":
			w.Write([]byte(`{"url":"https://mesh.example/auth/x","code":"ABCD"}`))
		case "/messages", "/messages/read":
			w.Write([]byte(`{"messages":[{"id":3,"kind":"notice","title":"t","body":"b","read":false}],"unread":1}`))
		case "/links":
			w.Write([]byte(`{"devices":[],"links":[]}`))
		case "/ping":
			w.Write([]byte(`{"peer":"nas","ip":"10.88.0.2","sent":5,"recv":5,"path":"direct"}`))
		default:
			if f.code != 0 {
				w.WriteHeader(f.code)
				w.Write([]byte(`{"error":"x"}`))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return f
}

func newTestServer(sock string) *webServer {
	return &webServer{prefix: "/app/net-5ibug-mesh", mesh: &meshClient{sock: sock}, lan: func() []string { return []string{"192.168.1.0/24"} }}
}

type reqOpt func(*http.Request)

func admin(r *http.Request) {
	r.Header.Set("X-Trim-Userid", "1000")
	r.Header.Set("X-Trim-Username", "admin")
	r.Header.Set("X-Trim-Isadmin", "true")
}

func normalUser(r *http.Request) {
	r.Header.Set("X-Trim-Userid", "1001")
	r.Header.Set("X-Trim-Isadmin", "false")
}

func fromPage(r *http.Request) { r.Header.Set("X-MeshNet-Request", "1") }

func do(s *webServer, method, path, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, path, rd)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(r)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestRequiresGateway(t *testing.T) {
	s := newTestServer("/nonexistent")
	for _, p := range []string{"/app/net-5ibug-mesh/", "/app/net-5ibug-mesh/api/status", "/api/info"} {
		if w := do(s, "GET", p, ""); w.Code != http.StatusForbidden {
			t.Errorf("%s 没有网关请求头应拒绝，得到 %d", p, w.Code)
		}
	}
}

func TestIndexBase(t *testing.T) {
	s := newTestServer("/nonexistent")
	for _, p := range []string{"/app/net-5ibug-mesh", "/app/net-5ibug-mesh/", "/"} {
		w := do(s, "GET", p, "", normalUser)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `<base href="/app/net-5ibug-mesh/">`) {
			t.Errorf("%s: %d %.200s", p, w.Code, w.Body.String())
		}
	}
	if w := do(s, "GET", "/app/net-5ibug-mesh/app.js", "", normalUser); w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("app.js: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if w := do(s, "GET", "/app/net-5ibug-mesh/../main.go", "", normalUser); w.Code != 404 {
		t.Errorf("路径穿越应 404，得到 %d", w.Code)
	}
}

func TestStatus(t *testing.T) {
	f := newFakeMeshnet(t)
	s := newTestServer(f.sock)
	w := do(s, "GET", "/app/net-5ibug-mesh/api/status", "", normalUser)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"running"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	// 后台服务没运行
	s = newTestServer(filepath.Join(filepath.Dir(f.sock), "none.sock"))
	w = do(s, "GET", "/app/net-5ibug-mesh/api/status", "", normalUser)
	var st map[string]string
	json.Unmarshal(w.Body.Bytes(), &st)
	if w.Code != 200 || st["state"] != "service_down" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestInfo(t *testing.T) {
	s := newTestServer("/nonexistent")
	w := do(s, "GET", "/app/net-5ibug-mesh/api/info", "", admin)
	var info struct {
		Admin bool     `json:"admin"`
		User  string   `json:"user"`
		LAN   []string `json:"lan"`
	}
	json.Unmarshal(w.Body.Bytes(), &info)
	if !info.Admin || info.User != "admin" || len(info.LAN) != 1 {
		t.Fatalf("%s", w.Body.String())
	}
}

func TestControlPermissions(t *testing.T) {
	f := newFakeMeshnet(t)
	s := newTestServer(f.sock)
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/down", "", admin); w.Code != 403 {
		t.Errorf("缺少 X-MeshNet-Request 应拒绝，得到 %d", w.Code)
	}
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/down", "", normalUser, fromPage); w.Code != 403 {
		t.Errorf("非管理员应拒绝，得到 %d", w.Code)
	}
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/down", "", admin, fromPage, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); w.Code != 403 {
		t.Errorf("跨站请求应拒绝，得到 %d", w.Code)
	}
	if len(f.reqs) != 0 {
		t.Fatalf("被拒绝的请求不应转发：%v", f.reqs)
	}
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/down", "", admin, fromPage); w.Code != 200 {
		t.Errorf("管理员断开：%d %s", w.Code, w.Body.String())
	}
	if len(f.reqs) != 1 || f.reqs[0] != "POST /down" {
		t.Fatalf("%v", f.reqs)
	}
	// meshnet 拒绝（operator_uid 不对）时给出可操作的提示
	f.code = 403
	w := do(s, "POST", "/app/net-5ibug-mesh/api/up", "", admin, fromPage)
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "重新启动") {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

func TestLogin(t *testing.T) {
	f := newFakeMeshnet(t)
	s := newTestServer(f.sock)
	w := do(s, "POST", "/app/net-5ibug-mesh/api/login", `{"server":"mesh.example.com/"}`, admin, fromPage)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "ABCD") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if f.body["/login"] != `{"server":"https://mesh.example.com"}` {
		t.Fatalf("转发的内容：%s", f.body["/login"])
	}
	for _, bad := range []string{`{"server":"ftp://x"}`, `{"server":"https://user:pw@x"}`, `{"server":"https://"}`} {
		if w := do(s, "POST", "/app/net-5ibug-mesh/api/login", bad, admin, fromPage); w.Code != 400 {
			t.Errorf("%s 应拒绝，得到 %d", bad, w.Code)
		}
	}
	// 空服务器地址：使用已保存的或默认服务器
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/login", `{"server":""}`, admin, fromPage); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
}

func TestPrefs(t *testing.T) {
	f := newFakeMeshnet(t)
	s := newTestServer(f.sock)
	w := do(s, "POST", "/app/net-5ibug-mesh/api/prefs", `{"advertise_routes":["192.168.1.0/24"," 192.168.1.0/24","10.0.0.0/8"],"accept_routes":false}`, admin, fromPage)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var got map[string]any
	json.Unmarshal([]byte(f.body["/prefs"]), &got)
	if routes, _ := got["advertise_routes"].([]any); len(routes) != 2 || got["accept_routes"] != false {
		t.Fatalf("转发的内容：%s", f.body["/prefs"])
	}
	// 清空网段要发送 []（null 在旧版 meshnet 里表示不修改）
	do(s, "POST", "/app/net-5ibug-mesh/api/prefs", `{"advertise_routes":[]}`, admin, fromPage)
	if f.body["/prefs"] != `{"advertise_routes":[]}` {
		t.Fatalf("清空网段：%s", f.body["/prefs"])
	}
	for _, bad := range []string{`{"advertise_routes":["192.168.1.5/24"]}`, `{"advertise_routes":["abc"]}`, `{}`, `not json`} {
		if w := do(s, "POST", "/app/net-5ibug-mesh/api/prefs", bad, admin, fromPage); w.Code != 400 {
			t.Errorf("%s 应拒绝，得到 %d", bad, w.Code)
		}
	}
}

func TestLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "meshnet.log")
	lg, err := openLog(path, 200, -1)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		lg.Printf("第 %d 行", i)
	}
	lg.Close()
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatal("超过大小上限应轮换日志")
	}
	lines, err := tailFile(path, 2)
	if err != nil || len(lines) != 2 || !strings.HasSuffix(lines[1], "第 19 行") {
		t.Fatalf("%v %q", err, lines)
	}

	s := newTestServer("/nonexistent")
	s.logPath = path
	if w := do(s, "GET", "/app/net-5ibug-mesh/api/log", "", normalUser); w.Code != 403 {
		t.Errorf("非管理员不能看日志，得到 %d", w.Code)
	}
	if w := do(s, "GET", "/app/net-5ibug-mesh/api/log", "", admin); w.Code != 200 || !strings.Contains(w.Body.String(), "第 19 行") {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

func TestSetOperator(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	// 不存在时创建
	if err := setOperator(path, 1234); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"operator_uid": 1234`) {
		t.Fatalf("%s", b)
	}
	// 保留其他字段
	os.WriteFile(path, []byte(`{"server":"https://s","token":"t","private_key":"k","operator_uid":5,"advertise_routes":["192.168.1.0/24"]}`), 0o600)
	if err := setOperator(path, 1234); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	b, _ = os.ReadFile(path)
	json.Unmarshal(b, &m)
	if m["operator_uid"] != float64(1234) || m["token"] != "t" || m["private_key"] != "k" || m["advertise_routes"] == nil {
		t.Fatalf("%s", b)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("权限 %v", st.Mode().Perm())
	}
	// 格式错误时不覆盖
	os.WriteFile(path, []byte(`{broken`), 0o600)
	if err := setOperator(path, 1); err == nil {
		t.Fatal("格式错误应报错")
	}
	if b, _ := os.ReadFile(path); string(b) != `{broken` {
		t.Fatal("不应覆盖格式错误的状态文件")
	}
}

func TestParseRoutes(t *testing.T) {
	got, err := parseRoutes([]string{"", "192.168.1.0/24", "192.168.1.0/24"})
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	if got, _ := parseRoutes(nil); got == nil {
		t.Fatal("空列表应编码为 []")
	}
}

func TestMessagesAndLatency(t *testing.T) {
	f := newFakeMeshnet(t)
	s := newTestServer(f.sock)
	// 只读接口：普通用户也能看
	for _, p := range []string{"messages", "links"} {
		w := do(s, "GET", "/app/net-5ibug-mesh/api/"+p, "", normalUser)
		if w.Code != 200 {
			t.Fatalf("GET %s: %d %s", p, w.Code, w.Body)
		}
	}
	if !strings.Contains(f.reqs[0], "GET /messages") || f.reqs[1] != "GET /links" {
		t.Fatalf("reqs = %v", f.reqs)
	}

	// 标记已读：必须给出具体 ID，空列表（后台服务会当成全部已读）被拒绝
	for _, bad := range []string{`{}`, `{"ids":[]}`, `{"ids":"x"}`} {
		if w := do(s, "POST", "/app/net-5ibug-mesh/api/messages/read", bad, admin, fromPage); w.Code != 400 {
			t.Errorf("read %s: %d", bad, w.Code)
		}
	}
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/messages/read", `{"ids":[3]}`, normalUser, fromPage); w.Code != 403 {
		t.Errorf("普通用户标记已读: %d", w.Code)
	}
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/messages/read", `{"ids":[3,5]}`, admin, fromPage); w.Code != 200 {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	if got := f.body["/messages/read"]; got != `{"ids":[3,5]}` {
		t.Errorf("read body = %s", got)
	}

	// 测延迟：只接受 IP，次数限制在 1~10
	for _, bad := range []string{`{}`, `{"peer":"nas"}`, `{"peer":"10.88.0.2/24"}`} {
		if w := do(s, "POST", "/app/net-5ibug-mesh/api/ping", bad, admin, fromPage); w.Code != 400 {
			t.Errorf("ping %s: %d", bad, w.Code)
		}
	}
	if w := do(s, "POST", "/app/net-5ibug-mesh/api/ping", `{"peer":" 10.88.0.2 ","count":99}`, admin, fromPage); w.Code != 200 || !strings.Contains(w.Body.String(), `"path":"direct"`) {
		t.Fatalf("ping: %d %s", w.Code, w.Body)
	}
	if got := f.body["/ping"]; got != `{"count":10,"peer":"10.88.0.2"}` {
		t.Errorf("ping body = %s", got)
	}
	do(s, "POST", "/app/net-5ibug-mesh/api/ping", `{"peer":"10.88.0.3"}`, admin, fromPage)
	if got := f.body["/ping"]; got != `{"count":5,"peer":"10.88.0.3"}` {
		t.Errorf("ping body = %s", got)
	}
}
