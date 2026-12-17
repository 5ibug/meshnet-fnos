# MeshNet for 飞牛 fnOS

[![构建](https://github.com/5ibug/meshnet-fnos/actions/workflows/build.yml/badge.svg)](https://github.com/5ibug/meshnet-fnos/actions/workflows/build.yml)
[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](LICENSE)

这是 [MeshNet](https://github.com/5ibug/meshnet) 的飞牛私有云 fnOS 应用。在 fnOS 上安装后，NAS 就加入了你的 MeshNet 虚拟组网：

- **在外面也能访问 NAS**：手机、笔记本在任何网络下，都能用虚拟 IP（10.88.x.x）直接访问家里的 NAS，不需要公网 IP，也不需要端口转发。
- **访问整个家庭局域网**：把 NAS 设为子网路由后，在外面也能访问家里的路由器、打印机、摄像头等设备。
- **在 fnOS 桌面上管理**：
  - 登录：在浏览器里批准设备即可，不需要在 NAS 上输入密码。
  - 查看每台设备是点对点直连还是经服务器中继，以及延迟和流量。
  - 一键申请子网路由。
  - 延迟检测：实时测本机到每台设备的延迟、丢包和连接方式，也能查看其他设备之间的连接情况。
  - 消息中心：查看 MeshNet 服务器发布的公告，重要公告会弹窗提醒。
  - 问题反馈：右上角“问题反馈”直接打开 [Issues](https://github.com/5ibug/meshnet/issues)。

## 下载

在 [Releases](https://github.com/5ibug/meshnet-fnos/releases) 下载与 NAS 处理器对应的安装包：

| NAS 处理器 | 安装包 |
|---|---|
| Intel / AMD（x86_64） | `MeshNet-fnos-<版本>-x86.fpk` |
| ARM（aarch64） | `MeshNet-fnos-<版本>-arm.fpk` |

## 安装

1. 用 NAS **管理员**账号登录 fnOS，打开**应用中心**，进入**手动安装**，选择下载好的 `.fpk` 文件。
2. 系统会提示“未经验证应用”，确认后继续安装。原因见下面的“常见问题”。
3. 打开 fnOS 桌面上的 **MeshNet**，点**登录**，再点**打开授权页面**。在 MeshNet 网页上登录账号并批准这台 NAS。还没有账号的话，可以在授权页面上注册。
4. 状态变成**已连接**后，在其他设备上安装 MeshNet 客户端并登录同一个账号，就可以用虚拟 IP 访问 NAS 了。

**开启子网路由**：

1. 在 MeshNet 窗口的“子网路由”卡片里，点自动识别出的局域网网段，然后点**保存**。
2. 到 MeshNet 网页控制台批准这个网段。

转发在 MeshNet 内部完成，不需要改动 NAS 的 IP 转发或防火墙设置。

**延迟检测**（0.7.0 起）：
- 设备列表里点在线设备旁的**测延迟**，结果显示在该设备那一行：平均延迟、丢包和连接方式（局域网直连、直连或中继）。
- 右上角**延迟检测**页面分两部分：
  - “本机到其他设备”：逐台实时检测。
  - “其他设备之间”：各设备定期上报的连接情况，会标出上报时间。
- 测延迟需要 NAS 管理员权限，并且 MeshNet 处于已连接状态。

**消息中心**（0.7.0 起）：
- 右上角**消息**旁的数字是未读公告数。打开消息中心后，普通公告会标为已读。
- 重要公告会自动弹窗，点**知道了**后才算已读，每台设备只弹一次。

完整的安装、验证和排查步骤见 [docs/安装与验证.md](docs/安装与验证.md)。

**系统要求**：fnOS 1.1.3100 或更新版本。

## 常见问题

**为什么只能手动安装，不能在应用中心搜索到？**
- 组网需要创建虚拟网卡，后台服务必须以 root 运行。
- 飞牛规定这类应用不能上架应用中心，所以只提供手动安装的安装包。

**会不会和命令行版 MeshNet 冲突？**
- 会。如果之前在 NAS 上用 `meshnet install` 装过系统服务，先运行下面的命令卸载它，再启动本应用：
  ```bash
  sudo meshnet uninstall
  ```

**之前装过旧版？**
- 早期的安装包（0.6.7，以及 2026-12-15 重新发布之前下载的 0.6.8）包名是 `meshnet`，现在改为 `net.5ibug.mesh`，fnOS 会把它当成另一个应用。
- 请先在应用中心卸载旧的 MeshNet，再安装新版，然后重新登录。
- 2026-12-15 傍晚修复之前下载的 0.6.8（包名已是 `net.5ibug.mesh`）打开会提示 404。版本号相同不能覆盖升级，请卸载后安装最新下载的包。

**怎么升级？**
- 下载新版本的 `.fpk`，在应用中心手动安装即可，登录状态会保留。
- 请不要在 NAS 上运行 `meshnet update`。

**卸载后设备还在网页控制台里？**
- 卸载不会自动注销设备。可以先在 MeshNet 窗口里点**注销**再卸载，也可以卸载后到网页控制台删除这台设备。

## 工作原理

```
应用中心 ── cmd/main（root）──▶ meshnet-fnos run（守护进程，root）
                                 ├─ meshnet up --service     MeshNet 官方 Linux 客户端（root：创建虚拟网卡）
                                 └─ meshnet-fnos web         网页控制台（以应用用户运行，不是 root）

fnOS 桌面 ── /app/net-5ibug-mesh（fnOS 统一网关，校验 NAS 登录）──▶ app.sock ──▶ meshnet-fnos web
                                                                      └──▶ /var/run/meshnet.sock（MeshNet 本地接口）
```

**meshnet**
- 安装包内的 `meshnet` 由 MeshNet 对应版本的源码编译，没有任何修改。
- 状态文件（含设备私钥）保存在 `/var/apps/net.5ibug.mesh/var/meshnet/`，只有 root 能读。

**meshnet-fnos run**
- 看护两个子进程，意外退出时自动重启。
- 停止应用时，meshnet 会清理虚拟网卡和路由。

**meshnet-fnos web**
- 只接受经 fnOS 网关转发、已登录 NAS 的请求。
- 修改设置要求 NAS 管理员，并带有防跨站请求伪造的检查。

## 从源码构建

需要：

- Go。
- [MeshNet 源码](https://github.com/5ibug/meshnet)，放在同级目录 `../meshnet`，或用 `MESHNET_SRC` 指定。
- 飞牛官方打包工具 [fnpack](https://developer.fnnas.com/docs/cli/fnpack)，放在 PATH 里，或用 `FNPACK` 指定。

```bash
./build.sh            # dist/MeshNet-fnos-<版本>-x86.fpk 和 -arm.fpk
./build.sh x86        # 只打 x86_64
SIGN=1 ./build.sh     # 用开发者证书签名（上传飞牛开发者中心需要）
go test ./...
```

**签名**
- 本机签名前先导入一次开发者证书：`fnpack cert import -key developer.key -crt developer.crt`。
- 也可以用 `SIGN_KEY` / `SIGN_CERT` 直接指定私钥和证书文件。
- 私钥不要提交到仓库。
- 校验签名包：`scripts/verify-signature.sh dist/*.fpk`。

**版本**
- 默认打包 MeshNet 仓库 `VERSION` 文件里的版本，从对应的 tag `v<版本>` 导出源码编译。
- 可以用 `MESHNET_VERSION` 指定 MeshNet 版本。
- 只改了打包内容时，用 `PKG_VERSION=0.6.7-1` 指定应用包版本。

**本机调试网页控制台**：

```bash
go run . web --listen 127.0.0.1:18098 --meshnet-sock /path/to/meshnet.sock --insecure-no-gateway-auth
```

### 自动打包

GitHub Actions（[.github/workflows/build.yml](.github/workflows/build.yml)）会在以下情况运行：

| 触发 | 结果 |
|---|---|
| 推送到 main、Pull Request | 测试并打包，安装包作为构建产物保留 7 天 |
| 手动运行（Actions → 构建 → Run workflow） | 同上，可以指定 MeshNet 版本 |
| 推送 tag `v<版本>` | 用开发者证书签名打包，校验签名后发布到 Releases，附 SHA256 校验值 |

- 发布新版本：`git tag v0.6.7 && git push origin v0.6.7`。
- tag 去掉结尾的 `-N`，就是要打包的 MeshNet 版本。
- fnpack 从飞牛官方地址下载，并校验 SHA256。
- 签名用的私钥和证书保存在 GitHub 环境 `fnos-signing` 的 Secrets（`FNOS_SIGN_KEY`、`FNOS_SIGN_CERT`）里。这个环境只允许 `v*` tag 的运行使用；推送 main 和 Pull Request 打的是未签名包，拿不到私钥。
- 签名后会检查证书指纹是否与工作流里的 `FNOS_CERT_SHA256` 一致。更换证书时，要同时更新 Secrets 和这个值。

## 目录

| 路径 | 内容 |
|---|---|
| `main.go` `run*.go` `web.go` `logfile.go` | meshnet-fnos 程序 |
| `web/` | 网页控制台（原生 HTML / CSS / JS，编译进程序） |
| `package/` | fnOS 应用包源码：`manifest.in`、`cmd/` 启停脚本、`config/`、`app/ui/` 桌面入口、图标 |
| `build.sh` | 构建脚本 |
| `docs/` | 安装与验证说明 |

应用包名（manifest 的 `appname`）是 `net.5ibug.mesh`，与飞牛开发者中心的注册包名一致，不能修改。

## 许可

本项目以 [GNU General Public License v3.0](LICENSE) 发布，与 MeshNet 相同。
