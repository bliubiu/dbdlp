#!/usr/bin/env bash
# dbdlp 发布构建脚本：前端静态导出 -> go:embed 内嵌 -> 交叉编译单文件产物 + SHA256 校验。
#
# 用法（在仓库根目录执行，或任意位置执行均自动定位仓库根）：
#   ./scripts/build-release.sh                        # 默认构建 windows/amd64 linux/amd64
#   ./scripts/build-release.sh linux/amd64 linux/arm64
#
# 产物输出到 build/（已被 .gitignore 忽略）：
#   dbdlp-windows-amd64.exe / dbdlp-linux-amd64 / *.sha256
set -euo pipefail

cd "${BASH_SOURCE[0]%/*}/.."

echo "[1/3] 构建前端静态导出（web/out）..."
(cd web && npm ci && npm run build)
mkdir -p web/out
touch web/out/.gitkeep

targets="${*:-windows/amd64 linux/amd64}"
version="$(cat VERSION 2>/dev/null || echo dev)"

mkdir -p build
for t in $targets; do
  os="${t%%/*}"
  arch="${t##*/}"
  name="dbdlp-${os}-${arch}"
  if [ "$os" = "windows" ]; then
    name="${name}.exe"
  fi
  echo "[2/3] 构建后端单文件（内嵌静态资源）：${name}（版本 ${version}）..."
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w" -o "build/${name}" ./cmd/dbdlp

  echo "[3/3] 生成校验文件 build/${name}.sha256 ..."
  (cd build && sha256sum "${name}" > "${name}.sha256")
done

echo "构建完成，产物见 build/ 目录"
