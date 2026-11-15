# Implementation Plan: 运行态观测（连接 + 规则 + 日志）

**Branch**: `main`（主干开发） | **Date**: 2026-11-14 | **Spec**: [spec.md](./spec.md)

**范围约定**：本计划覆盖 M3 观测里程碑全部 27 条功能需求与 8 条成功标准，将 `/connections`、`/rules`、`/logs` 从占位页实现为完整可用的原生观测页面，并补齐连接列持久化（`ui_state.json`）、内核流与运行应用日志双端脱敏及 5MiB 轮转尾载（`internal/core/logger`）、首页首屏规则数联动（`Home.RulesCount`）、链路变更自动断连（`CN-06`，P1）、跨页定位策略组（`PX-10` + `RL-03`）、4 种非就绪空态可执行操作与就绪态拉取失败重试，以及全量覆盖率门禁。完整九宫格卡片化、TUN/提权（M4）、设置全量表单开关（M5）、可视化规则编辑器（`PF-08～10`）与 14 语言 + RTL（M7）不在本计划内。

## Summary

在 001（核心外壳/代理/系统代理/托盘）与 002（多配置/订阅/管道/编辑器）的同进程纯 Go 架构之上，打通「内核观测与管控」：
1. **内核观测客户端（`internal/mihomo/client`）**：扩展连接明细解析、关闭单条/全部连接、`GET /rules`（真实区分 `GEOIP`/`GEOSITE` `size >= 0` 与 `RULE-SET` `-1`）、`GET /providers/rules`（兼容 `Inline`/`Compatible`）、`PUT /providers/rules/{name}` 与无总超时 HTTP 流式 `GET /logs`（兼容 `warn → warning`）；
2. **数据与日志基础设施（`internal/config/uistate`、`internal/config/verge`、`internal/core/logger`）**：实现 `ui_state.json` 原子保留未知字段存储（13 全列 / 7 默认可见列 / 禁止全隐藏）、`verge.yaml` 的 `auto_close_connection` 开关（默认 `true`），以及覆盖 4 类敏感模式的 `logger.Sanitize`、启动预载磁盘尾部 5,000 行、5MiB 轮转与关键事件 `slog` 埋点；
3. **应用编排与流式缓冲（`internal/app`）**：实现 500ms 激活态单飞差分采样（独占 `Conns.Stats` 全局口径）、乐观关闭 ≤200ms 与失败回滚、500 条已关闭归档、稳定 `StartTime`/`ID` 默认序、80ms 搜索防抖、规则刷新与 `Home.RulesCount` 同步、规则集全量统一单次刷新、5,000 行错保缓冲 + 200ms 批推送 + `/logs` 指数退避重连、双端 `Sanitize`、链路变化自动断连、`RestartKernel()` 与 `openPath`/`writeClipboard` 可注入测试 seam；
4. **原生观测 UI（`internal/ui`、`internal/ui/dialog`）**：构建 `/connections`、`/rules`、`/logs` 页面、列管理弹窗、`page_home.go` 首屏规则数胶囊与 `page_proxies.go` 跨页定位 2 秒高亮，严守所有非生成 `.go` 文件 `≤ 500` 行。

## Technical Context

**Language/Version**: Go 1.27.3（`go.mod` 固定；纯 Go，`CGO_ENABLED=0`）

**Primary Dependencies**:
- `github.com/egoist/mygo` v0.8.3（原生 UI：`ui.List`、`ui.ListState`、`ui.SearchField`、`ui.Dialog`、`mygo.Clipboard`、`mygo.Shell`；不新增外部 UI 库）
- `github.com/metacubex/mihomo` v1.19.33（内置内核与 Unix socket REST 接口：`/connections`、`/rules`、`/providers/rules`、`/logs`）
- `gopkg.in/yaml.v3` v3.0.1（`verge.yaml` 保留未知字段合并）
- 标准库 `net/http`、`log/slog`、`encoding/json`、`sync`、`time`、`strings`、`sort`

**Storage**:
- `<AppData>/ui_state.json`：通过 `internal/config/store.WriteFileAtomic` 原子写入（`0600` + `.bak`），保存连接 13 列可见性/列序及排序，保留未知字段；
- `<AppData>/verge.yaml`：沿用 `store.MergeYAMLKeepingUnknown` 增加 `auto_close_connection` 字段；
- `<AppData>/logs/myclash.log`（及 `myclash.log.1`）：应用结构化运行日志，单文件 5MiB 轮转，目录 `0700`、文件 `0600`，启动尾载 ≤ 5,000 行。

**Testing**: 标准库 `testing` + `ui.NewTester` + `net/http/httptest` + 可注入 `now`、`logStreamer`、`openPath`、`writeClipboard` 与短超时参数（零墙钟 5s 睡眠）+ `testing.B` 帧耗时基准 + `go test -race` + `go test -coverprofile`。

**Target Platform**: macOS 12+、Windows 10 1809+、Linux x64/arm64（纯 Go 无 cgo，Unix socket / 后续扩展命名管道与 HTTP 兼容）。

**Project Type**: 桌面应用（单模块、单进程、原生 UI）。

**Performance Goals**:
- 2,000 条连接、10,000 条规则、5,000 条日志下表格/列表单帧构建耗时 ≤ 16ms（对应 ≥ 60fps 单帧渲染预算，视口外不建行）；
- 活动连接 500ms 固定周期单飞采样、响应到达 ≤ 50ms 完成刷新，乐观关闭反馈 ≤ 200ms；
- 1,000 行/秒内核日志冲击下，5,000 行错保缓冲 + 200ms 批量发布，UI 交互切换与控件响应 ≤ 200ms；
- 搜索输入 80ms 防抖、≤ 100ms 生效。

**Constraints**:
- **单文件行数上限（F-3）**：既有文件 `internal/ui/shell.go`（492 行）、`internal/ui/page_home.go`（483 行）、`internal/app/usecase_profiles.go`（475 行）、`internal/app/engine.go`（436 行）余量紧凑，本次**禁止直接在高水位文件中堆积逻辑**：`Shell` 新增观测分发与跨页定位方法拆至 `internal/ui/shell_observability.go`，内核重启与就绪后联动助手放入 `internal/app/usecase_runtime.go`（当前仅 51 行），`page_connections.go` 行动作拆至 `page_connections_actions.go`，确保任意非生成 `.go` 文件严格 `≤ 500` 行；
- 函数 ≤ 50 行、`gocyclo` ≤ 12；全部包/类型/函数必须带中文注释（`tools/checkdoc`）；
- 严格单向依赖：`ui -> app -> {config, core, mihomo, ...}`；
- 覆盖率门禁（`docs/03` §8.2）：核心包（`internal/config`、`internal/enhance`、`internal/mihomo`、`internal/privilege/proto` 及 `internal/core/logger`）≥ 80%，`internal/ui` ≥ 50%，整体覆盖率不下降。

**Scale/Scope**: 27 条 FR / 8 条 SC / 5 个用户故事（US1～US4 为 P1、US5 为 P2）；覆盖 `/connections`、`/rules`、`/logs`、首页规则计数联动、自动断连、列管理持久化与跨页定位。

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 判定 | 依据 / 落实方式 |
|---|---|---|
| I. 单进程、纯 Go、无 WebView | ✅ PASS | 全部界面用 `mygo/ui`、`widget.Table`、`widget.List`；无新增外部依赖与 WebView；`CGO_ENABLED=0` 三平台构建 |
| II. 状态即真相，界面是状态的函数 | ✅ PASS（含受控视图例外说明） | 连接/规则/日志/定位目标 `Proxies.LocatedGroup` & `LocateSeq` 全部经 `App.publish` 写入 `Snapshot`；过滤、排序、文本及规则片段预格式化均在 `app` 完成，UI 只渲染可见切片。**受控例外**：沿用既有 `page_proxies.go` 中的折叠状态 `expanded` 与滚动位置 `proxyList`，仅在监听到 `LocateSeq` 变化时自动展开目标组、触发 `ScrollTo` 与 2 秒局部高亮动画计时，不反向写入领域模型 |
| III. 错误必须分类、可恢复、可解释 | ✅ PASS | 客户端走 `errs.Wrap`；连接/规则拉取超时或失败保留旧切片并展现重试横幅；规则集单条失败隔离至 `LastError` 允许重试；流重连连续失败显示手动重连；自动断连失败只记告警不阻断切换；4 种内核未就绪空态提供「导入配置」「重启内核」「查看应用日志」可执行恢复按钮 |
| IV. 用户数据不可损坏，兼容不可破坏 | ✅ PASS | `ui_state.json` 原子写（`0600`+`.bak`）+ 保留未知键，UI 阻止取消最后 1 列 + 加载 `Normalize` 强制第一列可见且坏文件安全回退；`verge.yaml` 继续保留未知键 |
| V. 安全默认、隐私默认 | ✅ PASS | 抽出 `logger.Sanitize` 统一覆盖 4 类敏感模式（query 敏感参数、`user:pass@`、高熵路径凭据、`Authorization:` 与 YAML/JSON 敏感键），同时拦截 **`StreamLogs → CoreRing`、`slog → AppRing/落盘` 与剪贴板复制** 三条出口 |
| VI. 可测量的质量门禁 | ✅ PASS | `ui.Tester` 虚拟化与 2000 连接/10000 规则/5000 日志 `≤16ms` 帧基准、1000 行/秒日志 UI ≤200ms 压力测试、`openPath`/`writeClipboard` 可注入 seam，以及 `go test -coverprofile` 验证核心包 `≥80%`、`internal/ui ≥50%`、总覆盖率不下降 |

> **F-5 工程化核对**：本次启用 `internal/core/logger`（`docs/02` §4 已列目录名）并新增 `internal/config/uistate` 子包；将补充 `docs/adr/0003-observability-streaming-and-ui-state.md`，同步登记到 `docs/02-technical-architecture.md` §4 与 `docs/04-coding-standards.md` §2.5 表。

## Project Structure

### Documentation (this feature)

```text
specs/003-observability/
├── spec.md              # 规格说明（27 FR / 8 SC / 5 US；P1: US1~US4，P2: US5）
├── checklists/
│   └── requirements.md  # 规格质量检查表（2 轮审查全通过）
├── research.md          # Phase 0：6 项技术决策（含双端脱敏/唯一统计源/稳定序/Inline语义/重连/seam）
├── data-model.md        # Phase 1：实体、文件布局、状态机与 ViewModel
├── quickstart.md        # Phase 1：全量门禁（含覆盖率检查）、基准与 5 个端到端验收场景
├── plan.md              # 本文件（含 10 PR 原子切片策略）
└── tasks.md             # Phase 2 输出（/speckit-tasks 生成）
```

> **contracts/ 说明**：本 feature 消费内核既有 REST 协议并向同进程 UI 暴露只读 Snapshot，不对外提供独立外部 API 或新 IPC 协议，契约均已在 `data-model.md` 与 `internal/mihomo/client` Go 类型中固定。

### Source Code (repository root)

> **单文件行数护栏**：所有新增及修改的非生成 `.go` 文件严格 `≤ 500` 行。

```text
myclash/
├── main.go                                   # 初始化 logger（尾载 + 脱敏 + 轮转）、记录启动/退出 slog、退出 Flush/Close、注入 LogDir 与平台 seam
├── locales/{en,zh-Hans}.json                 # 新增连接/规则/日志/列管理/首页规则数/空态按钮文案（运行 mygo generate 更新 catalog_gen.go）
├── internal/
│   ├── config/
│   │   ├── verge/model.go                    # 新增 AutoCloseConnection *bool（默认 true）
│   │   └── uistate/                          # 新增（F-5 + ADR-0003）：ui_state.json 模型与读写
│   │       ├── model.go                      # 13 ConnColumnID（7 默认可见）、ConnSortKey、Normalize
│   │       ├── store.go                      # Load / Save（0600 + .bak 原子写 + unknown 保留 + 坏文件回退）
│   │       └── uistate_test.go
│   ├── core/
│   │   └── logger/                           # 新增（docs/02 §4 + ADR-0003）：全链路脱敏与结构化日志
│   │       ├── sanitize.go                   # Sanitize：4 类敏感规则（query/userinfo/高熵path/Auth+YAML+JSON 键）
│   │       ├── logger.go                     # slog.Handler、5000 行错保 AppRing、启动尾部预载、5MiB 轮转
│   │       └── logger_test.go
│   ├── mihomo/client/
│   │   ├── connections.go                    # 扩展 ConnectionsDetail、CloseConnection、CloseAllConnections
│   │   ├── rules.go                          # 新增：Rules（size 真实语义）、RuleProviders（含 Inline/Compatible）、UpdateRuleProvider
│   │   ├── logs.go                           # 新增：StreamLogs（无总超时流式客户端、warn->warning 映射）
│   │   └── *_test.go                         # httptest 单元测试（短超时测试替身，无墙钟 5s 等待）
│   ├── app/
│   │   ├── snapshot.go                       # 扩展 Home.RulesCount、Verge.AutoCloseConnection、Conns/Rules/Logs
│   │   ├── snapshot_groups.go                # ProxiesView 新增 LocatedGroup / LocateSeq
│   │   ├── snapshot_observability.go         # ConnectionsVM（含 MatchedRuleText/RuleSnippetText）、RulesVM、LogsVM（含 DroppedNonErr/DroppedErr/StreamError）
│   │   ├── app.go                            # 挂载 logger、uistatePath、logDir、openPath / writeClipboard seam 与观测控制柄
│   │   ├── lifecycle.go                      # stopRuntime 安全停止规则/日志采集与连接采样、清理运行态
│   │   ├── traffic.go                        # 专责 60s/60m 流量图表，ConnectionsActive 时不覆写 Conns.Stats
│   │   ├── usecase_runtime.go                # 新增 RestartKernel()、onKernelReady(cli)（控制 engine.go ≤500 行）
│   │   ├── engine.go                         # 启动/就绪/失败 slog 埋点；onKernelReady；SelectProxy/SetMode 自动断连
│   │   ├── importer.go                       # 导入成功/失败 slog 事件埋点
│   │   ├── usecase_profile_update.go         # 订阅更新成功/失败（脱敏 URL）slog 事件埋点
│   │   ├── usecase_profile_edit.go           # 配置正文保存 slog 事件埋点
│   │   ├── usecase_sysproxy.go               # ApplySysproxy slog 事件埋点与成功路径自动断连
│   │   ├── usecase_profiles.go               # ActivateProfile / 索引保存 slog 埋点与成功路径自动断连
│   │   ├── usecase_connections.go            # 500ms 单飞差分、独占 Stats、500 条 closed、乐观关闭、StartTime+ID 稳定序、80ms 防抖、规则片段/列偏好、自动断连
│   │   ├── usecase_rules.go                  # 规则与规则集刷新、全部更新跳过 Inline 且结束单次统一刷新、LocateProxyGroup、80ms 防抖
│   │   ├── usecase_logs.go                   # StreamLogs + 强调用 logger.Sanitize、退避重连、5000 错保、200ms 批、应用日志与 OpenLogDir
│   │   └── usecase_*_test.go + autoclose_integration_test.go
│   └── ui/
│       ├── router.go                         # 移除 /connections、/rules、/logs 的 Planned 标记
│       ├── shell.go                          # Navigate 联动 SetConnectionsActive；dispatch 调用 shell_observability.go（保持 ≤500 行）
│       ├── shell_observability.go            # 观测页 page()/overlay() 分发与定位跳转联动
│       ├── icons/icons.go                    # 补充观测相关通用图标
│       ├── widget/table.go                   # 通用行点击 / 右键菜单 CellMenu 回调扩展
│       ├── page_home.go                      # heroPills 展示 Home.RulesCount（严格 ≤500 行）
│       ├── page_connections.go               # 4 统计卡 + 7 默认列/13 全列虚拟表 + 工具栏（含清空已关闭）+ 4 空态/重试
│       ├── page_connections_actions.go       # 复制主机/进程/命中规则/规则片段（脱敏）、定位策略组、行动作菜单
│       ├── dialog/conn_columns.go            # 列管理弹窗：13 列显隐、唯一可见列禁用取消、上下调序、恢复默认
│       ├── page_rules.go                     # 规则总数、80ms 搜索、规则集卡片（跳过 Inline/单独与全部更新/重试）、万行表与空态/定位
│       ├── page_proxies.go                   # 监听 LocateSeq：清过滤、展开组、ScrollTo 与 2 秒高亮
│       ├── page_logs.go                      # 来源/级别/搜索/暂停+清空语义/倒序/重连/打开目录 + 极端错误丢弃提示条 + 空态
│       └── page_*_test.go
├── tools/preview/
│   ├── main.go                               # 支持 -page connections/rules/logs
│   └── sample_observability.go               # 构造观测示例 Snapshot 供截图走查
└── docs/
    ├── adr/0003-observability-streaming-and-ui-state.md  # 新增：M3 架构决策记录
    ├── 02-technical-architecture.md                      # 同步 internal/config/uistate、internal/core/logger 与 M3 数据流
    └── 04-coding-standards.md                            # §2.5 文件归属表补充 uistate、logger 与拆分 UI 文件
```

## 数据流

```text
                ┌── GET /connections (500ms active 单飞) ──► app.connSampler (差分速率 + 独占 Stats + StartTime/ID 序 + 500 条 closed) ──► Snapshot.Conns
mihomo REST ────┼── GET /rules & /providers/rules ───────► app.rules (1-based + Inline 跳过 + 全部结束单次刷新 + Home.RulesCount) ────────► Snapshot.Rules & Home
(unix sock)     └── GET /logs?level=debug (流 + 退避重连) ──► logger.Sanitize ──► app.coreLogRing (5000 行错保) ──(200ms 批推送)───────► Snapshot.Logs

slog (全应用关键事件) ──► logger.Sanitize ──► internal/core/logger (5MiB 轮转 + 尾载/AppRing 5000 行错保) ────────────────────────────────► Snapshot.Logs

ui (page_rules / page_connections)
  ──► app.LocateProxyGroup(target)
         ├── 若命中用户策略组：清 Proxies.Filter、更新 LocatedGroup + LocateSeq ──► shell 导航 /proxies ──► page_proxies 展开/ScrollTo/2s 高亮
         └── 若为内置策略/不存在：发布非阻塞 Notice，保持原页
```

## 阶段与任务轮廓

- **Phase 1 (Setup)**: `ADR-0003` 与规范表更新、`verge.AutoCloseConnection`、`internal/config/uistate`、`internal/core/logger`（4 类 `Sanitize` + 尾载 + 5MiB 轮转 + 5000 错保）。
- **Phase 2 (Foundational)**: `mihomo/client` 扩展 + `app` 快照类型 + `openPath`/`writeClipboard` seam + `RestartKernel()` + `usecase_runtime.go` + 图标/译文目录 + `widget.Table`。
- **Phase 3 (US1 - 连接页 P1 MVP)**: `usecase_connections.go` + `page_connections.go`（唯一 `Stats`、500ms 采样、乐观关闭、500 条归档、「清空已关闭」、稳定默认序、80ms 防抖、空态可执行动作/失败重试、2000 行 `≤16ms`）。
- **Phase 4 (US2 - 规则、首页规则计数与跨页定位 P1)**: `usecase_rules.go` + `page_rules.go` + `page_home.go`（`RulesCount` 胶囊）+ `page_proxies.go`（2s 高亮定位），10,000 行 `≤16ms`。
- **Phase 5 (US3 - 内核流与应用日志全链路 P1)**: `usecase_logs.go`（流入口 `Sanitize` + 退避重连 + 错保 + 200ms 批）+ 全应用关键事件 `slog` 埋点 + `page_logs.go` + 1,000 行/秒高频 UI 压力测试 & 5,000 行帧基准。
- **Phase 6 (US4 - 链路变化自动断连 P1)**: 4 类链路切换接入 `auto_close_connection` + `embed` 换配置连接行为集成标定测试。
- **Phase 7 (US5 - 13 列管理持久化与快捷复制 P2)**: `dialog/conn_columns.go` + `page_connections_actions.go`（7 默认列、防全隐藏、上下调序、4 种复制与 `Sanitize` + `writeClipboard` seam）。
- **Phase 8 (Polish)**: 路由启用、`shell_observability.go` 集成、预览图工具与全量门禁（含核心包 `≥80%` / `ui ≥50%` 覆盖率、单文件 `≤500` 行）。

## PR 切片与提交策略（≤ 400 行 / ≤ 3 包门禁）

为满足宪章与开发规则的单 PR 规模限制（改动净增 ≤ 400 行、涉及包 ≤ 3 个），实施阶段建议按以下 10 个原子 PR 依次落地合并：

| PR 顺序 | 对应任务 | 涉及包 | 目标边界 |
|---|---|---|---|
| PR-1 | T001～T004 | `docs`、`config/verge` | ADR/规范表登记 + `auto_close_connection` 模型与测试 |
| PR-2 | T005～T006 | `config/uistate` | `ui_state.json` 13 列/7 默认列模型、归一化与原子读写测试 |
| PR-3 | T007～T008 | `core/logger` | 4 类 `Sanitize`、5MiB 轮转、尾载与 5000 行错保 `AppRing` |
| PR-4 | T009～T014 | `mihomo/client` | `/connections`、`/rules`、`/providers/rules`、流式 `/logs` 客户端与 `httptest` |
| PR-5 | T015～T017 | `app`、`ui/icons`、`locales` | 快照模型、seam 注入、`RestartKernel`、通用表与译文目录生成 |
| PR-6 | T018～T021 | `app`、`ui`（连接 MVP） | 连接采样/排序/乐观关闭/清空已关闭/`page_connections.go` + 2000 行基准 |
| PR-7 | T022～T025 | `app`、`ui`（规则 + 定位 + 首页数） | 规则/规则集、`Home.RulesCount` 首页胶囊、`page_rules.go` + `page_proxies.go` |
| PR-8 | T026～T030 | `main`、`app`、`ui` | 日志流重连与双端脱敏、关键事件 `slog` 埋点、`page_logs.go` + 压力测试 |
| PR-9 | T031～T035 | `app`、`ui`、`ui/dialog` | 自动断连 4 入口与集成标定、列管理弹窗、`page_connections_actions.go` 与 4 种复制 |
| PR-10 | T036～T038 | `ui`、`tools/preview` | `router.go`/`shell_observability.go` 集成、设计预览与全量覆盖率/门禁 |

> 注：若个别子包实现加测试仍接近 400 行，可先提交 `tests` 后紧接实现，严格满足每个 PR 涉及包 `≤ 3` 且净增可控。

## 性能与规模门槛

| 指标 | 目标（来自 spec SC） | 验证手段 |
|---|---|---|
| 2,000 条活动连接渲染 | ≤ 16ms / 帧（≥ 60fps，视口外不建行） | `BenchmarkConnectionsPage_2000Rows` + 文本树行数断言 |
| 10,000 条分流规则渲染 | ≤ 16ms / 帧（≥ 60fps，视口外不建行） | `BenchmarkRulesPage_10000Rows` + `TestRulesPage_Virtualized` |
| 5,000 条日志列表与 1,000 行/秒冲击 | 单帧 ≤ 16ms；UI 切换/交互 ≤ 200ms；缓冲 ≤ 5,000 | `BenchmarkLogsPage_5000Rows` + `TestLogsPage_FloodAndVirtualization` + `TestLogCollector_FloodPreservesErrorsAndThrottles` |
| 连接明细刷新周期 | 500ms 固定周期（≤ 50ms 完成发布），乐观关闭 ≤ 200ms | `TestConnectionSampler_DiffsSpeedAndArchivesClosed` + `TestConnectionClose_OptimisticAndRollback` |
| 覆盖率门槛（`docs/03` §8.2） | 核心包 `≥ 80%`、`internal/ui ≥ 50%`、总覆盖率不下降 | `go test -coverprofile=coverage.out ./internal/... && go tool cover -func=coverage.out` |
| 单文件体积 | 严格 `≤ 500` 行 / 非生成 `.go` 文件 | `wc -l` 门禁脚本检查 |

## Complexity Tracking

| 取舍 | 为什么非它不可 | 更简单的替代为何不够 |
|---|---|---|
| 新增 `internal/config/uistate` 子包 | `ui_state.json` 生命周期独立，需保留未知键与坏文件回退 | 混入 `verge` 会混淆配置语义并推高单文件行数 |
| 新增 `internal/core/logger` 子包 | 双链路共需 4 类 `Sanitize`、启动尾载、5MiB 轮转与 5000 错保 | 直读 stderr 无法尾载、轮转或执行脱敏拦截 |
| 激活门控 500ms 单飞 + 独立流客户端 + UI 局部高亮可控例外 | 节省后台消耗、`Stats` 单一口径、流不被 5s 超时打断、`LocateSeq` 驱动 2s 局部高亮 | 全时段高频解码耗时高；共用 5s client 会每 5 秒断流 |
| `shell_observability.go` & `usecase_runtime.go` 分流 | `shell.go`（492 行）与 `engine.go`（436 行）接近 500 行硬上限 | 直接堆在原文件会触发 F-3 门禁阻断 |
