# QueryNest Windows 构建脚本：构建前端并编译单文件 exe。
# 用法（PowerShell，项目根目录）：  .\scripts\build.ps1            # 构建当前平台
#                                  .\scripts\build.ps1 -Version 1.2.0
param(
  [string]$Version = "0.1.0",
  [switch]$SkipFrontend
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot

if (-not $SkipFrontend) {
  Write-Host "==> 构建前端"
  Push-Location (Join-Path $Root "frontend")
  if (-not (Test-Path "node_modules")) {
    if (Get-Command pnpm -ErrorAction SilentlyContinue) { pnpm install } else { npm ci }
  }
  if (Get-Command pnpm -ErrorAction SilentlyContinue) { pnpm build } else { npm run build }
  Pop-Location
}

Write-Host "==> 构建 Go 单文件可执行程序（版本 $Version）"
Push-Location (Join-Path $Root "backend")
$OutDir = Join-Path $Root "dist"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w -X main.version=$Version" -o (Join-Path $OutDir "querynest-windows-amd64.exe") .
Pop-Location
Write-Host "完成：dist\querynest-windows-amd64.exe"
