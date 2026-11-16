# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-16
**分支**：`main`
**最近代码提交**：`a1c8c8f feat(ui/proxies): 实现双栏工作台与自适应节点网格`
**任务状态**：`tasks.md` 24/55 已勾选（Phase 1–2 完成；**US1 完成**；US2–US6 与 Polish 未开始）

## 本切片范围

- Phase 3 / US1（T017–T024）：左侧组总览、右侧单组工作台、自适应虚拟化网格、
  基础卡片、常驻链路条、活动组与滚动记忆、视图与帧预算测试。
- 对应计划中的 **Checkpoint**：双栏可用，US1 独立验收通过（MVP）。
- 代理页已经**不再读取 `Proxies.Rows`**；旧单列列表、折叠与“显示全部”交互
  已随页面一起删除（T051 只剩 app 层旧模型）。
- 下一章从 **Phase 4 / US2（T025–T032）** 开始；US3 只动 app 层，可与 US2 并行。

## 已完成

### T017 页面骨架（`internal/ui/page_proxies.go`）

- `proxiesPage` 仍是 `pageShell`：工具条左侧搜索框、右侧模式分段控件与全部测速。
- 主体顺序：端口回退提示（可选）→ 链路条 → 左右两栏。
- 左栏 `Width(theme.ProxiesRailWidth)`，右栏 `Grow(1)`，两栏间距 `theme.SpaceL`（16），
  页面左右内边距仍是 `theme.PagePaddingX`（22）。
- 删除旧 `proxyRowView/proxyRowKind/rowGroup/rowNode/rowExpand`、`proxyRows`、
  `groupRows`、`groupRow`、`nodeRow`、`expandRow`、`collapsedNodes` 与
  `Shell.proxyList`、`Shell.expanded`。
- 搜索框改为直接调用 `app.SetProxyQuery`；`SetFilter` 只保留 app 层兼容壳。

### T018 组总览（`internal/ui/page_proxies_rail.go`）

- `widget.List` 玻璃面板、行高 `theme.ProxiesGroupRowHeight`（44），只构建可视行。
- 行内容：组类型图标（`icons.GroupSelect/Auto/Fallback/Balance/Relay`）、组名、
  第二行当前成员（空时 `ProxiesGroupNone`）、右侧成员数 `widget.Badge`、
  只读组显示 `icons.Lock`（新图标，16×16/currentColor）、3 DIP 健康条。
- 选中：`AccentSoft` 圆角底 + 左侧 3 DIP 强调竖条；定位高亮：`Accent` 16% 底；
  悬停：`p.Fill`；行间 1 DIP 分隔线。
- 单击整行调用 `app.SetProxyActiveGroup`；读屏名按契约拼装
  （组名、类型、当前成员、可用/总数、成员数，只读追加“只读”）。

### T019 工作台头部与网格（`internal/ui/page_proxies_grid.go`）

- 头部高 `theme.ProxiesHeaderHeight`（64）：组名（17/600）、类型徽标、
  只读标识、`ProxiesGroupMembers`、`ProxiesGroupNow`、右侧整组测速按钮；
  底部 1 DIP 分隔线；水平内边距 10，与卡片左缘对齐。
- 网格用 `mygoui.List` 按行虚拟化，一行最多 4 张卡片；列数由实测宽度换算：
  `cols = clamp(floor((track + gap) / (184 + gap)), 1, 4)`，`track = 工作台宽 - 20`，
  `gap = theme.ProxiesCardGap`（10）。
- 宽度来自 `host.Bounds().W`（上一帧的矩形）；首帧无值时用 852 的估计值，
  列数变化时调用 `c.Invalidate()` 让下一帧重排。实测 1180 → 4 列（卡片约 206），
  900 → 3 列（卡片 184）。
- 末行用等宽 `Box` 补齐；每行 `Padding(0,0,10,0)` 形成 10 DIP 行距。
- 稳定 Key：`gridRowKey` 用该行首个成员名；`ListState.Key` 每帧刷新，列数变化时
  滚动位置仍跟着同一批成员。
- 每个组各有一份 `*mygoui.ListState`（`proxiesViewState.grids`），切组保留滚动位置。

### T020 基础卡片（`internal/ui/page_proxies_nodes.go`）

- `ButtonBase` 卡片：`p.Card` 底 + 1 DIP `p.CardBorder`，圆角 `RadiusBox`（13），
  高 `ProxiesCardDetailedHeight`（60，密度为 compact 时 36）。
- 选中：`AccentSoft` 底 + `AccentBorder` + 左侧 3×22 强调竖条 + `icons.Check`；
  悬停：`FillStrong`；不可用：名称降为 `TextMuted`，延时胶囊红底红字。
- 名称单行截断（`SingleLine` + `Grow(1)`），延时胶囊 22 高/最小 58 宽，
  点击胶囊只调 `app.TestNode`，不冒泡到卡片。
- 卡片主体点击：`g.Selectable` 为真才调 `app.SelectProxy`；只读组暂不显示
  额外说明（US4/T039 补），也没有勾选态与“可选择”悬停提示。
- 列表为空时 `proxiesGridEmpty` 区分“该组暂无成员”和“搜索无结果 + 清除筛选”。

### T021 链路条（`internal/ui/page_proxies_path.go`）

- 高度新增 `theme.PathbarHeight`（40），常驻在工具条下方、两栏之上。
- 内容：模式胶囊（`TrayModeRule/Global/Direct`）→ 组/节点 chips（组弱化、
  节点浅底胶囊，单 chip 最多 170 宽）→ 末端延时胶囊。
- `Chain.Loop || Chain.Truncated` 时显示 `ProxiesChainError`（“链路异常”）并
  保留已解析层级；链路容器 `Grow(1) + MinWidth(0) + Clip()`，长链路不会
  把页面撑出横向滚动。
- 末端不可用/未测复用 `latencyLook` 与 `proxyDelayText`。

### T022 活动组与滚动记忆

- 活动组读取 `snap.Proxies.ActiveGroup`，缺失时回退 `Groups[0]`（`activeGroup`）。
- 切组只调 `SetProxyActiveGroup`（已持久化），不写额外偏好。
- 各网格滚动状态按组名保存在 `Shell.proxies.grids`。
- 跨页定位：`app.LocateProxyGroup` 现在在 publish 闭包里直接
  `s.Proxies.Prefs.ActiveGroup = target` 再重建；视图只负责把组栏滚到目标、
  开启 2 秒高亮（`isGroupHighlighted`），**不再在绘制期间调用 app 命令**。

### T023 / T024 测试

- `internal/ui/page_proxies_test.go`：
  - 11 组/74 节点夹具（`proxiesScaleSnapshot`，首组 7 人、其余 6–7 人）。
  - 组栏 11 行全部进入文本树；1180 首行 4 列、900 首行 3 列。
  - 切组后只显示新组成员；卡片点击不产生错误通知；链路条展示与切组更新；
    `Chain.Loop` 显示“链路异常”；定位激活目标组并保持 2 秒高亮；
    端口回退提示；工具栏模式与全部测速；过滤无结果 + 清除入口。
  - 布局几何：组名落在 248 组栏内、相邻卡片起点间距 ≥ 210（900 宽 ≥ 194）、
    右侧不越界。
- `internal/ui/page_proxies_perf_test.go`：
  - 74/11 与 500/50 两种夹具，切组 10 次与改变宽度 10 帧的平均帧耗时 ≤ 16ms。
  - 500 节点只布局可视行（44 个卡片有非零矩形）；50 组下切到第 50 组仍能渲染。
- `internal/ui/layout_test.go` 新增 `proxies-900x600`：最小窗口下代理页关键文本
  不越界。

## 当前快照契约（US2 直接使用）

```text
Snapshot.Proxies
  Groups        []GroupView   全部组；每组成员已按 Prefs 排序/过滤
  Regions       []RegionFacet 活动组地区计数（未过滤成员）
  Prefs         ProxiesPrefs  ActiveGroup/Sort/Density/Filter/Scope/Query/Region
  Chain         ChainView     Steps/Terminal/Depth/Loop/Truncated
  Testing       TestProgress  US3 接管前仍为零值
  ActiveGroup   实际生效组（偏好缺失回退首组）
  ActiveNode    活动组 Now；ActiveDelay/ActiveAvailable 取链路末端
  Total/Online  全局唯一节点去重后的总数/可用数
  Rows/Filter   旧页面兼容镜像（UI 已不再读取）
```

- `NodeView` 已有 `Protocol`、`Region`、`GroupType`；卡片 US2 可直接渲染。
- `GroupView` 已有 `Stats`（未过滤口径）与 `MatchCount`（全部作用域搜索时填充）。
- `Regions` 已按 Count 降序、Label 升序；界面只平铺前 6 个，其余进“其他 N”。

## 关键决策 / 与原文的偏差

1. **900 宽 3 列的实现方式**：契约的 200 最小宽在 900 窗口只能排 2 列
   （`900-44-248-16=592`，`3×200+2×10+20=640`）。按用户选择新增
   `theme.ProxiesCardNarrowMinWidth=184`，统一用它算列数并 clamp 4 列；
   1180 仍是 206 宽卡片。`contracts/proxies-ui.md` 第 3 节已同步公式与阈值
   （工作台宽 < 592 → 2 列，< 398 → 1 列）。
2. **定位激活下沉到 app**：`LocateProxyGroup` 在快照里改 `Prefs.ActiveGroup`，
   避免视图在 build 期间调用 `SetProxyActiveGroup`（会同步写 `ui_state.json`，
   违反“视图不做 I/O”）。UI 只做滚动与高亮。
3. **`NewWithState` 回填 `allGroups`**：之前测试/预览里触发切组会让
   `rebuildProxies(nil)` 把 Groups 清空；现在用快照里的组做未过滤来源，
   预览与 UI 测试的切组、过滤才走得通。生产路径仍由 `applyGroups` 回填。
4. **旧 UI 模型提前删除**：`collapsedNodes/expanded/显示全部` 属于 T051，但
   页面替换后已成死代码，随 US1 一起删除；`tasks.md` T051 只剩 app 层
   `ProxyRow/Rows`、`flattenGroups`、`filterGroups` 与 `engine_test`/`layout_test`
   的同步清理。T051 勾选时注意不要重复删 UI 部分。
5. **测速中标记暂缺**：`NodeView` 没有 `Testing` 字段，`testingRows` 目前只喂
   `compatRows`。US3（T033/T036）补逐节点标记与进度，届时不要在 UI 里另建状态。
6. **只读组**：引擎 `SelectProxy` 仍兜底拦截；UI 现在直接不调用，避免弹提示。
   US4/T039 再补“由内核自动选择”说明与无勾选态。
7. **groupKind 与 app 的 Selectable 不完全一致**：`groupKind` 把 `fallback`
   标为只读（首页沿用它），而 app 层的 `selectableGroupType` 允许 fallback
   手动选择。代理页只用 `GroupView.Selectable` 判断只读，组类型分类仅用于
   文案/图标。US4 接入只读语义时考虑是否统一这两处。
8. **新增文案 5 个**：`proxiesChainError`、`proxiesGroupNone`、
   `proxiesGroupMembers`（int 占位）、`proxiesReadonly`、`proxiesGroupRelay`；
   已跑 `go tool mygo generate` 刷新 `locales/catalog_gen.go`。
9. **新图标**：`icons.Lock`（组行与头部只读标识）。

## 验证结果

环境：macOS arm64；`go1.27.4`；`GOCACHE=/tmp/myclash-go-cache`（默认缓存在沙箱内
不可写）。提交时 pre-commit 会跑 `go build ./...`，需要把 `GOCACHE` 传给 git：

```bash
GOCACHE=/tmp/myclash-go-cache git commit ...
```

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -count=1                       # PASS
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app \
  ./internal/config/uistate ./internal/ui                                   # PASS
GOCACHE=/tmp/myclash-go-cache go vet ./...                                  # PASS
GOCACHE=/tmp/myclash-go-cache go vet -tags mygo_noinspector ./...           # PASS
GOCACHE=/tmp/myclash-go-cache GOLANGCI_LINT_CACHE=/tmp/golangci-cache \
  golangci-lint run ./...                                                   # 0 issues
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root ./internal      # PASS
gofmt -l .                                                                  # 无输出
```

帧预算（测试渲染器，非 race）：

| 夹具 | 切组 | 滚动 |
|---|---|---|
| 74 节点 / 11 组 | 5.98ms/帧 | 4.08ms/帧 |
| 500 节点 / 50 组 | 5.26ms/帧 | 4.94ms/帧 |

预览：`go run ./tools/preview -page proxies`（浅色/深色/900 宽）可正常渲染，
但 `tools/preview` 的代理页数据仍是 3 个组，尚未换成 11 组/74 节点（T052）。
本切片没有把预览图写进 `docs/design-preview/`。

## 未完成 / 下一章（Phase 4 US2，T025–T032）

目标：卡片常驻协议与地区；四种排序、四种筛选、地区筛选、本组/全部搜索。

建议顺序：

1. **T025** `page_proxies_nodes.go`：详细密度两行卡片（名称 + 协议/地区 chips +
   延时）；紧凑密度只留名称与延时；`Region.Label/Flag` 为空时用
   `ProxiesRegionUnknown`/`ProxiesProtocolUnknown` 占位；订阅信息类名称不做特殊样式。
2. **T026** `page_proxies_grid.go` 工具条：排序、密度、筛选三个控件。项目里
   已有 `widget.FieldSelect` + `SelectPanel`（见 `page_connections.go`）与
   `widget.Segment*`（见工具条），直接调 `SetProxySort/SetProxyDensity/SetProxyFilter`。
3. **T027** 地区筛选条：`snap.Proxies.Regions` 前 6 个 + “其他 N”下拉，单选，
   点击已选项取消（`SetProxyRegion`）。
4. **T028** 搜索作用域 segmented（本组/全部）、清空入口；全部模式用
   `Groups[].MatchCount` 标注组栏命中数，并在搜索后切到首个命中组。
5. **T029** 组行补命中计数与当前筛选摘要（`Stats` 始终未过滤口径）。
6. **T030** 可达性：卡片读屏名（名称/协议/地区/延时/状态）、组行已有
   `railLabel`，网格行可给 `ListState.Label` 补读屏名。
7. **T031/T032** 视图测试（协议/地区、两档密度、四种排序/筛选、地区 chips、
   搜索作用域与命中数）与 app 侧“按地区排序/筛选后统计不变”断言。

注意事项：

- **新 UI 只读 `Groups/Regions/Chain/Prefs`**，不要读 `Rows`；不要新增 `SetFilter` 调用。
- 工具条控件变更后快照会自动重建；地区筛选与搜索词不持久化，排序/密度/筛选/
  作用域/活动组会落盘。
- 切换地区或搜索后网格滚动位置可能越界：`ListState` 会自行收敛，必要时在
  `SetProxyRegion`/`SetProxyQuery` 后对本组 `ScrollTo(0, Start)`（在视图里判断
  `Prefs.Query/Region` 变化，不要在 app 层动视图状态）。
- 单文件 ≤500 行；`internal/ui` 不出现中文字面量或 `Hex("#`；文案走 `locales`，
  新增 JSON 后必须 `go tool mygo generate`。
- US3 可与 US2 并行（只动 `internal/app/usecase_delay.go` 与测试）；若同时改
  `page_proxies*.go`，按 T025→T039 的顺序合并，避免覆盖。

## 恢复方式

1. 读 `specs/004-proxies-master-detail/tasks.md` Phase 4、`plan.md` 的 Source Code
   布局、`contracts/proxies-ui.md` 第 3/4 节。
2. 先跑基线：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app ./internal/config/uistate ./internal/ui
   ```
3. 从 T025 开始；每完成一个任务跑 `go test ./internal/ui -run Proxies`，故事结束
   再跑 `go test ./...`、`go test -race ./internal/...` 与 `golangci-lint run ./...`。
4. 提交前记得把 `GOCACHE` 传给 git（pre-commit 会跑 `go build`）。

## 工作区注意

- 夹具仍只有 `internal/app/testdata/proxies_large.yaml`（11 组/74 节点，脱敏）。
  UI 测试用 `proxiesScaleSnapshot` 生成同形数据；两者保持口径一致。
- `internal/ui` 测试里 `tt.Find` 只返回第一个匹配；组栏与网格会出现同名文本
  （组栏“当前：X”、网格卡片），断言网格时用 `proxiesGridLeft` 过滤左侧组栏。
- `ui_state.json` 不在仓库内；`NewWithState` 不会写偏好（`uistatePath` 为空）。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`。
- `locales/catalog_gen.go` 是生成物，不要手改。
- `.agents/worktrees/exp-tray-popover` 是另一份实验工作树，不要在其中改动。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `a1c8c8f feat(ui/proxies)` | US1 页面骨架、组栏、网格、卡片、链路条、定位、测试、文案与契约 |
| `docs(specs)` | tasks 勾选与本进度文档 |
