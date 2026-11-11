---
description: "MyClash 首个可用闭环的任务清单"
---

# Tasks: 首个可用闭环（外壳 + 首页 + 代理页 + 系统代理 + 托盘）

**Input**: Design documents from `specs/001-core-shell-proxy/`

**Prerequisites**: [plan.md](./plan.md)、[spec.md](./spec.md)、[research.md](./research.md)、[data-model.md](./data-model.md)、[quickstart.md](./quickstart.md)

**Tests**: 规格未要求 TDD，但项目宪章（§VI 可测量门禁）与开发规则 §8 要求「每个页面 ≥3 条视图测试、核心包覆盖率 ≥80%」，故本清单包含测试任务，且**测试先于实现**（先写失败用例）。

**范围约定**：plan.md 已声明「本次只把阶段 A 规划到可执行粒度」。因此 **Phase 1 + Phase 2 = 阶段 A（项目创建与初始化），任务可直接执行**；Phase 3～6（用户故事）给出可追踪的任务骨架，在阶段 A 验收通过后按当时代码状态细化拆分（不改变目标与验收标准）。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可并行（不同文件、无未完成依赖）
- **[Story]**: 所属用户故事（US1～US4）
- 每条任务都给出精确文件路径与可验证的结果

## Path Conventions

单模块单二进制，仓库根即模块根：

```
main.go  mygo.json  go.mod
internal/{app,ui,ui/theme,errs,config/store,config/verge,config/profiles,mihomo,profile,core/tray}
locales/  resources/  tools/checkdoc/  specs/  docs/
```

---

## Phase 1: Setup（阶段 A0–A1，项目创建）

**Purpose**: 从空模块到「能打开窗口」的最小可运行工程

- [x] T001 验证工具链：`mise install && go version` 显示 ≥ go1.27.3；`go env GOVERSION` 在模块内一致；否则按 quickstart §0 处理（无文件变更）
- [x] T002 创建 `go.mod`：`module github.com/myclash/myclash`、`go 1.27.3`、`tool github.com/egoist/mygo/cmd/mygo`、`require github.com/egoist/mygo v0.8.3`
- [x] T003 [P] 创建 `mygo.json`：`name`、`identifier`（`io.github.myclash.myclash`）、`version 0.1.0`、`out "build"`
- [x] T004 [P] 由 `resources/mygo-proxy-logo.svg` 生成 `resources/icon.png`（1024×1024）与 `resources/tray.png`，供应用图标与托盘使用
- [x] T005 创建 `main.go`：`app.New()` → `mygo.App.WhenReady` 建窗口（`Title`/`Width 1180`/`Height 760`/`MinWidth 900`/`MinHeight 600`/`StateKey "main"`/`Content: ui.View(a.View)`）→ `mygo.App.Run()`
- [x] T006 运行 `go build ./...` 与 `CGO_ENABLED=0 GOOS=linux/windows go build ./...`，三平台均通过
- [x] T007 首次提交（`feat(build): 建立可运行的 mygo 项目骨架`，含 `Refs: FR-001`）

**Checkpoint**: 窗口可打开，三平台可编译。

---

## Phase 2: Foundational（阶段 A2–A7，阻塞所有用户故事）

**Purpose**: 状态、错误、配置存储、外壳、主题、i18n、门禁工具——所有用户故事都依赖它们

**⚠️ CRITICAL**: 本阶段未完成前，任何用户故事都无法被验收

### 基础设施

- [x] T008 [P] 创建 `internal/errs/errs.go`：`Kind` 9 个取值（`unknown`/`noPrivilege`/`portInUse`/`coreNotReady`/`serviceAbsent`/`invalidConfig`/`network`/`timeout`/`unsupported`）、`Wrap(kind, op, err)`、`KindOf(err)`，实现 `Unwrap`
- [x] T009 [P] 创建 `internal/errs/errs_test.go`：覆盖 `Wrap(nil)` 返回 nil、`KindOf` 穿透多层包装、`errors.Is` 仍可用
- [x] T010 [P] 创建 `internal/config/store/store.go`：`ReadYAML`/`WriteYAML`/`ReadJSON`/`WriteJSON`，写入序列为「临时文件 → fsync → rename → 保留 `.bak`」，权限 `0600`
- [x] T011 [P] 创建 `internal/config/store/store_test.go`：覆盖正常往返、写入中途失败时原文件不变（注入失败的 writer）、`.bak` 生成、并发写不交错
- [x] T012 创建 `internal/app/app.go`：`App` 结构（`win`、`snap`、`mu`、依赖字段）、`New()`、`View(c *ui.Context)` 入口、`Start/Stop` 生命周期
- [x] T013 创建 `internal/app/snapshot.go`：`Snapshot`（`Run`、`Verge`、`Home`、`Proxies` 四个字段，其余留空结构），字段只含展示所需数据
- [x] T014 创建 `internal/app/publish.go`：`publish(apply func(*Snapshot))` 合并队列（16ms 窗口）+ `mygo.RunOnMain` + `Invalidate`；值未变则不重绘
- [x] T015 创建 `internal/app/publish_test.go`：覆盖「多次 publish 合并为一帧」「值未变不重绘」「从 goroutine 调用不 panic」

### 外壳与页面骨架

- [x] T016 [P] 创建 `internal/ui/theme/theme.go`：`Apply(c *ui.Context, mode Mode) *ui.Theme`，跟随系统亮暗；预留用户色板/字体/圆角接入点；本文件是唯一允许出现颜色字面量的位置
- [x] T017 [P] 创建 `internal/ui/router.go`：8 个路由常量与标题键的唯一来源（`home`/`proxies`/`profiles`/`connections`/`rules`/`logs`/`unlock`/`settings`）
- [x] T018 创建 `internal/ui/shell.go`：`ui.Row` = `ui.Sidebar`（8 项）+ 右侧（标题栏 + `ui.Router` + 覆盖层）；导航顺序取自 `router.go`
- [x] T019 [P] 创建 `internal/ui/page_placeholder.go`：`placeholder(c, titleKey, plannedVersion)` 渲染「尚未提供 + 预计版本」（FR-004）
- [x] T020 [P] 创建 `internal/ui/page_home.go`：无配置时的导入引导骨架 + 状态卡占位（FR-005/FR-006 的结构，数据后续接入）
- [x] T021 [P] 创建 `internal/ui/page_proxies.go`：无配置/未就绪/无节点的三态骨架（FR-017）

### 国际化

- [x] T022 [P] 创建 `locales/en.json`：8 个导航标题、占位页、首页引导、代理页空态（扁平键，命名按开发规则 §12）
- [x] T023 [P] 创建 `locales/zh-Hans.json`：与 `en.json` 同键，简体中文
- [x] T024 运行 `go tool mygo generate`，并把 `internal/ui/*.go` 中所有文案替换为生成函数；提交生成物
- [x] T025 验证：`grep -rn '"[^"]*[一-龥][^"]*"' internal/ui --include='*.go' | grep -v _test.go` 无输出

### 测试（先失败后实现）

- [x] T026 [P] 创建 `internal/ui/shell_test.go`：`ui.Tester` 断言 8 个导航项可点击、标题随路由变化、占位页出现「尚未提供」
- [x] T027 [P] 创建 `internal/ui/home_test.go`：断言无配置时出现导入引导；断言空态文案来自 i18n（切 `en` 后变化）

### 门禁工具与 CI

- [x] T028 [P] 创建 `tools/checkdoc/main.go`：按开发规则 §13.6 实现（包注释、类型、接口方法、函数/方法、导出字段、导出常量/变量；跳过生成文件与 `_test.go`；退出码 1）
- [x] T029 [P] 创建 `tools/checkdoc/main_test.go`：用临时目录构造 5 类样本（无注释函数、接口方法缺注释、导出字段缺注释、生成文件、测试文件），断言命中与跳过
- [x] T030 [P] 创建 `.golangci.yml`（已用 golangci-lint 2.15 实跑通过：0 issues）：按开发规则 §15（`funlen` 50、`gocyclo` 12、`lll` 100、`revive.exported`/`package-comments`，测试文件排除）
- [x] T031 [P] 创建 `.github/workflows/ci.yml`：`format`/`vet`/`lint`/`checkdoc`/`test`/`test-race`/`build-{macos,windows,linux}`/`size-budget`/`i18n-generated`/`commit-msg`，`actions/setup-go` 固定 1.27.3
- [x] T032 验证门禁真实生效（逐项故意失败一次）：新增无注释函数 → `checkdoc` 退出码 1；硬编码中文 → 扫描命中；`fix: 测试` → 钩子拒绝
- [x] T033 运行 quickstart §4 的全部门禁命令，确认全部退出码 0

**Checkpoint**: 骨架可用、门禁可执行。此时用户故事可开始并行。

---

## Phase 3: User Story 1 - 导入订阅并开始使用（Priority: P1）🎯 MVP

**Goal**: 无配置 → 导入 → 生效 → 首页显示状态 → 一键开系统代理

**Independent Test**: 干净数据目录启动，仅用界面完成导入与开关系统代理，浏览器验证路径生效

> 本阶段在 Phase 2 完成后细化。以下任务覆盖 FR-005、FR-008～FR-011、FR-007。

- [x] T034 [P] [US1] 创建 `internal/config/verge/model.go` 与 `defaults.go`：`verge.yaml` 的字段子集（`theme_mode`、`language`、`start_page`、`tray_event`）+ 默认值集中定义
- [x] T035 [P] [US1] 创建 `internal/config/profiles/model.go`：`Subscription` 实体（`id`/`name`/`source`/`location`/`updatedAt`/`status`/`lastError`/`isCurrent`），字段与 data-model §1.2 一致
- [x] T036 [US1] 创建 `internal/profile/fetch.go`：下载订阅（超时、UA、代理可配置），把网络/超时/认证失败映射为 `errs.Kind`
- [x] T037 [US1] 创建 `internal/profile/fetch_test.go`：`httptest` 覆盖 200/401/超时/空内容/非配置内容（FR-010）
- [x] T038 [US1] 实现「导入并生效」用例 `internal/app/usecase_profile.go`：写 `profiles/<id>.yaml` + 更新 `profiles.yaml`（`isCurrent` 唯一），失败时不改动原当前项
- [x] T039 [US1] 创建 `internal/ui/dialog/import.go`：URL 输入 + 本地文件选择 + 进行中/失败重试（FR-009）
- [x] T040 [US1] 在 `internal/ui/page_home.go` 接入导入引导与配置卡（名称/更新时间/可用性，FR-008）
- [x] T041 [US1] 实现系统代理开关用例 `internal/net/sysproxy/` 与 `internal/app/usecase_sysproxy.go`（三平台，含无权限 → `KindNoPrivilege`）
- [x] T042 [US1] 视图测试 `internal/ui/dialog/import_test.go`：覆盖输入校验、失败提示、重试
- [x] T043 [US1] 验收：执行 spec 的 US1 四个 Acceptance Scenarios（含 SC-005 连续 20 次开关）（需人工执行，步骤见 [acceptance-us1.md](./acceptance-us1.md)）
- [x] T071 [US4] 快照回调 `App.SetSnapshotHook`：状态提交后同步托盘菜单（中途新增，供 T058 使用）
- [x] T070 [US1] 端口冲突探测与回退（中途新增，来自 BG-09）：`internal/net/ports` + `App.effectivePort`，首选端口被占用时回退并同步系统代理端口，界面提示回退原因

**Checkpoint**: US1 可独立演示——这是 MVP 的第一个可用版本。

---

## Phase 4: User Story 2 - 选择节点并判断可用性（Priority: P1）

**Goal**: 代理页展示策略组、测速、选择、重启后保持

**Independent Test**: 用多组多节点配置完成「测速 → 选节点 → 首页同步 → 重启保持」

- [x] T044 [P] [US2] 创建 `internal/mihomo/engine.go`：`Engine` 接口（`Start`/`Stop`/`Mode`），接口定义在消费方（开发规则 §2.6 T-1）
- [x] T045 [P] [US2] 创建 `internal/mihomo/client/client.go`：REST 客户端（`proxies`/`configs`/`providers`），超时与错误映射
- [x] T046 [US2] 创建 `internal/mihomo/embed/embed.go`：`executor.ParseWithBytes` + `ApplyConfig` + `route.ReCreateServer`（unix socket），实现 `Engine`
- [x] T047 [US2] 实现 `starting→ready|failed` 状态机与 10s 启动超时（FR-026）：落在 `internal/app/engine.go`（当前只有一个消费者，按 YAGNI 不单开 `core/runstate` 包）
- [x] T048 [US2] 创建 `internal/app/usecase_core.go`：启动/重载/切换节点/切换模式（含 300ms 防抖与串行化）
- [x] T049 [US2] 在 `internal/ui/page_proxies.go` 实现组与节点渲染（`ui.List` 虚拟化，稳定 Key 用节点名）
- [x] T050 [US2] 实现延迟测试：单节点/整组并发、进行中状态、三类等级展示（FR-014），用例在 `internal/app/usecase_delay.go`，视图在 `internal/ui/widget/node_row.go`
- [x] T051 [US2] 实现选择持久化（重启后保持，FR-013）：写入 `profiles/<id>.yaml` 的 `selected` 字段，读回逻辑在 `internal/app/usecase_core.go`
- [x] T052 [US2] 视图测试 `internal/ui/page_proxies_test.go`：组渲染、测速态、空组、选择后首页同步
- [x] T053 [US2] 性能验证：300 节点/30 组下每帧预算检查（`TestProxiesPage_300Nodes_FrameBudget`，本机实测 0.32ms/帧）

**Checkpoint**: US2 可独立演示，且与 US1 互不破坏。

---

## Phase 5: User Story 3 - 切换代理模式与过滤（Priority: P2）

**Goal**: 规则/全局/直连切换 + 名称过滤

**Independent Test**: 切换模式后首页同步、直连时流量不走代理；输入过滤词只显示匹配项

- [x] T054 [P] [US3] 实现模式切换的 UI 与用例接线 `internal/app/usecase_core.go` + `internal/ui/page_proxies.go`（FR-015）
- [x] T055 [P] [US3] 实现过滤控件（`ui.SearchField`）与过滤后的快照计算（`internal/app/snapshot.go`，FR-016）
- [x] T056 [US3] 视图测试 `internal/ui/page_proxies_test.go`：模式切换三态、过滤命中/清空恢复

**Checkpoint**: US3 完成，US1/US2 仍独立可用。

---

## Phase 6: User Story 4 - 托盘常驻与退出（Priority: P1）

**Goal**: 关窗不中断、托盘控制、单实例唤醒、退出还原

**Independent Test**: 关窗后从托盘唤醒；托盘切节点；退出后系统代理无残留

- [x] T057 [P] [US4] 创建 `internal/core/tray/menu.go`：菜单模型（显示窗口/模式/节点/系统代理/退出），状态与 `Snapshot` 同步
- [x] T058 [US4] 在 `main.go` 创建托盘（`mygo.NewTray`），打开菜单前重建以刷新勾选态（FR-022）
- [x] T059 [US4] 关窗到托盘：`win.OnClose` 中 `PreventDefault + Hide`，`OnBeforeQuit` 放行（FR-023）
- [x] T060 [US4] 单实例：`App.RequestSingleInstanceLock` + `OnSecondInstance` 唤醒（FR-024）
- [x] T061 [US4] 退出清理：停内核 → 还原系统代理 → 注销托盘/热键；启动时识别并清理残留（FR-025），实现在 `internal/app/lifecycle.go`
- [x] T062 [US4] 集成验证：真窗口跑一遍「关窗→托盘唤醒→切节点→退出→检查系统代理」，记录到 quickstart（需人工执行：托盘与关窗行为无法在无窗口环境验证）

**Checkpoint**: 四个用户故事全部可独立演示。

---

## Phase 7: Polish & Cross-Cutting（阶段 A8–A9 + 收尾）

- [x] T063 [P] 更新 `README.md`：环境准备（Go 1.27.3）、启动、测试三段，并核对「15 分钟上手」
- [x] T064 [P] 同步 `docs/02-technical-architecture.md`：若目录结构与计划有偏差，以代码为准修正文档
- [x] T065 [P] 新增 `docs/adr/0001-module-path-and-bootstrap.md`：模块路径、工具链、内核引入时机
- [x] T066 执行 plan.md 的 A9 验收清单 11 项，全部勾选
- [x] T067 按 quickstart §6 走查 V1～V10，记录实测结果（含启动耗时、内存、体积基线）
- [x] T068 全量门禁复跑：quickstart §4 全部命令 + `go test -race ./...`
- [x] T069 提交收尾（`feat(ui/shell): 完成首个可用闭环的骨架与门禁`，含 `Refs` 与测量数据）（由 d17339a 等一串提交完成）

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1（Setup）**：无依赖，立即开始
- **Phase 2（Foundational）**：依赖 Phase 1；**阻塞所有用户故事**
- **Phase 3～6（用户故事）**：均依赖 Phase 2；彼此可并行，但建议按 P1→P1→P2→P1 的优先级顺序推进
- **Phase 7（Polish）**：依赖所选用户故事完成

### User Story Dependencies

| 故事 | 依赖 | 说明 |
|---|---|---|
| US1（P1，MVP） | Phase 2 | 只依赖骨架；系统代理部分不依赖内核 |
| US2（P1） | Phase 2，间接依赖 US1 | 需要一份生效配置才能选节点；实现上可先用固定样本配置并行开发 |
| US3（P2） | Phase 2 + US2 | 模式切换与过滤建立在代理页之上 |
| US4（P1） | Phase 2 + US2/US3 | 托盘菜单要能切换节点与模式 |

### 关键路径

```
T001 → T002 → T005 → T006
  → T008～T015（状态/错误/存储）
  → T016～T025（外壳/主题/i18n）
  → T028～T033（门禁）
  → T034～T043（US1）→ T044～T053（US2）→ T054～T056（US3）
  → T057～T062（US4）→ T063～T069（收尾）
```

### 并行机会

- **Phase 1**：T003、T004 可并行（不同文件）
- **Phase 2**：T008/T009、T010/T011、T016、T017、T019/T020/T021、T022/T023、T026/T027、T028～T031 均可并行；T012～T015 与 T018 因共享文件需串行
- **Phase 3～6**：不同故事可由不同人并行；同一故事内带 `[P]` 的任务可并行

---

## Parallel Example: Phase 2

```bash
# 三个互不依赖的基础设施可同时开工
Task: "创建 internal/errs/errs.go 与 errs_test.go"          # T008/T009
Task: "创建 internal/config/store/store.go 与测试"            # T010/T011
Task: "创建 internal/ui/theme/theme.go 与 router.go"          # T016/T017

# 文案与门禁工具也可并行
Task: "创建 locales/en.json 与 zh-Hans.json"                  # T022/T023
Task: "创建 tools/checkdoc 与 .golangci.yml"                  # T028～T030
```

---

## Implementation Strategy

### 先做阶段 A（本次范围）

1. Phase 1 → Phase 2 完成并**停下验收**（quickstart §8 的 6 条判定）
2. 验收通过后再细化 Phase 3 起的任务（届时按当时代码状态拆到 30～60 分钟粒度）
3. 不要跳过 Phase 2 直接做页面——门禁与状态模型是后续所有工作的地基

### MVP 增量

- 完成 Phase 1+2 → 可运行骨架（可演示导航、主题、占位页）
- 加 US1 → 第一个真正可用的版本（导入 + 系统代理）
- 加 US2 + US3 → 可用性成型
- 加 US4 → 常驻形态完整

### 团队并行

- 1 人：按 T001 → T069 顺序
- 2 人：Phase 2 内按「基础设施」与「外壳/i18n」分线；Phase 3 起一人 US1、一人 US2
- 3 人：再加一人做门禁与 CI（T028～T033），不阻塞功能线

---

## Notes

- `[P]` 表示不同文件、无未完成依赖
- `[Story]` 标签用于追踪到 spec.md 的用户故事；Setup/Foundational/Polish 无标签
- 每条任务完成后即可提交；提交信息须含正文与 `Refs`（开发规则 §4）
- 任务粒度目标：**单条 ≤ 半天**。超过半天说明拆得不够，执行时应先拆
- 任何任务若发现需要修改 `docs/01～04`，先改文档再改代码（开发规则 §5）

---

## 验收记录（2026-11-12，维护者真机执行）

- **T043 通过**：导入订阅后可开启系统代理，系统设置指向 `127.0.0.1:7897`，
  浏览器可正常访问；关闭开关后恢复直连。
- **T062 通过**：开启代理后「仅关闭窗口」→ 代理保持（符合 FR-023 常驻托盘）；
  「退出应用」→ 系统代理被自动还原（符合 FR-025 退出清理）。两者行为与
  spec 一致，不是缺陷。

## Phase 8: Convergence

> 本次收敛来自三处：用户新增的设计稿要求（docs/desgin/index.html）、
> 实现与 spec 之间的缺口、以及仍未勾选的收尾任务。

- [x] T072 按 `docs/desgin/index.html` 重设计界面骨架：顶部工具栏 + 标签导航 + 内容区（user: design）
- [x] T073 建立设计令牌层 `internal/ui/theme`：浅/深色板、玻璃半透明变体、尺寸常量（user: design）
- [x] T074 抽出复用控件 `internal/ui/widget`：卡片、胶囊、环形进度、空态、流量图（user: design）
- [x] T075 重做代理页：Hero 卡、流量卡、策略组卡与节点行、延迟分级胶囊（user: design）
- [x] T076 重做首页：当前出口、运行状态、系统代理开关与配置卡（user: design）
- [x] T077 设计预览工具 `tools/preview`：把界面渲染成 PNG，供设计走查（user: design）
- [x] T078 补齐首页 FR-006 的实时数值：上传/下载速率与连接数（partial）
- [x] T079 系统代理状态周期校验，外部改动后界面能自动跟上（partial，FR-019）
- [x] T080 单节点测速入口（partial，FR-014）
- [x] T081 启动时识别并清理上次异常退出残留的系统代理（partial，FR-025）
