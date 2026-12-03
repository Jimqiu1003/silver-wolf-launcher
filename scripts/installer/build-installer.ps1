# 生成 Windows 安装包（NSIS）。
#
# 用法：
#   pwsh -File .\scripts\installer\build-installer.ps1                 # 用当前 bin/ 与文档
#   pwsh -File .\scripts\installer\build-installer.ps1 -SkipBuild      # 完全复用现有产物
#
# 产物：
#   dist\SilverWolfLauncher-<version>-win-x64-setup.exe
#   dist\installer-checksums.txt        ← 只记录 setup.exe 的 SHA-256
#
# 为什么不复用 dist\checksums.txt：那是**更新器的契约**，格式被
# internal/update 与 verify-release.ps1 双向钉死成"只有一条、键是 ZIP"。
# 往里加一行 setup.exe 会让更新器找不到自己的条目，所以安装包单独一份清单。
#
# 包内容只有：SilverWolf.exe、LICENSE、THIRD_PARTY_NOTICES.md、README.md。
# XXMI / SRMI / 3DMigoto / March7thHoney / 游戏 / MOD 一律不进包——它们是用户
# 自己的东西，用户配过某个目录也不代表可以把它复制进安装包。

[CmdletBinding()]
param(
    [string]$Version,
    [string]$SourceDir,
    [string]$OutDir = 'dist',
    [string]$NsisDir,
    [switch]$SkipBuild,
    [switch]$SkipSign
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$here = $PSScriptRoot
Set-Location $root

function Fail([string]$msg) {
    Write-Host "失败：$msg" -ForegroundColor Red
    exit 1
}

# ---- 版本号：唯一来源 internal/version --------------------------------
if (-not $Version) {
    $verSrc = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
    if ($verSrc -notmatch 'const Version = "([^"]+)"') { Fail '无法从 internal\version\version.go 读到版本号' }
    $Version = $Matches[1]
}
if ($Version -notmatch '^\d+\.\d+\.\d+$') { Fail "版本号格式不对：$Version（要 x.y.z）" }
$version4 = "$Version.0"
$arch = 'win-x64'
$setupName = "SilverWolfLauncher-$Version-$arch-setup.exe"

Write-Host "版本 $Version  目标 $arch"

# ---- 构建 -------------------------------------------------------------
if (-not $SkipBuild) {
    & pwsh -NoProfile -File (Join-Path $root 'build.ps1')
    if ($LASTEXITCODE -ne 0) { Fail "build.ps1 失败：$LASTEXITCODE" }
}

# ---- 暂存目录 ---------------------------------------------------------
if (-not $SourceDir) { $SourceDir = Join-Path $root ".local\installer-src-$Version" }
$SourceDir = [System.IO.Path]::GetFullPath($SourceDir)
if (-not (Test-Path $SourceDir)) { New-Item -ItemType Directory -Force -Path $SourceDir | Out-Null }

$packageFiles = @('SilverWolf.exe', 'LICENSE', 'THIRD_PARTY_NOTICES.md', 'README.md')
Copy-Item (Join-Path $root 'bin\SilverWolf.exe') (Join-Path $SourceDir 'SilverWolf.exe') -Force
foreach ($f in @('LICENSE', 'THIRD_PARTY_NOTICES.md', 'README.md')) {
    Copy-Item (Join-Path $root $f) (Join-Path $SourceDir $f) -Force
}
foreach ($f in $packageFiles) {
    $p = Join-Path $SourceDir $f
    if (-not (Test-Path $p)) { Fail "暂存目录缺少 $f" }
    if ((Get-Item $p).Length -le 0) { Fail "暂存目录里的 $f 是空文件" }
}

# 前端必须在 exe 里。缺了界面就是空壳——这正是 0.9.5 之前 build.ps1 会静默放行的情况。
$indexHtml = Join-Path $root 'frontend\dist\index.html'
if (Test-Path $indexHtml) {
    $needles = [regex]::Matches((Get-Content $indexHtml -Raw), 'assets/[A-Za-z0-9._-]+\.(js|css)') |
        ForEach-Object { $_.Value } | Select-Object -Unique
    $exeText = [System.Text.Encoding]::GetEncoding(28591).GetString(
        [System.IO.File]::ReadAllBytes((Join-Path $SourceDir 'SilverWolf.exe')))
    $missing = @($needles | Where-Object { $exeText.IndexOf($_, [System.StringComparison]::Ordinal) -lt 0 })
    if ($missing.Count -gt 0) {
        Fail "SilverWolf.exe 里找不到前端资源 $($missing -join ', ')——拒绝产出没有完整界面的安装包"
    }
    Write-Host "前端资源已确认嵌入：$($needles -join ', ')"
} else {
    Fail 'frontend\dist\index.html 不存在——先跑 build.ps1'
}

# ---- 找 makensis ------------------------------------------------------
function Find-Makensis([string]$explicit) {
    $candidates = @()
    if ($explicit) { $candidates += (Join-Path $explicit 'makensis.exe') }
    if ($env:NSISDIR) { $candidates += (Join-Path $env:NSISDIR 'makensis.exe') }
    $candidates += @(
        (Join-Path $root '.local\tools\nsis\makensis.exe'),
        "$env:ProgramFiles\NSIS\makensis.exe",
        "${env:ProgramFiles(x86)}\NSIS\makensis.exe"
    )
    foreach ($c in $candidates) {
        if ($c -and (Test-Path $c)) { return $c }
    }
    $cmd = Get-Command makensis.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    return $null
}

$makensis = Find-Makensis $NsisDir
if (-not $makensis) {
    Fail @'
找不到 makensis.exe。装一个 NSIS 3.x：
  winget install --id NSIS.NSIS -e
  choco install nsis -y
  或把便携版解压到 .local\tools\nsis\（与 CI 一致）
也可以用 -NsisDir <目录> 指定。
'@
}
$nsisVersion = (& $makensis /VERSION) -join ' '
Write-Host "NSIS：$makensis（$nsisVersion）"

# ---- 编译 -------------------------------------------------------------
$outPath = Join-Path $root $OutDir
if (-not (Test-Path $outPath)) { New-Item -ItemType Directory -Force -Path $outPath | Out-Null }
$setup = Join-Path $outPath $setupName
if (Test-Path $setup) { Remove-Item $setup -Force }

# 清掉其他版本的 setup，避免"发布里到底该传哪个"含糊
Get-ChildItem $outPath -Filter 'SilverWolfLauncher-*-win-x64-setup.exe' -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -ne $setupName } |
    ForEach-Object { Write-Host "清理旧版本安装包 $($_.Name)"; Remove-Item $_.FullName -Force }

$iconFile = Join-Path $root 'build\windows\icon.ico'
if (-not (Test-Path $iconFile)) { Fail '缺少 build\windows\icon.ico' }
$assetsDir = Join-Path $here 'assets'
foreach ($b in @('header.bmp', 'sidebar.bmp')) {
    if (-not (Test-Path (Join-Path $assetsDir $b))) { Fail "缺少安装器位图 assets\$b（跑 make-assets.py）" }
}

$defines = [ordered]@{
    'APP_VERSION'  = $Version
    'APP_VERSION4' = $version4
    'SOURCE_DIR'   = $SourceDir
    'OUTFILE'      = $setup
    'ICON_FILE'    = $iconFile
    'ASSETS_DIR'   = $assetsDir
}

# 走文件而不是 /D：仓库路径含空格，makensis 的 /D 不把值里的引号当分组符。
$definesPath = Join-Path $root '.local\installer-defines.nsh'
$lines = @('; 由 scripts\installer\build-installer.ps1 生成，勿手改')
foreach ($k in $defines.Keys) { $lines += ('!define {0} "{1}"' -f $k, $defines[$k]) }
[System.IO.File]::WriteAllText($definesPath, ($lines -join "`r`n") + "`r`n",
    (New-Object System.Text.UTF8Encoding($true)))

# setup.nsi 必须是 UTF-8 with BOM：makensis 靠 BOM 判断编码，没有就直接
# "Bad text encoding" 在 line 1 失败。编辑器保存时常把 BOM 吃掉，这里兜住。
$nsiPath = Join-Path $here 'setup.nsi'
$nsiBytes = [System.IO.File]::ReadAllBytes($nsiPath)
if (-not ($nsiBytes.Length -ge 3 -and $nsiBytes[0] -eq 0xEF -and $nsiBytes[1] -eq 0xBB -and $nsiBytes[2] -eq 0xBF)) {
    $text = [System.Text.Encoding]::UTF8.GetString($nsiBytes)
    [System.IO.File]::WriteAllText($nsiPath, $text, (New-Object System.Text.UTF8Encoding($true)))
    Write-Host 'setup.nsi 缺 UTF-8 BOM，已补回'
}

Write-Host "编译安装包…"
& $makensis /V3 $nsiPath
if ($LASTEXITCODE -ne 0) { Fail "makensis 失败：$LASTEXITCODE" }
if (-not (Test-Path $setup)) { Fail "没有产出 $setupName" }

$setupItem = Get-Item $setup
if ($setupItem.Length -lt 1MB) { Fail "安装包只有 $($setupItem.Length) 字节，明显不对" }

# ---- 自检 -------------------------------------------------------------
# 1) 是 PE
$fs = [System.IO.File]::OpenRead($setup)
try {
    $head = New-Object byte[] 2
    [void]$fs.Read($head, 0, 2)
    if ($head[0] -ne 0x4D -or $head[1] -ne 0x5A) { Fail 'setup.exe 不是 PE 文件' }
} finally { $fs.Dispose() }

# 2) 清单是 asInvoker —— 这是"安装不触发 UAC"的可验证证据，不是口头承诺
$setupText = [System.Text.Encoding]::GetEncoding(28591).GetString([System.IO.File]::ReadAllBytes($setup))
if ($setupText.IndexOf('requestedExecutionLevel', [System.StringComparison]::Ordinal) -lt 0) {
    Fail 'setup.exe 里找不到 requestedExecutionLevel —— 无法证明它不以管理员身份运行'
}
if ($setupText.IndexOf('level="asInvoker"', [System.StringComparison]::Ordinal) -lt 0) {
    Fail 'setup.exe 的清单不是 asInvoker：安装会触发 UAC'
}
if ($setupText.IndexOf('requireAdministrator', [System.StringComparison]::Ordinal) -ge 0) {
    Fail 'setup.exe 里出现了 requireAdministrator'
}
Write-Host '权限自检：清单为 asInvoker，安装不触发 UAC'

# ---- 签名 -------------------------------------------------------------
$signed = $false
if (-not $SkipSign) {
    . (Join-Path $root 'scripts\signing.ps1')
    $signed = Invoke-SignIfConfigured -Path @($setup)
}

# ---- 校验和 -----------------------------------------------------------
$hash = (Get-FileHash -Algorithm SHA256 -Path $setup).Hash.ToLower()
$sumsPath = Join-Path $outPath 'installer-checksums.txt'
"$hash  $setupName" | Set-Content $sumsPath -Encoding utf8
$check = (Get-Content $sumsPath -Raw).Trim()
if ($check -ne "$hash  $setupName") { Fail 'installer-checksums.txt 自检失败' }

Write-Host ''
Write-Host '产物'
Write-Host "  $setup  ($([math]::Round($setupItem.Length / 1MB, 2)) MB)"
Write-Host "  $sumsPath"
Write-Host ''
Write-Host "  $check"
Write-Host ''
if ($signed) {
    Write-Host '签名：已签名（见 signtool verify 输出）'
} else {
    Write-Host '签名：未签名（没有配置证书）。发布说明里必须如实写这一条。'
}
