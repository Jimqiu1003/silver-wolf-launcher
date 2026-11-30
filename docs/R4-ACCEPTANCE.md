# R4 验收报告 — 注入与证书

日期：2026-11-30
分支：`stabilization/0.7.0`
目标：**注入失败和证书失效都必须在游戏启动前被准确识别。**

---

## 1. 审查发现的缺口

### 注入

| R4 要求 | 改前状态 |
|---|---|
| 检查 `WriteProcessMemory` 实际写入字节数 | `written` 取了**从不使用** |
| 检查远程线程退出码 | 只 `WaitForSingleObject`，不读退出码 |
| 检查 `LoadLibraryW` 是否真正成功 | **不检查**。DLL 加载失败会被当成成功 |
| 区分 CyreneHook 与 SRMI 注入结果 | 失败时只报第一个 DLL 名，成功时无逐条记录 |

后果：`LoadLibraryW` 返回 0（DLL 没加载成功）时，启动流程会打印「游戏已启动」并进入
running 状态。3DMigoto 没接管 D3D11 这件事只能靠事后看日志有没有增长去猜。

### 证书

| R4 要求 | 改前状态 |
|---|---|
| 验证 CA 证书与私钥匹配 | 仅靠 `X509KeyPair` 隐式判断，失败则**落到重新生成** |
| 验证 CA 当前用户信任状态 | **不检查** |
| CA 失效时不得静默生成未受信任的新证书 | **违反**。解析失败 / 将过期时静默生成并覆盖文件 |
| 写入私钥后验证 Windows ACL | 不检查 |
| 不自动扩大证书信任范围 | 已满足（只写 CurrentUser），本轮补充了检查手段 |

最严重的一条在 `getCA()`：

```go
if tlsCert, err := tls.X509KeyPair(certPEM, keyPEM); err == nil {
    if time.Now().Before(cert.NotAfter.Add(-48 * time.Hour)) { return ca, nil }
}
// 落到这里：生成一张新 CA 并覆盖 pem
```

证书损坏、私钥被换、或者只是快到期，都会静默换上一张**不在任何信任库里**的新 CA。
之后 MITM 全线 TLS 握手失败，而代码认为一切正常，日志里只有一堆 `tls=fail`。

---

## 2. 改动

### 2.1 注入（`internal/platform/win/inject_windows.go`）

```go
if written != bufLen {
    return fmt.Errorf("WriteProcessMemory 只写入 %d/%d 字节", written, bufLen)
}
...
if r, _, e := procGetExitCodeTh.Call(...); r == 0 { return ... }
if exitCode == 0 {
    return fmt.Errorf("LoadLibraryW 返回 0：DLL 加载失败（位数不符 / 缺少依赖 / 路径不可读）")
}
```

`LoadLibraryW` 的返回值就是远程线程退出码（HMODULE，0 表示失败），这一条把
「DLL 没加载成功」从「看起来成功」变成「明确失败」。

新增 `InjectResult{DLL, OK, Err}`，`Launch` 返回逐 DLL 结果；即使中途失败也返回
已尝试的部分，会话据此逐条打印：

```
注入成功 CyreneHook.dll
注入失败 d3d11.dll：LoadLibraryW 返回 0：...
```

### 2.2 证书（`cert.go` 重构 + 新增 `ca_status.go`）

`getCA()` 拆成三段，职责明确：

| 函数 | 行为 |
|---|---|
| `loadCA()` | 只读校验。文件缺失 → `ErrCANotFound`；其余异常 → 具体错误 |
| `generateCA()` | 只在 `ErrCANotFound` 时被调用 |
| `getCA()` | 先 load，只有首次运行才 generate |

判定规则：

| 磁盘状态 | 行为 |
|---|---|
| 证书与私钥都不存在 | 生成（首次运行） |
| 只有证书 / 只有私钥 | **报错**，不补 |
| 配对失败 / 解析失败 | **报错**，不覆盖 |
| 即将过期（<48h） | **报错**，不替换 |

### 2.3 `DiagnoseCA` / 信任状态 / ACL

- `DiagnoseCA(dir)` 只读诊断，返回 `CAStatus{Subject, Thumbprint, NotAfter, KeyMatches, TrustedUser, TrustedMach, Problem}`
- 信任状态通过系统证书注册表判断：`HKCU\Software\Microsoft\SystemCertificates\Root\Certificates\<指纹>`
  （用注册表而不是 CryptoAPI：布局稳定，不需要打开证书存储）
- `KeyFileACLIsPrivate(path)` 解析文件 DACL，检查是否含 `Everyone` / `Authenticated Users` / `BUILTIN\Users`
  这类宽泛主体。**只检查，不改权限**——改系统 ACL 需要用户授权

`StartPrivate` 的 preflight 现在：

1. `DiagnoseCA` 失败 → 拒绝启动
2. `TrustedUser == false` → 拒绝启动，并给出「把哪个文件装到哪个位置」
3. 私钥 ACL 过宽 → **只警告**，不阻断（可能是用户有意为之）

---

## 3. 测试

| 用例 | 断言 |
|---|---|
| `TestCARefusesBrokenState` | 空目录生成；删私钥后报错且**不补新私钥、不覆盖证书**；换错私钥后报错且证书不变 |
| `TestDiagnoseCADoesNotWrite` | 诊断过程不产生任何文件 |
| `TestDiagnoseRealCA`（`SW_CA_DIR` 启用） | 真实证书：配对、指纹、`TrustedUser`、ACL 结论 |

真机输出：

```
subject=Cyrene Launcher Proxy
thumbprint=53BFFA9634830E7D47CDFBDCE5DCAE754E3C404F
notAfter=2036-11-24
trustedUser=true  trustedMachine=false
私钥 ACL: private=true（仅具体主体可访问）
```

`trustedMachine=false` 同时验证了 2026-11-30 那次 CA 缩权确实生效。

---

## 4. 过程中修掉的一个自身缺陷

`KeyFileACLIsPrivate` 第一版在真机上**无报错崩溃**。原因是：

```go
sd, _ := windows.GetNamedSecurityInfo(...)
defer windows.LocalFree(windows.Handle(unsafe.Pointer(sd)))   // ← 错
```

x/sys 的 `GetNamedSecurityInfo` 内部**已经** `LocalFree` 了系统堆上的描述符，
返回的是 Go 堆上的自相对副本。再对它 `LocalFree` 等于释放一个 Go 指针，
造成堆损坏。已去掉并写进注释。

教训：对第三方封装返回的指针，先看它内部是否已经接管所有权。

---

## 5. 已知限制

1. **ACL 检查只看「有没有宽泛主体」，不看具体权限位**。`BUILTIN\Users` 有写权限和只有读权限
   在这里都算不合格——对私钥来说都该收紧，所以这个近似是可接受的。
2. **信任检查只覆盖根证书存储**，不检查是否被策略（组策略 / 证书钉扎）额外限制。
3. **注入失败会终止游戏进程**（保持原行为）。SRMI 是可选的，理论上可以「模型注入失败但网络注入成功，
   仍然继续启动」，但那会让用户看到「明明开了模型注入却没生效」，不如直接失败。
4. `DiagnoseCA` 在每次启动时跑一次，涉及几次文件读与注册表查，耗时在毫秒级，不缓存。
