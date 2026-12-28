# 产出可分发的发布包，并生成与更新器一致的校验契约。
#
# 用法：
#   pwsh -File .\scripts\package.ps1
#   pwsh -File .\scripts\package.ps1 -SkipBuild       # 复用已有 bin/
#   pwsh -File .\scripts\package.ps1 -SkipInstaller   # 只要 ZIP，不出 setup.exe
#
# 产物（dist/）：
#   SilverWolfLauncher-<ver>-win-x64.zip          ← 便携包（更新器用这个）
#   SilverWolfLauncher-<ver>-win-x64-setup.exe    ← Windows 安装包
#   checksums.txt                                 ← 记录 ZIP 自身的 SHA-256，更新器读这个
#   installer-checksums.txt                       ← 记录 setup.exe 的 SHA-256，独立一份
#
# 包内另有一个 MANIFEST.txt，记录包内各文件的哈希，**用途不同**：
#   - dist/checksums.txt：发布校验契约，键是 ZIP 文件名，值是 ZIP 的 SHA-256
#   - 包内 MANIFEST.txt：包内文件清单，供人工核对
# 两者混用会让更新器永远找不到条目（R6-01 的成因）。
#
# 为什么安装包单独一个清单：checksums.txt 的格式被 internal/update 与
# verify-release.ps1 双向钉死成"只有一条、键是 ZIP"。往里加 setup.exe 会让
# 更新器查不到自己的条目，直接拒绝更新。所以安装包另开一份，互不影响。
#
# 包里只有本程序自己的二进制和文档。XXMI / SRMI / 3DMigoto / March7thHoney
# 是外部程序，不打包、不重新分发（见 THIRD_PARTY_NOTICES.md）。

[CmdletBinding()]
param(
    [switch]$SkipBuild,
    [switch]$SkipInstaller,
    [string]$OutDir = 'dist'
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Fail([string]$msg) {
    Write-Error $msg
    exit 1
}

# 版本号只有一个来源：internal/version
$verSrc = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
if ($verSrc -notmatch 'const Version = "([^"]+)"') {
    Fail '无法从 internal\version\version.go 读到版本号'
}
$version = $Matches[1]
$arch = 'win-x64'
$zipName = "SilverWolfLauncher-$version-$arch.zip"

Write-Host "版本 $version  目标 $arch"

if (-not $SkipBuild) {
    & (Join-Path $root 'build.ps1')
    if ($LASTEXITCODE -ne 0) { Fail "build.ps1 失败：$LASTEXITCODE" }
}

$required = @('bin\SilverWolf.exe', 'LICENSE', 'THIRD_PARTY_NOTICES.md', 'README.md')
foreach ($f in $required) {
    if (-not (Test-Path (Join-Path $root $f))) { Fail "缺少打包文件：$f" }
}

# 界面必须在 exe 里。这条门禁和 build.ps1 里的重复一次是故意的：
# package.ps1 -SkipBuild 会复用任意一个已有的 bin\SilverWolf.exe，包括
# 前端还没构建时编出来的那个空壳。发布前必须挡住。
$indexHtml = Join-Path $root 'frontend\dist\index.html'
if (-not (Test-Path $indexHtml)) { Fail 'frontend\dist\index.html 不存在——先跑 build.ps1' }
$needles = [regex]::Matches((Get-Content $indexHtml -Raw), 'assets/[A-Za-z0-9._-]+\.(js|css)') |
    ForEach-Object { $_.Value } | Select-Object -Unique
$exeText = [System.Text.Encoding]::GetEncoding(28591).GetString(
    [System.IO.File]::ReadAllBytes((Join-Path $root 'bin\SilverWolf.exe')))
if ($exeText -notmatch '<requestedExecutionLevel\s+[^>]*level="requireAdministrator"') {
    Fail '桌面 EXE 缺少管理员清单，请重新构建'
}
$missing = @($needles | Where-Object { $exeText.IndexOf($_, [System.StringComparison]::Ordinal) -lt 0 })
if ($missing.Count -gt 0) {
    Fail "bin\SilverWolf.exe 里找不到前端资源 $($missing -join ', ')：这个 exe 没有完整界面，拒绝打包"
}
Write-Host "前端资源已确认嵌入：$($needles -join ', ')"

$stage = Join-Path $root ".local\stage-$version"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

# 发布包里放桌面端；CLI 属于开发/排查工具，不随包分发
Copy-Item (Join-Path $root 'bin\SilverWolf.exe') (Join-Path $stage 'SilverWolf.exe')
foreach ($f in @('LICENSE', 'THIRD_PARTY_NOTICES.md', 'README.md')) {
    Copy-Item (Join-Path $root $f) (Join-Path $stage $f)
}

# 包内文件清单（用途：人工核对包内容；不参与发布校验）
$inner = foreach ($f in (Get-ChildItem $stage -File | Sort-Object Name)) {
    $h = (Get-FileHash -Algorithm SHA256 -Path $f.FullName).Hash.ToLower()
    "{0}  {1}" -f $h, $f.Name
}
$inner | Set-Content (Join-Path $stage 'MANIFEST.txt') -Encoding utf8

New-Item -ItemType Directory -Force -Path (Join-Path $root $OutDir) | Out-Null

# 清掉输出目录里**其他版本**的产物。
# 留着它们会让「发布里到底该上传哪个」变得含糊，也会让校验和契约的核对
# 遇到多个候选。当前版本的旧副本由下面单独覆盖。
$outPath = Join-Path $root $OutDir
Get-ChildItem $outPath -Filter 'SilverWolfLauncher-*-win-x64.zip' -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -ne $zipName } |
    ForEach-Object {
        Write-Host "清理旧版本产物 $($_.Name)"
        Remove-Item $_.FullName -Force
    }

$zip = Join-Path $root (Join-Path $OutDir $zipName)
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zip -CompressionLevel Optimal
Remove-Item $stage -Recurse -Force

if (-not (Test-Path $zip)) { Fail "打包未产出 $zipName" }
$zipItem = Get-Item $zip
if ($zipItem.Length -le 0) { Fail "打包产物为空：$zipName" }

# 发布校验契约：ZIP 自身的 SHA-256。
# 只写当前版本这一条——旧的 checksums.txt 被整体覆盖，避免旧版本条目混进本次发布。
$zipHash = (Get-FileHash -Algorithm SHA256 -Path $zip).Hash.ToLower()
$sumsPath = Join-Path $root (Join-Path $OutDir 'checksums.txt')
"$zipHash  $zipName" | Set-Content $sumsPath -Encoding utf8

# 自检：写完立刻读回来核对，避免写出一个自己都对不上的契约
$check = (Get-Content $sumsPath -Raw).Trim()
if ($check -ne "$zipHash  $zipName") {
    Fail "checksums.txt 自检失败：写入内容与预期不符"
}

Write-Host ""
Write-Host "产物"
Write-Host "  $($zipItem.FullName)  ($([math]::Round($zipItem.Length / 1MB, 2)) MB)"
Write-Host "  $sumsPath"

# ---- 安装包 -------------------------------------------------------------
$setupPath = Join-Path $outPath "SilverWolfLauncher-$version-$arch-setup.exe"
if (-not $SkipInstaller) {
    Write-Host ''
    Write-Host '构建安装包…'
    & pwsh -NoProfile -File (Join-Path $root 'scripts\installer\build-installer.ps1') `
        -Version $version -SkipBuild -OutDir $OutDir
    if ($LASTEXITCODE -ne 0) { Fail "安装包构建失败：$LASTEXITCODE" }
}

$setupHash = $null
if (Test-Path $setupPath) {
    $setupItem = Get-Item $setupPath
    $setupHash = (Get-FileHash -Algorithm SHA256 -Path $setupPath).Hash.ToLower()
    Write-Host "  $setupPath  ($([math]::Round($setupItem.Length / 1MB, 2)) MB)"
}

Write-Host ""
Write-Host "发布校验契约（更新器读这一条）："
Write-Host "  $check"
if ($setupHash) {
    Write-Host ""
    Write-Host "安装包校验（独立清单，更新器不读）："
    Write-Host "  $setupHash  $(Split-Path -Leaf $setupPath)"
}
Write-Host ""
Write-Host "包内文件（MANIFEST.txt，仅供人工核对）："
foreach ($l in $inner) { Write-Host "  $l" }
Write-Host ""
Write-Host "发布时需同时上传 ZIP、setup.exe 与 dist/checksums.txt；缺一即视为产物不完整。"

