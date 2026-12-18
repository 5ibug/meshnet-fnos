<div align="center">

<img src="docs/images/logo.svg" width="88" alt="MeshNet">

# MeshNet for 飞牛 fnOS

**让飞牛 NAS 加入 MeshNet 私有组网：在外面也能用虚拟 IP 访问家里的 NAS 和局域网**

[![版本](https://img.shields.io/github/v/release/5ibug/meshnet-fnos?label=%E7%89%88%E6%9C%AC&color=2859ed)](https://github.com/5ibug/meshnet-fnos/releases/latest) [![构建](https://github.com/5ibug/meshnet-fnos/actions/workflows/build.yml/badge.svg)](https://github.com/5ibug/meshnet-fnos/actions/workflows/build.yml) [![许可证](https://img.shields.io/github/license/5ibug/meshnet-fnos?label=%E8%AE%B8%E5%8F%AF%E8%AF%81)](LICENSE) [![fnOS](https://img.shields.io/badge/fnOS-1.1.3100%2B-555)](#安装)

[官网](https://mesh.5ibug.net) · [下载](#下载) · [主仓库](https://github.com/5ibug/meshnet) · [问题反馈](https://github.com/5ibug/meshnet/issues)

<img src="docs/images/connected.png" alt="MeshNet fnOS 应用：本机状态、子网路由和设备列表" width="900">

</div>

## 简介

这是 [MeshNet](https://github.com/5ibug/meshnet) 的飞牛 fnOS 应用。在 NAS 上安装并登录后，NAS 就和你的电脑、手机在同一个私有网络里：

- 每台设备都有固定的虚拟 IP（默认 `10.88.x.x`）和域名（`设备名.mesh`）。
- 在任何网络下都能直接访问 NAS 上的服务，例如 `http://10.88.0.5:5666`。
- 不需要公网 IP，也不需要在路由器上做端口转发。能直连就直连，连不上自动经服务器中继，全程 WireGuard 加密。

## 功能

| 功能 | 说明 |
|---|---|
| **在 fnOS 桌面管理** | 登录、连接、断开、注销都在 MeshNet 窗口里完成。登录时在浏览器里批准设备，不需要在 NAS 上输入密码 |
| **子网路由** | 一键把 NAS 所在的局域网共享给其他设备，在外面也能访问家里的路由器、打印机、摄像头 |
| **设备列表** | 每台设备是局域网直连、直连还是中继，以及延迟和流量 |
| **延迟检测** | 实时测本机到每台设备的延迟、丢包和连接方式；也能查看其他设备之间的连接情况 |
| **消息中心** | 查看服务器公告，重要公告会弹窗提醒 |
| **问题反馈** | 右上角直接打开 [Issues](https://github.com/5ibug/meshnet/issues) |
| **运行日志** | NAS 管理员可以在窗口里查看后台服务日志，方便排查 |
| **权限隔离** | 修改设置需要 NAS 管理员；网页控制台以普通应用用户运行，只有创建虚拟网卡的后台服务以 root 运行 |

## 截图

<table>
  <tr>
    <td width="50%"><img src="docs/images/login.png" alt="登录"></td>
    <td width="50%"><img src="docs/images/authorize.png" alt="在浏览器中批准"></td>
  </tr>
  <tr>
    <td align="center">登录：填写服务器地址</td>
    <td align="center">在浏览器中核对授权码并批准这台 NAS</td>
  </tr>
  <tr>
    <td><img src="docs/images/latency.png" alt="延迟检测"></td>
    <td><img src="docs/images/messages.png" alt="消息中心"></td>
  </tr>
  <tr>
    <td align="center">延迟检测：本机到各设备，以及其他设备之间</td>
    <td align="center">消息中心</td>
  </tr>
</table>

## 下载

| NAS 处理器 | 安装包 |
|---|---|
| Intel / AMD（x86_64） | [MeshNet-fnos-x86.fpk](https://mesh.5ibug.net/download/latest/fnos-x86) |
| ARM（aarch64） | [MeshNet-fnos-arm.fpk](https://mesh.5ibug.net/download/latest/fnos-arm) |

上面的链接从官网下载最新版本。也可以在 [Releases](https://github.com/5ibug/meshnet-fnos/releases) 下载，那里附有 SHA256 校验值。安装包都带飞牛开发者签名。

## 安装

**系统要求**：fnOS 1.1.3100 或更新版本。

1. 用 NAS **管理员**账号登录 fnOS，打开**应用中心**，进入**手动安装**，选择下载好的 `.fpk` 文件。
2. 如果提示“未经验证应用”，确认后继续安装。原因见下面的“常见问题”。
3. 打开 fnOS 桌面上的 **MeshNet**，点**登录**，再点**打开授权页面**。在 MeshNet 网页上登录账号，核对授权码后批准这台 NAS。还没有账号的话，可以在授权页面上注册。
4. 状态变成**已连接**后，在其他设备上安装 MeshNet 客户端并登录同一个账号，就可以用虚拟 IP 或 `设备名.mesh` 访问 NAS 了。

**升级**：下载新版本的 `.fpk`，在应用中心手动安装即可，登录状态会保留。请不要在 NAS 上运行 `meshnet update`。

完整的安装、验证和排查步骤见 [docs/安装与验证.md](docs/安装与验证.md)。

## 子网路由

子网路由让其他设备经这台 NAS 访问家里的整个局域网，局域网里的设备不需要安装 MeshNet。

1. 在 MeshNet 窗口的“子网路由”卡片里，点自动识别出的局域网网段（如 `192.168.1.0/24`），然后点**保存**。
2. 到 MeshNet 网页控制台的设备列表里点**批准转发**。批准后网段显示为“已生效”。
3. 其他设备会自动添加路由，之后可以直接访问 `192.168.1.x`。

<p align="center"><img src="docs/images/devices.png" alt="子网路由与设备列表" width="800"></p>

转发在 MeshNet 内部的用户态网络栈完成，不需要改动 NAS 的 IP 转发或防火墙设置。勾选“使用其他设备转发的网段”后，NAS 也能访问其他设备共享的局域网。

## 延迟检测与消息中心

**延迟检测**（0.7.0 起）：
- 设备列表里点在线设备旁的**测延迟**，结果显示在该设备那一行：平均延迟、丢包和连接方式（局域网直连、直连或中继）。
- 右上角**延迟检测**页面分两部分：
  - “本机到其他设备”：逐台实时检测。
  - “其他设备之间”：各设备定期上报的连接情况，会标出上报时间。
- 测延迟需要 NAS 管理员权限，并且 MeshNet 处于已连接状态。

**消息中心**（0.7.0 起）：
- 右上角**消息**旁的数字是未读公告数。打开消息中心后，普通公告会标为已读。
- 重要公告会自动弹窗，点**知道了**后才算已读，每台设备只弹一次。

## 常见问题

**为什么只能手动安装，不能在应用中心搜索到？**
- 组网需要创建虚拟网卡，后台服务必须以 root 运行。
- 飞牛规定这类应用不能上架应用中心，所以只提供手动安装的安装包。

**会不会和命令行版 MeshNet 冲突？**
- 会。如果之前在 NAS 上用 `meshnet install` 装过系统服务，先运行 `sudo meshnet uninstall` 卸载它，再启动本应用。

**之前装过旧版？**
- 早期的安装包（0.6.7，以及 2026-12-15 重新发布之前下载的 0.6.8）包名是 `meshnet`，现在改为 `net.5ibug.mesh`，fnOS 会把它当成另一个应用。请先在应用中心卸载旧的 MeshNet，再安装新版，然后重新登录。
- 2026-12-15 傍晚修复之前下载的 0.6.8 打开会提示 404。版本号相同不能覆盖升级，请卸载后安装新版。

**卸载后设备还在网页控制台里？**
- 卸载不会自动注销设备。可以先在 MeshNet 窗口里点**注销**再卸载，也可以卸载后到网页控制台删除这台设备。

**用普通用户 `ping` 提示没有权限？**
- fnOS 的 ping 只允许 root 使用，与 MeshNet 无关。可以用 `sudo ping`，或者直接在 MeshNet 窗口里点**测延迟**。详见 [docs/安装与验证.md](docs/安装与验证.md)。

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

## 从源码编译和打包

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
- 只改了打包内容时，用 `PKG_VERSION=0.7.0-1` 指定应用包版本。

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

- 发布新版本：`git tag v0.7.0 && git push origin v0.7.0`。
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
| `docs/` | 安装与验证说明、截图 |

应用包名（manifest 的 `appname`）是 `net.5ibug.mesh`，与飞牛开发者中心的注册包名一致，不能修改。

## 与主仓库的关系

- [5ibug/meshnet](https://github.com/5ibug/meshnet) 是 MeshNet 的主仓库，包含 Go 核心、各平台客户端和服务端。本仓库只负责飞牛 fnOS 的打包和网页控制台。
- 安装包里的 `meshnet` 由主仓库对应 tag 的源码编译，不做修改。本仓库的版本号与内置的 MeshNet 版本一致。
- 网页控制台只调用 `meshnet` 后台服务的本地接口（`/var/run/meshnet.sock`），不直接连接服务器。
- 联网、打洞、中继、子网路由等功能的问题，请到主仓库的 [Issues](https://github.com/5ibug/meshnet/issues) 反馈。

## 许可证

本项目以 [GNU General Public License v3.0](LICENSE) 发布，与 MeshNet 相同。
