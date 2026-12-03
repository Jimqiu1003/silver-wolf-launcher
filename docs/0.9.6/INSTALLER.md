# Windows 安装包（0.9.6）

用 NSIS 3.x + Modern UI 2 生成，不引入 WiX / Velopack / 独立运行库。
安装器只做四件事：复制四个文件、建快捷方式、写 HKCU 卸载项、装一个卸载器。

## 交付物

| 文件 | 用途 |
|---|---|
| `SilverWolfLauncher-<ver>-win-x64-setup.exe` | 安装包。装到 `%LOCALAPPDATA%\Programs\SilverWolfLauncher` |
| `SilverWolfLauncher-<ver>-win-x64.zip` | 便携包。解压即用，更新器也读它 |
| `checksums.txt` | **更新器契约**：一行，键是 ZIP 名，值是 ZIP 的 SHA-256 |
| `installer-checksums.txt` | 安装包自己的校验清单，更新器不读 |

两份清单分开是硬要求：`internal/update` 与 `scripts/verify-release.ps1` 都把
`checksums.txt` 钉死成"只有一条、键是 .zip"。往里加 setup.exe 会让更新器
找不到自己的条目并拒绝更新。

## 构建

```powershell
pwsh -File .\build.ps1                                # 前端 + CLI + 桌面端
pwsh -File .\scripts\package.ps1                      # ZIP + setup.exe + 两份清单
pwsh -File .\scripts\installer\build-installer.ps1    # 只出安装包
pwsh -File .\scripts\installer\test-installer.ps1     # 实机验收（装/升/卸/便携）
```

`build.ps1` 缺 `frontend/node_modules` 时会先 `npm ci`（按 lock 文件，确定性），
装不上就失败——不再像以前那样警告一句然后产出一个界面空壳的 exe。构建完会用
`frontend/dist/index.html` 里的资源哈希名回查 exe，确认界面真的嵌进去了。

NSIS 查找顺序：`-NsisDir` → `%NSISDIR%` → `.local\tools\nsis` →
`C:\Program Files (x86)\NSIS` → PATH。CI 用 `choco install nsis`。

版本号唯一来源是 `internal/version/version.go`；`build-installer.ps1` 读它，
写进 `.local\installer-defines.nsh`，再由 `setup.nsi` `!include`。

> 不走命令行 `/DNAME=value`：仓库路径含空格（"Silver Wolf Launcher"），
> makensis 的 `/D` 不把值里的引号当分组符，命令行传路径必炸。

## 安装向导

四页 Modern UI 2，中英双语按系统语言自动选，不弹语言选择框。

| 页 | 内容 |
|---|---|
| 1 欢迎 | 产品名、版本号、三行介绍、权限说明 |
| 2 安装位置与快捷方式 | 可编辑路径 + 浏览、桌面/开始菜单两个开关、WebView2 状态 |
| 3 正在安装 | 真实步骤：复制程序 → 建快捷方式 → 注册卸载信息 → 完成 |
| 4 完成 | 安装成功、版本、"立即运行"开关 |

截图见 `docs/0.9.6/screenshots/`（真实屏幕抓取，不是 PrintWindow）。

### 配色：深色标题带 + 浅色内容区

第一版做的是整窗深色，实测**不可读**：深底上，复选框文字、路径框、浏览按钮
全是黑字。原因在下面「踩过的坑」第一条。

现在：顶部标题带与左侧 164×314 面板是深色（`#12141C`，位图 + STATIC，颜色完全
可控），内容区是浅色（`#F7F8FA`）。所有原生控件都在浅色底上，对比度天然正确，
**不受系统深色主题影响**——这台机器就是 `AppsUseLightTheme=0`，即深色主题。

### 字体

系统默认字体在中文下是 8pt 宋体，偏小。`.onInit` 里建一次
`Microsoft YaHei UI 10pt`（正文 400 / 小标题 700），逐控件 `WM_SETFONT`。
**句柄全程不删**：删了而控件仍握着它，重绘时整行消失。

### 踩过的坑（都在 `setup.nsi` 里留了注释）

| 坑 | 后果 | 做法 |
|---|---|---|
| `SetCtlColors` 只对 STATIC 生效 | EDIT / BUTTON / CHECKBOX 永远用系统配色。整窗深色 ⇒ 深底黑字，完全不可读 | 内容区用浅色；不给这三类控件设颜色 |
| `SetCtlColors $HWNDPARENT` | 外层对话框的颜色会让孩子控件退化成无主题绘制，按钮/复选框变深底黑字 | 只碰 1034/1037/1038/1256 这几个 STATIC |
| `PrintWindow` 画不出主题控件 | 截图里按钮是浅色、文字可见，实际窗口是深底黑字——**缺陷就是这样漏掉的** | 验收必须用 `CopyFromScreen` 抓真实像素 |
| `ManifestDPIAware true` | NSIS 按新字体度量放大控件却不放大对话框，150% 缩放下正文被右边切掉 | 不加；由 Windows 整体虚拟化缩放 |
| 中文没有空格，`SS_LEFT` 只在空格断行 | 整段中文被右边裁掉 | 文案手写 `$\r$\n`，单行 ≤ 22 汉字 |
| 头部副标题过长 | 折到第二行，被标题带下沿裁掉 | 副标题压到一行内 |
| 标签用页面底色做背景 | 与对话框实际底色差一号，出现比页面略深的方块 | 用 `transparent` |
| `MUI_INSTFILESPAGE_COLORS` 配深色 | 日志框变深、正文仍是黑的 | 用系统默认配色 |
| 自定义字号 + 固定控件高度 | 文字比盒子高，压到下一行 | 按字号重算每个控件高度 |
## 权限边界

`RequestExecutionLevel user`，整个安装过程不请求管理员权限。`build-installer.ps1`
每次都会回读 setup.exe 的清单，断言 `level="asInvoker"` 且不含
`requireAdministrator`——这是可验证的证据，不是口头承诺。

安装器**只**做这些：

| 位置 | 动作 |
|---|---|
| `%LOCALAPPDATA%\Programs\SilverWolfLauncher` | 写 4 个文件 + `uninstall.exe` |
| `HKCU\...\Uninstall\SilverWolfLauncher` | 写卸载项 |
| `%USERPROFILE%\Desktop` | 一个 .lnk |
| `%APPDATA%\Microsoft\Windows\Start Menu\Programs` | 一个文件夹 + 两个 .lnk |

**不做**：写 HKLM、改系统代理、改 hosts、动机器级证书存储、装根 CA、加 Defender
排除项、改其他用户的文件、碰游戏目录。

运行阶段的权限沿用原有逻辑：私服模式的 UAC 由启动器自己按需申请（`--private`
子进程），与安装无关。

## 路径契约

| 内容 | 位置 | 卸载时 |
|---|---|---|
| 程序 | `%LOCALAPPDATA%\Programs\SilverWolfLauncher` | 删除 |
| 配置 | `%APPDATA%\SilverWolfLauncher\silverwolf.json` | **保留** |
| 日志 | `%APPDATA%\SilverWolfLauncher\logs` | **保留** |
| security 缓存 | `%APPDATA%\SilverWolfLauncher\cache\security` | **保留** |
| 素材 | `%APPDATA%\SilverWolfLauncher\artwork` | **保留** |
| 游戏 / 服务端 / MOD | 用户自选目录 | 从不触碰 |

程序目录与用户数据目录互不包含，这是"卸载不删配置"的结构性保证，不靠卸载脚本
小心翼翼。`$INSTDIR` 也只在空了才 `RMDir`——用户往里放过东西就留着。

## 升级

1. `InstallDirRegKey HKCU ... InstallLocation` 让安装器默认沿用上次的目录；
2. 读 `DisplayVersion` 判断是全新安装还是升级，安装页副标题随之改变；
3. 覆盖 exe 与文档、刷新快捷方式、刷新卸载项；
4. 配置、日志、security 缓存、各路径一律不动。

应用正在运行时：

- 先按窗口标题 `银狼 · Silver Wolf` 找主窗口，找不到再探测 `SilverWolf.exe`
  是否被独占（文件存在且打不开写句柄才算"在跑"）；
- 发 `WM_CLOSE`——和用户点窗口右上角的叉完全一样，**不是强杀**；
- 等 1.5 秒仍在，弹「重试 / 取消」；静默安装（`/S`）下不弹窗，直接以退出码 2 结束。

## 卸载

`uninstall.exe`（在"应用和功能"里显示为 Silver Wolf Launcher，`NoModify`/`NoRepair`）
只删安装器自己放进去的东西；用户数据全部保留。卸载器同样有运行检测。

## WebView2

Wails v3 alpha.74 在缺 WebView2 时只在 `setupChromium()` 里记一条日志就返回——
窗口照开、内容空白，用户分不清是"启动器坏了"还是"系统缺组件"。所以两处都探测：

- **安装器**：查
  `HKLM\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-…}`、
  `HKLM\SOFTWARE\Microsoft\EdgeUpdate\Clients\{…}`、
  `HKCU\Software\Microsoft\EdgeUpdate\Clients\{…}` 的 `pv`（`0.0.0.0` 视为没有），
  在安装页显示状态；缺失时给一句提示并可打开微软官方下载页，**不下载、不静默安装**。
- **程序自身**：`main.go` 启动前用同一个 loader 探测，缺失时弹一个说明框并给出
  官方链接，而不是开一个空窗口。命令行版本不受影响。

Windows 11 自带 Evergreen 运行时；精简镜像、部分 LTSC 可能没有。**不把运行时装进
安装包**：体积、更新、许可都该由微软负责。

## 签名

支持 Authenticode，但当前仓库没有有效证书，所以产物是**未签名**的——
不自签冒充可信发布者，也不在发布说明里声称已签。

配置齐了就自动签：

```powershell
$env:SW_SIGN_PFX = 'C:\path\cert.pfx'
$env:SW_SIGN_PASSWORD = '...'
# 或者用证书库指纹
$env:SW_SIGN_THUMBPRINT = 'ABCDEF...'
```

`scripts/signing.ps1` 会调用 `signtool sign /fd SHA256 /tr <ts>` 并立刻
`signtool verify /pa` 回验。CI 里对应 Secrets：`SW_SIGN_PFX_BASE64`、
`SW_SIGN_PASSWORD`、`SW_SIGN_THUMBPRINT`。配了证书却找不到 signtool 时直接失败，
不产出"看起来签过"的包。

## 验收

`scripts/installer/test-installer.ps1` 是唯一算数的验收，24 项检查，全部静默跑：

- 全新安装到**含中文和空格**的路径；程序文件、卸载器、快捷方式、HKCU 卸载项
- 不含 CLI 与任何外部工具
- 升级沿用在原位置、版本号更新、配置与日志字节不变、不清理未知文件
- 程序运行时再次安装不破坏产物
- 卸载后程序文件与快捷方式消失、目录只在空了才删、用户配置与日志保留
- ZIP 解压后能直接启动出主窗口

本机（Windows 11，**非管理员会话**）实测全部通过。

## 已知限制

- 未签名，首次运行会有 SmartScreen "未知发布者" 提示。
- 安装器是 DPI 非感知的，150%/200% 缩放下整窗被系统放大，位图会略软。
- 欢迎页与完成页的正文用的是 MUI 模板字体（约 9pt），比安装选项页的 10pt 略小；
  改模板字号会让固定的控件高度失配、重新出现文字压行，暂不动。
- 进度页的日志是系统默认浅色，没有跟品牌配色统一——深色覆盖会让正文变黑不可读。
- 不做差量更新、不做后台更新服务：升级就是重新跑一遍新版 Setup。
- 运行检测里"礼貌关窗"依赖窗口标题；标题改了仍能靠文件占用检测，只是不再能发 WM_CLOSE。