package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// 守护进程：以 root 运行（fnOS 的 cmd/main 以 run-as=root 启动它）。
//
//   - 以 root 启动 meshnet 后台服务（需要 /dev/net/tun），状态文件放在应用数据目录；
//   - 以应用用户启动网页控制台，监听套接字由本进程创建后传给它（target 目录不一定允许应用用户写）；
//   - 子进程意外退出时自动重启；收到 SIGTERM 时先停止子进程再退出。
//
// 网页控制台能控制 meshnet，是因为状态文件里的 operator_uid 设成了应用用户
// （meshnet 的本地接口允许 root、同一用户和 operator_uid 指定的用户修改设置）。

const (
	readyFile   = "meshnet-fnos.ready" // meshnet 本地接口可用后创建，cmd/main 据此判断启动完成
	logName     = "meshnet.log"
	logMaxSize  = 4 << 20
	stopTimeout = 10 * time.Second
)

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	dest := fs.String("dest", os.Getenv("TRIM_APPDEST"), "应用程序目录（TRIM_APPDEST）")
	varDir := fs.String("var", os.Getenv("TRIM_PKGVAR"), "应用数据目录（TRIM_PKGVAR）")
	userName := fs.String("user", os.Getenv("TRIM_USERNAME"), "网页控制台的运行用户（TRIM_USERNAME）")
	prefix := fs.String("prefix", gatewayPath(envOr("TRIM_APPNAME", appName)), "fnOS 统一网关路径（与 ui/config 的 gatewayPrefix 一致）")
	sock := fs.String("meshnet-sock", "/var/run/meshnet.sock", "meshnet 本地接口")
	fs.Parse(args)
	if *dest == "" || *varDir == "" {
		return errors.New("缺少 --dest / --var（应由 fnOS 的 cmd/main 启动）")
	}
	if os.Geteuid() != 0 {
		return errors.New("需要 root 权限（config/privilege 中应为 run-as=root）")
	}
	detach()
	uid, gid, err := lookupUser(*userName)
	if err != nil {
		return err
	}

	// 这台 NAS 上已经有 meshnet 在运行（例如用命令行 meshnet install 装过系统服务）：两者会抢同一个本地接口和虚拟网卡
	if c, err := net.DialTimeout("unix", *sock, time.Second); err == nil {
		c.Close()
		return errors.New("这台 NAS 上已经有 MeshNet 客户端在运行：可能是旧版 MeshNet 应用（包名 meshnet，请在应用中心卸载），或用命令行安装的系统服务（请运行 sudo meshnet uninstall）。处理后重新启动本应用")
	}

	stateDir := filepath.Join(*varDir, "meshnet")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	// 状态文件含私钥：目录只允许 root 访问（数据目录可能属于应用用户）
	os.Chown(stateDir, 0, 0)
	os.Chmod(stateDir, 0o700)
	statePath := filepath.Join(stateDir, "state.json")
	if err := setOperator(statePath, uid); err != nil {
		return fmt.Errorf("写入状态文件: %w", err)
	}

	lg, err := openLog(filepath.Join(*varDir, logName), logMaxSize, gid)
	if err != nil {
		return fmt.Errorf("打开日志: %w", err)
	}
	defer lg.Close()
	lg.Printf("MeshNet fnOS %s 启动", version)

	ready := filepath.Join(*varDir, readyFile)
	os.Remove(ready)
	defer os.Remove(ready)

	appSock := filepath.Join(*dest, "app.sock")
	os.Remove(appSock)
	ln, err := net.Listen("unix", appSock)
	if err != nil {
		return fmt.Errorf("监听 %s: %w", appSock, err)
	}
	defer os.Remove(appSock)
	// fnOS 网关以哪个用户连接套接字没有文档说明，官方示例用 0666；访问控制由网关登录校验和 X-Trim-Isadmin 完成
	os.Chmod(appSock, 0o666)
	ul := ln.(*net.UnixListener)
	lnFile, err := ul.File()
	if err != nil {
		return err
	}
	ul.SetUnlinkOnClose(false) // 文件描述符已复制给 lnFile（传给网页控制台），关闭 ln 时保留套接字文件
	ul.Close()

	self, err := os.Executable()
	if err != nil {
		return err
	}
	meshnetBin := filepath.Join(*dest, "bin", "meshnet")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var wg sync.WaitGroup
	wg.Add(2)
	go supervise(ctx, &wg, lg, "meshnet", func() *exec.Cmd { return meshnetCmd(meshnetBin, statePath) })
	go supervise(ctx, &wg, lg, "web", func() *exec.Cmd {
		c := exec.Command(self, "web", "--listen-fd", "3", "--prefix", *prefix, "--meshnet-sock", *sock,
			"--log", filepath.Join(*varDir, logName))
		c.ExtraFiles = []*os.File{lnFile}
		c.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=" + *varDir}
		c.SysProcAttr = childAttr(uid, gid)
		return c
	})

	// meshnet 本地接口可用后标记启动完成
	go func() {
		for ctx.Err() == nil {
			if c, err := net.DialTimeout("unix", *sock, time.Second); err == nil {
				c.Close()
				os.WriteFile(ready, []byte(strconv.Itoa(os.Getpid())), 0o644)
				lg.Printf("后台服务已就绪")
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(300 * time.Millisecond):
			}
		}
	}()

	<-ctx.Done()
	lg.Printf("正在停止")
	wg.Wait()
	lg.Printf("已停止")
	return nil
}

// supervise 运行子进程，意外退出后按退避间隔重启，直到 ctx 结束（结束时先发 SIGTERM，超时再强制结束）。
func supervise(ctx context.Context, wg *sync.WaitGroup, lg *logFile, name string, build func() *exec.Cmd) {
	defer wg.Done()
	out := lg.prefixWriter(name)
	defer out.Close()
	backoff := time.Second
	for ctx.Err() == nil {
		cmd := build()
		cmd.Stdout, cmd.Stderr = out, out
		started := time.Now()
		code := -1
		if err := cmd.Start(); err != nil {
			lg.Printf("%s 启动失败: %v", name, err)
		} else {
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				code = cmd.ProcessState.ExitCode()
				lg.Printf("%s 已退出（%v）", name, exitText(err))
			case <-ctx.Done():
				cmd.Process.Signal(syscall.SIGTERM)
				select {
				case <-done:
				case <-time.After(stopTimeout):
					lg.Printf("%s 没有在 %v 内退出，强制结束", name, stopTimeout)
					cmd.Process.Kill()
					<-done
				}
				return
			}
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		wait := backoff
		if code == 75 { // meshnet 安装了新版本后以 75 退出，立即重启
			wait = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// meshnetCmd 返回运行 meshnet 后台服务的命令（root）。
// MESHNET_OS=fnos 让 meshnet 向服务器上报系统为飞牛 fnOS（网页上显示 NAS 图标）；
// 不认识这个变量的旧版 meshnet 会忽略它。其他环境变量原样保留。
func meshnetCmd(bin, statePath string) *exec.Cmd {
	c := exec.Command(bin, "up", "--service", "--state", statePath)
	c.Env = append(os.Environ(), "MESHNET_OS=fnos")
	c.SysProcAttr = childAttr(-1, -1)
	return c
}

func exitText(err error) string {
	if err == nil {
		return "正常退出"
	}
	return err.Error()
}

// lookupUser 返回应用用户的 uid / gid；没有指定用户时用 TRIM_UID / TRIM_GID。
func lookupUser(name string) (uid, gid int, err error) {
	if name != "" {
		if u, err := user.Lookup(name); err == nil {
			uid, _ = strconv.Atoi(u.Uid)
			gid, _ = strconv.Atoi(u.Gid)
		}
	}
	if uid == 0 {
		uid, _ = strconv.Atoi(os.Getenv("TRIM_UID"))
		gid, _ = strconv.Atoi(os.Getenv("TRIM_GID"))
	}
	if uid <= 0 || gid <= 0 {
		// 没有应用用户（run-as=root 时系统可能不创建）：退回 nobody，仍然不以 root 运行网页控制台
		if u, err := user.Lookup("nobody"); err == nil {
			uid, _ = strconv.Atoi(u.Uid)
			gid, _ = strconv.Atoi(u.Gid)
		}
	}
	if uid <= 0 || gid <= 0 {
		return 0, 0, fmt.Errorf("找不到应用用户 %q（网页控制台不以 root 运行）", name)
	}
	return uid, gid, nil
}

// setOperator 把状态文件中的 operator_uid 设为 uid，其他字段原样保留。
// 状态文件不存在时创建一个只含 operator_uid 的文件（meshnet 会当作未登录）。
func setOperator(path string, uid int) error {
	m := map[string]json.RawMessage{}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("%s 格式错误: %w", path, err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	want := strconv.Itoa(uid)
	if string(m["operator_uid"]) == want {
		return nil
	}
	m["operator_uid"] = json.RawMessage(want)
	b, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
