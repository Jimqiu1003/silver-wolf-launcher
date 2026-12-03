# 代码签名（可选）。
#
# 现状：项目没有有效的 Authenticode 证书。**不伪造、不自签冒充发布者**。
# 配置齐了才签，没配就明确报告"未签名"，绝不静默跳过当作已签。
#
# 配置方式（环境变量，CI 用 Secrets 注入，本地用临时会话变量）：
#   SW_SIGN_PFX        证书文件路径（.pfx）
#   SW_SIGN_THUMBPRINT 或者：当前用户证书库里的证书指纹
#   SW_SIGN_PASSWORD   PFX 密码（用 SW_SIGN_PFX 时需要）
#   SW_SIGN_TIMESTAMP  时间戳服务，默认 http://timestamp.digicert.com
#
# 用法：
#   . .\scripts\signing.ps1
#   Invoke-SignIfConfigured -Path .\dist\SilverWolfLauncher-<version>-win-x64-setup.exe

function Get-SignTool {
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $roots = @(
        "$env:ProgramFiles(x86)\Windows Kits\10\bin",
        "$env:ProgramFiles\Windows Kits\10\bin",
        "$env:ProgramFiles(x86)\Windows Kits\8.1\bin"
    ) | Where-Object { $_ -and (Test-Path $_) }
    foreach ($r in $roots) {
        $found = Get-ChildItem "$r\*\x64\signtool.exe" -ErrorAction SilentlyContinue |
            Sort-Object FullName -Descending | Select-Object -First 1
        if ($found) { return $found.FullName }
    }
    return $null
}

function Test-SigningConfigured {
    return [bool]($env:SW_SIGN_PFX -or $env:SW_SIGN_THUMBPRINT)
}

function Invoke-SignIfConfigured {
    param(
        [Parameter(Mandatory = $true)][string[]]$Path
    )

    if (-not (Test-SigningConfigured)) {
        Write-Host '签名：未配置证书（SW_SIGN_PFX / SW_SIGN_THUMBPRINT 都没有），产物保持未签名'
        return $false
    }

    $signtool = Get-SignTool
    if (-not $signtool) {
        throw '配置了签名证书，但找不到 signtool.exe（Windows SDK）——拒绝静默产出“看起来签过”的包'
    }

    if ($env:SW_SIGN_PFX) {
        if (-not (Test-Path $env:SW_SIGN_PFX)) { throw "SW_SIGN_PFX 指向的文件不存在：$env:SW_SIGN_PFX" }
        $certArgs = @('/f', $env:SW_SIGN_PFX)
        if ($env:SW_SIGN_PASSWORD) { $certArgs += @('/p', $env:SW_SIGN_PASSWORD) }
    } else {
        $certArgs = @('/sha1', $env:SW_SIGN_THUMBPRINT)
    }

    $ts = if ($env:SW_SIGN_TIMESTAMP) { $env:SW_SIGN_TIMESTAMP } else { 'http://timestamp.digicert.com' }

    foreach ($p in $Path) {
        Write-Host "签名：$p"
        & $signtool sign /fd SHA256 /tr $ts /td SHA256 @certArgs $p
        if ($LASTEXITCODE -ne 0) { throw "签名失败：$p ($LASTEXITCODE)" }
        & $signtool verify /pa $p
        if ($LASTEXITCODE -ne 0) { throw "签名校验失败：$p ($LASTEXITCODE)" }
    }
    return $true
}
