# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 的结构，版本号按阶段推进。

## [Unreleased]

### 计划中
- P1 核心启动引擎（CLI）
- P2 网络重定向打通

---

## [0.1.0] - 2026-11-28

P0：资产与技术盘点。**只产出文档，不改任何现有源码。**

### 新增
- `docs/PRD.md` — 产品需求与 v1.0 验收标准
- `docs/ARCHITECTURE.md` — 分层架构、5 条 ADR、会话状态机、网络/注入设计
- `docs/DEVELOPMENT.md` — 环境、构建、测试、风险操作清单
- `docs/UPSTREAM.md` — 7 个上游依赖的版本锁定与许可证义务
- `docs/TECHNICAL-INVENTORY.md` — 现有代码能力边界、可复用资产、缺口
- `docs/ROADMAP.md` — P0–P6 计划与工时
- `CHANGELOG.md`

### 盘点结论（摘要）
- 工作区已存在 git 项目（HEAD `59ea765`），当前是围绕 Cyrene 的运维面板；核心入口 `Launcher/Start-Cyrene.cmd` 已随目录删除而失效。
- 真正可复用的核心是 2026-11-27 的自建启动器：已解决 UAC 提权、双 DLL 注入、MITM 代理起停。
- 三大缺口：双模式状态机、网络重定向打通、服务端版本管理。
- 许可证纠错：Cyrene 为 **MIT**（非 GPLv3）；XXMI/SRMI 为 GPL-3.0；March7thHoney 为 AGPL-3.0。结论是 XXMI/SRMI/服务端只作外部程序接入，不链接、不分发。

### 未做
- 未修改 `main.go` / `launcher_windows.go` / `ui/*` 任何一行
- 未处理 5 个未提交文件的既有改动
- 未提交 git commit（等待确认）

---

## 历史（P0 之前）

### 2026-11-19 — `59ea765` Build Silver Wolf local launcher with Cyrene themes
基于 CyreneLauncher v1.2.6 的 Go + Wails 写法建立桌面壳：崩铁/原神两张状态卡、路径设置、AstaPS 日志摘要、主题背景切换。
