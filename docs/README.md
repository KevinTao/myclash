# MyClash 文档

MyClash = 用 [mygo](https://github.com/egoist/mygo)（Go 桌面框架）重写 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev)（Tauri + Rust）。

## 阅读顺序

| 步骤 | 文档 | 内容 |
|---|---|---|
| 1 | [01 功能需求文档](01-product-requirements.md) | 以 Clash Verge v2.6.0 为基线的完整功能清单：8 个页面、141 条功能需求 + 16 条非功能需求（P0/P1/P2）、91 命令覆盖矩阵、设置项全目录、数据格式、非功能指标、范围外项 |
| 2 | [02 技术架构 v0.2](02-technical-architecture.md) | 现状架构剖析 + 目标架构：**UI 用 mygo 原生 UI 全量重写**（无 WebView/无 IPC）、Go 包结构、状态与刷新模型、页面级控件映射、内核嵌入、提权服务、系统代理、托盘、主题/i18n、测试策略、风险与 ADR、91 命令映射 |
| 3 | [03 开发规则](03-development-rules.md) | 硬约束、分支/提交/评审、质量门禁、测试策略、性能与资源预算、依赖与许可、安全与隐私、发布、ADR 与例外流程 |
| 4 | [04 代码规范](04-coding-standards.md) | Go 包结构、错误处理、并发、日志、配置持久化、**原生 UI 编码规范**、内核交互、系统集成、测试、i18n、静态检查配置 |
| — | [项目宪章](../.specify/memory/constitution.md) | 六条核心原则 + 技术约束 + 治理规则（最高约束，docs/03·04 为其展开） |

> 下一步（第 5 步）：`speckit-specify` 以架构文档 §12 的 **M1 垂直切片**（首页 + 代理页 + 系统代理 + 托盘）为首个 feature，生成 `specs/001-.../spec.md`。

## 本地钩子（克隆后执行一次）

```bash
git config core.hooksPath .githooks
git config commit.template .gitmessage
```

- `.githooks/commit-msg`：校验提交信息格式、正文长度与 `Refs`（规则见 [03 开发规则](03-development-rules.md) §4）
- `.githooks/pre-commit`：`gofmt` 检查、`go vet`、注释完整性（`checkdoc`）

## 分析基线（可复现）

| 项 | 值 |
|---|---|
| Clash Verge Rev | v2.6.0，commit `389dddf51204984e91a9769c3dee08db2eeefbb2`（2026-11-10） |
| mygo | v0.8.3，commit `fececd37d75f0d1d704c7be4321235b15ac99beb`（2026-11-11） |
| mihomo（内核） | Go 模块 `github.com/metacubex/mihomo` v1.19.33（GPL-3.0） |
| 分析方式 | 两个仓库均浅克隆到临时目录做源码取证（`path:line` 引用），并对内核嵌入做了实际编译与运行验证 |

## 已完成的关键验证

```text
# 内核可作为 Go 库嵌入并运行（纯 Go，无 cgo）
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o embedtest .
→ 49 MB；依赖模块 178 个
./embedtest
→ executor.ParseWithBytes 成功；route.ReCreateServer 启动
→ GET /version  {"meta":true,"version":"1.10.0"}
→ GET /configs  → 完整配置 JSON（tun/tuic-server 等字段齐全）
```

结论：进程内嵌内核可行（默认方案）；TUN 仍需 root，故服务模式 + sidecar 作为必要补充。

## UI 技术形态（v0.2 更正）

界面**不使用 WebView/HTML/CSS/JS**，全部用 mygo 原生 UI（package `ui`，Go + GPU 绘制）重写：

- 状态在 Go，视图是 `func (a *App) View(c *ui.Context)`，每帧按状态重建，`Invalidate` 时才重绘；
- 无 IPC、无 TypeScript、无 Vite/pnpm，构建链只剩 `go build`；
- MUI 控件已有对应实现（Table/List/Outline/Chart/CodeEditor/DiffViewer/Markdown/Sidebar/Router/Dialog/Toast/Form…），只有「CSS 注入」这类 Web 定制能力被移除；
- UI 测试用 `ui.NewTester` 在无窗口环境跑（替代 vitest）；
- 表格与列表组件的设计对照、用法与尺寸约定见 [ui/table.md](ui/table.md) 与 [ui/list.md](ui/list.md)。

## 需要先解决的环境问题

- 本机 Go 为 **1.26.1**，mygo 要求 **≥ 1.27.3**（`go.mod`）。构建前需升级 Go 工具链。
- 上游 `github.com/MetaCubeX/mihomo` 仓库地址当前解析到一个无关项目，但 Go 模块代理仍可拉取。构建需锁定版本与校验和，并准备镜像（见 02 文档风险 R1）。
