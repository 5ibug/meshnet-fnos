#!/usr/bin/env bash
# 构建 MeshNet 飞牛 fnOS 应用包（.fpk）到 dist/。用法：
#   ./build.sh              x86 和 arm 两个包
#   ./build.sh x86          只打 x86_64 包
#
# 环境变量：
#   MESHNET_SRC      meshnet 源码仓库（默认 ../meshnet）
#   MESHNET_VERSION  打包的 meshnet 版本（默认取 meshnet 仓库 VERSION 文件），从对应的 git tag v<版本> 导出源码编译，
#                    不受仓库工作区里未提交改动的影响
#   PKG_VERSION      应用包版本（默认与 meshnet 版本相同；只改了 fnOS 打包时用 0.6.7-1 这样的版本）
#   FNPACK           飞牛官方打包工具 fnpack 的路径（默认 PATH 里的 fnpack，
#                    或 ~/Library/Caches/meshnet-fnos/fnpack-1.3.4/fnpack）
#   SIGN=1           用开发者证书签名（上传飞牛开发者中心必须签名）。默认使用 fnpack cert import 导入的证书，
#                    也可以用 SIGN_KEY / SIGN_CERT 指定私钥和证书文件。私钥只放在本机，不要放进仓库或 CI
#
# 产物：dist/MeshNet-fnos-<版本>-{x86,arm}.fpk
#   不签名（默认）：只能在应用中心“手动安装”，会提示“未经验证应用”
#   签名（SIGN=1，GitHub Actions 发布 v* 标签时也会签名）：可以上传开发者中心
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$PWD
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

SRC="${MESHNET_SRC:-../meshnet}"
SRC=$(cd "$SRC" && pwd)
MESHNET_VERSION="${MESHNET_VERSION:-$(tr -d '[:space:]' < "$SRC/VERSION")}"
PKG_VERSION="${PKG_VERSION:-$MESHNET_VERSION}"

FNPACK="${FNPACK:-$(command -v fnpack || true)}"
if [[ -z "$FNPACK" && -x "$HOME/Library/Caches/meshnet-fnos/fnpack-1.3.4/fnpack" ]]; then
  FNPACK="$HOME/Library/Caches/meshnet-fnos/fnpack-1.3.4/fnpack"
fi
[[ -n "$FNPACK" ]] || { echo "没有找到 fnpack：从 https://developer.fnnas.com/docs/cli/fnpack 下载，或用 FNPACK=路径 指定" >&2; exit 1; }

sign_args=(--nosign)
if [[ "${SIGN:-}" == 1 ]]; then
  sign_args=()
  if [[ -n "${SIGN_KEY:-}" || -n "${SIGN_CERT:-}" ]]; then
    [[ -f "${SIGN_KEY:-}" && -f "${SIGN_CERT:-}" ]] || { echo "SIGN_KEY 和 SIGN_CERT 要同时指定为存在的文件" >&2; exit 1; }
    sign_args=(--key "$SIGN_KEY" --cert "$SIGN_CERT")
  else
    "$FNPACK" cert status >/dev/null || { echo "没有可用的开发者证书：先运行 fnpack cert import -key developer.key -crt developer.crt" >&2; exit 1; }
  fi
fi

targets=("$@")
[[ ${#targets[@]} -gt 0 ]] || targets=(x86 arm)

# meshnet 源码：从 tag 导出到 dist/src-<版本>
msrc="$ROOT/dist/src-$MESHNET_VERSION"
if [[ ! -f "$msrc/go.mod" ]]; then
  echo "==> 导出 meshnet v$MESHNET_VERSION 源码"
  rm -rf "$msrc" && mkdir -p "$msrc"
  git -C "$SRC" archive "v$MESHNET_VERSION" | tar -x -C "$msrc"
fi

for plat in "${targets[@]}"; do
  case $plat in
    x86) goarch=amd64 ;;
    arm) goarch=arm64 ;;
    *) echo "未知平台：$plat（可选 x86 arm）" >&2; exit 2 ;;
  esac
  echo "==> fnOS $plat（linux/$goarch）"
  stage="$ROOT/dist/stage-$plat"
  rm -rf "$stage" && mkdir -p "$stage"
  # 包源码：package/ 下除模板外的文件
  (cd package && tar --exclude manifest.in --exclude .DS_Store -cf - .) | tar -xf - -C "$stage"
  mkdir -p "$stage/app/bin" "$stage/wizard"
  sed -e "s/@VERSION@/$PKG_VERSION/" -e "s/@PLATFORM@/$plat/" -e "s/@MESHNET_VERSION@/$MESHNET_VERSION/" \
    package/manifest.in > "$stage/manifest"
  cp LICENSE "$stage/LICENSE"

  # meshnet 源码是从 tag 导出的（不是 git 仓库），放在本仓库的 dist/ 下：
  # 不关掉 -buildvcs 的话，Go 会把本仓库的提交号记成 meshnet 的构建来源
  (cd "$msrc" && GOOS=linux GOARCH=$goarch CGO_ENABLED=0 go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=$MESHNET_VERSION" -o "$stage/app/bin/meshnet" ./cmd/meshnet)
  GOOS=linux GOARCH=$goarch CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=$PKG_VERSION" -o "$stage/app/bin/meshnet-fnos" .

  chmod 755 "$stage"/cmd/* "$stage"/app/bin/*
  command -v xattr >/dev/null && xattr -cr "$stage"
  (cd "$stage" && COPYFILE_DISABLE=1 "$FNPACK" build ${sign_args[@]+"${sign_args[@]}"})
  out="$ROOT/dist/MeshNet-fnos-$PKG_VERSION-$plat.fpk"
  mv "$stage"/*.fpk "$out"   # fnpack 以 appname 命名产物
  echo "    $out"
done
