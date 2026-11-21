# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-17
**分支**：`main`
**最近代码提交**：`a386829 docs(specs): 记录 004 US6 进度与 Polish 入口`
**任务状态**：`tasks.md` 55/55 全部完成（Phase 1–2、US1–US6、Polish T050–T055）

## 本切片范围（Polish，T050–T055）

- **键盘（T050）**：组栏上下键切组、`Cmd/Ctrl+F` 聚焦搜索、`Esc` 清空后再按
  一次退出焦点、网格方向键按列数移动焦点、`Enter` 选择、`Space` 只测速；
  窄窗头部组下拉 `Enter`/`Space` 展开、`Esc` 收起。6 个新用例覆盖全部路径。
- **旧模型清理（T051）**：删除 `ProxyRow`/`Rows`/`Filter` 兼容镜像、
  `filterGroups`、`compatRows`、`SetFilter` 旧入口与 `testingRows` 死状态；
  视图只读 `Groups/Regions/Prefs/Chain/Testing`。`locales` 清掉三条不再使用
  的文案并重跑生成器。
- **预览（T052）**：代理页数据改为 11 组/74 节点/29 地区/3 协议/3 层嵌套；
  `-name` 参数让 900 与 760 宽截图有独立文件名；新增数据形状、布局与双主题
  亮度差的渲染级测试。
- **文档（T053）**：`docs/ui/list.md` 新增「选择与键盘」与「代理页工作台」
  两节（双栏、密度、排序、地区、只读组、窄窗、空态与键位表）；README 补
  900/760 两张截图与 `-name` 生成命令。
- **门禁（T054/T055）**：全量测试、race、vet、checkdoc、gofmt、生成器、
  golangci-lint 全绿；74/11 与 500/50 帧数据、测速请求数与双主题截图已记入
  `quickstart.md` 第 8 节。

## 上一章范围（US6，T047–T049）

- **窄窗降级**：页面内容宽（窗口宽减左右内边距 44）小于 `theme.ProxiesNarrowWidth`
  （760）时不再画 248 DIP 的组栏，工作台占满宽度，头部标题列换成组选择下拉。
  触发器保留类型图标、组名、健康摘要（`可用/总数`）、类型徽标、只读锁与
  「已定位」徽标；下拉列出全部组，行为与组栏完全一致（取消定位高亮、清空
  嵌套导航、持久化活动组）。
- **900×600**：仍保留组栏与 3 列网格，这是 US1 既有验收（SC-008 的窗口尺寸与
  FR-018 的内容宽阈值是两件事）。900 宽全流程测试覆盖切组—搜索—选节点—测速。
- **五类空态重画**：判定顺序改为 启动中 → 失败 → 无订阅 → 搜索无结果 →
  已运行但无节点 → 内核未运行。失败态在「重启内核」旁新增「查看应用日志」；
  未运行与「配置里没有代理节点」拆成两套文案，都给出查看日志入口；无订阅仍
  是两个导入入口；过滤无结果仍给清除筛选。
- **组为空**：说明从一句标题扩展为「该组暂无成员」+ 说明 + 「选择其他组」
  下拉。动作直接嵌在空态里，窄窗下不依赖已折叠的组栏。
- **搜索框可达性**：给 `SearchField` 补 `Label("搜索组与节点")`，原来只有
  placeholder；同时为 T050 的 `Cmd/Ctrl+F` 与键盘测试留出稳定的可读名。
- 对应计划中的 **Checkpoint**：小窗口与异常态达到 SC-008。
- 下一章是 **Polish（T050–T055）**：键盘、旧模型清理、预览、文档与完整门禁。

## 已完成（Polish）

### T050 键盘与焦点

`internal/ui/widget/list.go`

- `ListOptions` 新增 `Choose func(row int)`：列表在选择变化后回调行号（与
  `Selected`/`Selection` 配套），`List` 返回内层 `ui.List` 而不是外层材质
  包装，调用方可以直接挂 `OnChange`。
- 抽出 `applyListIdentity` / `attachChoose`，把 `List` 的圈复杂度从 14 降到
  12 以下（golangci-lint gocyclo）。

`internal/ui/page_proxies.go`

- `proxiesViewState` 新增 `railSel`/`railActive`（组栏键盘选择）、
  `searchFocus`/`headGroupFocus`（`mygoui.Handle`）、`searchFocused`、
  `cards`（按「组名+节点名」缓存的卡片焦点句柄）。
- `proxiesShortcuts` 注册 `Cmd/Ctrl+F` → `searchFocus.Focus(c)`；
  `leaveProxySearch` 在搜索框已空时按 `Esc` 把焦点交给组栏（窄窗交给头部
  组下拉）。
- `focusProxyCard` 按成员下标 + 列数换算相邻卡片，并把目标行
  `ScrollIntoView`。

`internal/ui/page_proxies_rail.go`

- 组栏 `ListState.Selected` 指向 `railSel`，`Choose` 把行号写回
  `pickProxyGroup`；与单击完全同语义（取消定位、清空 `nav`、持久化）。
- `syncRailSelection` 只在活动组被外部改变时同步选择，避免方向键的选择被
  下一帧快照覆盖。
- 窄窗头部触发器绑定 `headGroupFocus`。

`internal/ui/page_proxies_nodes.go`

- 每张卡片 `Bind` 焦点句柄；方向键 `OnShortcut` 移动焦点，`Space` 只对
  具体节点注册（嵌套组成员的 `Space` 仍是选择）。
- 卡片 `FocusRing(false)` 并自绘 2 DIP 强调色焦点环：方向键移动焦点不属于
  框架认定的「键盘来源」焦点，默认环不会亮。

`internal/ui/page_proxies_keyboard_test.go`（新文件）

- `TestProxiesPage_RailArrowKeysSwitchGroup`、`CmdFFocusesSearch`、
  `EscapeClearsSearchThenLeavesFocus`、`GridArrowKeysMoveFocus`、
  `EnterSelectsSpaceTests`（注入记录型内核客户端，断言 Enter 触发一次
  `Select`、Space 只触发 `Delay` 且当前成员不变）、
  `NarrowHeadSelectKeyboardOpensAndCloses`。

### T051 删除旧模型

- `internal/app/snapshot.go`：删 `ProxyRow`、`RowGroup`/`RowNode`、
  `ProxiesView.Rows`、`ProxiesView.Filter`。
- `internal/app/snapshot_groups.go`：删 `filterGroups`、`compatRows` 与
  `Filter: prefs.Query`。
- `internal/app/usecase_proxies.go`：删 `view.Rows = compatRows(...)`、
  `rowTesting`、`testingKey`、`SetFilter` 兼容壳。
- `internal/app/usecase_delay.go` + `app.go`：删 `testingRows` 写点与字段。
- `internal/app/usecase_rules.go`：删定位时写 `s.Proxies.Filter` 的兼容分支。
- 测试：`engine_test.go` 改用 `Groups[].Nodes`，删 `TestFilterGroups_*`，
  把 `TestSetFilter_UpdatesVisibleRows` 改为 `TestSetProxyQuery_FiltersVisibleNodes`
  （新增 `visibleNodes` 助手）；`kernel_integration_test.go`、
  `usecase_delay_test.go`、`usecase_rules_test.go`、`usecase_proxies_test.go`
  同步；UI 的 `shell_test.go`/`layout_test.go` 删 `Rows` 赋值。
- `locales/*.json` 删 `proxiesGroupFilter`、`proxiesGroupFilterUnavailable`、
  `proxiesCollapse` 并重跑 `go tool mygo generate`。

### T052 预览与截图

- `tools/preview/main.go`：`sampleProxies` 改为 11 组/74 节点/29 地区/
  3 协议/3 层嵌套（入口组列出全部节点并嵌入子组，链路 4 步、Depth 3）；
  新增 `previewRegions`/`previewNodes`/`previewStats`/`previewRegionFacets`/
  `previewChain` 等助手；`-name` 覆盖输出文件名；删 `flatten`。
- 生成 `proxies.png`（1180 浅色）、`proxies-dark.png`、`proxies-900.png`
  （900 双栏 3 列）、`proxies-760.png`（折叠为头部下拉）。
- 新增 `tools/preview/main_test.go`：数据形状（11/74/29/3/3 层）、每个嵌套
  成员都存在、脱敏检查、1180 首行 4 列 + 组栏 248×高、900 双栏 3 列、760
  折叠且头部下拉可展开、深浅主题平均亮度差 ≥ 40。

### T053 文档

- `docs/ui/list.md`：新增「选择与键盘」（`Selected` + `Choose` 的用法与
  幂等约定）与「代理页工作台」（双栏、密度、排序、地区、只读组、窄窗阈值、
  六类空态、键位表、2 DIP 自绘焦点环）；预览命令补 `-dark`/`-name`。
- `README.md`：补 900/760 两张截图与四条生成命令，说明双栏与折叠。

### T054 / T055 门禁

见 `quickstart.md` 第 8 节的表格：全量测试、race、vet（含 `mygo_noinspector`
标签）、checkdoc、gofmt、生成器与 golangci-lint 全绿；74/11 切组
4.24–5.04 ms、滚动 3.69–3.89 ms，500/50 切组 4.49–4.68 ms、滚动
3.99–4.05 ms；全部测速请求数 75 = 74 节点 + 1 个订阅信息节点。

## 已完成（US6，上一章）

### T047 窄窗折叠组栏为头部组选择下拉

`internal/ui/page_proxies.go`

- `proxiesViewState` 新增 `narrow bool`；`proxiesBody` 先调用
  `updateProxyNarrow`，再决定是否画 `proxiesRail`。
- `updateProxyNarrow` 用 `c.Size()`（窗口内容尺寸，构建时即可知）减去
  `2*theme.PagePaddingX` 与 `theme.ProxiesNarrowWidth` 比较。没有用上一帧
  `Bounds()`：窗口尺寸不是布局产物，用它可以避免首帧画错、再 `Invalidate`
  补一帧的闪烁，也不会有「折叠后宽度变化触发反复重排」的隐患。
- 窄窗下两栏 `Row` 只放工作台，网格可用宽度从 900 宽的 592 变为 716，
  仍按 184 下限排 3 列。

`internal/ui/page_proxies_rail.go`

- 新增 `pickProxyGroup`，组栏行与下拉项共用：取消 2 秒定位高亮、清空
  `proxies.nav`、`SetProxyActiveGroup`（持久化）。组栏原来的内联 OnClick 收缩成
  一次调用。
- 新增 `proxiesGroupSelectField` / `proxiesGroupMenuItem` / `proxyGroupMenuLabel`：
  下拉项显示打勾、类型图标、组名、当前成员、成员数与只读锁。
- 下拉项读屏名 = 组栏读屏名 + 「切换策略组」。组栏行与下拉项在可达性树里
  因此不再重名（测试点击与读屏朗读都受益）。
- `proxiesHeadGroupSelect` 绘制窄窗头部触发器，拆出 `headGroupTitleRow` 与
  `headGroupMetaRow` 控制函数长度；定位窗口内标题改用 `AccentInk` 并加
  「已定位」徽标，触发器读屏名追加「已定位」，US5 的线索在折叠布局里不退化。
- `proxiesGroupPickAction` 是「组为空」空态里的内嵌组选择：触发器写
  「选择其他组」，浮层复用同一套组列表。

`internal/ui/page_proxies_grid.go`

- `proxiesWorkbenchHead` 改收 `snap`，窄窗分支换成头部下拉；宽窗分支的
  `headTitle`/`headMeta` 保持不变。
- `proxiesGridEmpty` 的「组为空」分支补说明与 `proxiesGroupPickAction`。

### T048 五类空态与组为空

`internal/ui/page_proxies_nodes.go`

- `proxiesEmpty` 的判定顺序重排：`starting` → `failed` → `!HasProfile` →
  `Query != ""` → `PhaseReady`（配置里没有节点）→ 其他（内核未运行）。
  无订阅优先于搜索无结果，避免配置文件都没了却先提示「搜不到」。
- 失败态 `coreFailure` 现在是一行两个按钮：`CoreRetry`（`app.Restore`）与
  `ObsEmptyFailedLogs`（`openAppLogs`）。
- 新增 `viewLogsAction` / `openAppLogs`：`SetLogsSource(LogSourceApp)` +
  `Navigate("/logs")`，与规则页、连接页的「查看日志」路径一致。
- 新增文案 `proxiesNoNodesTitle/Body`，与 `proxiesPendingTitle/Body` 区分
  「内核没跑」和「配置里没有代理节点」；`proxiesPending*` 文案从「配置已导入 /
  节点列表会随内核接入」改为「内核未运行 / 先启动内核，反复停止可查看日志」。
- 空态容器左右内边距从 0 改为 `theme.PagePaddingX`，与页面其他区域一致。

`internal/ui/page_proxies_grid.go`

- 「组为空」空态使用新的 `proxiesGroupEmptyBody` 与内嵌组选择；搜索无结果、
  地区/状态筛选无结果两个分支保持原有清除入口。

### T049 视图测试

`internal/ui/page_proxies_test.go`

- `TestProxiesPage_NarrowWindowCollapsesRailIntoHeadSelect`（760×600，内容宽
  716）：断言组栏列表消失、其他组名不再常驻、头部触发器可读名与健康摘要存在；
  经下拉切到第二组后活动组、成员、旧成员消失与下拉收起全部正确，并
  `checkLayout` 断言无横向溢出。
- `TestProxiesPage_NarrowLocateKeepsLocatedBadge`：窄窗定位仍有「已定位」
  文字线索，2.1 秒后熄灭。
- `TestProxiesPage_900x600CompletesCoreFlow`：900 宽断言组栏仍在（3 列），
  切组 → 在搜索框输入 `N01`（真实焦点与输入）→ 只留命中成员 → 点节点 →
  点整组测速；没有内核客户端时全流程无错误通知、无溢出。
- `TestProxiesPage_EmptyStatesExplainAndOfferActions` 七个用例：无订阅
  （两个导入入口）、启动中、失败（重启 + 查看日志，点击后路由与日志来源
  正确）、内核未运行（查看日志）、已运行但无节点、过滤无结果（清除后恢复
  成员）、组为空（说明 + 选择其他组，切换后显示新组成员，且不与无订阅空态
  混淆）。

## 视图状态与不变量

```text
Shell.locate
  seq   uint64      已消费的定位序号
  group string      当前高亮的组
  until time.Time   高亮截止（2 秒窗口，c.After 驱动重绘）

Shell.proxies (proxiesViewState)
  rail        ListState   组栏滚动（定位时 ScrollTo(Center)）
  grids       map[string]*ListState  每个组一份网格滚动（面包屑返回依赖它）
  gridWidth   float32 / cols int / showFlag bool  上一帧布局
  lastQuery/lastRegion    变化时把活动网格滚回首行
  searchScope/searchQuery 全部作用域切组的去重标记
  nav         []string    嵌套组导航栈（根→父），只存在于会话内
  narrow      bool        内容宽 < 760，组栏折叠为头部下拉
  railSel     int         组栏键盘选择行（ListState.Selected 指向它）
  railActive  string      railSel 最后一次同步的活动组名
  searchFocus Handle      搜索框句柄，Cmd/Ctrl+F 聚焦
  headGroupFocus Handle   窄窗组下拉触发器句柄，Esc 退出搜索时接焦点
  searchFocused bool      搜索框是否持有键盘焦点（决定 Esc 是否接管）
  cards       map[string]*Handle  卡片焦点句柄（键 = 组名 + 节点名）
  filter      string      搜索框文本（Shell 字段，与 app 的 Prefs.Query 同步）

App
  allGroups   []GroupView  未过滤的唯一数据源；活动组回退按它解析
  uistatePath string       空表示测试/预览不写偏好
```

- 视图只读 `Groups/Regions/Chain/Prefs/Testing`；`Rows`/`Filter` 已随 T051 删除。
- 键盘状态全部是纯视图状态：`railSel`/`railActive`/`searchFocused`/`cards`
  不进快照、不持久化；切组仍通过 `SetProxyActiveGroup` 落盘。
- `nav` 不进快照、不持久化；定位与组栏/下拉切组都会清空 `nav`。
- `narrow` 是纯视图状态，不进快照、不持久化；`c.Size()` 每帧重算。
- 定位放宽筛选只改内存；`SetProxyFilter` 等 setter 才会写 `ui_state.json`。
- 快照偏好中的 `ActiveGroup` 在组列表非空时**总是实际生效组**。

## 当前快照契约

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
  LocatedGroup  跨页定位目标（既有）
  LocateSeq     定位序号（既有）
```

- Polish 没有新增快照字段，只删除了 `Rows`/`Filter` 兼容镜像：视图现在只读
  `Groups/Regions/Prefs/Chain/Testing`，旧扁平行模型与 `compatRows` 都已移除。
- `Prefs.ActiveGroup` 的语义仍是「组列表非空时一定存在」；若后续需要记住
  子组或组暂缺时不回退，要重新设计而不是改回退点。
- 键盘选择（`railSel`）是纯视图状态，不写偏好；写回活动组仍走
  `SetProxyActiveGroup`，因此重启恢复的仍是持久化偏好。

## 关键决策 / 与原文的偏差

1. **760 阈值按「窗口宽 − 44」实现，生产窗口最小 900，折叠分支实际不可达**：
   契约同时要求「900 宽 3 列」（需保留 248 组栏）与「内容宽 < 760 折叠」。
   若把阈值改成工作台宽度（900 时 592），900 就会折叠成 4 列，直接推翻 US1
   的 3 列验收。本切片按字面实现 760 并保留 900 双栏，用 760 宽测试器与预览
   覆盖折叠；`quickstart.md` 的 S9/§3 原先写「900×600 组栏折叠」与此矛盾，
   已改为「900 保留组栏，760 宽预览复核折叠」。**如果产品希望 900 就折叠，
   需要同时修订 FR-018、SC-008、列数公式与 US1 的三列测试，是一次产品决策
   而不是实现细节。**
2. **用 `c.Size()` 而不是 `Bounds()` 判断窄窗**：窗口尺寸在构建前已知；用
   上一帧边界会让首帧按宽布局画一遍再重排，且折叠/展开本身会改变被测元素
   宽度，容易形成来回抖动。`c.Size()` 每帧同值，判断稳定。
3. **组选择复用组栏的 `pickProxyGroup`**：窄窗下拉不是另一套语义——取消定位
   高亮、清空 `nav`、持久化活动组三点必须与组栏一致，否则「切组后返回」和
   「重启恢复」会分叉。
4. **下拉项读屏名追加「切换策略组」**：组栏行与下拉项原本逐字同名的
   `railLabel` 在可达性树里会重名，读屏器无法区分「概览」与「动作」，测试也只
   能点到组栏。追加动作词后两边都能唯一命中。窄窗无组栏时不影响。
5. **空态顺序把「无订阅」放在「搜索无结果」之前**：配置被删除后旧搜索词仍可能
   留在偏好里；先提示导入才是可执行的下一步。
6. **「已运行但无节点」与「内核未运行」拆文案**：都显示「内核未运行」会在配置
   本身没有代理节点时误导用户。两者动作都是查看日志，说明不同。
7. **组为空的内嵌下拉**：契约的动作是「切换组」；窄窗下组栏不存在，只写一句
   「请切换组」没有可执行入口。内嵌下拉让两种布局都有同一个动作。
8. **给搜索框补 Label 而不是在测试里点 placeholder**：placeholder 不是稳定的
   可访问名；补 Label 同时提升读屏体验，也为 T050 的 `Cmd/Ctrl+F` 留锚点。
9. **组栏键盘选择用 `ListState.Selected` + `Choose`，不另写一份键处理**：
   框架的 List 已经处理上下键、Home/End、首字母定位与滚动跟随；再挂一套
   `OnShortcut` 会与它抢同一个键（同一节点上两份注册，谁先消费不确定）。
   `Choose` 回调在构帧之后运行，把行号交给 `pickProxyGroup`，与单击同语义。
   `syncRailSelection` 只在活动组被外部改变时同步，避免方向键刚做的选择被
   下一帧快照覆盖。
10. **`Esc` 是两段式**：搜索框非空时框架自带的清除按钮会先消费 `Esc`（清空
    并保持焦点）；为空时才轮到页面的窗级快捷键，把焦点交回组栏/头部下拉。
    要做到「一次 Esc 清空并退出」必须绕过 SearchField 的清除逻辑（手工清
    editor 文本），代价大于收益；契约已按两段式改写。
11. **卡片自绘 2 DIP 焦点环**：方向键换焦点通过 `Handle.Focus` 完成，不属于
    框架记录的「键盘来源」焦点（`focusVisible` 不会置位），默认焦点环不亮。
    卡片因此 `FocusRing(false)` 关掉默认环，在 `Focused()` 时用强调色描一圈，
    鼠标点进来也保持一致的可视焦点。
12. **`Space` 只在具体节点上注册**：嵌套组卡片不是出口，测速对它没有意义；
    让它保持 ButtonBase 的点击（= 选择子组），与 `Enter` 一致。具体节点上
    `Space` 通过 `OnShortcut` 顶掉按钮激活，因此不会误触选择。

## 验证结果

环境：macOS arm64；Go 1.27.4；`GOCACHE=/tmp/myclash-go-cache`（默认缓存在沙箱内
不可写）。pre-commit 会跑 gofmt/build/vet/checkdoc，提交前在同一 shell
`export GOCACHE=/tmp/myclash-go-cache`。

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -count=1                       # PASS
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/... -count=1        # PASS
GOCACHE=/tmp/myclash-go-cache go vet ./...                                 # PASS
GOCACHE=/tmp/myclash-go-cache go vet -tags mygo_noinspector ./...           # PASS
GOCACHE=/tmp/myclash-go-cache GOLANGCI_LINT_CACHE=/tmp/golangci-cache \
  golangci-lint run ./...                                                  # 0 issues
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root ./internal     # PASS
gofmt -l .                                                                 # 无输出
GOCACHE=/tmp/myclash-go-cache go tool mygo generate                        # 幂等
```

- 第一次 `go test -race ./internal/...` 在 `internal/net/ports` 报
  `TestPick_SkipsOccupiedPort`：Pick 返回的端口随即被系统其他进程占走。
  单包复跑 3 次全绿、全量复跑也绿，判定为既有端口竞态抖动，与本切片无关。
- golangci-lint 首轮报 `proxiesHeadGroupSelect` 超过 50 行（funlen），拆出
  `headGroupTitleRow`/`headGroupMetaRow` 后 0 issues。
- 预览已手工渲染 760×600 与 900×600 到 `/tmp/us6preview` 做几何复核；仓库内
  `docs/design-preview/` 未更新，留给 T052。
- ~~没有重测帧预算~~：Polish 已按 quickstart 第 8 节记录：74/11 切组
  4.24–5.04 ms、滚动 3.69–3.89 ms；500/50 切组 4.49–4.68 ms、滚动
  3.99–4.05 ms（3 次取样，均远低于 16 ms 预算）。
- `go test ./...`、`go test -race ./internal/...`、`go vet ./...`、
  `go vet -tags mygo_noinspector ./...`、`checkdoc`、`gofmt -l .`、
  `go tool mygo generate` 与 `golangci-lint run ./...` 全部通过（0 issues）。
- 新预览四张已生成；`tools/preview/main_test.go` 断言 1180 首行 4 列、组栏
  248 宽、760 折叠且头部下拉可展开、深浅主题平均亮度差 ≥ 40。

## 全部任务已完成 / 后续可选工作

`tasks.md` 55/55 已勾选。本分支可以评审与提交，剩余的是产品与质量层面的
可选项，不是任务缺口：

1. **真机端到端**：`go tool mygo dev` 按 quickstart 第 6 节 S1–S12 走一遍，
   重点看新键盘路径（`Cmd+F`、`Esc`、网格方向键、`Space` 测速）在真实窗口
   与输入法下的手感，以及 900×600 最小窗口的滚动。
2. **760 折叠是预览口径**：主窗口最小宽度 900，折叠分支只在 760 宽预览与
   视图测试里可达。若产品希望 900 就折叠，需要同时修订 FR-018、SC-008、
   列数公式与 US1 三列验收（见「关键决策」第 1 条）。
3. **可选的清理**：`tools/preview` 里既有的订阅示例名 `xb1821.com` 是
   Polish 之前就存在的占位值，本切片没有改动它（代理页截图不显示该字段）；
   若要彻底满足「仓库内无任何域名形态示例」，可改成 `机场 · 主订阅` 并重生成
   home/profiles 截图。

注意事项：

- `page_proxies*.go` 仍是活跃改动面；保留 `EnterProxyGroup`（会话内）
  与 `SetProxyActiveGroup`（持久化）的分工，窄窗下拉也走 `pickProxyGroup`。
- 定位高亮的 2 秒计时用 `c.After(2*time.Second)`，不要改成轮询；测试推进用
  `tt.Advance`。窄窗定位线索由 `proxiesHeadGroupSelect` 承担。
- 组栏键盘选择依赖 `ListState.Selected` + `ListOptions.Choose`；不要再给组栏
  另挂 Up/Down 的 `OnShortcut`，否则同一个键会有两份注册、谁先消费不确定。
- 卡片焦点环是自绘的（`FocusRing(false)` + 2 DIP `pt.Stroke`）；改卡片边框/
  背景时不要把这圈描边覆盖掉，否则键盘焦点在深色下几乎不可见。
- 夹具仍是手工构造、不经过 app 过滤：UI 测试制造筛选时用 app setter
  （`SetProxyQuery`/`SetProxyRegion`/`SetProxyFilter`），否则 `NewWithState`
  的 `allGroups` 会与快照一起被改掉。
- `ui_state.json` 不在仓库内；`NewWithState` 不会写偏好（`uistatePath` 为空）。
- `locales/catalog_gen.go` 是生成物，不要手改；新增文案后跑
  `go tool mygo generate`。

## 恢复方式（如需继续）

1. 读 `specs/004-proxies-master-detail/quickstart.md` 第 8 节的门禁记录、
   `contracts/proxies-ui.md` 的交互/可达性两节与 `tasks.md`（已全部勾选）。
2. 跑基线：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app \
     ./internal/config/uistate ./internal/ui ./tools/preview
   ```
3. 改键盘相关代码后至少跑
   `go test ./internal/ui -run 'Proxies' -count=1` 与
   `go test ./tools/preview -count=1`；改夹具或预览数据还要重生成四张图。
4. 提交前 `export GOCACHE=/tmp/myclash-go-cache`（pre-commit 会跑 `go build`）。

## 工作区注意

- 夹具仍只有 `internal/app/testdata/proxies_large.yaml`（11 组/74 节点，脱敏）。
  UI 测试用 `proxiesScaleSnapshot`（US1）、`proxiesRichSnapshot`（US2）、
  `proxiesDelaySnapshot`（US3）、只读/嵌套/循环三个夹具（US4）；US6 新增用例
  沿用 `proxiesSnapshot`/`proxiesRichSnapshot`，窄窗用 760×600。
- **可达性**：`tt.Access(name)` 按可访问名精确匹配；带 Label 的按钮是叶子，
  其子元素不会出现在可达性树里。`tt.Find` 能拿到按钮/卡片的矩形。
  `tt.HasText` 是子串匹配，`tt.Click` 要求精确命中。
- **组下拉读屏名**：头部触发器 = `railLabel`（定位时再追加「已定位」）；
  下拉项 = `railLabel + "，切换策略组"`（`proxyGroupMenuLabel`）。宽窗组栏行
  仍是裸 `railLabel`，三者不重名。
- **滚动测试**：`shell.proxies.grids[组名].ScrollTo(row, mygoui.Start)` 后
  再 `tt.Frame()`，用 `Visible()` 断言首行；组栏用
  `shell.proxies.rail.ScrollTo(idx, Center)` + `Visible()`。
- `tt.Find` 只返回第一个匹配，`tt.Texts()`/`HasText` 会包含读屏名：组栏会显示
  组的当前成员与全部组名，嵌套组卡片的名字必然与组栏重名，所以卡片定位用
  读屏名（`nestedCardA11y`）而不是裸名字。
- 控件点击建议用读屏名（「排序」「筛选」「搜索范围」「全部测速」「进入组」
  「返回」「搜索组与节点」），避免「全部/全部地区」这类可见文字重名。
- UI 测试若启动真实测速（会从后台 goroutine publish），app 的 16ms 定时器可能
  与 `tt.Frame()` 并发提交；`NewWithState` 深拷贝成员切片，快照只读安全，
  但断言前仍要 `FlushForTest()` + 轮询。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`。
- `.agents/worktrees/exp-tray-popover` 是另一份实验工作树，不要在其中改动。

## 提交清单（Phase 9）

| 提交 | 范围 |
|---|---|
| `feat(ui/proxies)` | 键盘（组栏上下键、`Cmd/Ctrl+F`、两段式 `Esc`、网格方向键、`Enter`/`Space`、窄窗下拉键位）、`ListOptions.Choose`、卡片 2 DIP 自绘焦点环、6 个键盘用例 |
| `refactor(app/proxies)` | 删除 `ProxyRow`/`Rows`/`Filter`、`filterGroups`/`compatRows`、`SetFilter`、`testingRows`、定位的 Filter 兼容分支；同步 app/UI 测试与三条废弃文案 |
| `feat(tools/preview)` | 代理页 11 组/74 节点/29 地区/3 协议/3 层嵌套、`-name` 参数、四张预览、`main_test.go` 数据与渲染守卫 |
| `docs(ui)` | `docs/ui/list.md` 的选择与键盘、代理页工作台两节；README 补 900/760 截图与命令 |
| `docs(specs)` | tasks 全部勾选、contracts 交互键盘口径、quickstart 门禁记录与本进度文档 |
