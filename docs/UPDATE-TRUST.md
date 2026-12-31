# 更新信任链（Ed25519）

自更新要回答两个不同的问题，混在一起会让其中一半永远缺失：

| 问题 | 回答者 | 能证明什么 |
|---|---|---|
| 这个文件是不是完整、没坏 | `checksums.txt` 的 SHA-256 | **完整性** |
| 这份摘要是谁写的 | `manifest.json` + `manifest.sig` 的 Ed25519 签名 | **真实性** |
| 用户是否允许这次替换 | 界面按钮 + 后端闸门 | **授权** |

本文件只说第二条。第一条与第三条分别在 `docs/archive/R6-ACCEPTANCE.md`、`internal/app/update.go`。

---

## 1. 为什么 SHA-256 不够

`checksums.txt` 和 ZIP 从同一个 Release、同一条 HTTPS 连接下来。能改 ZIP 的人，
同时也能改 `checksums.txt`——两者一起换掉，摘要比对当然通过。

所以真实性必须来自**发布之前就已经固定在客户端里的东西**：一把公钥。
公钥编译进二进制，下载内容无法影响它；只有持有对应私钥的人能产出通过验证的清单。

---

## 2. 信任根

| 项 | 值 / 位置 |
|---|---|
| 算法 | Ed25519（`crypto/ed25519`，标准库） |
| 公钥 | `internal/update/signature.go` 的 `productionPublicKeyHex`（64 个十六进制字符 = 32 字节） |
| 私钥 | 发布机的 `C:\Users\Jim\Documents\silver-wolf-signing\ed25519.seed`（32 字节种子的十六进制）；CI 里是仓库 secret `SW_ED25519_PRIVATE_KEY` |
| 私钥权限 | 文件 ACL 仅当前用户与 SYSTEM，不带继承 |
| 签名覆盖 | `manifest.json` 的**规范 JSON 字节**（字段顺序由 `Manifest` 结构体固定，不依赖 map 遍历） |
| 清单字段 | `schema` / `product` / `version` / `platform` / `arch` / `assetName` / `assetSize` / `sha256` |

私钥不进仓库、不进构建产物、不被运行时接触。仓库里只有公钥，泄露公钥不构成风险。

**私钥丢失 = 无法再发可自更新的版本**，只能走「内置新公钥的过渡版本」。
因此私钥至少在两处离线介质各留一份备份，且备份不与本仓库同仓。

---

## 3. 客户端校验顺序

`update.FetchWith`（`internal/update/apply.go`）按顺序做，任一步失败即丢弃下载：

1. 来源必须是 HTTPS（回环地址除外，仅测试用）
2. 取 `checksums.txt`；目标资产名**必须**有对应条目，摘要必须一致
3. 取 `manifest.json` + `manifest.sig`；签名必须能用内置公钥验证通过
4. `MatchAsset`：清单里的资产名、大小、SHA-256 必须与下载物逐项相同
5. 清单里的版本必须等于本次更新目标版本
6. 解压出的 `SilverWolf.exe` 必须是合法 PE、架构正确
7. 全部通过才写下载记录并标记 `signed: true`

`ApplyUpdate` 的闸门：会话空闲 + 跨进程锁 + 记录 `signed` + 暂存文件复查通过，
才会拉起替换进程。任一条不满足就拒绝，且拒绝发生在**后端**，不只是按钮置灰。

方向上的约定：**找不到条目、清单缺失、字段不认识，一律拒绝**。
没有「兼容旧格式先放行」的降级路径——那正是攻击者会利用的缝隙。

---

## 4. 发布流程

```
改 internal/version/version.go
  → commit
  → git tag v0.9.9 && git push origin v0.9.9
  → Release 工作流：
       前端构建 → go test → build.ps1 → package.ps1
       → verify-release.ps1 → test-installer.ps1
       → （可选）Authenticode 签 setup.exe
       → sign-release 生成 manifest.json + manifest.sig
       → 交叉校验（manifest = checksums.txt = ZIP 实际摘要）
       → 创建 draft Release（6 个资产）
  → 人工核对 draft：资产齐全、发布说明里的公钥指纹正确
  → 点发布
```

CI 里签名是**硬门槛**：缺 `SW_ED25519_PRIVATE_KEY` 时步骤直接失败。
理由很直接——公钥已经内置，没有清单的包 100% 无法自更新，发出去只会制造
「下载了就卡住」的版本，不如不发。

---

## 5. 密钥轮换

已经发出去的旧版本只认旧公钥。直接换公钥会让它们无法验证新版本，所以按两版过渡：

1. 生成新密钥对，把**新旧两把公钥都**写进 `productionPublicKeyHex`
   （`Trust.Keys` 本来就是多钥结构，任一验证通过即可）
2. 发一个过渡版本，签名的私钥用**新钥**（此时旧版本仍无法验证新签名，
   所以过渡版本要由旧钥也能验证——实际做法：过渡版本用旧钥签，
   新钥先随版本分发出去）
3. 等过渡版本铺开，再发一个只用新钥签名的版本
4. 确认无旧版本在用后，从源码中删掉旧公钥

顺序不能颠倒：先让新公钥抵达客户端，再用它签东西。

---

## 6. 已知剩余风险（明确不做的事）

| 风险 | 现状 | 为什么现在不处理 |
|---|---|---|
| 降级 / 重放：攻击者提供**旧版本**的真实签名清单 | 未防御。清单里只有版本号，没有单调计数器或过期时间 | 彻底解决需要 TUF 的角色与快照机制；方案已明确本次不引入 TUF |
| 账号被攻破后发布恶意版本 | 只靠 GitHub 账号安全与 draft 人工发布 | 本轮不引入多人审批签名 |
| 私钥在发布机上被读取 | 只靠文件 ACL 与机器本身的安全 | 未使用 HSM / 硬件令牌 |
| Authenticode 缺失 | 无代码签名证书；SmartScreen 会提示 | 证书成本不在本阶段，且明确不生成自签证书冒充发布者 |

这些不是「已解决」，是「记录在案、当前接受」。写在这里是为了让下一个人
不要以为签名链等于完整供应链安全。

---

## 7. 复核方法

发布后核对三件事即可：

```powershell
# 1. manifest 与 checksums 描述同一个 ZIP
Get-Content dist\manifest.json -Raw | ConvertFrom-Json | Select-Object assetName, assetSize, sha256
Get-Content dist\checksums.txt

# 2. ZIP 实际摘要
(Get-FileHash dist\SilverWolfLauncher-<ver>-win-x64.zip -Algorithm SHA256).Hash.ToLower()

# 3. 发布说明里的公钥指纹 = 内置公钥的 SHA-256
[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData(
  [Convert]::FromHexString('<productionPublicKeyHex>')))
```

客户端视角的端到端验证（真实渠道下载 + 验签）在 0.9.9 发布时做过一次，
结论记录在 Issue #3 的收尾评论里。

---

## 8. 服务端更新（March7thHoney）的信任边界

「服务端」页的服务端更新与启动器自更新是两条信任链，不能混用：

| 项 | 启动器自更新 | 服务端更新 |
|---|---|---|
| 完整性 | `checksums.txt` + 签名清单 | GitHub Release 资产大小 + `asset.digest`（`sha256:...`） |
| 真实性 | 内置 Ed25519 公钥验签 | 无签名；信任边界是 GitHub 仓库与账号（HTTPS 元数据与资产同源） |
| 授权 | 会话空闲 + 跨进程锁 + 既有签名记录 | 会话空闲 + 服务端/游戏未运行 + 用户点击 |

`internal/update/prod.go` 只接受 `Mar7thDev/March7thHoney` 的 `prod-*` 发布里的 `win-x64.zip`，下载地址限定为本仓库的 GitHub release 路径；缺摘要、摘要/大小不符、包内路径穿越、符号链接、缺 `March7thHoney.exe` 一律拒绝。安装到 `Sandbox\March7thHoney-<版本>` 新目录，不覆盖已有版本；切换写入配置前经过与手动切换相同的运行状态闸门。

更新下载不读取 `HTTP_PROXY`/`HTTPS_PROXY`，优先直连；直连传输层失败且用户启用了 Windows 系统代理时，GitHub 资产主机（`github.com` / `*.githubusercontent.com`）改用系统代理下载；`api.github.com` 元数据请求始终直连。该代理判定只影响更新链路，不改变 `internal/netenv.Direct` 的直连语义。
