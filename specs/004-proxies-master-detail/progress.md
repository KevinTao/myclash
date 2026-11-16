# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-16
**分支**：`main`
**最近代码提交**：`f9f020e feat(ui/proxies): 实现协议地区检索与工作台控件`
**任务状态**：`tasks.md` 32/55 已勾选（Phase 1–2 完成；**US1、US2 完成**；US3–US6 与 Polish 未开始）

## 本切片范围（US2，T025–T032）

- 详细密度两行卡片（名称 + 协议/地区 chips + 延时）、紧凑密度只留名称与延时。
- 工作台工具条：排序、密度、筛选三个控件；地区筛选条（全部 + 前 6 个 + “其他 N”）。
- 工具条搜索作用域（本组/全部）、一键清除筛选；全部作用域搜索的组栏命中数
  与首个命中组切换。
- 组行命中计数与筛选摘要、卡片/网格行/控件的读屏名。
- 对应计划中的 **Checkpoint**：卡片信息与检索能力完整，US1+US2 可交付。
- 下一章从 **Phase 5 / US3（T033–T038）** 开始；US4 的卡片/网格改动接在
  T025–T030 之后，避免覆盖 `page_proxies_nodes.go`。

## 已完成

### T025 详细/紧凑卡片（`internal/ui/page_proxies_nodes.go`）

- 详细密度（60 高）两行：第一行名称，第二行协议 chip + 地区 chip；
  紧凑密度（36 高）只有名称与延时胶囊。延时胶囊、选中竖条/勾、悬停、
  失败态与点击语义沿用 US1。
- 协议 chip：具体节点显示 `Protocol`（hy2/trojan/anytls/...），为空时显示
  `ProxiesProtocolUnknown`；成员是嵌套组（`GroupType != ""`）时显示组类型
  （手动/自动/故障转移/负载均衡/链式），避免误标成“未知协议”。
- 地区 chip：`Flag + " " + Label`；`Region.Code == ""` 时显示
  `ProxiesRegionUnknown`；嵌套组成员且无地区时暂时不画地区 chip，等 T040。
  卡片宽度 < `theme.ProxiesCardMinWidth`（200）时省略旗帜 emoji，优先保证
  协议与地区名完整；宽度跨过阈值会 `Invalidate()`（`proxiesViewState.showFlag`）。
- 卡片 `Label` 读屏名：名称、协议、地区、延时、状态（已选择/可用/不可用）。
- 订阅信息类节点与普通节点完全一致：不隐藏、不降级、不特殊样式。

### T026 工作台工具条（`internal/ui/page_proxies_controls.go`，新增）

- 原 `page_proxies_grid.go` 拆出控件与地区条，避免单文件超过 500 行：
  grid 276 行、controls 398 行。
- 控件行位于工作台头部（64）与网格之间：排序下拉（宽 128）、密度 segmented
  （详细/紧凑）、筛选下拉（宽 112）；筛选生效时右侧出现“清除筛选”按钮。
- 排序/筛选共用 `proxySelect` + `proxySelectField`：触发器显示当前值 + 箭头，
  浮层用 `widget.SelectPanel`，当前值打勾；选中后调
  `SetProxySort`/`SetProxyFilter`（自动落盘）。
- 密度是 `widget.SegmentTrack`，`Label(ProxiesDensityLabel)`；切到紧凑时网格
  立即按 36 高重排，切回详细恢复 chips。
- 头部成员数在过滤生效时显示 `ProxiesGroupMembersShown(可见, 总数)`
  （“显示 M/N 个成员”），避免把可见数量误读成组的总成员数。

### T027 地区筛选条

- `snap.Proxies.Regions` 按 Count 降序取前 6 个平铺，其余进“其他 N”下拉；
  第一枚恒为“全部地区”。
- chip 单选；点击已选中的地区再次调用 `SetProxyRegion("")` 取消。选中态是
  `AccentSoft` 底 + `AccentBorder` 边 + 加粗文字，颜色不是唯一信息载体。
- “其他 N”下拉每项显示 `旗帜 名称` + 计数徽标（`widget.Badge`），项读屏名
  `地区名，计数`——卡片上的地区 chip 与下拉项同名，读屏名带计数才可区分。
- 平铺 chips 放在单独的 `Clip()` 行里，防超长地区名把工作台撑出横向滚动；
  “其他 N”是它的兄弟节点，避免下拉浮层被祖先裁剪（踩过：`Row.Clip()` 会裁掉
  整棵子树里的 popover，点击命不中）。
- 地区筛选只作用于活动组（app 层 `filterGroupNodes` 既有语义）；`Regions`
  始终按未过滤成员统计，选中后计数不缩水。

### T028 搜索作用域、清空与首个命中组

- 工具条搜索框（宽 200）右侧新增“本组/全部”segmented，直接调 `SetProxyScope`
  （落盘）；`SearchField` 自带清除按钮，Esc 清空沿用框架行为。
- 一键清除：工具条“清除筛选”按钮在 `Query/Region/Filter` 任一非默认时出现，
  `clearProxyFilters` 依次清空三者（保留排序与密度）；空态里的清除入口复用
  同一函数，不再只清搜索词。
- 空态区分三种原因：有搜索词 → `ProxiesNoMatch(query)`；只有地区/状态筛选 →
  `ProxiesFilterNoMatch`；都没有 → `ProxiesGroupEmpty`（“该组暂无成员”）。
- 全部作用域搜索：组名后显示“命中 N”徽标（有命中用强调浅底，零命中弱化）；
  `syncAllScopeSearch` 只在搜索词或作用域变化后的第一帧、且**活动组没有任何
  命中**时，切到首个 `MatchCount > 0` 的组。因此不会在绘制期间每帧下发命令，
  也不会从本来就有命中的组跳走。

### T029 组行命中与筛选摘要（`page_proxies_rail.go`）

- 组名行：全部作用域搜索时追加“命中 N”徽标。
- 右侧计数徽标：筛选生效且可见数 ≠ 总数时显示 `可见/总数`（如 `3/10`），
  否则仍是总数；健康条与只读标识不变。
- 读屏名在原有“组名、类型、当前成员、可用/总数、成员数”之后追加
  “命中 N”（全部作用域搜索时）与“显示 M/N 个成员”（筛选生效时）。
- `Stats` 始终由未过滤成员计算（app 层保证），组行信息不会因搜索失真。

### T030 可达性

- 卡片：`nodeCardLabel` = 名称、协议、地区、延时、状态。
- 网格行：`ListState.Label = gridRowLabel`，按行拼该行卡片名（“，”分隔）。
- 组行：`railLabel` 扩展命中与可见数（见 T029）。
- 控件：排序/筛选触发器 `.Label(排序/筛选)`，密度 track
  `Label(密度)`，作用域 track `Label(搜索范围)`，地区条行 `Label(地区)`，
  “其他 N”触发器 `Label(按地区筛选)`。
- 测试可直接 `tt.Click("筛选")` / `tt.Click("排序")`，按读屏名命中控件。

### T031 / T032 测试

- `internal/ui/page_proxies_test.go` 新增夹具与 8 个测试：
  - `proxiesRichSnapshot`：首组 10 个成员、3 种协议、8 个地区（含“未标注”）、
    未测/不可用/订阅信息类节点；Stats 与 Regions 手工对齐。
  - 协议与地区渲染、两档密度、四种排序（含按延时实际顺序）、四种筛选、
    地区 chip 选中与取消、“其他 N”下拉、作用域 segmented + 全部作用域首个
    命中组切换、清除筛选恢复全部成员。
  - `findInGrid` 过滤左侧组栏；注意 `tt.Texts()` **包含读屏名**，
    断言 chip 是否存在要用精确文本（`Find`）而不是 `HasText`。
- `internal/app/snapshot_proxies_test.go` 新增：
  - `TestBuildProxiesView_RegionSortOrdersByCountThenName`：地区排序先按
    Count 降序、再按名称自然序，且不改变 Now/ActiveNode。
  - `TestBuildProxiesView_RegionFilterKeepsStatsAndRegionCounts`：地区 + 状态
    筛选后 `Stats`、`Regions`、`Now`、全局 Total/Online 仍是未过滤口径；
    全部作用域下地区筛选只作用于活动组。

## 视图状态与不变量（US3+ 直接使用）

```text
Shell.proxies (proxiesViewState)
  rail        ListState   组栏滚动
  grids       map[string]*ListState  每个组一份网格滚动
  gridWidth   float32     上一帧工作台宽度
  cols        int         当前列数
  showFlag    bool        卡片是否放得下地区旗帜
  lastQuery/lastRegion    变化时把活动网格滚回首行
  searchScope/searchQuery 全部作用域切组的去重标记
```

- 新 UI 只读 `Groups/Regions/Chain/Prefs`，**不读 `Rows`/`Filter`**。
- `Groups[].Nodes` 是排序、筛选、搜索、地区筛选之后的可见成员；
  `Stats` 与 `Regions` 始终是未过滤口径。
- 视图不排序、不聚合、不解析名称；所有派生仍在 app 层。

## 当前快照契约（US3 直接使用）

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

- `NodeView` 有 `Protocol`、`Region`、`GroupType`，卡片直接渲染；
  **仍没有 `Testing` 字段**，逐节点测速中标记由 US3 补。
- `GroupView` 的 `Stats`（未过滤口径）与 `MatchCount`（全部作用域搜索时有值）
  已可满足组栏需求。

## 关键决策 / 与原文的偏差

1. **900 宽 3 列的实现方式**：契约的 200 最小宽在 900 窗口只能排 2 列，
   统一用 `theme.ProxiesCardNarrowMinWidth=184` 算列数并 clamp 4 列；
   `contracts/proxies-ui.md` 第 3 节已同步。
2. **定位与搜索切组的分工**：跨页定位仍在 app 层改 `Prefs.ActiveGroup`；
   全部作用域搜索的“切到首个命中组”放在视图的 `syncAllScopeSearch`，
   只在搜索词/作用域变化后的第一帧、活动组无命中时触发一次。这是对
   “视图不做 I/O”的最小妥协：命中结果只能在快照里看到，且必须标脏一次。
3. **地区 chip 的窄卡片策略**：卡片宽 < 200 时省略旗帜 emoji，而不是截断
   地区名；`showFlag` 跨帧比较并在阈值变化时重绘。
4. **地区下拉项的读屏名带计数**：下拉项与卡片地区 chip 可见文字相同，
   `tt.Click`/读屏都按名字匹配，因此把计数放进读屏名（`美国，1`）。
5. **“其他 N”与 `Row.Clip()`**：`Clip()` 会裁掉祖先链上的 popover；平铺
   chips 单独 `Clip()`，“其他 N”保持为兄弟节点。后续做横向滚动时勿把
   popover 再塞进裁剪容器。
6. **清除筛选是组合动作**：一次调用里依次 `SetProxyQuery("")`、
   `SetProxyRegion("")`、`SetProxyFilter(all)`；三次 publish 在同一帧合并，
   不需要新增 app 命令。
7. **旧决策仍有效**：`NewWithState` 用快照组回填 `allGroups`；UI 旧折叠模型
   已在 US1 删除（T051 只剩 app 层 `ProxyRow/Rows`、`flattenGroups`、
   `filterGroups`）；只读组 UI 不调用 `SelectProxy`，说明文案留 US4/T039；
   `groupKind` 与 app 的 `Selectable` 语义仍不完全一致，US4 统一。
8. **新增文案 13 个**：`proxiesSortLabel`、`proxiesDensityLabel`、
   `proxiesFilterLabel`、`proxiesRegionLabel`、`proxiesRegionAll`、
   `proxiesRegionMore`、`proxiesRegionMenuTitle`、`proxiesScopeLabel`、
   `proxiesSelected`、`proxiesAvailable`、`proxiesRailMatches`、
   `proxiesGroupMembersShown`、`proxiesFilterNoMatch`；已跑
   `go tool mygo generate` 刷新 `locales/catalog_gen.go`。

## 验证结果

环境：macOS arm64；Go 1.27.4；`GOCACHE=/tmp/myclash-go-cache`（默认缓存在沙箱内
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

帧预算（测试渲染器，非 race；新增工具条与 chips 后仍低于 16ms）：

| 夹具 | 切组 | 滚动 |
|---|---|---|
| 74 节点 / 11 组 | 6.38ms/帧 | 4.11ms/帧 |
| 500 节点 / 50 组 | 5.06ms/帧 | 4.85ms/帧 |

预览：`go run ./tools/preview -out /tmp/... -page proxies` 在 1180、900×600、
深色三种口径下均正常渲染；`tools/preview` 的代理页数据仍是 3 个组、尚未换成
11 组/74 节点（T052），本切片没有把预览图写进 `docs/design-preview/`。

## 未完成 / 下一章（Phase 5 US3，T033–T038）

目标：全部测速按唯一节点去重、显示进度、结果跨组一致、测速期间卡片不跳动。

建议顺序：

1. **T033** `internal/app/usecase_delay.go`：全部测速先对全部组成员名去重
   （排除组名与内置出口），全局并发 8，维护 `TestProgress{Testing,Done,Total}`，
   逐个结果写回；失败节点单独标记、不中断整体。
2. **T034** `recordDelay` 结果扇出：同一名字在所有包含它的组里延时/可用一致；
   整组测速也扇出。
3. **T035** `usecase_delay_test.go`：假客户端计数 = 唯一节点数（74）、进度推进、
   跨组一致、失败不中断、订阅信息类节点也计入唯一节点总数。
4. **T036** `page_proxies.go`：全部测速按钮显示 `Done/Total` 并在进行中禁用；
   保留单节点与整组测速入口（`latencyPill`、头部“测速”）。
5. **T037** `page_proxies_grid.go`：排序为延时时，测速期间沿用开始前顺序，
   `Testing` 结束后重排一次。可把“冻结顺序”放在快照里（app 记一份
   `testingOrder`）或视图缓存（只允许纯展示缓存，需在进度文档说明）。
6. **T038** `page_proxies_test.go`：进度文案、按钮禁用、顺序冻结的视图测试。

注意事项：

- **不要在 UI 里另建测速状态**：`TestProgress` 已进快照；逐节点标记需要扩展
  `NodeView.Testing`（US3/T033 一并做）。`testingRows`/`compatRows` 目前只喂旧
  `Rows`，T051 删除时不要误删测速所需的映射。
- 工具条位置已占满（排序/密度/筛选/清除），进度建议放在“全部测速”按钮内或
  按钮旁，不要新增一行挤压网格。
- 现有 `proxiesRichSnapshot` 的 Stats 是手工值；若 US3 在 app 层重算并回填，
  记得同步夹具，避免视图测试与 app 口径不一致。
- US4（T039–T042）会改 `page_proxies_nodes.go` 的卡片与 `page_proxies_grid.go`
  的面包屑；US6（T047–T049）会动窄窗与空态。US2 新控件在窄窗（<760）下的
  降级还未处理，T047 需要在隐藏组栏时重新安排工具条宽度。

## 恢复方式

1. 读 `specs/004-proxies-master-detail/tasks.md` Phase 5、`plan.md` 的 Source Code
   布局、`contracts/proxies-ui.md` 第 2/4/7 节。
2. 先跑基线：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app ./internal/config/uistate ./internal/ui
   ```
3. 从 T033 开始；每完成一个任务跑 `go test ./internal/app -run Delay` 或
   `go test ./internal/ui -run Proxies`，故事结束再跑 `go test ./...`、
   `go test -race ./internal/...` 与 `golangci-lint run ./...`。
4. 提交前记得把 `GOCACHE` 传给 git（pre-commit 会跑 `go build`）。

## 工作区注意

- 夹具仍只有 `internal/app/testdata/proxies_large.yaml`（11 组/74 节点，脱敏）。
  UI 测试用 `proxiesScaleSnapshot`（US1）与 `proxiesRichSnapshot`（US2）生成
  同形数据；三者口径要对齐。
- `tt.Find` 只返回第一个匹配，`tt.Texts()`/`HasText` 会包含读屏名：
  断言网格内容时用 `findInGrid`（排除左侧组栏）或精确文本；断言 chip 是否
  存在时不要用 `HasText("hy2")`（卡片读屏名里也有协议）。
- 组栏与网格会出现同名文本（组栏“当前：X”、网格卡片）；读屏名更长，不会与
  精确文本冲突。
- 控件点击建议用读屏名（“排序”“筛选”“搜索范围”），避免“全部/全部地区”
  这类可见文字重名。
- `ui_state.json` 不在仓库内；`NewWithState` 不会写偏好（`uistatePath` 为空）。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`。
- `locales/catalog_gen.go` 是生成物，不要手改。
- `.agents/worktrees/exp-tray-popover` 是另一份实验工作树，不要在其中改动。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `f9f020e feat(ui/proxies)` | US2 卡片 chips、工具条、地区条、作用域、组行摘要、可达性与测试、文案与生成物 |
| `docs(specs)` | tasks 勾选与本进度文档 |
