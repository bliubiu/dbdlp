# dbdlp 发布构建脚本（PowerShell 版）：前端静态导出 -> go:embed 内嵌 -> 交叉编译单文件产物 + SHA256 校验。
#
# 用法（在 PowerShell 中执行，任意位置执行均自动定位仓库根）：
#   .\scripts\build-release.ps1                          # 默认构建 windows/amd64 linux/amd64
#   .\scripts\build-release.ps1 -Targets linux/amd64,linux/arm64
#   .\scripts\build-release.ps1 -SkipFrontend            # 复用已有 web/out，仅编译后端
#
# 产物输出到 build/（已被 .gitignore 忽略）：
#   dbdlp-windows-amd64.exe / dbdlp-linux-amd64 / *.sha256
param(
    [string[]]$Targets = @('windows/amd64', 'linux/amd64'),
    [switch]$SkipFrontend
)

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

if (-not $SkipFrontend) {
    Write-Host "[1/3] 构建前端静态导出（web/out）..."
    Push-Location (Join-Path $repoRoot 'web')
    try {
        npm ci
        if ($LASTEXITCODE -ne 0) { throw 'npm ci 失败' }
        npm run build
        if ($LASTEXITCODE -ne 0) { throw '前端构建失败' }
    }
    finally {
        Pop-Location
    }
}
else {
    Write-Host "[1/3] 跳过前端构建（复用已有 web/out）"
}
New-Item -ItemType Directory -Force -Path (Join-Path $repoRoot 'web\out') | Out-Null
New-Item -ItemType File -Force -Path (Join-Path $repoRoot 'web\out\.gitkeep') | Out-Null

# 从 version.go 读取 CalVer 版本号，经 ldflags 注入二进制
$version = 'dev'
$versionGo = Join-Path $repoRoot 'internal\interfaces\cli\version.go'
if (Test-Path $versionGo) {
    $match = Select-String -Path $versionGo -Pattern 'Version = "([^"]+)"'
    if ($match) { $version = $match.Matches[0].Groups[1].Value }
}

New-Item -ItemType Directory -Force -Path (Join-Path $repoRoot 'build') | Out-Null
foreach ($target in $Targets) {
    $parts = $target.Split('/')
    $os = $parts[0]
    $arch = $parts[1]
    $name = "dbdlp-$os-$arch"
    if ($os -eq 'windows') { $name = "$name.exe" }

    Write-Host "[2/3] 构建后端单文件（内嵌静态资源）：$name（版本 $version）..."
    $env:CGO_ENABLED = '0'
    $env:GOOS = $os
    $env:GOARCH = $arch
    try {
        go build -trimpath -ldflags "-s -w -X dbdlp/internal/interfaces/cli.Version=$version" -o (Join-Path $repoRoot "build\$name") ./cmd/dbdlp
        if ($LASTEXITCODE -ne 0) { throw "go build 失败：$name" }
    }
    finally {
        Remove-Item Env:GOOS -ErrorAction SilentlyContinue
        Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
        Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }

    Write-Host "[3/3] 生成校验文件 build\$name.sha256 ..."
    $hash = (Get-FileHash -Algorithm SHA256 -Path (Join-Path $repoRoot "build\$name")).Hash.ToLower()
    [System.IO.File]::WriteAllText((Join-Path $repoRoot "build\$name.sha256"), "$hash  $name`n")
}

Write-Host "构建完成，产物见 build/ 目录"
