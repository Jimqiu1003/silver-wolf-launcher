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

Write-Host '构建 Rust 网络组件…'
& cargo build --release --locked --manifest-path .\network\Cargo.toml
if ($LASTEXITCODE -ne 0) { throw "Rust 网络组件构建失败 ($LASTEXITCODE)" }
Copy-Item -LiteralPath .\network\target\release\silverwolf-network.exe -Destination .\bin\silverwolf-network.exe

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
