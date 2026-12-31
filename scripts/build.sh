#!/usr/bin/env bash
# QueryNest 一键构建：先构建前端（产物写入 backend/internal/web/dist 并通过 go:embed 打包），
# 再交叉编译各平台单文件可执行程序到 dist/。
#
# 用法：
#   ./scripts/build.sh                       # 构建前端 + 全部目标平台
#   VERSION=1.2.0 ./scripts/build.sh         # 指定版本号（写入程序 version）
#   SKIP_FRONTEND=1 ./scripts/build.sh       # 仅重新编译 Go（复用已有前端产物）
#   TARGETS="darwin/arm64 linux/amd64" ./scripts/build.sh   # 只构建指定平台
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:-0.1.0}"
OUT_DIR="${OUT_DIR:-$ROOT/dist}"
SKIP_FRONTEND="${SKIP_FRONTEND:-0}"
TARGETS="${TARGETS:-darwin/arm64 darwin/amd64 windows/amd64 linux/amd64 linux/arm64}"

if [ "$SKIP_FRONTEND" != "1" ]; then
  echo "==> 构建前端"
  cd "$ROOT/frontend"
  if command -v pnpm >/dev/null 2>&1; then
    [ -d node_modules ] || pnpm install
    pnpm build
  else
    [ -d node_modules ] || npm ci
    npm run build
  fi
else
  echo "==> 跳过前端构建（SKIP_FRONTEND=1）"
fi

echo "==> 构建 Go 单文件可执行程序（版本 ${VERSION}，CGO_ENABLED=0）"
cd "$ROOT/backend"
mkdir -p "$OUT_DIR"
for target in $TARGETS; do
  os="${target%/*}"
  arch="${target#*/}"
  ext=""
  [ "$os" = "windows" ] && ext=".exe"
  out="$OUT_DIR/querynest-${os}-${arch}${ext}"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" -o "$out" .
  echo "    -> $out"
done

echo "完成。产物位于 $OUT_DIR"
