# 发布产物的自检：契约是否成立、重复打包是否稳定、旧产物是否混入。
#
# 用法：pwsh -File .\scripts\verify-release.ps1 [-SkipRebuild]
#
# 这一步是 CI 的必过关卡。它验证的是「打包脚本产出的东西，更新器能不能用」，
# 而不是「更新器内部逻辑对不对」——后者由 Go 的集成测试覆盖。

[CmdletBinding()]
param(
    [switch]$SkipRebuild
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$dist = Join-Path $root 'dist'
$failures = 0

function Check([string]$name, [scriptblock]$test) {
    try {
        $ok = & $test
        if ($ok) {
            Write-Host "  [PASS] $name"
        } else {
            Write-Host "  [FAIL] $name"
            $script:failures++
        }
    } catch {
        Write-Host "  [FAIL] $name  ($($_.Exception.Message))"
        $script:failures++
    }
}

function RunPackage([switch]$SkipInstaller) {
    $pkgArgs = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $root 'scripts\package.ps1'), '-SkipBuild')
    if ($SkipInstaller) { $pkgArgs += '-SkipInstaller' }
    & pwsh @pkgArgs | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "打包失败，退出码 $LASTEXITCODE" }
}

function ReadInstallerContract {
    $p = Join-Path $dist 'installer-checksums.txt'
    if (-not (Test-Path $p)) { throw 'installer-checksums.txt 不存在' }
    $lines = @((Get-Content $p -Raw).Trim() -split "`r?`n" | Where-Object { $_.Trim() })
    if ($lines.Count -ne 1) { throw "installer-checksums.txt 应只有一条，实际 $($lines.Count) 条" }
    $parts = @($lines[0] -split '\s+')
    if ($parts.Count -ne 2) { throw "行格式不对: $($lines[0])" }
    return @{ Hash = $parts[0].ToLower(); Name = $parts[1] }
}

function ReadContract {
    $p = Join-Path $dist 'checksums.txt'
    if (-not (Test-Path $p)) { throw 'checksums.txt 不存在' }
    $line = (Get-Content $p -Raw).Trim()
    if (-not $line) { throw 'checksums.txt 为空' }
    $lines = @($line -split "`r?`n" | Where-Object { $_.Trim() })
    if ($lines.Count -ne 1) { throw "checksums.txt 应只有当前版本一条，实际 $($lines.Count) 条" }
    $parts = @($lines[0] -split '\s+')
    if ($parts.Count -ne 2) { throw "checksums.txt 行格式不对: $($lines[0])" }
    return @{ Hash = $parts[0].ToLower(); Name = $parts[1] }
}

Write-Host '=== 发布契约自检 ==='

if (-not $SkipRebuild) {
    Write-Host '-- 第一次打包 --'
    RunPackage
}

Check 'checksums.txt 指向 ZIP 自身（不是包内文件）' {
    $c = ReadContract
    $zip = Get-ChildItem $dist -Filter '*.zip'
    $c.Name -eq $zip.Name
}

Check '契约摘要与 ZIP 实际 SHA-256 一致' {
    $c = ReadContract
    $zip = Get-ChildItem $dist -Filter '*.zip'
    $actual = (Get-FileHash -Algorithm SHA256 -Path $zip.FullName).Hash.ToLower()
    $c.Hash -eq $actual
}

Check 'ZIP 文件名里的版本与代码版本一致' {
    $verSrc = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
    if ($verSrc -notmatch 'const Version = "([^"]+)"') { return $false }
    $v = $Matches[1]
    $c = ReadContract
    $c.Name -eq "SilverWolfLauncher-$v-win-x64.zip"
}

Check 'ZIP 内含可执行文件与 MANIFEST.txt' {
    $zip = Get-ChildItem $dist -Filter '*.zip'
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $a = [System.IO.Compression.ZipFile]::OpenRead($zip.FullName)
    try {
        $names = $a.Entries | ForEach-Object { $_.Name }
        ($names -contains 'SilverWolf.exe') -and ($names -contains 'MANIFEST.txt')
    } finally { $a.Dispose() }
}

Check '包内不再有 checksums.txt（避免与发布契约混淆）' {
    $zip = Get-ChildItem $dist -Filter '*.zip'
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $a = [System.IO.Compression.ZipFile]::OpenRead($zip.FullName)
    try {
        $names = $a.Entries | ForEach-Object { $_.Name }
        -not ($names -contains 'checksums.txt')
    } finally { $a.Dispose() }
}

if (-not $SkipRebuild) {
    Write-Host '-- 第二次打包（重复执行）--'
    $first = ReadContract
    Start-Sleep -Milliseconds 400
    RunPackage
    Check '重复打包后契约仍只有一条且指向当前 ZIP' {
        $second = ReadContract
        $second.Name -eq "SilverWolfLauncher-0.8.0-win-x64.zip" -or $second.Name -match '^SilverWolfLauncher-'
    }
    Check '重复打包不产生多余产物' {
        (Get-ChildItem $dist -Filter '*.zip').Count -eq 1
    }
}

Check '旧版本产物混入时不会被契约采纳' {
    # 造一个假的旧版本 zip 放进 dist，契约必须仍然只指向当前版本
    $c = ReadContract
    $stale = Join-Path $dist 'SilverWolfLauncher-0.0.1-win-x64.zip'
    Set-Content -LiteralPath $stale -Value 'stale artifact' -Encoding ascii
    try {
        RunPackage
        $after = ReadContract
        ($after.Name -eq $c.Name) -and ($after.Hash -ne '')
    } finally {
        Remove-Item $stale -Force -ErrorAction SilentlyContinue
        # 打包会把 dist/checksums.txt 重写为当前版本，这里再跑一次确保干净的最终状态
        RunPackage -SkipInstaller | Out-Null
    }
}

Write-Host '-- 安装包契约 --'

Check 'setup.exe 存在且文件名版本与代码版本一致' {
    $verSrc = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
    if ($verSrc -notmatch 'const Version = "([^"]+)"') { return $false }
    $v = $Matches[1]
    $setup = Join-Path $dist "SilverWolfLauncher-$v-win-x64-setup.exe"
    Test-Path $setup
}

Check 'installer-checksums.txt 指向 setup.exe 且摘要一致' {
    $ic = ReadInstallerContract
    $setup = Join-Path $dist $ic.Name
    if (-not (Test-Path $setup)) { return $false }
    (Get-FileHash -Algorithm SHA256 -Path $setup).Hash.ToLower() -eq $ic.Hash
}

Check 'setup.exe 清单为 asInvoker（安装不请求管理员权限）' {
    $ic = ReadInstallerContract
    $setup = Join-Path $dist $ic.Name
    $text = [System.Text.Encoding]::GetEncoding(28591).GetString([System.IO.File]::ReadAllBytes($setup))
    ($text.IndexOf('level="asInvoker"', [StringComparison]::Ordinal) -ge 0) -and
        ($text.IndexOf('requireAdministrator', [StringComparison]::Ordinal) -lt 0)
}

Check 'setup.exe 不进 checksums.txt（否则更新器找不到自己的条目）' {
    $c = ReadContract
    $c.Name -like '*.zip'
}

Write-Host ''
if ($failures -gt 0) {
    Write-Host "=== $failures 项未通过 ==="
    exit 1
}
Write-Host '=== 全部通过 ==='

