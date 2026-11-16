# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-16
**分支**：`main`
**最近代码提交**：`0ff3107 feat(ui/proxies): 自动组只读与嵌套组进入导航`
**任务状态**：`tasks.md` 42/55 已勾选（Phase 1–2 完成；**US1、US2、US3、US4 完成**；
US5–US6 与 Polish 未开始）

## 本切片范围（US4，T039–T042）

- 只读组（`!GroupView.Selectable`）不再呈现可选语义：不画选中勾与选中竖条、
  悬停不变色、卡片主体点击不调用 `SelectProxy`；工作台头部用
  `locales.ProxiesReadonlyNote()`（「由内核自动选择」）替代原来的「只读」。
  延时胶囊仍然可点，单节点与整组测速入口不变。
- 嵌套组成员（`NodeView.GroupType != ""`）的卡片：组类型图标、组类型 chip、
  `→ 当前成员` 次行、「进入」按钮。主体点击仍是「把子组设为父组当前成员」，
  进入按钮切换工作台到子组且不改任何选择。
- 进入子组后工作台头部显示 `父组 › 子组` 面包屑与「返回」按钮；导航栈只存在
  会话内（`proxiesViewState.nav`），不写偏好；返回时逐级退回，各组网格滚动
  位置由既有的 `grids map[string]*ListState` 保留。
- 循环引用（进入自身，或进入已在导航路径上的组）禁用进入按钮，嵌套卡片次行
  改显示「循环引用，不能进入」；送经 `App.EnterProxyGroup` 的切换不写偏好。
- 顺带修正双栏 Row 的交叉轴对齐（见「关键决策 3」）：这是验证 T041 滚动保留
  时发现的既有布局缺陷，成员多的组会把网格撑出窗口。
- 对应计划中的 **Checkpoint**：自动组与嵌套组行为符合 FR-013/FR-014。
- 下一章从 **Phase 7 / US5（T043–T046）** 开始；`page_proxies.go` 的定位链路、
  `usecase_proxies.go` 的偏好闭环与 `uistate` 回退是本切片的主要改动面。

## 已完成

### T039 只读组（`internal/ui/page_proxies_nodes.go`）

- `proxyCardContent` 只在 `selected && !readonly` 时画勾选；`proxyCard` 的选中
  竖条同样受 `readonly` 保护。只读组保留 `AccentSoft` 底色，当前成员仍可辨认，
  但不再出现「可手动选择」的勾。
- 悬停态：`case card.Hovered() && !readonly`，只读组不换成 `FillStrong`。
- 主体点击：`card.Clicked()` 后仅在可选手动组调用 `SelectProxy`。app 层 T016
  的拦截仍在，UI 也不再呈现可选语义，两层都不发请求。
- 头部说明：`headTitle` 在 `!g.Selectable` 时显示 `ProxiesReadonlyNote()`；
  组栏仍用 `ProxiesReadonly()`（只读徽标 + Tooltip 说明）。
- 延时胶囊（`latencyPill`）与整组测速按钮完全不受只读影响。

### T040 嵌套组卡片（`internal/ui/page_proxies_nodes.go`）

- `proxyCardInput` 汇总卡片绘制输入（组、节点、调色板、密度、地区旗帜、
  子组当前成员、循环状态），避免 12 个参数逐个传递；`proxyNodeCard` 只负责
  取子组状态与放置「进入」浮层。
- 嵌套卡片内容：`groupTypeIcon(kind)` 类型图标（颜色走 `railIconColor`）、
  名称、`nodeNestedChips` 第二行（组类型 chip + `→ 当前成员`）、延时胶囊。
  子组不在快照里或 `Now` 为空时显示「未选择」。
- 「进入」按钮：20×20、`icons.ArrowRight`、读屏名「进入组」、Tooltip 同名；
  hover 加深底色，循环引用时 `Disabled(true)` + Tooltip「循环引用，不能进入」。
- **按钮与卡片是兄弟节点**：卡片是 `ButtonBase` 且带 Label，在可达性树里是
  叶子（`leafRole`），嵌在里面的按钮读屏器根本看不到。因此用外层
  `mygoui.Box` 包住卡片，按钮 `Absolute().Right(74).Top((height-20)/2)` 浮在
  卡片右侧；`proxiesNestedEnterRight = 74` 让开 10 DIP 内边距与 58 DIP 胶囊，
  名称列加 `Padding(0, 24, 0, 0)` 避免长名字穿到按钮底下。
- 两种点击语义之外：进入按钮的点击不会冒泡到卡片（命中链最内层可交互元素
  是按钮），卡片主体点击也不会触发进入。

### T041 面包屑与返回（`internal/ui/page_proxies.go`、`page_proxies_grid.go`）

- `proxiesViewState.nav []string` 是从根到当前组父组的导航栈，纯会话状态。
- `enterNestedGroup`：把父组压栈 → `App.EnterProxyGroup(child)`，循环引用
  （`proxyNavBlocks`）时不压栈也不切换。
- `leaveNestedGroup`：弹出栈顶 → `App.EnterProxyGroup(parent)`；父组网格状态
  仍在 `s.proxies.grids` 里，滚动位置天然保留（测试断言 `ListState.Visible()`）。
- 头部：`len(nav) > 0` 时在标题列左侧插「返回」`SmallButton`
  （`icons.ArrowLeft`），标题改为 `strings.Join(nav + 当前组, " › ")`；
  `proxiesBreadcrumbSep = " › "`。
- 导航复位点：组栏点击（新的入口组）、跨页定位（`syncLocateState`）、全部
  作用域搜索自动切组（`syncAllScopeSearch`）都会清空 `nav`；`syncProxyNav`
  在配置变化后剔除已不存在的祖先，活动组本身消失时整条作废。
- `App.EnterProxyGroup`（`internal/app/usecase_proxies.go`）只改快照里的
  `Prefs.ActiveGroup` 并重建，**不写 `ui_state.json`**；`SetProxyActiveGroup`
  仍然是「组栏选择 + 持久化」的入口。两者语义不同，不要合并。

### T042 视图测试（`internal/ui/page_proxies_nested_test.go`，新增）

- `uiSelectClient`：记录 `Select(group, node)`，`Proxies` 返回错误让选择后的
  回写提前结束，用例只观察「是否发起了选择」；`waitSelectCalls` 轮询等待。
- `proxiesReadonlySnapshot` / `proxiesNestedSnapshot` / `proxiesCycleSnapshot`
  三个夹具：只读自动组；80 个成员（嵌套组在第 61 位，即第 15 行，用于滚动
  保留）；A → B → A 循环。`showNestedCard` 用 `ListState.ScrollTo(10, Start)`
  滚到嵌套卡片所在位置。
- 四个用例：
  - `TestProxiesPage_ReadonlyGroupExplainsAndIgnoresClicks`：头部有
    「由内核自动选择」；点未选中成员后当前成员不变、选择请求 0 次、无提示。
  - `TestProxiesPage_NestedCardBodySelectsChildGroup`：卡片显示 `→ 当前成员`
    与可聚焦的「进入组」；按钮落在卡片范围内；点卡片主体发出
    `Select(父组, 子组)` 且不切组。
  - `TestProxiesPage_EnterNestedGroupShowsBreadcrumbAndReturns`：进入后切到
    子组、出现 `父组 › 子组`；返回后回到父组、导航栈清空、`Visible()` 仍是
    进入前的行；再次进入后点组栏父组，面包屑与导航栈一起复位。
  - `TestProxiesPage_EnterNestedGroupBlocksCycle`：A→B 后，B 里的 A 卡片显示
    「循环引用，不能进入」、进入按钮 `Disabled`，点击不改变活动组且栈长度
    不变；返回仍可用。
- app 层新增 `TestEnterProxyGroup_ChangesWithoutPersisting`：切换成功、持久化
  仍是父组、缺失组被忽略。

## 视图状态与不变量（US5+ 直接使用）

```text
App（主线程 / publish 闭包）
  testProgress   TestProgress         Testing/Done/Total（US3）
  testAllActive  bool                 同一帧重复触发保护（US3）
  testingOrder   map[string][]string  测速期间冻结的各组显示顺序（US3）
  testingRows    map[string]bool      旧 Rows 的逐组测速标记（T051 删除）

Shell.proxies (proxiesViewState)
  rail        ListState   组栏滚动
  grids       map[string]*ListState  每个组一份网格滚动（面包屑返回依赖它）
  gridWidth   float32 / cols int / showFlag bool  上一帧布局
  lastQuery/lastRegion    变化时把活动网格滚回首行
  searchScope/searchQuery 全部作用域切组的去重标记
  nav         []string    嵌套组导航栈（根→父），只存在于会话内
```

- 新 UI 只读 `Groups/Regions/Chain/Prefs/Testing`，**不读 `Rows`/`Filter`**。
- `nav` 不进快照、不持久化；`App.EnterProxyGroup` 也不写偏好，因此重启后
  回到 `ui_state.json` 里持久化的入口组。
- 视图不排序、不聚合、不解析名称；子组当前成员来自 `Groups` 的 `Now`
  （`nestedGroupNow` 只做按名字查找，不派生新数据）。

## 当前快照契约（US5 直接使用）

```text
Snapshot.Proxies
  Groups        []GroupView   全部组；成员已排序/冻结、已过滤（US4 未改字段）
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

- **本切片没有新增快照字段**；只读、嵌套与导航全部由既有 `Selectable`/
  `GroupType`/`Now` 派生。
- `EnterProxyGroup` 与 `SetProxyActiveGroup` 都改 `Prefs.ActiveGroup`，差别只在
  是否调用 `saveProxiesUIState`。
- `NodeView.GroupType` 非空即视为嵌套组成员；`Protocol`/`Region` 为空是正常
  形态，不要把它们补成「未知协议」。

## 关键决策 / 与原文的偏差

1. **导航状态放 view state，切换命令不持久化**（进度文档上一章的建议 A）：
   `nav` 在 `proxiesViewState`，`App.EnterProxyGroup` 只改内存快照。这样重启
   回到持久化入口组，也避免子组被写进 `activeGroup` 后无面包屑可退。代价：
   US5 若要让「重启恢复到上次所在组（含子组）」需要另设计，不能直接复用
   `EnterProxyGroup`。
2. **「进入」按钮与卡片做成兄弟节点 + 绝对定位**：本框架里带 Label 的
   `ButtonBase` 在可达性树中是叶子，子按钮不会出现（`leafRole`），把按钮
   嵌进卡片会让「进入组」对读屏器不可见、也不可单独聚焦（交互契约 §6 要求
   单独可聚焦）。兄弟节点保住两个独立的按钮角色；卡片内容用右侧 Padding
   避开浮层。**重写卡片时不要退回嵌套按钮。**
3. **修正双栏 Row 的对齐（超出 US4 字面范围）**：`mygoui.Row` 交叉轴默认居中，
   而 Rail/Workbench 的高度此前都是内容高。成员多的组（现网每组 ~74 个成员）
   会把网格撑到上千 DIP，内容被垂直居中后头部与网格顶部被裁掉、网格也无法
   滚动。给 `proxiesBody` 的两栏 Row 加 `AlignItems(mygoui.Stretch)` 后，
   Workbench 拿到确定高度，网格恢复裁剪与滚动，帧预算也略有下降。T041 的
   「返回后保留滚动位置」此前根本无法成立。
4. **只读头部文案改为说明句**：`headTitle` 用 `ProxiesReadonlyNote()` 取代
   「只读」；组栏徽标仍是「只读」。两处都保留 Lock 图标，颜色不是唯一信息。
5. **循环判定只看导航路径 + 自身**：`proxyNavBlocks` 检查 `child == 父组` 或
   `child ∈ nav`。更深的环（子组内部再绕回祖先）会在真正走到那一步时被拦截；
   不在视图层遍历整个包含关系图，避免 UI 做派生。
6. **嵌套卡片读屏名按契约**：`子组名，组，当前成员`（「组」用新增
   `proxiesGroupNode`）；具体节点仍是 `名称，协议，地区，延时，状态`。
   实测延时胶囊不在可达性树里（`Row + OnClick` 没有角色），保持现状。
7. **T025 的组类型兜底保留**：`nodeProtocolText` 仍含 `GroupType` 分支，虽然
   嵌套卡片改走 `nodeNestedChips`，但该函数是兜底与测试口径的一部分，别当
   死代码删掉。
8. **新增资源**：文案 `proxiesEnterGroup`、`proxiesEnterLoop`、`proxiesBack`、
   `proxiesNestedNow`、`proxiesGroupNode`（en/zh 各一条，已生成
   `locales/catalog_gen.go`）；图标 `icons.ArrowLeft`、`icons.ArrowRight`
   （16×16、currentColor，已加入 `icons_test.go` 的尺寸表）。
9. **`enterNestedGroup` 保留 bool 返回值**：循环/空子组时返回 false，便于后续
   在调用处加提示；当前 UI 用 `proxyNavBlocks` 预先禁用按钮。

## 验证结果

环境：macOS arm64；Go 1.27.4；`GOCACHE=/tmp/myclash-go-cache`（默认缓存在沙箱内
不可写）。提交时 `core.hooksPath=.githooks`，pre-commit 会跑 gofmt/build/vet/
checkdoc；若 hook 里看不到 `GOCACHE`，先在同一个 shell `export` 再 `git commit`：

```bash
export GOCACHE=/tmp/myclash-go-cache
```

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -count=1                       # PASS
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app \
  ./internal/config/uistate ./internal/ui                                  # PASS（复跑）
GOCACHE=/tmp/myclash-go-cache go vet ./...                                 # PASS
GOCACHE=/tmp/myclash-go-cache go vet -tags mygo_noinspector ./...           # PASS
GOCACHE=/tmp/myclash-go-cache GOLANGCI_LINT_CACHE=/tmp/golangci-cache \
  golangci-lint run ./...                                                  # 0 issues
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root ./internal     # PASS
gofmt -l .                                                                 # 无输出
GOCACHE=/tmp/myclash-go-cache go tool mygo generate                        # 幂等
```

- 无窗口环境下 `go test -race ./internal/app` 出现过一次
  `TestTestNode_UpdatesOnlyThatRow` 5s 超时（`delayKernelClient` 轮询），单独
  运行与整套复跑均通过；该用例与本切片改动无关，遇到时先单跑确认是否为
  并行负载导致的偶发超时。
- 帧预算（测试渲染器，非 race；切组/滚动各 10 帧）：

  | 夹具 | 切组 | 滚动 |
  |---|---|---|
  | 74 节点 / 11 组 | 4.86ms/帧 | 3.75ms/帧 |
  | 500 节点 / 50 组 | 4.61ms/帧 | 4.04ms/帧 |

  注意这两个夹具是「节点按组均分」（每组 7/10 个成员）。现网 `proxies_large.yaml`
  是 11 组、每组 ~74 个成员（同一节点池复制进多个组），网格行数远多于夹具；
  布局修复后行为正确，但 T054/T055 若要按现网口径记录帧数据，建议再加一个
  「11 组 × 74 成员」的形状。

## 未完成 / 下一章（Phase 7 US5，T043–T046）

目标：从规则/连接定位到组并高亮；重启恢复视图偏好，非法值回退。

建议顺序：

1. **T043** `internal/ui/page_proxies.go` 的 `syncLocateState` 已有「消费
   `LocateSeq`、滚组栏到可见、2 秒高亮组行」的骨架；本切片已补「定位清空
   `nav`」。还差：清掉冲突的 `Filter`/`Region`（`LocateProxyGroup` 只清了
   `Query`）、组栏与工作台**标题**同时高亮、以及定位到当前被筛选隐藏的组时
   放宽条件。高亮计时用 `c.After(2*time.Second)`，不要改成轮询。
2. **T044** `internal/app/usecase_proxies.go` + `internal/config/uistate/model.go`
   的加载/保存闭环。注意本切片新增了 `EnterProxyGroup`（不持久化）：重启
   恢复走 `SetProxyActiveGroup` 之外的加载路径，组不存在时回退首组；测试要
   断言「进入子组 → 重启（重新 `SetDataDir`/加载）→ 仍在父组」。
3. **T045** 视图与 uistate 测试：定位（含被筛选隐藏的目标组）、重启恢复、
   损坏回退、组消失回退。定位会用 `LocateProxyGroup`（app 层）驱动，UI 只
   断言 `locate.group` 与滚动/高亮。
4. **T046** 复核 `usecase_rules.go` / `usecase_connections_view.go` 的定位写入
   未被新语义破坏；`LocateProxyGroup` 会改 `Prefs.ActiveGroup`（不持久化），
   与本切片的导航清空配合，测试里同时断言 `LocateSeq` 推进与 `nav` 清空。

注意事项：

- US5 会动 `page_proxies.go` 与 `usecase_proxies.go`；保留
  `EnterProxyGroup`（会话内）与 `SetProxyActiveGroup`（持久化）的分工，
  别把定位改成持久化。
- 面包屑与返回按钮在头部占宽；US6（T047）窄窗（<760）隐藏组栏时要把
  「返回 + 面包屑 + 类型徽标 + 测速」重新排布，别让标题列被压到 0。
- `proxiesRichSnapshot` 的 Stats 是手工值；若 US5 在 app 层重算并回填，记得
  同步夹具。US5 不需要新增快照字段（定位字段已存在）。
- 空态文案（US6/T048）目前集中在 `proxiesEmpty`/`proxiesGridEmpty`；本切片
  没动它们。

## 恢复方式

1. 读 `specs/004-proxies-master-detail/tasks.md` Phase 7、`plan.md` 的 Source Code
   布局、`contracts/proxies-ui.md` 的定位/持久化两节与 `data-model.md` 的
   `ProxiesState`。
2. 先跑基线：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app \
     ./internal/config/uistate ./internal/ui
   ```
3. 从 T043 开始；每完成一个任务跑 `go test ./internal/ui -run Proxies`，故事
   结束再跑 `go test ./...`、`go test -race ./internal/...` 与
   `golangci-lint run ./...`。
4. 提交前 `export GOCACHE=/tmp/myclash-go-cache`（pre-commit 会跑 `go build`）。

## 工作区注意

- 夹具仍只有 `internal/app/testdata/proxies_large.yaml`（11 组/74 节点，脱敏）。
  UI 测试用 `proxiesScaleSnapshot`（US1）、`proxiesRichSnapshot`（US2）、
  `proxiesDelaySnapshot`（US3）与新增的只读/嵌套/循环三个夹具（US4）；口径要对齐。
- **可达性**：`tt.Access(name)` 按可访问名精确匹配；带 Label 的按钮是叶子，
  其子元素不会出现在可达性树里（本切片把「进入」做成兄弟节点的原因）。
  `tt.Find` 能拿到按钮/卡片的矩形，卡片主体点击可用 `ClickAt` 落在左侧区域。
- **滚动测试**：`shell.proxies.grids[组名].ScrollTo(row, mygoui.Start)` 后
  再 `tt.Frame()`，用 `Visible()` 断言首行；滚轮 `tt.Scroll` 也生效，但行高与
  窗口高度相关，断言行号更稳。
- `tt.Find` 只返回第一个匹配，`tt.Texts()`/`HasText` 会包含读屏名：组栏会显示
  组的当前成员与全部组名，嵌套组卡片的名字必然与组栏重名，所以卡片定位用
  读屏名（`nestedCardA11y`）而不是裸名字。
- 控件点击建议用读屏名（「排序」「筛选」「搜索范围」「全部测速」「进入组」
  「返回」），避免「全部/全部地区」这类可见文字重名。
- UI 测试若启动真实测速（会从后台 goroutine publish），app 的 16ms 定时器可能
  与 `tt.Frame()` 并发提交；`NewWithState` 深拷贝成员切片，快照只读安全，
  但断言前仍要 `FlushForTest()` + 轮询。
- `ui_state.json` 不在仓库内；`NewWithState` 不会写偏好（`uistatePath` 为空）。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`。`go build` 会在 stderr 打一条
  `writing stat cache` 警告，退出码仍为 0。
- `locales/catalog_gen.go` 是生成物，不要手改。
- `.agents/worktrees/exp-tray-popover` 是另一份实验工作树，不要在其中改动。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `0ff3107 feat(ui/proxies)` | 只读组、嵌套卡片与进入按钮、面包屑/返回、会话内导航、`App.EnterProxyGroup`、双栏 Stretch 修正、图标/文案/生成物、app 与 UI 测试 |
| `docs(specs)` | tasks 勾选 T039–T042 与本进度文档 |
