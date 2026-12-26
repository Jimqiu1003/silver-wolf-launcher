# GameLab 原生服务端

在游戏库选择「鸣潮」，总览管理独立客户端，服务端页可以单独启停、查看日志、检查源码更新。服务端不需要 Docker。关闭界面后，管理进程会继续运行，重新打开银狼即可停服。退出游戏后再停服，等待游戏、登录、配置三个进程依次退出。

## 本机布局

以包含 `PrivateServers` 的 GameLab 为根。优先读取用户配置目录的 `game-lab.json` 中的 `root`，否则从现有服务端或 XXMI 位置推断，最后检查固定盘的 `06_Game-Lab`。鸣潮路径均相对 `PrivateServers/Wuthering Waves`。

| 位置 | 用途 |
| --- | --- |
| `Clients/CN-4.0` | 独立正式客户端，检查 common 元数据和本地资源版本。目录名和文件存在性无法证明客户端能登录 |
| `Server/zizzy-current` | [zizzy](https://git.xeondev.com/CoLynch/zizzy) 的 4.0 LIVE 工作树，程序位于 zig-out/bin，数据位于 assets/BinData |
| `Server/zizzy-current/state` | 仅按需读取 account/link 和 player 下的等级与普通物品，不读取凭据，不推断在线状态 |
| `Ops/Backups` | 更新前保留 state、已有旧式存档、BinData 和运行文件。备份可能包含凭据，请勿上传 |

仅使用已配置的私服入口，缺失时不会回退到官服。MOD 使用 [XXMI 的启动接口](https://github.com/SpectrumQT/XXMI-Launcher/wiki/More-Start-Options)，需要用户已在 XXMI 安装 WWMI，且游戏目录与自定义入口均对应独立客户端。银狼只管理该 importer 的 Mods 一级目录。安装包不附带客户端、补丁、WWMI 或游戏数据。

## 更新与恢复

「检查更新」对照固定上游 master。「备份并更新」会从上游获取并构建代码，请先确认信任该来源。需要 Git、Tools 下的 Zig 0.16.0、干净的 master 和可快进历史。仅更新同一 LIVE 系列的服务端源码和二进制，客户端与 BinData 需另行核对。先在临时工作树构建，复查状态后再切换。

若切换中断，银狼会阻止启动。查看 `%APPDATA%/SilverWolfLauncher/games/wuwa/pending-update.json` 中的旧提交、目标提交与备份路径。停服并保留现状，在独立目录核对旧提交、恢复对应程序和数据，确认一致后再移走标记。不要将旧版本存档直接合并进新服。

## 适配接口与验收

1. 在 `internal/gamelab` 定义 Spec，声明受控相对路径、进程顺序和每个端口的协议及所属服务。由 `internal/adapters/lab` 静态注册，按实际能力声明。当前通用部分包括路径解析、托管进程、并发锁、日志过滤和端口归属。
2. 版本识别、启动参数、更新源、存档格式和 importer 规则是游戏特有逻辑。新增游戏需分别实现并测试，未支持的接口应拒绝请求。前端只传游戏 ID 和已知操作，不传命令。
3. `LabStatus` 提供只读快照，`LabAction` 处理操作，`LabPlayers` 单独读取存档，`LabMods` 和 `ToggleLabMod` 操作当前游戏的目录。切换工作区销毁旧轮询。
4. 验收时分别记录服务进程、监听、客户端、连接及游戏内登录。只认 127.0.0.1 上独占且 PID、创建时间吻合的端口。子进程保留代理并追加本机 NO_PROXY，不能据此推断游戏遵从该变量。TCP 连接也不能证明 UDP 游戏会话成功。测试应覆盖重复启动、错误归属、敏感日志、并发更新和停服后端口释放。
