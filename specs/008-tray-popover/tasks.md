---

description: "Executable task list for 008-tray-popover implementation"
---

# Tasks: 托盘快捷代理面板（008-tray-popover）

**Input**: Design documents from `/specs/008-tray-popover/`

**Prerequisites**: `plan.md`, `spec.md`, `research.md`, `data-model.md`, `contracts/popover-ui-contract.md`, `quickstart.md`

**Tests**: 本项目宪章 VI 强制要求单元测试与 `mygo/ui.Tester` 无窗口视图测试覆盖，且需通过 `go test -race`、`go vet`、`golangci-lint` 与三平台 `CGO_ENABLED=0` 构建门禁，因此各 User Story 均包含对应的测试任务。

**Organization**: 任务按 User Story（P1 → P1 → P2 → P3）组织，每个阶段均为可独立验证的增量交付单元。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可并行执行（涉及不同文件且无未完成前置依赖）
- **[Story]**: 任务所属用户故事标签（`[US1]`、`[US2]`、`[US3]`、`[US4]`）
- 每条任务均包含精确的仓库相对文件路径与关键约束

---

## Phase 1: Setup（多语言文案与生成物准备）

**Purpose**: 补充托盘快捷面板与设置项所需的中英文多语言键并重新生成强类型目录，避免后续 UI 出现硬编码文案。

- [X] T001 [P] 在 `locales/zh-Hans.json` 新增托盘快捷面板与设置文案键（包含「快捷面板」`generalTrayPopover`、打开主窗口、无可用节点、直连模式提示、自动策略组只读提示、TUN 权限不可用提示等）
- [X] T002 [P] 在 `locales/en.json` 新增与 `locales/zh-Hans.json` 一一对应的英文文案键
- [X] T003 执行 `go generate ./locales/...` 重新生成 `locales/catalog_gen.go` 并确认无缺失键或格式差异

---

## Phase 2: Foundational（配置模型与外壳视图状态底座）

**Purpose**: 完成所有 User Story 共享的配置枚举扩展与 `Shell` 纯视图状态底座。

**⚠️ CRITICAL**: 所有 User Story 阶段必须等待本阶段完成后再开始。

- [X] T004 在 `internal/config/verge/model.go` 新增常量 `TrayPopover = "popover"`，将 `Default().TrayClick` 与 `Config.Normalize()` 非法/空值回退更新为 `TrayPopover`，并在 `Normalize()` 中放行 `{TrayPopover, TrayShowWindow, TrayMenu, TrayNone}` 四个合法值（更新对应注释）
- [X] T005 [P] 更新 `internal/config/verge/model_test.go` 中的默认值与归一化测试，验证 `Default().TrayClick == verge.TrayPopover`、未知值回退至 `verge.TrayPopover` 且 4 个合法值原样保留
- [X] T006 [P] 更新 `internal/app/snapshot.go` 中 `Settings.TrayClick` 字段注释，明确合法取值为 `popover`、`showWindow`、`menu` 或 `none`
- [X] T007 在 `internal/ui/shell.go` 定义纯视图结构体 `popoverViewState`（字段：`selectedGroup string`、`lastMode string`、`pendingGroup string`、`pendingNode string`、`inlineError string`、`onDismiss func()`，不放入 `ui.Local`），挂载到 `Shell.popover` 并新增导出方法 `SetPopoverDismiss(fn func())` 供 `tray.go` 注入关闭回调

**Checkpoint**: 底座就绪——`TrayPopover` 配置模型、多语言目录与 `Shell` 视图状态均已可用，可以开始按 User Story 交付。

---

## Phase 3: User Story 1 - 左键托盘图标弹出与收起代理状态面板 (Priority: P1) 🎯 MVP

**Goal**: 实现深空主题（无旋转星球背景）的 `Shell.QuickPanel` 骨架、状态头部（运行阶段/模式/当前出口摘要）、实时上传/下载速率与活跃连接数 + 紧凑 `goglass/linechart` 迷你流量折线图，并在 `tray.go` 接入 `mygo.NewFlyout` 弹出/收起与实时刷新生命周期。

**Independent Test**: 使用 `ui.Tester` 在主窗口为浅色主题的情况下渲染 `Shell.QuickPanel`，断言强制应用深空主题且零地球渲染调用、运行状态与出口摘要准确、流量未就绪时迷你折线图保持固定高度显示等待提示、有流量时正确渲染双曲线与速率；桌面端左键点击托盘图标可在图标下方弹出，再次点击/失焦/按 Esc 正常收起。

### Implementation for User Story 1

- [X] T008 [US1] 创建 `internal/ui/popover.go`，实现 `Shell.QuickPanel(c *mygoui.Context)` 根视图：固定调用 `theme.Apply(c, theme.ModeDark)` 与 `p := theme.DarkPalette()`（强制 `p.Preset = theme.PresetDefault`，`p.GlassStyle = snap.Verge.GlassStyle`，忽略主窗口浅色/跟随系统设置），在根容器 `Draw` 回调中绘制深空线性渐变（`p.BgFrom → p.BgMid → p.BgTo`，135°）与三处深空光晕（`p.GlowPurple`/`p.GlowBlue`/`p.GlowTeal`）及圆角描边，显式不调用 `s.earth.draw` 或加载地球底图
- [X] T009 [US1] 在 `internal/ui/popover.go` 实现固定头部区 `quickHeader`：展示代理内核运行状态胶囊（运行中/启动中/未运行/异常）、当前生效出口节点名（单行截断）与延迟、以及右上角「打开主窗口」图标/按钮（点击先调用 `s.popover.onDismiss` 再调用 `s.Show()`）
- [X] T010 [US1] 在 `internal/ui/popover.go` 实现固定流量概览卡 `quickTraffic`：复用 `snap.Traffic` 与 `page_home_charts.go` 中的 `formatTrafficRateAxis`/`trafficChartLabels`，以紧凑深空玻璃卡片展示实时下载/上传速率、活跃连接数与 `goglass/linechart` 迷你折线图（`Height(72)`、`Frameless(true)`、`Smooth(true)`、`AreaFill(true)`、`AreaGradient(true)`、`Animated(false)`、`YTicks(2)`、`EmptyText(locales.TrafficWaiting())`），确保 `!tv.Ready` 时显示 `—` 与固定高度等待占位态
- [X] T011 [US1] 改造 `tray.go` 中的 `startTray`：在 macOS/Windows 创建 `mygo.NewFlyout` 切换闭包（`Tray: tr`、`Placement: mygo.PlacementBottom`、`Gap: 6`、`Width: 360`、`Height: 520`、`Focusable: true`、`Popover: true`、`Shadow: true`、`Content: mygoui.View(shell.QuickPanel)`），绑定 `panel.OnClosed(func() { panel = nil })`、调用 `shell.SetPopoverDismiss`、在 `a.SetSnapshotHook` 中当 `panel != nil` 时调用 `panel.Invalidate()`，并在 `mygo.App.OnWillQuit` 时关闭已打开的面板
- [X] T012 [P] [US1] 创建 `internal/ui/popover_test.go`，编写 US1 视图测试（`mygo/ui.Tester`）：验证浅色主题设置下 `QuickPanel` 强制应用深空主题且不调用地球渲染、运行状态与当前出口展示、实时速率/连接数/折线图在就绪态与未就绪占位态的渲染

**Checkpoint**: US1 独立可用——左键托盘即可弹出深空主题实时状态与流量概览面板并可靠收起。

---

## Phase 4: User Story 2 - 快速开关代理与切换分流模式 (Priority: P1)

**Goal**: 在快捷面板固定控制区实现系统代理独立开关、TUN 模式独立开关与规则/全局/直连分流模式分段切换，提供失败时的内联错误提示与真实状态回退，以及内核未运行/异常时的清晰禁用与排查入口。

**Independent Test**: 使用 `ui.Tester` 模拟点击系统代理开关、TUN 开关（含提权服务未安装失败场景）与分流模式分段条（含切换失败回弹），验证分别触发对应 `App` 用例、失败时面板就地显示可读错误且开关状态保持真实值、内核非 `PhaseReady` 时禁用切换控件并展示原因。

### Implementation for User Story 2

- [X] T013 [US2] 在 `internal/ui/popover.go` 实现固定代理开关区 `quickControls`：使用 `goglass/card` 与 `goglass/toggle` 绘制「系统代理」与「TUN 模式」两个独立开关（按 `snap.Sysproxy.Enabled`/`Busy` 与 `snap.System.Tun.Enabled`/`Active`/`Busy` 渲染，内核非 `PhaseReady` 或忙碌时禁用），点击分别调用 `s.app.ApplySysproxy(!on)` 与 `s.app.EnableTun()`/`s.app.DisableTun()`；当 TUN 提权服务未就绪或底层返回错误（`snap.Sysproxy.Error`/`snap.System.Tun.Error`）时在控制卡内联展示可读错误提示并保持开关真实状态
- [X] T014 [US2] 在 `internal/ui/popover.go` 的 `quickControls` 内添加分流模式行：使用 `goglass/segmented`（`segmentedSkin(p)`）提供「规则 / 全局 / 直连」三段切换，复用 `s.pendingMode`/`s.modeRejectSeen` 待确认与失败回弹语义，内核未就绪时禁用，若 `snap.Run.ModeError != ""` 则内联展示失败原因
- [X] T015 [US2] 在 `internal/ui/popover.go` 补充内核未运行/启动中/异常态处理：当 `snap.Run.Phase != app.PhaseReady` 时，在状态区展示阶段说明或失败原因（`snap.Run.Failure`），禁用不可用的代理开关与模式切换，并突出提供「打开主窗口」排查/重试入口
- [X] T016 [P] [US2] 在 `internal/ui/popover_test.go` 补充 US2 视图测试：覆盖系统代理开关切换、TUN 开关切换与未装提权服务时的内联错误拒绝、分流模式三段切换与失败提示、内核 `PhaseFailed`/`PhaseNotRunning` 时的禁用态与错误展示

**Checkpoint**: US1 + US2 构成完整核心 MVP——无需打开主窗口即可查看状态、实时流量并完成全部常用代理开关与模式切换。

---

## Phase 5: User Story 3 - 在托盘面板内快速切换策略组与节点 (Priority: P2)

**Goal**: 在快捷面板底部弹性区域实现策略组选择器（含 `global` 模式自动定位 `GLOBAL` 组、`direct` 模式直连提示）与内部纵向可滚动的完整节点列表，支持点击手动组节点即时高亮切换且保持面板打开，自动组清晰标示只读，空配置显示友好引导。

**Independent Test**: 使用 `ui.Tester` 构造多策略组与 35+ 节点快照，验证切换策略组、点击手动组节点触发 `SelectProxy` 且不调用 `onDismiss`（面板保持打开）、自动组禁用点击、切到 `global` 时有 `GLOBAL` 自动聚焦/无 `GLOBAL` 保持原组、切到 `direct` 显示直连提示、空配置显示引导文案与打开主窗口入口。

### Implementation for User Story 3

- [X] T017 [US3] 在 `internal/ui/popover.go` 实现策略组解析与模式联动辅助函数 `resolvePopoverGroup(snap app.Snapshot)`：当 `snap.Run.Mode == "global"` 且 `s.popover.lastMode != "global"` 时，若存在不区分大小写匹配 `"GLOBAL"` 的策略组则自动切换 `s.popover.selectedGroup` 至该组，否则保持原 `selectedGroup` 不变；若当前 `selectedGroup` 不存在于快照中则回退至 `quickActiveGroup(snap)`
- [X] T018 [US3] 在 `internal/ui/popover.go` 实现弹性节点区 `quickNodes`：直连模式（`snap.Run.Mode == "direct"`）展示直连提示卡；无配置或无策略组/节点时展示 `goglass/empty` 空态及「打开主窗口」引导按钮；正常模式下渲染顶部策略组选择器（支持在全部策略组间切换 + 策略组类型徽标，自动组附只读提示）
- [X] T019 [US3] 在 `internal/ui/popover.go` 实现内部纵向滚动节点列表 `quickNodeList` 与单行节点 `quickNodeRow`：占满面板剩余高度内部滚动（固定头部/流量/控制区不动），每行显示选中对勾图标、单行截断节点名、地区标签（`node.Region.Label` 非空且非「未标注」时展示）与延迟文本；手动组点击非当前节点时记录 `pendingGroup`/`pendingNode` 并调用 `s.app.SelectProxy(group.Name, node.Name)`，保持面板打开；自动/只读组禁用点击
- [X] T020 [P] [US3] 在 `internal/ui/popover_test.go` 补充 US3 视图测试：覆盖策略组切换、35+ 节点列表渲染、点击手动组节点触发 `SelectProxy` 且面板保持打开（`dismissed == false`）、只读自动组不可切换、`global` 模式有/无 `GLOBAL` 组两种定位行为、`direct` 模式直连提示与无节点空态

**Checkpoint**: US1 + US2 + US3 均已独立完成并通过视图测试，覆盖全部高频托盘代理操作。

---

## Phase 6: User Story 4 - 面板与主窗口、右键菜单及托盘偏好的协同 (Priority: P3)

**Goal**: 将「设置 → 基础 → 托盘左键点击」新增「快捷面板」首选项并实现无需重启即时生效；完善 `tray.go` 对 4 种左键配置（`popover`/`showWindow`/`menu`/`none`）、右键原生菜单、打开主窗口联动与 Linux 降级行为的完整分发。

**Independent Test**: 在设置页视图测试中验证「快捷面板」作为默认首选项可与其他 3 个选项自由切换并立即持久化；在 `tray.go` 路径中验证 4 种 `TrayClick` 行为即时生效、右键始终先收起面板再弹出原生菜单、点击面板内「打开主窗口」先收起面板再唤起主窗口。

### Implementation for User Story 4

- [X] T021 [US4] 更新 `internal/ui/page_settings_general.go` 的 `generalTrayClickRow`，将选项列表扩展为 `[verge.TrayPopover, verge.TrayShowWindow, verge.TrayMenu, verge.TrayNone]`（以 `locales.GeneralTrayPopover()` 作为首选项），点击调用 `s.app.SetTrayClick(action)` 即时生效
- [X] T022 [US4] 完善 `tray.go` 中的左键/右键与跨平台分发逻辑：macOS/Windows 左键实时读取 `a.Snapshot().Settings.Config.TrayClick`，按 `TrayPopover`（切换 Flyout）、`TrayShowWindow`（关闭面板并 `shell.Show()`）、`TrayMenu`（关闭面板并临时 `SetMenu` + `PopUpMenu()`）、`TrayNone`（无操作）执行；右键始终先关闭已打开面板再临时 `SetMenu` + `PopUpMenu()`；Linux 保持 `opts.Menu` 并在快照签名变化时更新菜单、点击按需降级调用 `shell.Show()`
- [X] T023 [P] [US4] 更新 `internal/ui/page_settings_general_test.go` 验证「托盘左键点击」包含「快捷面板」选项且切换至各选项均正确持久化到 `verge.Config.TrayClick`
- [X] T024 [P] [US4] 在 `internal/ui/popover_test.go` 补充 US4 协同测试：验证点击面板内「打开主窗口」先触发 `onDismiss` 收起回调再唤起主窗口，以及快照外部变更（模式/系统代理/节点）后重绘立即同步显示最新状态

**Checkpoint**: 所有 4 个 User Story 均已完成并可独立验证。

---

## Phase 7: Polish & Cross-Cutting Concerns（注释、门禁与三平台验证）

**Purpose**: 确保全部代码符合宪章注释规范、多语言生成物一致、无竞态/Lint 告警，且三平台纯 Go 构建全绿。

- [X] T025 核对所有新增与修改文件（`tray.go`、`internal/config/verge/model.go`、`internal/ui/shell.go`、`internal/ui/popover.go`、`internal/ui/page_settings_general.go`）的包、类型、字段、常量与函数注释，确保齐全且与实际行为一致
- [X] T026 执行 `go test -race ./internal/config/verge/... ./internal/app/... ./internal/ui/...` 与 `go vet ./...`，修复任何测试或静态检查问题
- [ ] T027 执行 `golangci-lint run ./...` 并消除全部告警（本特性新增代码已清零；仓库内既有未提交重构遗留 58 处 `internal/ui` 告警，需在其合并前单独处理）
- [X] T028 执行三平台纯 Go 交叉构建验证（`CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build .`、`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build .`、`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build .`），并对照 `specs/008-tray-popover/quickstart.md` 完成最终自检

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)** → 无前置依赖，立即可开始。
- **Phase 2 (Foundational)** → 依赖 Phase 1 完成（或 `T004`–`T007` 可与 `T001`–`T002` 并行，`T003` 在 Phase 3 前完成即可），**阻塞**所有 User Story 阶段。
- **Phase 3 (US1, P1)** → 依赖 Phase 2 完成，构建 `popover.go` 与 `tray.go` 核心骨架。
- **Phase 4 (US2, P1)** → 依赖 Phase 3 完成（在同一 `internal/ui/popover.go` 内增量添加控制区）。
- **Phase 5 (US3, P2)** → 依赖 Phase 3 完成（可紧随 Phase 4 在 `internal/ui/popover.go` 补充节点区）。
- **Phase 6 (US4, P3)** → 依赖 Phase 2 与 Phase 3 完成（`T021`/`T023` 修改设置页，与 `T022` 修改 `tray.go` 互不冲突，可并行）。
- **Phase 7 (Polish)** → 依赖所有 User Story 阶段完成。

### Parallel Opportunities

- **Phase 1**: `T001`（`locales/zh-Hans.json`）与 `T002`（`locales/en.json`）可并行。
- **Phase 2**: `T005`（`model_test.go`）、`T006`（`snapshot.go`）、`T007`（`shell.go`）在 `T004` 完成后可并行。
- **Phase 6**: `T021`（`page_settings_general.go`）、`T022`（`tray.go`）、`T023`（`page_settings_general_test.go`）可并行执行。

---

## Implementation Strategy

### MVP First（US1 + US2）

1. 完成 Phase 1（多语言）+ Phase 2（`TrayPopover` 配置与 `Shell` 视图状态底座）。
2. 完成 Phase 3（US1：深空主题 Flyout 弹出/收起 + 状态头 + 实时速率与迷你折线图）并运行 `popover_test.go` 验证。
3. 完成 Phase 4（US2：系统代理/TUN 独立开关 + 分流模式切换 + 错误回退）并验证。
4. 此时已具备可演示、可日常使用的 MVP。

### Incremental Delivery

5. 完成 Phase 5（US3：策略组切换 + Global/Direct 联动 + 可滚动全量节点列表）。
6. 完成 Phase 6（US4：设置页「快捷面板」选项与 `tray.go` 4 模式实时分发、右键菜单与 Linux 降级）。
7. 完成 Phase 7（注释审查、`go test -race`、`go vet`、`golangci-lint` 与三平台 `CGO_ENABLED=0` 构建全绿）。
