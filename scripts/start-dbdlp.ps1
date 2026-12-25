<#
.SYNOPSIS
    dbdlp 一键启动脚本（Web 控制台 + HTTP API）
.DESCRIPTION
    默认后台启动（守护模式，脚本退出后服务持续运行）；
    支持前台调试、停止服务、状态查看。自动预检：
    exe 存在性、重复启动、端口占用。
.EXAMPLE
    .\start-dbdlp.ps1             后台启动（默认）
    .\start-dbdlp.ps1 -Foreground 前台启动（Ctrl+C 停止，日志显示在终端）
    .\start-dbdlp.ps1 -Stop      停止运行中的服务
    .\start-dbdlp.ps1 -Status     查看服务状态
#>
param(
    [switch]$Foreground,
    [switch]$Stop,
    [switch]$Status
)

$ProjectRoot = if ($PSScriptRoot) { $PSScriptRoot } else { (Get-Location).Path }
Set-Location $ProjectRoot
$Exe = Join-Path $ProjectRoot 'dbdlp.exe'
$ConfigFile = Join-Path $ProjectRoot 'dbdlp.toml'

# 从 dbdlp.toml 解析监听地址与端口（默认 0.0.0.0:8080）
$listen = '0.0.0.0:8080'
if (Test-Path $ConfigFile) {
    $toml = [System.IO.File]::ReadAllText($ConfigFile, [System.Text.Encoding]::UTF8)
    if ($toml -match 'listen\s*=\s*"([^"]+)"') { $listen = $Matches[1] }
}
$port = '8080'
if ($listen -match ':(\d+)\s*$') { $port = $Matches[1] }

function Get-DbdlpProc { Get-Process dbdlp -ErrorAction SilentlyContinue }

# ---- 停止服务 ----
if ($Stop) {
    $p = Get-DbdlpProc
    if ($p) { Stop-Process -Id $p.Id -Force; Write-Host "服务已停止 (PID=$($p.Id)" -ForegroundColor Yellow }
    else { Write-Host '服务未在运行' -ForegroundColor Yellow }
    exit 0
}

# ---- 查看状态 ----
if ($Status) {
    $p = Get-DbdlpProc
    if ($p) { Write-Host "服务运行中 (PID=$($p.Id)，监听 $listen)" -ForegroundColor Green }
    else { Write-Host '服务未运行' -ForegroundColor Yellow }
    exit 0
}

# ---- 预检 ----
if (-not (Test-Path $Exe)) {
    Write-Host "错误：未找到 dbdlp.exe：$Exe" -ForegroundColor Red
    Write-Host '请先构建：go build -mod=vendor -o dbdlp.exe ./cmd/dbdlp' -ForegroundColor Yellow
    exit 1
}
$p = Get-DbdlpProc
if ($p) {
    Write-Host "服务已在运行 (PID=$($p.Id)，如需重启请先执行：.\start-dbdlp.ps1 -Stop" -ForegroundColor Yellow
    exit 0
}
$portUsed = Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue
if ($portUsed) {
    $ownId = ($portUsed | Select-Object -First 1).OwningProcess
    $procName = (Get-Process -Id $ownId -ErrorAction SilentlyContinue).ProcessName
    Write-Host "端口 $port 已被 $procName (PID=$ownId) 占用，请先停止或修改 dbdlp.toml 的 [web].listen" -ForegroundColor Red
    exit 1
}

# ---- 启动服务 ----
if ($Foreground) {
    Write-Host "前台启动，Ctrl+C 停止..." -ForegroundColor Cyan
    Write-Host "访问：http://127.0.0.1:$port   日志：$ProjectRoot\logs" -ForegroundColor Cyan
    & $Exe serve
    exit $LASTEXITCODE
}

$proc = Start-Process -FilePath $Exe -ArgumentList 'serve' -WorkingDirectory $ProjectRoot -WindowStyle Hidden -PassThru
Start-Sleep -Seconds 2
if ($proc.HasExited) {
    Write-Host '服务启动失败，请用 -Foreground 前台启动查看错误，或检查 logs\ 下日志' -ForegroundColor Red
    exit 1
}
$localIp = (Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -notlike '127.*' -and $_.PrefixOrigin -ne 'WellKnown' } | Select-Object -First 1).IPAddress
Write-Host '服务已启动（后台守护）：' -ForegroundColor Green
Write-Host "  回环访问 ：http://127.0.0.1:$port"
if ($localIp) { Write-Host "  本地 IP 访问：http://${localIp}:$port" }
Write-Host "  进程 PID   ：$($proc.Id)"
Write-Host "  日志目录   ：$ProjectRoot\logs"
Write-Host "  停止服务   ：.\start-dbdlp.ps1 -Stop"