#!/usr/bin/env bash
# 本地开发：同时启动 Go 后端（18080，不自动打开浏览器）与 Vite 前端开发服务器（5173）。
# 访问 http://127.0.0.1:5173/ ，Vite 会把 /api 代理到后端。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# 开发模式固定令牌，使 Vite 注入到首页的令牌与后端一致（生产环境始终为随机令牌）。
export QUERYNEST_TOKEN="${QUERYNEST_TOKEN:-querynest-dev-token-local}"

( cd "$ROOT/backend" && QUERYNEST_TOKEN="$QUERYNEST_TOKEN" go run . -no-browser -port 18080 -data-dir "$ROOT/.dev-data" ) &
BACKEND_PID=$!
cleanup() { kill "$BACKEND_PID" 2>/dev/null || true; }
trap cleanup EXIT INT TERM

cd "$ROOT/frontend"
if [ ! -d node_modules ]; then
  if command -v pnpm >/dev/null 2>&1; then pnpm install; else npm ci; fi
fi
if command -v pnpm >/dev/null 2>&1; then
  QUERYNEST_TOKEN="$QUERYNEST_TOKEN" pnpm dev
else
  QUERYNEST_TOKEN="$QUERYNEST_TOKEN" npm run dev
fi
