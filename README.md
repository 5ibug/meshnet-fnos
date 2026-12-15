# MeshNet for 飞牛 fnOS

这个应用让飞牛 fnOS NAS 加入 [MeshNet](https://github.com/5ibug/meshnet) 虚拟组网：

- 在外面也能用虚拟 IP 访问 NAS。
- 可以把 NAS 设为子网路由，从外面访问家里的局域网。

装好后在 fnOS 桌面打开 MeshNet，就能登录、查看设备和设置子网路由。

安装和验证步骤见 [docs/安装与验证.md](docs/安装与验证.md)。

## 工作方式

```
fnOS 应用中心 ──cmd/main start（root）──▶ meshnet-fnos run（守护进程，root）
                                          ├─ meshnet up --service --state var/meshnet/state.json   （root：虚拟网卡）
                                          └─ meshnet-fnos web（应用用户 meshnet）
fnOS 桌面 ──/app/meshnet（统一网关，校验 NAS 登录）──▶ target/app.sock ──▶ meshnet-fnos web
                                                                       └──▶ /var/run/meshnet.sock（meshnet 本地接口）
```

**meshnet**
- 使用官方 Linux 客户端，由构建脚本从 meshnet 仓库对应版本的 tag 编译，不做任何修改。
- 状态文件放在应用数据目录，只有 root 能读。

**meshnet-fnos run**
- 由 `cmd/main` 启动。
- 子进程意外退出时自动重启。
- 停止时先结束子进程再退出。
- 把状态文件里的 `operator_uid` 设为应用用户，网页控制台因此不需要 root 也能控制 meshnet。

**meshnet-fnos web**
- 网页控制台，界面文件内嵌在程序里。
- 只接受经 fnOS 网关转发的请求，也就是带 `X-Trim-Userid` 的请求。
- 修改类操作要求 NAS 管理员，并带有防跨站请求伪造的请求头。

**子网路由**
- 转发在 meshnet 内部的用户态协议栈里完成。
- 不需要改 NAS 的 IP 转发或防火墙。

**不能上架应用中心**
- 飞牛规定常驻 root 的应用不能上架。
- 组网必须以 root 运行，所以只能在应用中心“手动安装”。

## 构建

需要：

- Go 1.24 或更新版本。
- 同级目录下的 meshnet 仓库（`../meshnet`）。
- 飞牛官方打包工具 [fnpack](https://developer.fnnas.com/docs/cli/fnpack)。

```bash
./build.sh            # dist/MeshNet-fnos-<版本>-x86.fpk 和 -arm.fpk
./build.sh x86        # 只打 x86_64
go test ./...
```

- 版本默认取 meshnet 仓库的 `VERSION`，并编译对应 tag 的源码。
- 只改了打包内容时，用 `PKG_VERSION=0.6.7-1 ./build.sh` 指定应用包版本。
- 打出的包没有签名。

本机调试网页控制台的步骤：

1. 先运行一个 meshnet 或模拟程序，监听在某个 Unix 套接字上。
2. 再启动网页控制台：

   ```bash
   go run . web --listen 127.0.0.1:18098 --meshnet-sock /path/to/meshnet.sock --insecure-no-gateway-auth
   ```

## 目录

| 路径 | 内容 |
|---|---|
| `main.go` `run*.go` `web.go` `logfile.go` | meshnet-fnos 程序 |
| `web/` | 网页控制台（原生 HTML/CSS/JS） |
| `package/` | fnOS 应用包源码：`manifest.in`、`cmd/`、`config/`、`app/ui/`、图标 |
| `build.sh` | 构建脚本 |

## 许可

GPL-3.0，与 MeshNet 相同。
