# GameLab 原生服务端

在游戏库选择「原神」「绝区零」或「鸣潮」。总览管理客户端和 MOD，服务端页可以单独启停、查看日志、读取存档和检查更新。均不需要 Docker。关闭界面后服务端继续运行，重新打开银狼即可接管。先退出游戏，再正常停服。

银狼用本地文件检查版本，不把联网查新当成启动条件。原神和绝区零首次使用时优先选取客户端和服务端都匹配的版本，各版本独立保存存档和日志。鸣潮的两套 4.0 客户端共用同一服务端和存档。切换前须退出游戏、停止服务，选择保存在用户配置目录的 `games/<游戏 ID>/edition.json`。服务端可以独立运行，未完整校验的客户端不能启动。启动器不下载游戏包。XXMI 与游戏自身可能发起更新或资源请求。

## 本地 MOD 库

- 银狼使用当前游戏与版本对应的 XXMI 预设。若客户端磁盘暂时离线，预设与已选客户端绝对路径一致、独立 MOD 目录可访问时仍可管理。启动前另行检查客户端文件、版本和实际路径。检测到匹配的 SRMI 时可以在崩铁设置中采用并保存路径，仍需单独开启 MOD。
- 「MOD」页读取各组件的 `Mods` 目录。绝区零还能识别 [ZZZ Mod Hub](https://github.com/The-Sea-Man/ZZZ-Mod-Hub) 的 `category.json` 和 `.zmm-meta.json`，读取本地缓存的角色图标。角色头像仅用于分组。点击名称后再读取 MOD 预览图、文件大小和 INI 快捷键。银狼不下载图片，不改写第三方元数据。
- 勾选多项可批量切换。选择角色后可在同组只启用一个 MOD。使用 `DISABLED` 前缀启停，移动时检查目标同名项。若另一个工具已修改列表，请刷新后再操作。批处理失败时尝试回退，出现回退错误请按提示检查目录。避免同时使用两个管理器整理同一目录。
- 「方案」保存当前启停组合。项目增减后暂停应用不匹配的方案。撤销仅针对上次启停操作，移动和导入不在撤销范围内。标签、备注、收藏和方案按游戏、版本及实际路径保存在用户配置目录 `games/<游戏 ID>/mods/<分组>/mod-library.json`。
- 每次导入一个可信来源的 MOD 文件夹或 ZIP，需含可用的 INI。限制为 8192 个条目和 2 GiB，仅复制支持的资源文件，拒绝链接、程序和加载器配置。导入保留源文件，默认停用。

## 启动与显示设置

「通用」控制检测到游戏进程后如何处理银狼窗口，默认保留。原神、绝区零和鸣潮可分别设置客户端等待时间，默认 60 秒，不改变服务端超时或 XXMI 配置。绝区零和鸣潮可调整默认 MOD 选择，原神仍使用 GIMI 私服预设。启动器缩放、主题和这些偏好保存于本机 WebView 存储。「恢复本组默认」仅重置当前设置分组。组件页用于核对路径、版本和启动类型，展开「输入与日志」可查看当前预设。崩铁在「路径与端口」编辑本机配置，未保存的草稿在当前窗口内保留。系统代理和隧道网卡的状态在「高级 · 诊断」分开显示。请在 XXMI 内维护其命令和组件配置。

## 本机布局

以包含 `PrivateServers` 的 GameLab 为根。优先读取用户配置目录的 `game-lab.json` 中的 `root`，否则从现有服务端或 XXMI 位置推断，最后检查固定盘的 `06_Game-Lab`。下表的客户端和服务端路径相对相应游戏目录。

| 游戏 | 版本 | 客户端 | 服务端 | 本机端口 |
| --- | --- | --- | --- | --- |
| `Genshin Impact` | 本地 7.2 | `Genshin Impact Game` | `Servers/AstaPS-7.2` | TCP 8088、27028 和 UDP 22101 |
| `Genshin Impact` | 正式 7.3 | `Clients/CN-7.3` | `Servers/AstaPS-7.3` | 同上 |
| `ZZZ` | 测试 3.5.1 | `Client/CNBetaWin` | `Source/Cecilia` | TCP 12401、20501 |
| `ZZZ` | 正式 3.4 | `Clients/CN-3.4` | `Source/Cecilia-CN-3.4` | 同上 |

### 原神

使用已安装的 Java 21 和 GameLab 根目录的 `Tools/MongoDB/7.0.50/bin/mongod.exe`。AstaPS 目录包含 `resources`、`data`、`config.json`、`grasscutter-<版本>.jar` 和 `silverwolf-release.json`。发布记录含 `version` 与 64 位十六进制 `sha256`，只接受当前客户端系列。启动时校验 JAR 与 MongoDB 程序，先验证数据库本机端口归属和响应，再启动 Java。HTTP、游戏和数据库均绑定 `127.0.0.1`。两处数据库配置均指向 `mongodb://127.0.0.1:27028`，数据库名为 `grasscutter`，服务模式为 `HYBRID`，关闭 Web 控制台。

原数据库停服后，在总览选择「导入存档副本」。银狼读取 `mongodb-data`，先检查锁和文件状态，再逐文件校验副本，最终发布至所选服务端的 `mongo-native`。原目录始终保留，不会合并或覆盖已有副本。两个版本各自独立演进。启动服务端后按需读取账号名、角色 UID、等级和按物品 ID 汇总的数量，查询排除密码、令牌等字段。

可选的本地名称表放在 `Ops/ItemNames/zh-cn` 下，支持 `Item.txt`、`Weapon.txt` 和 `Artifact.txt`，每行按 `数字ID:名称` 编写，UTF-8 编码。可使用已有的 [Grasscutter Tools 索引](https://github.com/jie65535/GrasscutterCommandGenerator/tree/main/Source/GrasscutterTools/Resources/zh-cn)。未收录或存在冲突时只显示 ID。启动器不联网获取或分发名称表。

### 绝区零

Cecilia 的 `zig-out/bin/cecilia.exe` 与 `defaults/cecilia.zon` 要求来自同一版本，分别识别 `CNBetaWin3.5.1` 和 `CNPRODWin3.4.0`。网关和 HTTP 都使用 TCP。只用服务端自带的 `print-player` 读取 `cecilia-storage/players` 下的数字 ID 存档，按角色、音擎和驱动盘汇总，不读取 SDK 账号凭据，不显示无法验证的在线状态。

### 客户端和 MOD

银狼复用本机已安装的 [XXMI 预设](https://github.com/SpectrumQT/XXMI-Launcher/wiki/More-Start-Options)，通过 `--nogui --xxmi` 启动 GIMI 或 ZZMI，不写入 XXMI 配置。游戏文件夹与所选客户端必须指向同一实际目录。旧版本使用已经存在的配套私服入口。预设缺失或错配时保留服务端操作，不回退到官方入口。若 XXMI 中有旧版服务端预启动命令，可在 XXMI 停用该命令，避免重复拉起服务。银狼只会在服务端身份和监听已经核验后调用预设。

### 鸣潮

下表路径相对 `PrivateServers/Wuthering Waves`。

| 位置 | 用途 |
| --- | --- |
| `Clients/CN-4.0` 或 `Clients/Global-4.0` | 国服或国际服独立正式客户端，检查 common 元数据和本地资源版本。目录名和文件存在性无法证明客户端能登录 |
| `Server/zizzy-current` | [zizzy](https://git.xeondev.com/CoLynch/zizzy) 的 4.0 LIVE 工作树，程序位于 zig-out/bin，数据位于 assets/BinData |
| `Server/zizzy-current/state` | 仅按需读取 account/link 和 player 下的等级与普通物品，不读取凭据，不推断在线状态 |
| `Ops/Backups` | 更新前保留 state、已有旧式存档、BinData 和运行文件。备份可能包含凭据，请勿上传 |

已有手动选择时沿用该选择。首次打开时依次检查运行中的服务端、匹配的 WWMI 预设、通过检查的独立客户端。两套都可用时优先国服。两套都不可用时展示国服的检查结果，仍可单独管理服务端。可用 `select-live`、`select-global` 切换。

启动需要有效的三段式 4.0.x 版本号、完整的本地安装、客户端程序、独立入口和配套文件。普通启动使用国服 UHD 或国际服 HD。MOD 使用 [XXMI 的启动接口](https://github.com/SpectrumQT/XXMI-Launcher/wiki/More-Start-Options)，WWMI 游戏目录和自定义入口须匹配所选独立客户端。入口路径可加双引号，只允许省略参数或附加 `-krqlv=hd`、`-krqlv=uhd` 之一。启动器不改系统代理，不回退到官方入口。安装包不附带客户端、补丁、WWMI 或游戏数据。

## 更新与恢复

原神 7.2 和绝区零 3.5.1 测试版固定保留。原神正式版仅接受 [AstaPS](https://github.com/MeChen618/AstaPS) 同系列的 `grasscutter.jar`，校验发布地址、大小和 SHA-256。可复用已经存在的版本文件。停服后备份配置、旧 JAR、数据和独立数据库，最后原子切换版本记录。绝区零正式版只在配套的 `prod-3.4.0-cn` 分支对照更新，核对 Zig 0.17.1、服务端标签和存档路径，在临时工作树构建并备份后快进。更新不会升级客户端。备份在各游戏的 `Ops/Backups`，其中含个人存档，勿上传。

### 鸣潮更新

「检查更新」对照固定上游 master。「备份并更新」会从上游获取并构建代码，请先确认信任该来源。需要 Git、Tools 下的 Zig 0.16.0、干净的 master 和可快进历史。仅更新同一 LIVE 系列的服务端源码和二进制，客户端与 BinData 需另行核对。先在临时工作树构建，复查状态后再切换。

若切换中断，银狼会阻止启动。查看 `%APPDATA%/SilverWolfLauncher/games/wuwa/pending-update.json` 中的旧提交、目标提交与备份路径。停服并保留现状，在独立目录核对旧提交、恢复对应程序和数据，确认一致后再移走标记。不要将旧版本存档直接合并进新服。

## 适配接口与验收

1. 在 `internal/gamelab` 定义 Spec，声明受控相对路径、进程顺序和每个端口的协议及所属服务。由 `internal/adapters/lab` 静态注册，按实际能力声明。当前通用部分包括路径解析、托管进程、并发锁、日志过滤和端口归属。
2. 版本识别、启动参数、更新源、存档格式和 importer 规则是游戏特有逻辑。新增游戏需分别实现并测试，未支持的接口应拒绝请求。前端只传游戏 ID、已显示的版本通道和已知操作，不传命令。
3. `LabStatus` 提供只读快照，`LabAction` 处理操作，`LabPlayers` 单独读取存档，`LabMods` 和 `ToggleLabMod` 操作当前游戏的目录。切换工作区销毁旧轮询。
4. 验收时分别记录服务进程、监听、客户端、连接及游戏内登录。只认 127.0.0.1 上独占且 PID、创建时间吻合的端口。子进程保留代理并追加本机 NO_PROXY，不能据此推断游戏遵从该变量。TCP 连接也不能证明 UDP 游戏会话成功。测试应覆盖重复启动、错误归属、敏感日志、并发更新和停服后端口释放。

命令行使用 `silverwolf-cli.exe lab <genshin|zzz|wuwa> <操作>`。`status` 查看本地环境，`select-local` 和 `select-live` 切换双版本，`import` 仅为原神复制存档，`start`、`stop`、`logs` 管理服务端，`players` 只输出汇总数量。`mods` 使用所选版本的已有 XXMI 预设。开发时可设置 `SILVERWOLF_LAB_SMOKE=1` 后运行 `go test -v ./internal/gamelab -run TestConfiguredOfflinePairs`，只读核对实际安装，默认测试只使用临时目录。

## 本机图库

可以直接在「总览 → 更换封面 → 使用本地图片」选择图片。要在多张海报间切换，把有权使用的 JPEG、PNG 或 WebP 放进 %APPDATA% 下的 SilverWolfLauncher/artwork/posters 目录，按游戏分别存放在 hsr、wuwa、genshin 和 zzz 子目录。每个目录最多显示 32 张，每张不超过 8 MiB，只读取本层文件。两位数字加短横线的文件名前缀用于排序。切换页面后重新读取。

有旧封面时保留原图。初次使用时，未单独指定的游戏库图片会跟随总览所选海报。可以在「游戏库卡片」下单独选图或调整左右位置。可选的 focus.json 用文件名映射到 0 至 100 的水平取景百分比，默认 50。选图与取景偏好由本机 WebView 保存。删除某张海报后回退到原封面或其余可用图片。程序不联网获取图库。

## 本机服务端自检

崩铁可在「服务端」选择「测试服务端」，也可运行 silverwolf-cli server test。仅接受已配置完成、版本相符、使用回环地址的本机服务端。检测已有服务、游戏或会话时拒绝复用。启动后核对 TCP 和 UDP 端口所属进程、初始化日志与调度响应，再向本次进程请求正常退出。未能正常停止时保留服务端并提示处理。

原神、绝区零和鸣潮可单独启动本机服务端。独立客户端未完整安装时，服务端的端口和日志仍可检查。鸣潮历史 Client 目录只用来核对版本，不会加入可启动版本列表。端口和接口通过不能证明客户端已登录。
