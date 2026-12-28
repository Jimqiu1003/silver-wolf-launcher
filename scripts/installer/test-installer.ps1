# 安装包的实机验收：全新安装 → 升级 → 运行中阻断 → 卸载 → 便携包。
#
#   pwsh -File .\scripts\installer\test-installer.ps1
#   pwsh -File .\scripts\installer\test-installer.ps1 -KeepInstall   # 结束后不卸载
#
# 这是 CI 的必过关卡，也是本地发布前的最后一道。它验证的是"用户能不能装上、
# 升级会不会丢配置、卸载会不会删数据"，不是"脚本跑起来没报错"。
#
# 仅在独立 Windows 测试用户或干净的 CI 环境运行。安装器使用 /S，窗口测试会实际启动桌面程序。

[CmdletBinding()]
param(
    [string]$SetupPath,
    [string]$ZipPath,
    [string]$WorkRoot,
    [switch]$CheckOnly,
    [switch]$KeepInstall
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$dist = Join-Path $root 'dist'
$failures = 0

function Check([string]$name, [scriptblock]$test) {
    try {
        if (& $test) { Write-Host "  [PASS] $name" }
        else { Write-Host "  [FAIL] $name"; $script:failures++ }
    } catch {
        Write-Host "  [FAIL] $name  ($($_.Exception.Message))"
        $script:failures++
    }
}

function Info([string]$msg) { Write-Host "  · $msg" }

$verSrc = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
if ($verSrc -notmatch 'const Version = "([^"]+)"') { throw '读不到版本号' }
$version = $Matches[1]

if (-not $SetupPath) { $SetupPath = Join-Path $dist "SilverWolfLauncher-$version-win-x64-setup.exe" }
if (-not $ZipPath) { $ZipPath = Join-Path $dist "SilverWolfLauncher-$version-win-x64.zip" }
if (-not (Test-Path $SetupPath)) { throw "找不到安装包：$SetupPath" }

if (-not $WorkRoot) { $WorkRoot = Join-Path $root ".local\acceptance-$version" }

# 安装路径刻意带中文和空格：这是最容易在 NSIS 里出事的组合
$target = Join-Path $WorkRoot '测试 目录\银狼 Launcher'
$uninstKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\SilverWolfLauncher'
$cfgDir = Join-Path $env:APPDATA 'SilverWolfLauncher'
$desktopLnk = Join-Path ([Environment]::GetFolderPath('Desktop')) 'Silver Wolf Launcher.lnk'
$startMenuDir = Join-Path ([Environment]::GetFolderPath('Programs')) 'Silver Wolf Launcher'

Write-Host '=== 安装包验收 ==='

$isElevated = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).
    IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
Info "当前会话是否管理员：$isElevated（应为 False，否则'非管理员安装'这条没被真正验证）"
Info "安装路径：$target"

# 真实安装器会修改当前用户的卸载项、快捷方式和配置。遇到现有数据直接退出。
$occupied = @($uninstKey, $cfgDir, $desktopLnk, $startMenuDir, $WorkRoot,
    (Join-Path $env:LOCALAPPDATA 'Programs\SilverWolfLauncher')) |
    Where-Object { Test-Path -LiteralPath $_ }
if ($occupied) {
    if ($CheckOnly) {
        Info '当前用户或测试目录中有既有数据，已阻止安装验收。未写入任何文件。'
        return
    }
    throw '安装验收需要没有银狼安装、配置或快捷方式的专用测试用户，且工作目录必须尚未创建。已保留现有环境。'
}
if ($CheckOnly) { Info '未检测到既有安装或配置。仅完成预检。'; return }
New-Item -ItemType Directory -Path $WorkRoot | Out-Null

# ---- 1. 全新安装 -------------------------------------------------------
Write-Host '-- 全新安装 --'
$p = Start-Process -FilePath $SetupPath -ArgumentList '/S', "/D=$target" -PassThru -Wait
Check '安装器退出码为 0' { $p.ExitCode -eq 0 }
Check '程序文件落在指定目录（含中文与空格）' {
    (Test-Path (Join-Path $target 'SilverWolf.exe')) -and
    (Test-Path (Join-Path $target 'LICENSE')) -and
    (Test-Path (Join-Path $target 'THIRD_PARTY_NOTICES.md')) -and
    (Test-Path (Join-Path $target 'README.md'))
}
Check '生成了卸载器' { Test-Path (Join-Path $target 'uninstall.exe') }
Check '安装后的桌面程序与构建产物一致' {
    (Get-FileHash -LiteralPath (Join-Path $target 'SilverWolf.exe')).Hash -eq
        (Get-FileHash -LiteralPath (Join-Path $root 'bin\SilverWolf.exe')).Hash
}
Check '安装包不含外部工具（只装自己的东西）' {
    $names = @(Get-ChildItem $target -File | ForEach-Object { $_.Name })
    $names.Count -eq 5 -and -not ($names -match 'cli|XXMI|SRMI|3DMigoto|March7th')
}
Check '卸载信息写在 HKCU（不是 HKLM）' {
    (Test-Path $uninstKey) -and -not (Test-Path ($uninstKey -replace '^HKCU:', 'HKLM:'))
}
Check '注册了版本号与安装位置' {
    $k = Get-ItemProperty $uninstKey
    $k.DisplayVersion -eq $version -and $k.InstallLocation -eq $target
}
Check '创建了桌面快捷方式' { Test-Path $desktopLnk }
Check '创建了开始菜单快捷方式' { Test-Path (Join-Path $startMenuDir 'Silver Wolf Launcher.lnk') }

# ---- 2. 用户数据与升级 ------------------------------------------------
Write-Host '-- 升级 --'
New-Item -ItemType Directory -Force -Path (Join-Path $cfgDir 'logs') | Out-Null
$cfgFile = Join-Path $cfgDir 'silverwolf.json'
'{"gamePath":"D:\\GAMES\\StarRail","serverPath":"D:\\SRV\\March7th"}' |
    Set-Content -Path $cfgFile -Encoding utf8
$logFile = Join-Path $cfgDir 'logs\launcher.log'
'previous run' | Set-Content -Path $logFile -Encoding utf8
$cfgBefore = (Get-FileHash $cfgFile -Algorithm SHA256).Hash

# 伪装成已安装的旧版本，用来验证"检测到旧版本 + 原位升级"
Set-ItemProperty -Path $uninstKey -Name 'DisplayVersion' -Value '0.9.0'
'stale' | Set-Content (Join-Path $target 'stale-from-old-version.txt') -Encoding ascii

$p2 = Start-Process -FilePath $SetupPath -ArgumentList '/S' -PassThru -Wait
Check '升级退出码为 0' { $p2.ExitCode -eq 0 }
Check '升级沿用原安装位置（没有另起目录）' {
    (Get-ItemProperty $uninstKey).InstallLocation -eq $target
}
Check '升级后版本号已更新' { (Get-ItemProperty $uninstKey).DisplayVersion -eq $version }
Check '配置文件未被改动' { (Get-FileHash $cfgFile -Algorithm SHA256).Hash -eq $cfgBefore }
Check '日志文件还在' { Test-Path $logFile }
Check '不在安装目录里塞用户数据' {
    -not (Test-Path (Join-Path $target 'logs')) -and -not (Test-Path (Join-Path $target 'silverwolf.json'))
}
Check '升级不清理安装目录里的未知文件' {
    Test-Path (Join-Path $target 'stale-from-old-version.txt')
}
# 这个文件只是为了验证上一条；留着会让"目录只在空了才删除"的断言失效
Remove-Item (Join-Path $target 'stale-from-old-version.txt') -Force

# ---- 3. 运行中升级被阻止 ---------------------------------------------
Write-Host '-- 运行中的程序 --'
$app = Start-Process -FilePath (Join-Path $target 'SilverWolf.exe') -PassThru
Start-Sleep -Seconds 6
$alive = -not $app.HasExited
Info "启动器已启动：$alive（窗口标题 $(($app.MainWindowTitle))）"
$p3 = Start-Process -FilePath $SetupPath -ArgumentList '/S' -PassThru -Wait
Check '运行中拒绝静默安装并保持原窗口' { $alive -and $p3.ExitCode -eq 2 -and -not $app.HasExited }
Check '程序文件仍然完整' { Test-Path (Join-Path $target 'SilverWolf.exe') }
if (-not $app.HasExited) { Stop-Process -Id $app.Id -Force -ErrorAction SilentlyContinue }
Start-Sleep -Seconds 2

# ---- 4. 卸载 -----------------------------------------------------------
Write-Host '-- 卸载 --'
$p4 = Start-Process -FilePath (Join-Path $target 'uninstall.exe') -ArgumentList '/S' -PassThru -Wait
Start-Sleep -Seconds 3
Check '卸载退出码为 0' { $p4.ExitCode -eq 0 }
Check '程序文件已删除' { -not (Test-Path (Join-Path $target 'SilverWolf.exe')) }
Check '安装目录已移除（且没连带删掉父目录）' {
    -not (Test-Path $target) -and (Test-Path (Split-Path -Parent $target))
}
Check '卸载信息已清除' { -not (Test-Path $uninstKey) }
Check '快捷方式已删除' {
    -not (Test-Path $desktopLnk) -and -not (Test-Path (Join-Path $startMenuDir 'Silver Wolf Launcher.lnk'))
}
Check '用户配置保留' { (Test-Path $cfgFile) -and (Get-FileHash $cfgFile -Algorithm SHA256).Hash -eq $cfgBefore }
Check '日志保留' { Test-Path $logFile }

# ---- 5. 便携包 ---------------------------------------------------------
Write-Host '-- 便携 ZIP --'
if (Test-Path $ZipPath) {
    $ex = Join-Path $WorkRoot 'zip-portable'
    Expand-Archive -Path $ZipPath -DestinationPath $ex -Force
    Check 'ZIP 解压后可直接运行（含 exe 与文档，不需要安装）' {
        (Test-Path (Join-Path $ex 'SilverWolf.exe')) -and (Test-Path (Join-Path $ex 'MANIFEST.txt'))
    }
    $portable = Start-Process -FilePath (Join-Path $ex 'SilverWolf.exe') -PassThru
    Start-Sleep -Seconds 8
    Check '便携版能启动出主窗口' {
        -not $portable.HasExited -and $portable.MainWindowTitle -like '*银狼*'
    }
    $parallelInstall = Start-Process -FilePath $SetupPath -ArgumentList '/S', "/D=$target" -PassThru -Wait
    Check '独立安装不关闭便携版' {
        $parallelInstall.ExitCode -eq 0 -and -not $portable.HasExited -and
        (Test-Path -LiteralPath (Join-Path $target 'SilverWolf.exe'))
    }
    if (Test-Path -LiteralPath (Join-Path $target 'uninstall.exe')) {
        $parallelRemove = Start-Process -FilePath (Join-Path $target 'uninstall.exe') -ArgumentList '/S' -PassThru -Wait
        Start-Sleep -Seconds 3
        Check '卸载独立安装不关闭便携版' {
            $parallelRemove.ExitCode -eq 0 -and -not $portable.HasExited -and -not (Test-Path -LiteralPath $target)
        }
    }
    if (-not $portable.HasExited) { Stop-Process -Id $portable.Id -Force -ErrorAction SilentlyContinue }
} else {
    Info "没有 $ZipPath，跳过便携包检查"
}

# ---- 收尾 -------------------------------------------------------------
if ($KeepInstall) {
    $p5 = Start-Process -FilePath $SetupPath -ArgumentList '/S', "/D=$target" -PassThru -Wait
    Info "保留安装（退出码 $($p5.ExitCode)）：$target"
}

Write-Host ''
if ($failures -gt 0) {
    Write-Host "=== $failures 项未通过 ==="
    exit 1
}
Write-Host '=== 全部通过 ==='
