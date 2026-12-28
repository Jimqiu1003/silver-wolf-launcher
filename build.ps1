# 构建两个产物。
#
# 为什么需要这个脚本而不是直接 go build：
#   SilverWolf.exe 含 DLL 注入实现（VirtualAllocEx / WriteProcessMemory /
#   CreateRemoteThread），Defender 的行为启发式会把它判为
#   Behavior:Win32/DefenseEvasion.A!ml 并删除——连链接阶段在 %TEMP% 里的
#   临时产物也会被删，报 "Operation did not complete successfully"。
#
#   所以两件事必须同时成立：
#     1. 输出目录在 Defender 排除列表里（本机已排除 D:\01_MyProjects）
#     2. 构建临时目录也在排除区内 → 用 GOTMPDIR 指到项目内 .local\tmp
#
#   只做 1 不做 2，构建仍然失败。
#
# 前端：
#   desktop 二进制用 //go:embed all:frontend/dist 嵌入界面。以前缺
#   node_modules 时这里只警告并跳过前端，结果是"能构建、能安装、打开是空壳"。
#   安装包不能有这种静默降级，所以现在：缺依赖就按 package-lock.json 用
#   npm ci 装（确定性、可复现，不复用可能漂移的 node_modules），装不上就失败；
#   构建完再回读 exe 校验 dist 里的资源哈希名确实嵌进去了。

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

# 便携版 Go 不在 PATH 时自动补上
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $portable = 'D:\99_Temp\go\sdk\go'
    if (Test-Path (Join-Path $portable 'bin\go.exe')) {
        $env:GOROOT = $portable
        $env:PATH = "$portable\bin;$env:PATH"
    } else {
        throw '找不到 go，也不在 D:\99_Temp\go\sdk\go'
    }
}

$env:GOTMPDIR = Join-Path $root '.local\tmp'
New-Item -ItemType Directory -Force -Path $env:GOTMPDIR | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $root 'bin') | Out-Null

# ---- 前端 ----------------------------------------------------------------
$fe = Join-Path $root 'frontend'
if (-not (Test-Path (Join-Path $fe 'package-lock.json'))) {
    throw 'frontend/package-lock.json 缺失——前端依赖必须锁版本，否则构建不可复现'
}

if (-not (Test-Path (Join-Path $fe 'node_modules'))) {
    Write-Host '安装前端依赖（npm ci，按 lock 文件）…'
    Push-Location $fe
    try {
        & npm ci
        if ($LASTEXITCODE -ne 0) { throw "npm ci 失败 ($LASTEXITCODE)" }
    } finally { Pop-Location }
}

Write-Host '构建前端…'
Push-Location $fe
try {
    & npm run build
    if ($LASTEXITCODE -ne 0) { throw "前端构建失败 ($LASTEXITCODE)" }
} finally { Pop-Location }

$indexHtml = Join-Path $fe 'dist\index.html'
if (-not (Test-Path $indexHtml)) { throw '前端构建没有产出 frontend/dist/index.html' }

# vite 的 emptyOutDir 会把 frontend/dist 清空，连仓库里那个占位文件一起删掉。
# 占位文件是 main.go 的 //go:embed all:frontend/dist 在"没有构建前端"时唯一的
# 匹配项——丢了它，干净克隆下 go build 直接失败。所以每次构建完补回来。
$keep = Join-Path $fe 'dist\.gitkeep'
if (-not (Test-Path $keep)) {
    New-Item -ItemType File -Path $keep -Force | Out-Null
    Write-Host '已补回 frontend/dist/.gitkeep（vite emptyOutDir 会清空该目录）'
}

# ---- 桌面端图标和 UAC 清单 ------------------------------------------------
#
# Windows 的可执行文件图标不是链接期从 .ico 读的，必须先把图标编进一个 .syso
# 资源对象，Go 链接时才会带上。仓库里已提交的 rsrc_windows_*.syso 让新克隆
# 无需额外工具也能构建出带图标的 exe；但如果换了 build\windows\icon.ico 而没
# 重新生成 syso，exe 会静默沿用旧图标。
#
# 所以：装了 go-winres 就每次按当前 ico 重新生成（幂等，换图标不会漏），
# 没装则沿用仓库里的 syso 并明确提示。
$winres = Join-Path (& go env GOPATH) 'bin\go-winres.exe'
if (Test-Path $winres) {
    & $winres simply --admin --icon 'build\windows\icon.ico'
    if ($LASTEXITCODE -ne 0) { throw '生成桌面图标与管理员清单失败' }
} else {
    Write-Host '未安装 go-winres，沿用仓库中的 .syso（改了 icon.ico 也不会生效）'
}

Write-Host '构建 CLI…'
& go build -trimpath -o .\bin\silverwolf-cli.exe .\cmd\launcher
if ($LASTEXITCODE -ne 0) { throw "CLI 构建失败 ($LASTEXITCODE)" }

Write-Host '构建桌面端…'
& go build -tags production -trimpath -ldflags '-H=windowsgui' -o .\bin\SilverWolf.exe .
if ($LASTEXITCODE -ne 0) { throw "桌面端构建失败 ($LASTEXITCODE)" }

if (-not (Test-Path .\bin\SilverWolf.exe)) {
    throw 'SilverWolf.exe 构建后立即消失——Defender 仍在拦截，检查排除路径与 GOTMPDIR'
}

# ---- 前端确实在 exe 里 ---------------------------------------------------
#
# 只检查 index.html 存在是不够的：exe 可能嵌的还是上一次的 dist，或者根本没嵌。
# vite 给产物文件名带内容哈希，所以拿当前 dist 里的资源名去 exe 里找——找到
# 才说明"这个 exe 用的是这次构建出来的界面"。
$needles = [regex]::Matches((Get-Content $indexHtml -Raw), 'assets/[A-Za-z0-9._-]+\.(js|css)') |
    ForEach-Object { $_.Value } |
    Select-Object -Unique
if (-not $needles) { throw 'frontend/dist/index.html 里没有 assets/*.js|css 引用，前端产物不正常' }

$exeText = [System.Text.Encoding]::GetEncoding(28591).GetString(
    [System.IO.File]::ReadAllBytes((Join-Path $root 'bin\SilverWolf.exe')))
if ($exeText -notmatch '<requestedExecutionLevel\s+[^>]*level="requireAdministrator"') {
    throw '桌面 EXE 缺少管理员清单，请使用 go-winres simply --admin --icon build\windows\icon.ico 更新资源'
}
$missing = @($needles | Where-Object { $exeText.IndexOf($_, [System.StringComparison]::Ordinal) -lt 0 })
if ($missing.Count -gt 0) {
    throw "SilverWolf.exe 里找不到前端资源 $($missing -join ', ')——界面没有嵌进去，这个包里没有完整 UI"
}
Write-Host "前端资源已嵌入：$($needles -join ', ')"

Get-ChildItem .\bin | Select-Object Name, @{n = 'MB'; e = { [math]::Round($_.Length / 1MB, 1) } }, LastWriteTime | Format-Table -AutoSize
