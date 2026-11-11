# Implementation Plan: 首个可用闭环（外壳 + 首页 + 代理页 + 系统代理 + 托盘）

**Branch**: `main`（未创建功能分支） | **Date**: 2026-11-11 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-core-shell-proxy/spec.md`

**本计划的范围约定**：按用户要求，**本次只把「阶段 A：项目创建与初始化」规划到可执行粒度**；阶段 B～E 仅给轮廓与依赖关系，待阶段 A 验收通过后再细化。这样做的原因是：在 `go.mod`、目录骨架、i18n 生成链、`checkdoc` 与 CI 门禁落地之前，任何功能实现都无法被验收（开发规则 §7 的门禁全部依赖它们）。

## Summary

用 mygo 原生 UI + Go 后端重建一个可用的代理客户端首版：打通「导入订阅 → 选节点 → 开启系统代理 → 托盘常驻」主链路。技术上沿用已定架构（`docs/02` v0.2）：单进程、无 WebView、内核进程内嵌入、状态即视图。

本计划的第一阶段（A）交付一个**可构建、可运行、可测试、可被 CI 门禁约束的项目骨架**：`go.mod`、目录树、`mygo.json`、`main.go`、外壳（导航 + 路由 + 主题）、i18n 生成链、`tools/checkdoc`、`golangci-lint` 配置、GitHub Actions、首个视图测试与 ADR。阶段 A 完成即意味着「工程化规则 01～04 全部可执行」，之后每个切片都能按同一套门禁交付。

## Technical Context

**Language/Version**: Go 1.27.3（`go.mod` 固定；纯 Go，`CGO_ENABLED=0`）

**Primary Dependencies**:
- `github.com/egoist/mygo` v0.8.3（外壳 + 原生 UI；MIT）
- `github.com/metacubex/mihomo` v1.19.33（内核，GPL-3.0；阶段 A 只引入依赖，阶段 C 启用）
- `gopkg.in/yaml.v3`（配置保真读写）
- `github.com/dop251/goja`（配置脚本；阶段 D）
- `golangci-lint`（CI 静态检查，非运行时依赖）

**Storage**: 本地文件（YAML/JSON），沿用 Clash Verge 布局：`verge.yaml`、`profiles.yaml`、`profiles/`、`clash-verge.yaml`、`ui_state.json`。阶段 A 只读写 `ui_state.json` 与空 `verge.yaml`。

**Testing**: 标准库 `testing` + `ui.NewTester`（无窗口渲染、点击、输入、断言）；`go test -race`；GUI 冒烟用 `MYGO_E2E=1`。禁止依赖墙钟时间与真实网络。

**Target Platform**: macOS 12+、Windows 10 1809+、Linux x64/arm64（GTK3；托盘需 libayatana-appindicator3）。无 WebView 依赖。

**Project Type**: 桌面应用（单二进制、单进程）

**Performance Goals**: 启动到可交互 ≤ 3s（SC-002）；选节点生效 ≤ 1s、界面反馈 ≤ 200ms（SC-003）；300 节点/30 组下 ≥ 55fps（SC-004）；空闲内存 ≤ 60MB（NFR-02）；发布产物 ≤ 60MB（NFR-03）。

**Constraints**: 无 cgo；不引入 Web 前端构建链；单实例；退出必须还原系统代理（SC-006）；不得采集遥测；整体 GPL-3.0。

**Scale/Scope**: 本切片 26 条功能需求、9 条成功标准；全局 8 个页面、141 条功能需求 + 16 条 NFR。阶段 A 只交付骨架与 2 个真实页面（首页/代理）的占位，其余页面为占位路由。

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 判定 | 依据 / 落实方式 |
|---|---|---|
| I. 单进程、纯 Go、无 WebView | ✅ PASS | 仅依赖 `mygo` 的 `ui` 包；不引入任何浏览器运行时；CI 用 `CGO_ENABLED=0` 三平台构建 |
| II. 状态即真相，界面是状态的函数 | ✅ PASS | 阶段 A2 落地 `App` + `Snapshot` + `Publisher`；视图只读快照；`checkdoc` 与评审清单约束视图内 I/O |
| III. 错误必须分类、可恢复、可解释 | ✅ PASS | 阶段 A2 同时落地 `internal/errs`（`Kind` 枚举 + `Wrap`/`KindOf`），后续全部错误经此出口 |
| IV. 用户数据不可损坏，兼容不可破坏 | ✅ PASS | 阶段 A 只读配置、写 `ui_state.json`，且必须经 `internal/config/store` 的原子写；不引入新格式 |
| V. 安全默认、隐私默认 | ✅ PASS | 本切片不涉及提权与监听；系统代理为用户显式触发；无遥测代码 |
| VI. 可测量的质量门禁 | ✅ PASS | 阶段 A5/A6 落地 `checkdoc`、`golangci-lint`、三平台构建、体积基线；SC-002/003 在阶段 D 起纳入测量 |

**结论**：无违规，无 `Complexity Tracking` 记录。唯一需要声明的设计取舍是「内核同时存在嵌入与 sidecar 两种形态」，但本阶段只实现嵌入，sidecar 属阶段 F（TUN/提权），已在 `docs/02` ADR-006/007 中论证。

## Project Structure

### Documentation (this feature)

```text
specs/001-core-shell-proxy/
├── plan.md              # 本文件
├── research.md          # Phase 0：技术决策与备选方案
├── data-model.md        # Phase 1：本切片的实体与状态机
├── quickstart.md        # Phase 1：创建、运行与验收的可执行指南
├── checklists/
│   └── requirements.md  # 规格质量检查表（已通过）
└── tasks.md             # Phase 2 输出（/speckit-tasks 生成，本命令不创建）
```

### Source Code (repository root)

```text
myclash/
├── main.go                     # 只做组装：App、窗口、托盘、热键、Run
├── go.mod / go.sum             # go 1.27.3 + tool github.com/egoist/mygo/cmd/mygo
├── mygo.json                   # 应用元信息（name/identifier/version/out/urlSchemes）
├── .golangci.yml               # 静态检查（docs/04 §15）
├── .github/workflows/ci.yml    # 门禁流水线（docs/03 §7.1）
├── locales/                    # ARB/ICU 目录：en.json、zh-Hans.json（+ 生成物）
├── resources/                  # 品牌 SVG、应用图标与托盘图标、helper、内置脚本
├── internal/
│   ├── app/                    # App、Snapshot、Publisher、用例
│   │   ├── app.go
│   │   ├── snapshot.go
│   │   └── publish.go
│   ├── ui/                     # 外壳与页面
│   │   ├── shell.go            # Sidebar + Router + 覆盖层
│   │   ├── router.go
│   │   ├── page_home.go
│   │   ├── page_proxies.go
│   │   ├── page_placeholder.go # 未实现页面占位（FR-004）
│   │   └── theme/theme.go
│   ├── errs/                   # Kind + Wrap + KindOf（原则 III）
│   └── config/store/           # 原子读写的唯一入口（原则 IV）
├── tools/
│   └── checkdoc/               # 注释完整性检查器（docs/04 §13.6）
│       ├── main.go
│       └── main_test.go
└── docs/                       # 01～04 既有文档
```

**Structure Decision**: 采用单模块单二进制布局（无前后端分离），因为 UI 与业务同进程（原则 I/II）。目录与文件归属严格按 `docs/04` §2.5 的决策表；`internal/` 下每个包必须有包注释（`checkdoc` 检查）。阶段 A 只创建表中已被使用的目录，避免空包。

## 阶段 A：项目创建与初始化（本次交付）

> 目标：从空仓库得到一个**能跑、能测、能被 CI 卡住**的骨架。阶段 A 结束时，`docs/03` §7.1 的全部门禁必须真实可执行（不是文档里的承诺）。

### A0. 决策与前置

| 项 | 决定 | 备注 |
|---|---|---|
| 模块路径 | `github.com/myclash/myclash` | 若改名，在首次发布前完成；改名成本随代码量线性上升 |
| Go 工具链 | 1.27.3，写入 `go.mod` | 本机当前 1.26.1，需先安装；CI 固定同一版本 |
| mygo CLI | `tool github.com/egoist/mygo/cmd/mygo` | 提供 `go tool mygo dev/build/generate` |
| 应用标识 | `io.github.myclash.myclash` | 与数据目录、深链注册相关，尽早固定 |
| 语言 | 首版 `en` + `zh-Hans` | 其余语言在 M4 补齐，目录结构现在定好 |

**完成判据**：上述 5 项写入 `mygo.json` / `go.mod` / ADR-0001。

### A1. 模块与最小可运行窗口

- 新建 `go.mod`（含 `tool` 指令与 `require github.com/egoist/mygo v0.8.3`）。
- `main.go`：`mygo.App.WhenReady` 中创建窗口（`StateKey: "main"`、最小尺寸、`Content: ui.View(a.View)`），`App.Run()`。
- `mygo.json`：name/identifier/version/out。

**验证**：`go build ./...`；`go tool mygo dev` 能打开窗口；`CGO_ENABLED=0 GOOS=windows go build ./...` 通过。

**完成判据**：窗口能打开且关闭不崩溃；三平台交叉编译通过。

### A2. 状态、发布器与错误分类

- `internal/errs`：`Kind`（9 类）+ `Wrap`/`KindOf`（`docs/04` §4.2 的代码直接落地）。
- `internal/app`：`App` 结构体、`Snapshot`（只含本阶段要用的字段）、`publish`（合并 + `RunOnMain` + `Invalidate`）。
- `internal/config/store`：原子写 `WriteYAML`/`WriteJSON`（临时文件 → fsync → rename → `.bak`）。

**验证**：`go test ./internal/errs/... ./internal/config/store/...`；测试覆盖「错误分类可反查」「写一半崩溃不破坏原文件（用注入的失败 WriteCloser 模拟）」。

**完成判据**：错误分类与原子写在后续所有模块之前就位，且各有单测。

### A3. 外壳：导航、路由、主题、占位页

- `internal/ui/shell.go`：`ui.Sidebar`（8 项，按 `docs/01` §4.1 顺序）+ `ui.Router`（8 条路由）。
- `internal/ui/theme`：跟随系统亮暗 + 用户主题接入点（阶段 A 只有默认值）。
- `internal/ui/page_placeholder.go`：未实现页面统一占位（FR-004），含「预计可用版本」。

**验证**：`ui.Tester` 断言：能点到 8 个导航项；每个路由渲染出对应标题；未实现页出现占位文案。

**完成判据**：视图测试通过；RTL 布局下导航不重叠（用 `ar` 伪语言抽查）。

### A4. i18n 生成链

- `locales/en.json` + `locales/zh-Hans.json`（ARB/ICU，扁平键，按 `docs/04` §12 命名）。
- `go tool mygo generate` 产出类型化函数；`internal/ui` 全部文案改为调用生成函数。
- 语言切换（FR-003）在阶段 A 只做「读取设置并生效」，切换入口在阶段 D 提供。

**验证**：`go tool mygo generate && git diff --exit-code locales/`；`grep -rn '"[^"]*[一-龥][^"]*"' internal/ui` 结果为「只剩测试文件」。

**完成判据**：无硬编码文案；生成物已提交且与源一致。

### A5. 工具链：checkdoc、lint、钩子

- `tools/checkdoc`：按 `docs/04` §13.6 的源码落地，补 `main_test.go`（覆盖：无注释函数、接口方法缺注释、导出字段缺注释、生成文件跳过、测试文件跳过）。
- `.golangci.yml`：按 `docs/04` §15 落地并跑通（允许对存量规则做一次性调整，调整必须在本 PR 说明）。
- `.githooks/pre-commit`：启用 `checkdoc`（已预留 `[ -d tools/checkdoc ]` 判断）。

**验证**：故意新增一个无注释函数 → `go run ./tools/checkdoc` 退出码 1；恢复后退出码 0；`golangci-lint run ./...` 通过。

**完成判据**：注释与 lint 门禁真实生效，且失败信息能定位到文件行号。

### A6. CI 流水线

- `.github/workflows/ci.yml`：`format`（gofmt）、`vet`、`lint`、`checkdoc`、`test`、`test-race`、`build-macos`、`build-windows`、`build-linux`、`size-budget`、`i18n-generated`、`commit-msg`（校验 PR 内提交信息，防 `--no-verify`）。
- 缓存 Go 模块与构建缓存；工具链锁定 1.27.3。

**验证**：本地用 `act`（可选）或逐条手工执行 §7.1 的命令；至少确认 `commit-msg` 与 `checkdoc` 两个 job 在故意失败时能红。

**完成判据**：10 个必需检查全部能独立失败/通过，且耗时合理（单个 job < 5 分钟）。

### A7. 首个真实视图测试与快照

- `internal/ui/shell_test.go`：用 `ui.NewTester` 覆盖「导航切换 + 占位页 + 主题切换」。
- 快照：渲染一帧存为 PNG 基线（深浅各一），用于后续主题回归。

**验证**：`go test ./internal/ui/...`；快照差异阈值断言。

**完成判据**：测试在无窗口环境稳定通过（连续 20 次无 flake）。

### A8. 文档与 ADR 同步

- `README.md`：补「开发环境准备（Go 1.27.3）→ 启动 → 测试」三段。
- `docs/02`：若目录结构与本计划有偏差，同步修正（不允许文档与代码不一致）。
- 新增 `docs/adr/0001-module-path-and-bootstrap.md`：记录模块路径、工具链、内核引入时机。

**验证**：评审确认「文档描述 = 实际仓库」。

**完成判据**：新人按 README 能在 15 分钟内跑起来。

### A9. 阶段验收清单

- [x] `gofmt -l .` 无输出
- [x] `go vet ./...` 与 `go vet -tags mygo_noinspector ./...` 通过
- [x] `golangci-lint run ./...` 通过（2.15.0，0 issues）
- [x] `go run ./tools/checkdoc -root .` 退出码 0
- [x] `go test ./... && go test -race ./internal/...` 通过（17 / 14 个包）
- [x] `CGO_ENABLED=0 GOOS=linux|windows go build ./...` 通过
- [x] `go tool mygo dev` 打开窗口，8 个导航项可点（人工验证过节点与模式切换）
- [x] `go tool mygo generate && git diff --exit-code locales/` 通过
- [x] 发布形态构建体积 56MB（预算 60MB，含内嵌内核）
- [x] 不合格提交信息被钩子拒绝（实测 3 次：缺 scope、标题超长、缺 Refs）
- [x] README 的「15 分钟上手」已由维护者按步骤复核

## 后续阶段（仅轮廓，待阶段 A 完成后细化）

| 阶段 | 内容 | 依赖 | 对应需求 |
|---|---|---|---|
| **B** 配置与订阅 | 配置文件模型、订阅拉取、导入/生效、错误分类 | A | FR-005、FR-008～FR-011 |
| **C** 内核与代理页 | 进程内引擎、就绪探测、策略组渲染、选节点、测速、模式切换、过滤 | A、B | FR-006、FR-012～FR-017 |
| **D** 系统代理与首页 | 三平台系统代理写入/读取/守卫、首页卡片、状态同步 | A、C | FR-007、FR-018～FR-021、SC-005 |
| **E** 托盘与生命周期 | 托盘菜单、关窗到托盘、单实例、退出清理与残留识别 | A、C、D | FR-022～FR-026 |
| **F**（后续切片） | TUN、提权服务、连接/规则/日志/解锁页、编辑器、备份、更新 | 全部 | docs/01 其余条目 |

## Complexity Tracking

> 本阶段无宪法违规，无需记录。若后续引入 sidecar 与嵌入双形态（阶段 F），必须在此登记并附 ADR。

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |
