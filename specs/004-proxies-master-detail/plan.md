# Implementation Plan: 代理页双栏工作台

**Branch**: `004-proxies-master-detail` | **Date**: 2026-11-16 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/004-proxies-master-detail/spec.md`

## Summary

对应 PRD 中 PX-01/03/05/06/10/11 的展示与交互要求。把代理页从“单列、可折叠的分组长列表”改为“左侧组总览 + 右侧单组工作台”。右侧节点区改用按宽度自适应的 2–4 列虚拟化网格，节点卡片常驻显示名称、协议、地区与延时；默认详细密度，支持默认/延时/名称/地区四种排序，全部/可用/未测/需关注四种筛选，“本组/全部”两种搜索作用域，以及“主力地区 + 其他”地区筛选。

数据层同步修正三处与规模直接相关的问题：全部测速按唯一节点去重（现网约 835 次请求 → 74 次）、测速结果在所有包含该节点的组之间保持一致、自动选择组标记为只读。协议取自内核返回的类型，地区从节点名派生（旗帜/中文地区词），均不做网络查询。订阅信息类节点与普通节点完全同等处理。

视图偏好（活动组、排序、密度、筛选、搜索作用域）写入现有 `ui_state.json`，非法值回退默认。跨页定位、单节点/整组测速、模式切换、空态与错误态全部保留。

## Technical Context

**Language/Version**: Go 1.27.3（`go.mod` 固定）

**Primary Dependencies**: `github.com/egoist/mygo` v0.8.3（原生 UI、`plugins/glass`）、`github.com/metacubex/mihomo` v1.19.33（嵌入式内核）、`gopkg.in/yaml.v3`

**Storage**: `ui_state.json`（视图偏好，原子写、保留未知字段）；订阅 YAML 与 profile 数据格式不变；无数据库

**Testing**: `go test ./...`、`go test -race ./internal/...`、`ui.Tester` 无窗口视图测试、`tools/preview` 浅/深色截图、帧预算测试

**Target Platform**: macOS 12+、Windows 10 1809+、Linux GTK3（`CGO_ENABLED=0`）

**Project Type**: 桌面应用（单进程，Go + GPU 原生 UI）

**Performance Goals**: 74 节点/11 组与 500 节点/50 组两种规模下交互帧 ≤ 16ms；全部测速请求数 = 唯一节点数；组总览与节点网格只构建可视行

**Constraints**: 不新增第三方依赖；视图不排序、不聚合、不做 I/O；状态变更走单一通道；不采集遥测；测试夹具必须脱敏，不含真实订阅域名与口令

**Scale/Scope**: 现网 11 组/74 节点/29 地区/3 协议；设计上限 50 组/500 节点/3 层嵌套

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 结论 | 说明 |
|---|---|---|
| I. 单进程、纯 Go、无 WebView | 通过 | 仍使用 mygo 原生 UI，不引入 Web 界面 |
| II. 状态即真相，界面是状态的函数 | 通过 | 排序/筛选/聚合/去重全部在 app 层完成并写入快照；UI 只持有活动组、滚动位置等纯视图偏好 |
| III. 错误必须分类、可恢复、可解释 | 通过 | 只读组在数据层拦截选择；测速失败沿用既有 `errs.Kind`；空态与失败态各有恢复入口 |
| IV. 用户数据不可损坏，兼容不可破坏 | 通过 | 只扩展 `ui_state.json`，沿用原子写与未知字段保留；订阅与 profile 格式不变 |
| V. 安全默认、隐私默认 | 通过 | 无遥测；地区仅从名称派生，不做 IP 查询；夹具脱敏 |
| VI. 可测量的质量门禁 | 通过 | 帧预算、请求计数、视图测试、双主题预览、`go vet`/lint/race 均纳入验收 |

无违反项，无需申请例外，`Complexity Tracking` 留空。

**Phase 1 设计后复核**：数据模型、契约与任务拆分均未引入新依赖、未破坏视图纯函数约束、未改变订阅与 profile 格式，结论仍为通过。

## Project Structure

### Documentation (this feature)

```text
specs/004-proxies-master-detail/
├── plan.md              # 本文件
├── research.md          # Phase 0：技术决策与取舍
├── data-model.md        # Phase 1：视图模型、偏好与状态流转
├── quickstart.md        # Phase 1：可执行的验证场景
├── contracts/           # Phase 1：快照字段与界面交互契约
│   └── proxies-ui.md
├── checklists/
│   └── requirements.md
└── tasks.md             # Phase 2：任务清单
```

### Source Code (repository root)

```text
internal/
├── app/
│   ├── snapshot.go                 # 扩展 NodeView/GroupView/ProxiesView
│   ├── snapshot_groups.go          # 排序、筛选、地区统计、链路解析（替换 flatten/filter）
│   ├── engine.go                   # groupViews 填充协议；SelectProxy 只读拦截；SetProxy* 写入偏好
│   ├── usecase_delay.go            # 全部测速去重、全局并发、进度、结果扇出
│   └── testdata/                   # 新增脱敏大配置夹具（11 组/74 节点，仅供 app 测试）
├── config/
│   └── uistate/
│       ├── model.go                # ProxiesState 与校验/回退
│       ├── store.go                # 原子保存（复用现有实现）
│       └── uistate_test.go         # 偏好往返、非法值回退
└── ui/
    ├── page_proxies.go             # 页面骨架：工具条、搜索作用域、左右分栏、定位
    ├── page_proxies_rail.go        # 新增：组总览列表与组行
    ├── page_proxies_grid.go        # 新增：工作台头部、偏好控件、网格行
    ├── page_proxies_nodes.go       # 节点卡片、延时、嵌套组卡片、空态
    ├── page_proxies_path.go        # 新增：当前链路条
    ├── shell.go                    # 视图偏好字段、快捷键、定位状态
    ├── theme/theme.go              # 组栏宽度、卡片高度/最小宽度、间距
    └── icons/icons.go              # 组类型图标（选择/自动/故障转移/负载/链式）

tools/preview/main.go               # 预览数据改为 11 组/74 节点，新增窄窗预览
docs/ui/list.md                     # 更新代理页说明
docs/design-preview/proxies*.png    # 重新生成浅/深色预览
locales/*.json                      # 新增文案（排序/密度/筛选/只读/地区等）
```

**Structure Decision**: 沿用现有单模块布局：视图模型与业务计算在 `internal/app`，纯视图在 `internal/ui`，偏好持久化在 `internal/config/uistate`。代理页按职责拆为页面骨架、组栏、工作台、卡片、链路条五个文件，避免单文件继续膨胀。

## Complexity Tracking

> 无宪章违反项，本节留空。
