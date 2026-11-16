# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-16
**分支**：`main`
**最近代码提交**：`583b2c2 feat(ui/proxies): 全部测速去重与进度、测速期顺序冻结`
**任务状态**：`tasks.md` 38/55 已勾选（Phase 1–2 完成；**US1、US2、US3 完成**；US4–US6 与 Polish 未开始）

## 本切片范围（US3，T033–T038）

- 全部测速按唯一节点名字去重（排除组名、嵌套组与内置出口），全局并发 8。
- `TestProgress{Testing,Done,Total}` 驱动进度；每完成一个节点推进一次，
  收尾时 `Done == Total`、`Testing` 置 false。
- 结果扇出到所有包含该名字的组；`TestGroup` / `TestNode` 的单次结果也扇出。
- `NodeView.Testing` 进入快照：卡片延时胶囊显示「测速中…」，切组后仍能看到。
- 「全部测速」按钮进行中显示 `完成/总数` 并禁用；完成后恢复。
- 「按延时」排序时冻结测速开始前的卡片顺序，结束后按新结果重排一次。
- 对应计划中的 **Checkpoint**：请求数、进度与跨组一致性达到 SC-003/SC-004。
- 下一章从 **Phase 6 / US4（T039–T042）** 开始；`page_proxies_nodes.go` 与
  `page_proxies_grid.go` 会再次改动，注意保留 `NodeView.Testing` 的渲染。

## 已完成

### T033 全部测速去重（`internal/app/usecase_delay.go`）

- `uniqueDelayTargets` 收集全部组成员名：`GroupType != ""` 的嵌套组、与组名
  重名的成员、`builtinOutbound`（DIRECT/REJECT…）全部排除，再排序保证顺序
  稳定。订阅信息类节点没有特殊分支，自然计入唯一节点总数（FR-021）。
- `TestAll` 先同步判重（`testAllActive` + `testProgress.Testing`），再在**一次**
  publish 里写入进度、把所有出现该名字的成员标记为测速中并重建快照；随后
  `runTestAll` 用 `sem` 限制全局并发（`delayConcurrency = 8`）。
- 每个结果走 `recordTestAllDelay`：写回、`Done++`、重建；全部结束后
  `finishTestAll` 清残留标记、`Done=Total`、`Testing=false`、解除顺序冻结。
- `NodeView` 新增 `Testing bool`（`snapshot.go`）；测速标记是快照字段，UI 不另
  建状态。

### T034 结果扇出（`applyDelay`）

- `applyDelay(node, delay, ok)` 遍历全部组，把结果与 `Testing=false` 写到每个
  `Name == node` 的成员，并删除 `testingRows` 的对应键；`recordDelay` 只负责
  publish + 重建。
- `TestGroup` 与 `TestNode` 都改走 `recordDelay(node, …)`，不再按「发起组」
  写回，因此整组测速与单节点测速同样满足 FR-012。
- 失败节点按 `Delay=0, Available=false` 记录，其余节点继续测，不中断整体。

### T035 测速用例（`internal/app/usecase_delay_test.go`）

新增 `gatedDelayClient`：按名字统计请求、跟踪并发峰值、可让全部或指定名字
在返回前等待 gate。四个用例：

- `TestTestAll_DedupesUniqueNodesAndDrivesProgress`：夹具 74 个节点 + 一个订阅
  信息节点（加入两个组）→ `Total=75`；挡住 `🇭🇰 香港 01` 时进度停在
  `Done=Total-1` 且该节点在所有组都标为测速中；放开后请求总数 75、每个名字
  只请求一次、组名不参与测速、信息节点按普通节点写回；最后逐组核对延时与
  可用状态，同一名字跨组完全一致。
- `TestTestAll_FailureDoesNotAbortAndFansOut`：共享节点失败、其余成功；断言
  失败节点在两个组都是 `(0,false)`，成功节点照常写回，请求数 = 唯一节点数 3。
- `TestTestAll_CapsGlobalConcurrencyAtEight`：20 个节点全部阻塞时只有 8 个请求
  启动、峰值恰为 8；放开后 20 个全部完成，峰值仍为 8。
- `TestTestAll_FreezesDelayOrderWhileTesting`：旧延时顺序 `[B(50) A(100)]`，
  新结果为 `A(10) B(60)`；挡住 A 的结果时顺序仍是 `[B A]`，结束后变为
  `[A B]`，证明只重排一次。

### T036 进度显示与按钮禁用（`internal/ui/page_proxies.go`）

- 抽出 `proxiesTestAllButton`：`Testing` 时按钮文案换成
  `locales.ProxiesTestAllProgress(Done, Total)`（「测速中 12/74」），并
  `btn.Disabled(true)`；点击处理同时检查 `!progress.Testing`，双保险。
- 完成后恢复「全部测速」普通文案（不保留 12/74），按钮重新可用。
- 单节点测速（延时胶囊）与整组测速（工作台头部「测速」）入口保持不变。
- 延时胶囊在 `Testing` 时显示 `ProxiesTesting`（「测速中…」）并使用中性色；
  卡片读屏名因此带上「测速中…」，`nodeCardLabel` 无需再拼一次。
- 新增文案 `proxiesTestAllProgress`（en/zh 各一条，带 done/total 占位符），
  已跑 `go tool mygo generate` 刷新 `locales/catalog_gen.go`。

### T037 测速期间顺序冻结

- 实现放在 **app 层**（任务允许「快照里记一份 testingOrder」的选项）：
  `App.testingOrder map[string][]string` 记录各组显示顺序。
- `rebuildProxies` → `freezeDelayOrder`：仅当 `Testing` 且排序为 `delay` 时
  返回冻结表；首次需要时用 `captureNodeOrder` 按当前排序生成，之后复用。
  测速结束（`Testing=false`）即清空，下一次重建按新结果重排一次。
- `buildProxiesViewWith` 新增 frozen 参数；`filterGroupViews` 命中冻结表的组
  走 `freezeNodeOrder`（稳定排序，冻结表里没有的新成员排在末尾），其余仍走
  `sortNodes`。`buildProxiesView` 保持原签名，既有测试无需改动。
- UI 仍然只按快照顺序绘制，没有新增任何排序逻辑。

### T038 视图测试（`internal/ui/page_proxies_delay_test.go`，新增）

- 单独建文件，避免 `page_proxies_test.go` 继续膨胀。
- `TestProxiesPage_TestingStateShowsProgressAndMarksNodes`：注入
  `Testing{true,3,74}`，断言按钮文案、`tt.Access(...).Disabled`、被测试节点在
  网格里显示「测速中…」。
- `TestProxiesPage_TestAllProgressDisablesAndFreezesDelayOrder`：真实点击
  「全部测速」并注入 `uiDelayClient`（可挡住 A 的结果）。断言进行中进度 1/2、
  按钮禁用、网格保持 `[B A]`；放开后 `2/2`、顺序变为 `[A B]`、按钮恢复可用。

## 视图状态与不变量（US4+ 直接使用）

```text
App（主线程 / publish 闭包）
  testProgress   TestProgress         Testing/Done/Total；完成后 Done=Total、Testing=false
  testAllActive  bool                 同一帧重复触发保护，收尾时清零
  testingOrder   map[string][]string  测速期间冻结的各组显示顺序
  testingRows    map[string]bool      旧 Rows 的逐组测速标记（T051 删除）

Shell.proxies (proxiesViewState)
  rail        ListState   组栏滚动
  grids       map[string]*ListState  每个组一份网格滚动
  gridWidth   float32     上一帧工作台宽度
  cols        int         当前列数
  showFlag    bool        卡片是否放得下地区旗帜
  lastQuery/lastRegion    变化时把活动网格滚回首行
  searchScope/searchQuery 全部作用域切组的去重标记
```

- 新 UI 只读 `Groups/Regions/Chain/Prefs/Testing`，**不读 `Rows`/`Filter`**。
- `Groups[].Nodes` 是过滤、排序（或冻结顺序）之后的可见成员；
  `Stats` 与 `Regions` 始终是未过滤口径。
- 视图不排序、不聚合、不解析名称；所有派生仍在 app 层。

## 当前快照契约（US4 直接使用）

```text
Snapshot.Proxies
  Groups        []GroupView   全部组；成员已排序/冻结、已过滤
    NodeView{Name,Delay,Available,GroupType,Protocol,Region,Testing}
  Regions       []RegionFacet 活动组地区计数（未过滤成员）
  Prefs         ProxiesPrefs  ActiveGroup/Sort/Density/Filter/Scope/Query/Region
  Chain         ChainView     Steps/Terminal/Depth/Loop/Truncated
  Testing       TestProgress  Testing/Done/Total
  ActiveGroup   实际生效组（偏好缺失回退首组）
  ActiveNode    活动组 Now；ActiveDelay/ActiveAvailable 取链路末端
  Total/Online  全局唯一节点去重后的总数/可用数
  Rows/Filter   旧页面兼容镜像（UI 已不再读取）
```

- `NodeView.Testing` 是本切片新增的唯一快照字段；`GroupView` 未变。
- 进度在完成后保留 `Done=Total`，UI 只在 `Testing` 为 true 时显示数字。
- 全局唯一节点口径（`summarizeUniqueNodes`）与测速去重口径一致：嵌套组不计、
  信息类节点计入。

## 关键决策 / 与原文的偏差

1. **冻结顺序放在 app 层**：T037 给了「快照里的 testingOrder」与「视图缓存」
   两个选项；选前者，保持「UI 不排序」的视图契约。冻结表在 `rebuildProxies`
   第一次需要时懒生成，若测速中途才切到「按延时」，就从切换时的顺序开始冻结。
2. **并发常量统一为 8**：`delayConcurrency` 由 4 提到 8，整组测速与全部测速
   共用同一上限；T033 只要求全部测速全局 8，整组测速顺带受益。
3. **冻结只覆盖「全部测速」**：`TestProgress` 只描述全部测速；整组/单节点
   测速仍会实时重排。规格场景 3 针对「全部测速」；若后续要覆盖整组测速，
   需要额外的 per-group 测速计数，不要复用 `testProgress`。
4. **`NewWithState` 深拷贝成员切片**：原先只复制 `[]GroupView`，`Nodes`
   与快照共享底层数组；测速回写与测试渲染并发时会被 `-race` 抓到。现在
   逐组复制 `Nodes`，同时从快照回填 `testProgress`（预览/UI 测试可带进行中
   的进度，也阻止再次触发 TestAll）。
5. **单节点/整组测速只标「发起组」**：结果仍扇出（FR-012），但 `Testing`
   标记按 data-model 的说明只在发起组显示；全部测速才在所有组标记。
6. **收尾进度保留数字**：完成后 `Testing=false、Done=Total`，按钮文案恢复
   普通文本；测试可断言最终进度，又不会常驻一个 74/74 的按钮。
7. **旧决策仍有效**：`testingRows`/`compatRows` 只喂旧 `Rows`，T051 删除时
   测速所需状态已是 `NodeView.Testing` + `applyDelay` 的清理逻辑，不要误删；
   `NewWithState` 回填 `allGroups`；只读组 UI 说明文案留 US4/T039；
   `groupKind` 与 app 的 `Selectable` 语义仍不完全一致，US4 统一。
8. **新增文案 1 个**：`proxiesTestAllProgress`；`proxiesTesting` 之前已存在但
   未被使用，本切片用于延时胶囊与卡片读屏名。

## 验证结果

环境：macOS arm64；Go 1.27.4；`GOCACHE=/tmp/myclash-go-cache`（默认缓存在沙箱内
不可写）。提交时 pre-commit 会跑 `go build`/`go vet`/`checkdoc`，需要把 `GOCACHE`
传给 git：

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

帧预算（测试渲染器，非 race；本切片未改网格渲染路径，数值与上一片同量级）：

| 夹具 | 切组 | 滚动 |
|---|---|---|
| 74 节点 / 11 组 | 6.74ms/帧 | 4.23ms/帧 |
| 500 节点 / 50 组 | 5.29ms/帧 | 5.11ms/帧 |

## 未完成 / 下一章（Phase 6 US4，T039–T042）

目标：自动组不可手动选择；嵌套组区分「选择」与「进入」，并提供返回路径。

建议顺序：

1. **T039** `internal/ui/page_proxies_nodes.go` 只读态：`g.Selectable == false`
   时隐藏勾选与选中竖条、卡片主体点击不发 `SelectProxy`、悬停不提示可选择；
   延时胶囊保持可点；在卡片或头部展示 `locales.ProxiesReadonlyNote()`
   （「由内核自动选择」，目前只用于组栏 Tooltip）。app 层 `SelectProxy` 已有
   拦截（T016），UI 只是不呈现可选语义。
2. **T040** 嵌套组卡片：`n.GroupType != ""` 时画组类型图标（`icons.GroupAuto/
   GroupFallback/GroupLoad/GroupRelay` 已有）、`→ 当前节点` 次行与「进入」
   按钮；主体点击仍走 `SelectProxy`（父组当前成员），进入按钮走新的导航命令。
   注意两个点击区域不能互相冒泡（`ButtonBase` 里再放按钮时确认命中）。
3. **T041** 面包屑与返回：进入子组后在工作台头部显示「父组 › 子组」并可返回，
   保留父组网格滚动位置（`s.proxies.grids` 已按组名保存）；循环引用时禁用进入。
   **先定导航状态放哪**：若直接用 `SetProxyActiveGroup` 进入子组，会把子组写进
   `ui_state.json` 的 activeGroup，重启后仍停在子组。建议在 `proxiesViewState`
   里加 `nav []string` 只做会话内导航，返回时恢复父组与滚动位置；若坚持写偏好，
   需在进度文档说明并补 T044/T045 的回退断言。
4. **T042** `internal/ui/page_proxies_test.go`（或继续拆新文件）加视图测试：
   只读组点击无效果、两种点击语义、面包屑返回、循环提示。

注意事项：

- US4 会改 `page_proxies_nodes.go` 与 `page_proxies_grid.go`；保留
  `NodeView.Testing` → 「测速中…」的渲染与 `proxiesTestAllButton` 的禁用逻辑，
  别在重写卡片时丢掉。
- `nodeRegionText` 目前对嵌套组成员返回空串，等 T040 用「当前节点」次行占位；
  不要把组类型塞进协议 chip 的逻辑又删掉（T025 的占位分支仍在用）。
- `proxiesRichSnapshot` 的 Stats 是手工值；若 US4 在 app 层重算并回填，记得同步
  夹具，避免视图测试与 app 口径不一致。
- US6（T047–T049）会动窄窗与空态；US2 新控件在窄窗（<760）下的降级仍未处理，
  T047 需要在隐藏组栏时重新安排工具条宽度。

## 恢复方式

1. 读 `specs/004-proxies-master-detail/tasks.md` Phase 6、`plan.md` 的 Source Code
   布局、`contracts/proxies-ui.md` 第 4/6 节与 `data-model.md` 的 GroupStats。
2. 先跑基线：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app ./internal/config/uistate ./internal/ui
   ```
3. 从 T039 开始；每完成一个任务跑 `go test ./internal/ui -run Proxies`，故事结束
   再跑 `go test ./...`、`go test -race ./internal/...` 与 `golangci-lint run ./...`。
4. 提交前记得把 `GOCACHE` 传给 git（pre-commit 会跑 `go build`）。

## 工作区注意

- 夹具仍只有 `internal/app/testdata/proxies_large.yaml`（11 组/74 节点，脱敏）。
  UI 测试用 `proxiesScaleSnapshot`（US1）、`proxiesRichSnapshot`（US2）与
  `proxiesDelaySnapshot`（US3）生成同形数据；口径要对齐。
- `tt.Find` 只返回第一个匹配，`tt.Texts()`/`HasText` 会包含读屏名：
  断言网格内容时用 `findInGrid`（排除左侧组栏）或精确文本。**组栏会显示组的
  当前成员**，节点名若与 `Now` 相同，`tt.Find` 会先命中组栏；测速用例里把
  `Now` 置空或换用不重名的节点名。
- `tt.Access(name)` 可读 `Disabled` 等可达性状态，适合断言测速按钮禁用。
- 控件点击建议用读屏名（「排序」「筛选」「搜索范围」「全部测速」），避免
  「全部/全部地区」这类可见文字重名。
- UI 测试若启动真实测速（会从后台 goroutine publish），app 的 16ms 定时器可能
  与 `tt.Frame()` 并发提交；`NewWithState` 已深拷贝成员切片，快照只读安全，
  但断言前仍要 `FlushForTest()` + 轮询，不要假设一次 flush 就落定。
- `ui_state.json` 不在仓库内；`NewWithState` 不会写偏好（`uistatePath` 为空）。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`。`go build` 会在 stderr 打一条
  `writing stat cache` 警告，退出码仍为 0。
- `locales/catalog_gen.go` 是生成物，不要手改。
- `.agents/worktrees/exp-tray-popover` 是另一份实验工作树，不要在其中改动。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `583b2c2 feat(ui/proxies)` | 全部测速去重、并发 8、TestProgress、结果扇出、NodeView.Testing、按钮进度/禁用、延时胶囊测速态、顺序冻结、app/UI 测试、文案与生成物 |
| `docs(specs)` | tasks 勾选 T033–T038 与本进度文档 |
