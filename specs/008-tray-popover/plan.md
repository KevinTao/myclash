# Implementation Plan: 托盘快捷代理面板（008-tray-popover）

**Branch**: `008-tray-popover` | **Date**: 2026-11-29 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/008-tray-popover/spec.md`

## Summary

在桌面端左键点击系统托盘图标时，基于 `mygo.NewFlyout` 在托盘图标下方弹出紧凑的**深空主题**（Dark/Deep-Space only，无旋转 3D 星球背景）快捷代理面板，复用当前主窗口的深空渐变底色、柔和光晕与 `goglass` 玻璃组件风格，提供：
1. 代理运行状态、当前出口摘要、实时上传/下载速率、活跃连接数与 `goglass/linechart` 迷你流量折线图；
2. 系统代理与 TUN 独立快速开关、规则/全局/直连分流模式切换（含失败内联提示与真实状态回退）；
3. 策略组切换（切换至全局模式且存在 `GLOBAL` 组时自动定位，否则保留原组；直连模式提示直连）与可纵向滚动的全部节点列表（点击切换后保持面板打开，自动组只读标示）；
4. 「设置 → 基础 → 托盘左键点击」新增「快捷面板」选项并设为默认（即时生效），同时完整保留右键原生托盘菜单与「打开主窗口」入口。

## Technical Context

**Language/Version**: Go `1.27.4`（`CGO_ENABLED=0`，零 WebView）  
**Primary Dependencies**: `github.com/egoist/mygo v0.10.0`（含 `mygo.NewFlyout`、`mygo/ui`）、`github.com/kevintao/goglass`（`card`/`linechart`/`segmented`/`toggle`/`button`/`badge`/`dropdown`/`alert`/`empty`）、`github.com/metacubex/mihomo v1.19.33`  
**Storage**: 复用 `verge.yaml`（`internal/config/verge` + `internal/config/store.MergeYAMLKeepingUnknown` 原子写），仅在 `tray_event` 字段新增合法值 `"popover"` 并设为默认  
**Testing**: `go test -race`（单元测试 + `mygo/ui.Tester` 无窗口视图测试）、`go vet`、`golangci-lint`、三平台交叉构建验证  
**Target Platform**: macOS / Windows（原生左键 Flyout 弹层 + 右键菜单）、Linux（优雅降级保留原生托盘菜单）  
**Project Type**: 单进程原生桌面客户端（Go + GPU 渲染）  
**Performance Goals**: 托盘左键弹出耗时 < 150ms；跨窗口状态同步 < 500ms；实时速率与迷你折线图刷新无布局抖动、无 3D 地球着色器开销  
**Constraints**: 强制固定深空主题（忽略主窗口浅色/跟随系统设置）；严禁引入 WebView 或新增外部依赖；UI 只读 `app.Snapshot`，不持有业务状态  
**Scale/Scope**: 紧凑悬浮窗体（360×520 DIP），支持多策略组与 30+ 节点流畅滚动；涉及约 4 个既有包的小范围增量改动（`main`/`tray.go`、`internal/config/verge`、`internal/ui`、`locales`）

## Constitution Check

*GATE: Evaluated before Phase 0 research and re-checked after Phase 1 design — ALL PASS.*

| 宪章原则 | 检查结果 | 说明 |
|----------|----------|------|
| **I. 单进程、纯 Go、无 WebView** | PASS | 完全基于 `mygo.NewFlyout` + `mygo/ui` + `goglass` 实现，`CGO_ENABLED=0` 三平台可构建，零 WebView/新增依赖。 |
| **II. 状态即真相，界面是状态的函数** | PASS | `Shell.QuickPanel` 只读 `app.Snapshot`，所有开关/模式/节点动作走 `app.App` 单一通道；仅在 `Shell` 持有最小纯视图交互态 `popoverViewState`，不放入 `ui.Local`。 |
| **III. 错误必须分类、可恢复、可解释** | PASS | 系统代理、TUN（含权限不足/未装服务）与分流模式切换失败均就地展示清晰可读原因并回退至快照真实状态，不吞错、不破坏现有连接。 |
| **IV. 用户数据不可损坏，兼容不可破坏** | PASS | `verge.yaml` 仍走 `MergeYAMLKeepingUnknown` 原子写；仅扩展 `tray_event` 枚举值 `"popover"`，无破坏性字段变更。 |
| **V. 安全默认、隐私默认** | PASS | TUN 权限检查与提权边界复用既有安全链路，不新增后台端口、不记录敏感信息、不引入遥测。 |
| **VI. 可测量的质量门禁** | PASS | 新增配置单测、设置页视图测试与完整 `popover_test.go`（`ui.Tester`），并纳入 `go test -race`、`go vet`、`golangci-lint`、`go generate ./locales/...` 与三平台构建验证；全部导出/非导出函数按规范写全注释。 |

## Project Structure

### Documentation (this feature)

```text
specs/008-tray-popover/
├── spec.md                              # 需求规格（含 Clarifications）
├── plan.md                              # 本技术设计方案
├── research.md                          # Phase 0 技术调研与决策
├── data-model.md                        # Phase 1 数据模型与状态转移
├── quickstart.md                        # Phase 1 验证与手工验收指南
├── contracts/
│   └── popover-ui-contract.md           # Phase 1 托盘、视觉与设置契约
└── checklists/
    └── requirements.md                  # 规格质量检查单（16/16）
```

### Source Code (repository root)

```text
tray.go                                  # 改造托盘左键按 TrayClick 实时分发（Flyout/主窗口/菜单/无）、右键弹窗菜单、SnapshotHook 刷新与退出清理
internal/
├── config/
│   └── verge/
│       ├── model.go                     # 新增 TrayPopover = "popover"，更新 Default() 与 Normalize() 默认值
│       └── model_test.go                # 更新默认与归一化测试覆盖 TrayPopover
└── ui/
    ├── shell.go                         # Shell 新增 popoverViewState 字段与 SetPopoverDismiss 回调绑定
    ├── popover.go                       # 新增：Shell.QuickPanel 深空主题托盘快捷面板（状态/流量折线图/系统代理与TUN开关/分流模式/策略组与可滚动节点列表/打开主窗口）
    ├── popover_test.go                  # 新增：ui.Tester 无窗口视图测试（覆盖 FR-005～FR-019 与边界场景）
    ├── page_settings_general.go         # 在「托盘左键点击」行新增「快捷面板」首选项
    └── page_settings_general_test.go    # 更新设置页托盘点击行为测试
locales/
├── zh-Hans.json                         # 新增托盘快捷面板与「快捷面板」选项中文文案
├── en.json                              # 新增对应英文文案
└── catalog_gen.go                       # 通过 go generate ./locales/... 自动生成
```

**Structure Decision**: 严格遵循 `docs/04-coding-standards.md` 既有目录归属，不新增顶层目录或子包：托盘宿主与 Flyout 生命周期留在根包 `tray.go`；视图层留在 `internal/ui/popover.go`（与 `page_home.go`、`page_home_charts.go` 同包复用 `goglass` 皮肤与图表格式化工具）；配置枚举留在 `internal/config/verge/model.go`；多语言文案统一走 `locales/` 生成物。

## Complexity Tracking

> 无宪章违规项，无需例外审批。
