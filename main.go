// meshnet-fnos 是 MeshNet 飞牛 fnOS 应用的辅助程序：
//
//	meshnet-fnos run   守护进程（root）：启动并看护 meshnet 后台服务和网页控制台
//	meshnet-fnos web   网页控制台（应用用户）：经 fnOS 统一网关提供界面，转发到 meshnet 本地接口
//
// 由 cmd/main 启动，一般不需要手动运行。
package main

import (
	"fmt"
	"os"
	"strings"
)

// appName 是 fnOS 应用包名（manifest 的 appname，与开发者中心的注册包名一致，注册后不能修改）。
const appName = "net.5ibug.mesh"

// gatewayPath 是应用在 fnOS 统一网关上的路径。fnOS 只接受以 "/app/" 加上
// 把点号换成短横线的包名开头的 gatewayPrefix（应用中心 validateSocketPrefix），
// 否则不注册网关路由，打开应用时网关返回 404。net.5ibug.mesh → /app/net-5ibug-mesh。
func gatewayPath(name string) string {
	return "/app/" + strings.ReplaceAll(name, ".", "-")
}

// version 由 build.sh 通过 -ldflags "-X main.version=..." 写入。
var version = "dev"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: meshnet-fnos run|web|version [参数]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "web":
		err = cmdWeb(os.Args[2:])
	case "version", "--version":
		fmt.Println(version)
	default:
		fmt.Fprintln(os.Stderr, "未知命令:", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

// envOr 返回环境变量 k 的值，为空时返回 def。
func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
