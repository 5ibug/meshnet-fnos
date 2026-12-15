package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSupervise(t *testing.T) {
	dir := t.TempDir()
	lg, err := openLog(filepath.Join(dir, "log"), 1<<20, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer lg.Close()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	// 立即退出的子进程会被重启
	counter := filepath.Join(dir, "count")
	wg.Add(1)
	go supervise(ctx, &wg, lg, "flaky", func() *exec.Cmd {
		return exec.Command("sh", "-c", "echo run >> "+counter+"; echo 输出一行; exit 1")
	})
	// 长期运行的子进程在结束时收到 SIGTERM
	marker := filepath.Join(dir, "term")
	wg.Add(1)
	go supervise(ctx, &wg, lg, "long", func() *exec.Cmd {
		return exec.Command("sh", "-c", "trap 'echo term > "+marker+"; exit 0' TERM; while :; do sleep 0.1; done")
	})

	time.Sleep(1600 * time.Millisecond) // 第一次重启在 1 秒后
	cancel()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("停止超时")
	}
	b, _ := os.ReadFile(counter)
	if n := strings.Count(string(b), "run"); n < 2 {
		t.Errorf("应重启过，运行了 %d 次", n)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("长期运行的子进程没有收到 SIGTERM")
	}
	lg.Close()
	log, _ := os.ReadFile(filepath.Join(dir, "log"))
	if !strings.Contains(string(log), "[flaky] 输出一行") || !strings.Contains(string(log), "flaky 已退出") {
		t.Errorf("日志：%s", log)
	}
}

func TestMeshnetCmd(t *testing.T) {
	t.Setenv("TRIM_APPNAME", "net.5ibug.mesh")
	c := meshnetCmd("/var/apps/net.5ibug.mesh/target/bin/meshnet", "/var/apps/net.5ibug.mesh/var/meshnet/state.json")
	want := []string{"/var/apps/net.5ibug.mesh/target/bin/meshnet", "up", "--service", "--state", "/var/apps/net.5ibug.mesh/var/meshnet/state.json"}
	if !slices.Equal(c.Args, want) {
		t.Errorf("参数：%q", c.Args)
	}
	if !slices.Contains(c.Env, "MESHNET_OS=fnos") {
		t.Error("没有设置 MESHNET_OS=fnos")
	}
	if !slices.Contains(c.Env, "TRIM_APPNAME=net.5ibug.mesh") || len(c.Env) != len(os.Environ())+1 {
		t.Error("应保留原有的环境变量")
	}
}

func TestGatewayPath(t *testing.T) {
	// fnOS 应用中心只接受以 "/app/"+点号换成短横线的包名 开头的网关路径
	if got := gatewayPath(appName); got != "/app/net-5ibug-mesh" {
		t.Fatalf("gatewayPath(%q) = %q", appName, got)
	}
	cfg, err := os.ReadFile("package/app/ui/config")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"gatewayPrefix": "`, `"url": "`} {
		if !strings.Contains(string(cfg), key+gatewayPath(appName)+`"`) {
			t.Errorf("package/app/ui/config 的 %s 应为 %s", strings.Trim(key, `": `), gatewayPath(appName))
		}
	}
}
