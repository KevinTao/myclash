---
description: "Task list for 代理页双栏工作台"
---

# Tasks: 代理页双栏工作台

**Input**: Design documents from `/specs/004-proxies-master-detail/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/proxies-ui.md, quickstart.md

**Tests**: 项目宪章 VI 要求可测量门禁，本清单包含单元、视图与性能测试任务；不采用 TDD，测试与实现同任务或紧随其后。

**Organization**: 任务按用户故事分组，每个故事可独立实现与验证。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可并行（不同文件、无未完成依赖）
- **[Story]**: 所属用户故事（US1–US6）
- 每个任务包含明确文件路径

## Phase 1: Setup（共享准备）

**Purpose**: 夹具、尺寸、图标与文案等跨故事共享资源

- [x] T001 [P] 在 `internal/app/testdata/proxies_large.yaml` 新建脱敏大配置夹具：11 个组、74 个节点、29 个地区、3 种协议、3 层嵌套，禁止包含真实域名与口令
- [x] T002 在 `internal/app/proxies_fixture_test.go` 添加夹具加载与形状断言（组数 11、唯一节点 74、地区 29、协议 3、最大深度 3）
- [x] T003 [P] 在 `internal/ui/theme/theme.go` 增加尺寸常量：组栏 248、组行 44、工作台头部 64、卡片最小宽 200、卡片间距 10、详细高 60、紧凑高 36
- [x] T004 [P] 在 `internal/ui/icons/icons.go` 增加五种组类型图标（手动选择、自动测速、故障转移、负载均衡、链式），沿用 16×16 与 currentColor 约定
- [x] T005 [P] 在 `locales/en.json` 与 `locales/zh-Hans.json` 增加文案键（排序四项、密度两项、筛选四项、只读说明、地区未标注、协议占位、组为空、搜索作用域），并运行 `go tool mygo generate` 刷新 `locales/catalog_gen.go`

---

## Phase 2: Foundational（阻断性前置）

**Purpose**: 所有用户故事都依赖的视图模型、偏好与命令；未完成前不得开始故事实现

- [x] T006 在 `internal/app/snapshot.go` 扩展 `NodeView`：新增 `Protocol string`、`Region RegionRef`（`Code/Label/Flag`）；扩展 `GroupView`：新增 `Selectable bool`、`Stats GroupStats`；按 `data-model.md` 写字段注释
- [x] T007 在 `internal/app/snapshot_proxies.go` 实现协议短标签映射（Hysteria2→hy2、Trojan→trojan、AnyTLS→anytls、Shadowsocks→ss、Vmess→vmess、Vless→vless、Tuic→tuic，未知保留原文）及表驱动测试 `internal/app/snapshot_proxies_test.go`
- [x] T008 在 `internal/app/snapshot_proxies.go` 实现地区解析：开头双 Regional Indicator → ISO/中文名；否则地区关键词表；失败归“未标注”；同时产出 `RegionFacet` 计数；测试覆盖 `🇭🇰 香港 01`、`🇲🇾 马来西亚 01`、无旗帜名与流量类名称
- [x] T009 在 `internal/app/snapshot_proxies.go` 实现四种排序（default/delay/name/region）与自然序比较（数字段按数值），保持选择状态不变；测试覆盖 10 与 2 的排序、未测/不可用末尾
- [x] T010 在 `internal/app/snapshot_proxies.go` 实现筛选（all/available/untested/attention）与搜索（本组/全部、匹配组名/节点名/协议/地区、每组命中数），保证不删除当前选择所在组；测试覆盖叠加与边界，并断言订阅信息类名称（如“剩余流量：X GB”）不被过滤或降级
- [x] T011 在 `internal/app/snapshot_proxies.go` 实现链路解析 `ChainView`：从当前组沿 `Now` 下钻，深度上限 8，循环终止并标记；测试覆盖 3 层嵌套、循环、超深
- [x] T012 在 `internal/app/snapshot_groups.go` 实现 `buildProxiesView`：产出已排序/筛选的 `Groups`、`Regions`、`Chain`、`Stats`、`ActiveGroup/ActiveNode`、`Total/Online`；新路径不再使用 `flattenGroups`/`filterGroups`，旧函数保留到 T051 统一删除
- [x] T013 在 `internal/config/uistate/model.go` 新增 `ProxiesState`（activeGroup/sort/density/filter/scope）、枚举校验与回退，保留未知字段；在 `internal/config/uistate/uistate_test.go` 覆盖往返、非法值、缺失段
- [x] T014 在 `internal/app/usecase_proxies.go` 实现六个偏好命令（Query/Scope/Sort/Density/Filter/ActiveGroup）与内存地区筛选 `SetProxyRegion`，持久化沿用 `uistate.Save` 原子写；在 `internal/app/usecase_proxies_test.go` 覆盖写入后重载一致、组不存在回退
- [x] T015 在 `internal/app/engine.go` 的 `groupViews` 中填充 `Protocol`、`Selectable`（selector/fallback 可选；urltest/load-balance/relay 不可选，与内核 `SelectAble` 及 FR-013 一致）与 `Stats`；更新 `internal/app/engine_test.go`
- [x] T016 在 `internal/app/engine.go` 的 `SelectProxy` 增加只读组拦截：不可选择时直接返回并给出原因，不发起内核请求；在 `internal/app/engine_test.go` 用假客户端断言零请求

**Checkpoint**: `go test ./internal/app ./internal/config/uistate` 全绿，可开始任一用户故事

---

## Phase 3: User Story 1 - 双栏总览与单组选节点（Priority: P1）

**Goal**: 左侧一屏列出全部组，右侧一次展示一个组的节点网格，点击即可选择。

**Independent Test**: 11 组/74 节点夹具下，组栏 11 行全部可见；切组后右侧只显示该组；点击节点后组行与链路条同步；1180/900 两档列数正确。

- [x] T017 [US1] 在 `internal/ui/page_proxies.go` 实现页面骨架：工具条、链路条占位、左右两栏；保留模式切换与全部测速入口，删除旧单列表调用
- [x] T018 [US1] 在 `internal/ui/page_proxies_rail.go` 实现组总览：行高 44、类型图标、组名、当前成员、健康条、成员数、只读标识；点击切换活动组
- [x] T019 [US1] 在 `internal/ui/page_proxies_grid.go` 实现工作台头部（组名、类型、成员数、当前成员）与虚拟化网格容器：按 `cols = clamp(floor((W-20+10)/(200+10)),1,4)` 计算列数，行 = 一行卡片，稳定 Key
- [x] T020 [US1] 在 `internal/ui/page_proxies_nodes.go` 实现基础卡片：名称单行截断、延时胶囊、选中竖条/勾、hover、失败态；卡片主体点击触发 `SelectProxy`
- [x] T021 [US1] 在 `internal/ui/page_proxies_path.go` 实现当前链路条：模式 + 组/节点 chips + 末端延时；解析异常时显示“链路异常”
- [x] T022 [US1] 在 `internal/ui/page_proxies.go` 与 `internal/ui/shell.go` 接入活动组状态：默认取偏好或首个组，切组时保留各网格滚动位置
- [x] T023 [US1] 在 `internal/ui/page_proxies_test.go` 增加视图测试：1180 下 4 列、900 下 3 列、组栏 11 行进入文本树、切组、点击选择、链路条更新
- [x] T024 [US1] 在 `internal/ui/page_proxies_perf_test.go` 增加帧预算：74/11 与 500/50 两种夹具切组与滚动 ≤ 16ms

**Checkpoint**: 双栏可用，US1 独立验收通过（MVP）

---

## Phase 4: User Story 2 - 协议、地区与检索（Priority: P1）

**Goal**: 每张卡片常驻显示协议与地区；支持四种排序、四种筛选、地区筛选与“本组/全部”搜索。

**Independent Test**: 74 节点组内，卡片同时显示协议与地区；延时排序正确；地区“香港”只剩 9 个；搜索“hy2”只剩 9 个；清空后恢复全部。

- [ ] T025 [US2] 在 `internal/ui/page_proxies_nodes.go` 实现详细密度两行卡片：协议 chip、地区 chip（国旗+中文名）、延时胶囊；未识别时显示占位；紧凑密度只保留名称与延时；订阅信息类名称不做特殊样式
- [ ] T026 [US2] 在 `internal/ui/page_proxies_grid.go` 实现工作台工具条：排序（默认/延时/名称/地区）、密度（详细/紧凑）、筛选（全部/可用/未测/需关注）三个控件
- [ ] T027 [US2] 在 `internal/ui/page_proxies_grid.go` 实现地区筛选条：全部 + 前 6 个地区（按 Count 降序）+ “其他 N”下拉，单选与取消
- [ ] T028 [US2] 在 `internal/ui/page_proxies.go` 实现搜索作用域 segmented（本组/全部）、清空入口，以及全部模式下组栏命中数标注与首个命中组切换
- [ ] T029 [US2] 在 `internal/ui/page_proxies_rail.go` 增加搜索命中计数与当前筛选摘要，避免组行信息因过滤而失真
- [ ] T030 [US2] 在 `internal/ui/page_proxies_nodes.go` 与 `page_proxies_rail.go` 补齐可达性标签：卡片含名称/协议/地区/延时/状态；组行含类型/当前成员/可用数/总数/只读
- [ ] T031 [US2] 在 `internal/ui/page_proxies_test.go` 增加视图测试：协议与地区渲染、两档密度、四种排序、四种筛选、地区 chips、搜索作用域与命中数
- [ ] T032 [US2] 在 `internal/app/snapshot_proxies_test.go` 增加“按地区排序”与“筛选后组统计不变”的断言

**Checkpoint**: 卡片信息与检索能力完整，US1+US2 可交付

---

## Phase 5: User Story 3 - 去重测速与一致结果（Priority: P1）

**Goal**: 全部测速按唯一节点执行，显示进度，结果跨组一致，测速期间卡片不跳动。

**Independent Test**: 11 组/74 节点下触发全部测速，假客户端记录 74 次延时请求；同一节点在两组延时一致；排序为延时时卡片顺序在测速期间不变。

- [ ] T033 [US3] 在 `internal/app/usecase_delay.go` 实现全部测速去重（组名与内置出口排除）、全局并发 8、`TestProgress{Testing,Done,Total}` 与逐节点结果回写
- [ ] T034 [US3] 在 `internal/app/usecase_delay.go` 修改 `recordDelay`，结果扇出到所有包含该名字的组，保证同名节点一致
- [ ] T035 [US3] 在 `internal/app/usecase_delay_test.go` 增加假客户端计数断言（74 次）、进度推进、跨组一致性、失败节点不中断整体，并断言订阅信息类节点也计入唯一节点总数
- [ ] T036 [US3] 在 `internal/ui/page_proxies.go` 实现测速进度显示与按钮禁用，保留单节点/整组测速入口
- [ ] T037 [US3] 在 `internal/ui/page_proxies_grid.go` 实现测速期间顺序冻结：排序为延时时沿用测速开始前的顺序，结束后重排一次
- [ ] T038 [US3] 在 `internal/ui/page_proxies_test.go` 增加测速进度与防跳动视图测试

**Checkpoint**: 测速请求数、进度与一致性达到 SC-003/SC-004

---

## Phase 6: User Story 4 - 只读自动组与嵌套组导航（Priority: P2）

**Goal**: 自动组不可手动选择；嵌套组区分“选择”与“进入”，并提供返回路径。

**Independent Test**: 在自动组点击成员无选择、无错误；父组中点击子组卡片主体改变父组成员，点击进入按钮切换到子组并可返回。

- [ ] T039 [US4] 在 `internal/ui/page_proxies_nodes.go` 实现只读态：隐藏勾选、禁用主体点击、保留延时测速，显示“由内核自动选择”说明
- [ ] T040 [US4] 在 `internal/ui/page_proxies_nodes.go` 实现嵌套组卡片：组图标、`→ 当前节点` 次行、进入按钮；两种点击语义分离
- [ ] T041 [US4] 在 `internal/ui/page_proxies_grid.go` 实现进入子组后的面包屑与返回，保留父组滚动位置；循环引用时禁用进入
- [ ] T042 [US4] 在 `internal/ui/page_proxies_test.go` 增加视图测试：只读点击无效果、两种点击语义、面包屑返回、循环提示

**Checkpoint**: 自动组与嵌套组行为符合 FR-013/FR-014

---

## Phase 7: User Story 5 - 跨页定位与视图记忆（Priority: P2）

**Goal**: 规则/连接页可定位到组并高亮；重启恢复视图偏好，非法值回退。

**Independent Test**: 从规则页定位后目标组激活并高亮约 2 秒；重启恢复组/排序/密度/筛选/作用域；偏好损坏或无对应组时回退默认。

- [ ] T043 [US5] 在 `internal/ui/page_proxies.go` 改造定位：消费 `LocateSeq`、激活目标组、滚动组栏、清除冲突的搜索/筛选、组行与标题高亮 2 秒
- [ ] T044 [US5] 在 `internal/app/usecase_proxies.go` 与 `internal/config/uistate/model.go` 完成偏好加载/保存闭环（活动组、排序、密度、筛选、作用域），组不存在时回退首个组
- [ ] T045 [US5] 在 `internal/ui/page_proxies_test.go` 与 `internal/config/uistate/uistate_test.go` 增加定位、重启恢复、损坏回退、组消失回退测试
- [ ] T046 [US5] 在 `internal/app/usecase_rules.go` 与 `internal/app/usecase_connections_view.go` 复核定位写入未被新语义破坏，更新相关测试

**Checkpoint**: 定位与视图记忆达到 SC-006/SC-007

---

## Phase 8: User Story 6 - 窄窗与异常状态（Priority: P3）

**Goal**: 900×600 与内容宽 < 760 时可用；五类空态/错误态各有说明与动作。

**Independent Test**: 900×600 下完成切组—搜索—选节点—测速；五种空态均显示正确文案与入口。

- [ ] T047 [US6] 在 `internal/ui/page_proxies_rail.go` 与 `page_proxies_grid.go` 实现窄窗降级：内容宽 < 760 隐藏组栏，工作台头部改为组选择下拉
- [ ] T048 [US6] 在 `internal/ui/page_proxies_nodes.go` 重画五类状态：无订阅、内核启动中、内核失败、有配置未运行、过滤无结果；组为空单独提示
- [ ] T049 [US6] 在 `internal/ui/page_proxies_test.go` 增加 900×600、窄窗折叠、五类空态与组为空的视图测试

**Checkpoint**: 小窗口与异常态达到 SC-008

---

## Phase 9: Polish & Cross-Cutting（收尾）

**Purpose**: 键盘、旧代码清理、文档、预览与完整门禁

- [ ] T050 [P] 在 `internal/ui/page_proxies.go` 与 `internal/ui/shell.go` 实现键盘：组栏上下键切组、`Cmd/Ctrl+F` 聚焦搜索、`Esc` 清空、网格方向键与 Enter/Space；在 `internal/ui/page_proxies_test.go` 增加键盘测试
- [ ] T051 [P] 删除旧模型与交互：`internal/app/snapshot.go` 的 `ProxyRow/Rows`、`flattenGroups`、`filterGroups`，`internal/ui/page_proxies*.go` 的 `collapsedNodes`、`expanded`、显示全部/收起；同步更新 `internal/app/engine_test.go`、`internal/ui/layout_test.go`
- [ ] T052 [P] 更新 `tools/preview/main.go` 的代理页数据为 11 组/74 节点，并生成浅色、深色与 900 宽三张预览到 `docs/design-preview/`
- [ ] T053 [P] 更新 `docs/ui/list.md` 的代理页章节与 `README.md` 截图引用，说明双栏、密度、排序、地区与只读组
- [ ] T054 运行完整门禁：`go test ./...`、`go test -race ./internal/...`、`go vet ./...`、`go run ./tools/preview -page proxies`，按 `specs/004-proxies-master-detail/quickstart.md` 逐项记录结果
- [ ] T055 在 `specs/004-proxies-master-detail/quickstart.md` 复核宪章 VI 的可测量门禁：附 74/11 与 500/50 帧数据、测速请求数、双主题截图，确认无真实订阅数据进入仓库

---

## Requirements Coverage

| 需求 | 覆盖任务 |
|---|---|
| FR-001 双栏结构 | T017–T019 |
| FR-002 组总览信息 | T018 |
| FR-003 自适应网格 | T019 |
| FR-004 卡片名称/协议/地区/延时 | T025 |
| FR-005 密度切换（默认详细） | T025、T026 |
| FR-006 四种排序 | T009、T026 |
| FR-007 四种筛选 | T010、T026 |
| FR-008 地区筛选 | T008、T027 |
| FR-009 搜索作用域 | T010、T028 |
| FR-010 搜索匹配范围与空入口 | T028 |
| FR-011 去重测速与进度 | T033 |
| FR-012 结果跨组一致 | T034 |
| FR-013 自动组只读 | T016、T039 |
| FR-014 嵌套组两种语义 | T040、T041 |
| FR-015 当前链路条 | T011、T021 |
| FR-016 跨页定位 | T043 |
| FR-017 视图偏好持久化 | T013、T014、T044 |
| FR-018 窄窗降级 | T047 |
| FR-019 五类空态 | T048 |
| FR-020 键盘操作 | T050 |
| FR-021 订阅信息节点同等处理 | T010、T025、T035 |
| FR-022 既有能力保留 | T036、T046、T054 |
| FR-023 帧预算 | T024、T054 |

## Dependencies

```text
Phase 1 (T001–T005)
   └─> Phase 2 (T006–T016)
         ├─> US1 (T017–T024)
         │     ├─> US2 (T025–T032)
         │     ├─> US4 (T039–T042)
         │     ├─> US5 (T043–T046)
         │     └─> US6 (T047–T049)
         └─> US3 (T033–T038)   # 仅依赖 app 层，可与 US1 并行
```

- US2 依赖 US1 的组栏/网格骨架与卡片容器。
- US4 依赖 US1 的卡片与网格；与 US2 可并行（文件重叠时按 T025→T039 顺序）。
- US5 依赖 Phase 2 的偏好命令；定位部分依赖 US1 的组栏。
- US6 依赖 US1 布局与 US2 工具条。
- Polish 依赖全部故事完成；T051 必须在 T017–T049 之后。

## Parallel Execution Examples

```text
# 数据层与视图层并行（Phase 2 后）
Stream A: T033 → T034 → T035（app 测速）
Stream B: T017 → T018 → T019 → T020（US1 骨架与卡片）

# US2 与 US4 并行（US1 完成后）
Stream A: T025 → T026 → T027 → T028 → T029 → T031
Stream B: T039 → T040 → T041 → T042（避免同时改 page_proxies_nodes.go）

# 收尾并行
T050 / T051 / T052 / T053 可分头执行，最后统一跑 T054–T055
```

## Implementation Strategy

1. **MVP（US1）**：先交付双栏、组总览、单组网格、选择与链路条。仅此一项即可解决“找不到、比不了”的核心问题。
2. **第二增量（US2）**：补齐协议/地区、排序、筛选、搜索作用域——让网格真正可比较。
3. **第三增量（US3）**：去重测速与一致结果，可与 MVP 并行开发，独立上线。
4. **后续增量**：US4（只读/嵌套）、US5（定位/记忆）、US6（窄窗/空态）。
5. **收尾**：键盘与可达性、旧代码清理、预览与文档、完整门禁。

## Format Validation

- 所有任务均以 `- [ ] Txxx` 开头，包含明确文件路径。
- 仅用户故事阶段任务带 `[US1]`–`[US6]` 标签；Setup/Foundational/Polish 不带。
- `[P]` 仅用于不同文件且无未完成依赖的任务。
- 任务总数 55；US1 8 项、US2 8 项、US3 6 项、US4 4 项、US5 4 项、US6 3 项、Setup 5 项、Foundational 11 项、Polish 6 项。
