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

# 前端依赖装过才构建，避免新克隆时失败
$fe = Join-Path $root 'frontend'
if (Test-Path (Join-Path $fe 'node_modules')) {
    Write-Host '构建前端…'
    Push-Location $fe
    try { & npm run build } finally { Pop-Location }
} else {
    Write-Warning 'frontend/node_modules 不存在，跳过前端；界面将显示「前端尚未构建」提示页'
}

# 图标资源。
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
    & $winres simply --icon 'build\windows\icon.ico' 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { Write-Warning '图标资源生成失败，沿用仓库中的 .syso' }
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

Get-ChildItem .\bin | Select-Object Name, @{n = 'MB'; e = { [math]::Round($_.Length / 1MB, 1) } }, LastWriteTime | Format-Table -AutoSize
