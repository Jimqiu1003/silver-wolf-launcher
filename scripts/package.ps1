# 产出可分发的发布包。
#
# 用法：
#   pwsh -File .\scripts\package.ps1
#   pwsh -File .\scripts\package.ps1 -SkipBuild     # 复用已有 bin/
#
# 产物：dist\SilverWolfLauncher-<ver>-win-x64.zip
#
# 包里只有本程序自己的二进制和文档。XXMI / SRMI / 3DMigoto / March7thHoney
# 是外部程序，不打包、不重新分发（见 THIRD_PARTY_NOTICES.md）。

[CmdletBinding()]
param(
    [switch]$SkipBuild,
    [string]$OutDir = 'dist'
)

$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

# 版本号只有一个来源：internal/version
$verSrc = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
if ($verSrc -notmatch 'const Version = "([^"]+)"') {
    throw '无法从 internal\version\version.go 读到版本号'
}
$version = $Matches[1]
Write-Host "版本 $version"

if (-not $SkipBuild) {
    & (Join-Path $root 'build.ps1')
    if ($LASTEXITCODE -ne 0) { throw "build.ps1 失败：$LASTEXITCODE" }
}

foreach ($f in @('bin\SilverWolf.exe', 'LICENSE', 'THIRD_PARTY_NOTICES.md', 'README.md')) {
    if (-not (Test-Path (Join-Path $root $f))) { throw "缺少打包文件：$f" }
}

$stage = Join-Path $root ".local\stage-$version"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

# 发布包里放的是桌面端；CLI 属于开发/排查工具，不随包分发
Copy-Item (Join-Path $root 'bin\SilverWolf.exe') (Join-Path $stage 'SilverWolf.exe')
foreach ($f in @('LICENSE', 'THIRD_PARTY_NOTICES.md', 'README.md')) {
    Copy-Item (Join-Path $root $f) (Join-Path $stage $f)
}

# 校验和：更新流程靠它确认「下载到的就是我们发布的」
$lines = foreach ($f in (Get-ChildItem $stage -File | Sort-Object Name)) {
    $h = (Get-FileHash -Algorithm SHA256 -Path $f.FullName).Hash.ToLower()
    "{0}  {1}" -f $h, $f.Name
}
$lines | Set-Content (Join-Path $stage 'checksums.txt') -Encoding utf8

New-Item -ItemType Directory -Force -Path (Join-Path $root $OutDir) | Out-Null
$zip = Join-Path $root (Join-Path $OutDir "SilverWolfLauncher-$version-win-x64.zip")
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zip -CompressionLevel Optimal

Remove-Item $stage -Recurse -Force

$zipItem = Get-Item $zip
Write-Host ""
Write-Host "产物  $($zipItem.FullName)"
Write-Host "大小  $([math]::Round($zipItem.Length / 1MB, 2)) MB"
Write-Host ""
Write-Host "内容："
foreach ($l in $lines) { Write-Host "  $l" }
Write-Host ""
Write-Host "分发前记得：GitHub Release 里要一并上传 checksums.txt，"
Write-Host "自更新靠它校验，缺了就会被拒绝（这是刻意的）。"
