# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-16
**分支**：`main`
**最近代码提交**：`a6ae7ca feat(ui/proxies): 定位放宽筛选与双处高亮、活动组回退`
**任务状态**：`tasks.md` 46/55 已勾选（Phase 1–2 与 US1–US5 完成；
US6 与 Polish 未开始）

## 本切片范围（US5，T043–T046）

- 跨页定位（规则页 / 连接页）现在会**自动放宽**目标组上冲突的搜索、地区与
  状态筛选：`LocateProxyGroup` 在 app 层清掉 `Query`/`Region`/`Filter`，UI 同步
  清空搜索框与嵌套组导航，并滚动组栏到目标行。
- 定位高亮在**组栏与工作台标题同时可见**：定位会同时把目标组设为活动组，
  旧的 `drawRailRow` 选中分支会吞掉高亮，因此改为在选中态之上叠加一圈强调
  描边；标题改用强调色并追加「已定位」徽标（颜色不是唯一线索，读屏器可读，
  也可被测试断言）。两者仍在 2 秒后随 `locate` 窗口一起熄灭。
- 活动组偏好补齐回退：`uistate.ResolveActiveGroup` + `rebuildProxies` 在组列表
  已知时把 `Prefs.ActiveGroup` 解析为实际生效组，组不存在则回退首个组；回退
  **只在内存里**发生，不覆盖 `ui_state.json`。
- 测试：定位（含被筛选隐藏的目标组、组栏滚动、标题徽标、2 秒熄灭）、重启
  恢复五项偏好、活动组消失回退、损坏 `proxies` 段回退、规则页与连接页定位
  放宽筛选。
- 对应计划中的 **Checkpoint**：定位与视图记忆达到 SC-006/SC-007。
- 下一章从 **Phase 8 / US6（T047–T049）** 开始；随后是 Polish
  （T050–T055）。

## 已完成

### T043 定位放宽筛选与双处高亮

`internal/app/usecase_rules.go`

- `LocateProxyGroup` 在 `publish` 闭包里把 `Prefs.Query`、`Prefs.Region` 清空，
  `Prefs.Filter` 回退 `all`，再设 `ActiveGroup = target`、`LocatedGroup` 并推进
  `LocateSeq`。目标组仍按 `a.allGroups` 校验；内置策略与不存在的组保持原先的
  「只提示、不推进序号」行为。
- 放宽**不写回** `ui_state.json`：定位不是一次筛选偏好变更，用户自己的筛选
  选择在下次启动时仍恢复。这一点与 `SetProxyFilter` 的持久化语义刻意不同。
- `a.allGroups` 为空但快照里已有组时，仍沿用原有的兼容分支（只写
  `Proxies.Filter` 镜像），本切片在该分支同样清了 Query/Region/Filter。

`internal/ui/page_proxies.go` / `page_proxies_rail.go` / `page_proxies_grid.go`

- `syncLocateState` 原骨架保持不变（消费 `LocateSeq`、清 `nav` 与搜索框文本、
  `rail.ScrollTo(idx, Center)`、`c.After(2*time.Second)`）；筛选放宽上移到 app
  层，视图不在绘制期间改业务偏好。
- `drawRailRow`：高亮改为在所有底色分支之后单独
  `pt.Stroke(inner, p.AccentBorder, theme.RadiusRow, 1.5)`。原因是定位目标同时
  是活动组，`active` 分支先命中，原来的 `highlighted` 底色永远看不到。
- `headTitle` 新增 `highlighted` 入参：标题用 `p.AccentInk`，并在名称后追加
  `widget.TypeBadge` + `locales.ProxiesLocated()`（强调浅底）。窗口 2 秒由
  `isGroupHighlighted` 控制，与组栏一致。
- 新增文案 `proxiesLocated`（en/zh 各一条，已生成 `locales/catalog_gen.go`）；
  本切片没有新增图标。

### T044 偏好加载/保存闭环与活动组回退

`internal/config/uistate/model.go`

- 新增纯函数 `ResolveActiveGroup(active string, groups []string) string`：
  名称仍在清单中时原样返回，否则回退首个组；清单为空返回空串（保留「尚未
  加载配置」的形态）。回退不写回文件，用户原始选择保留到组重新出现。

`internal/app/usecase_proxies.go`

- `rebuildProxies` 在 `len(a.allGroups) > 0` 时用 `ResolveActiveGroup` 解析
  `Prefs.ActiveGroup`，再交给 `buildProxiesViewWith`；新增 `groupNames` 辅助。
  这样快照里的偏好与实际生效组一致，`ProxiesView.ActiveGroup` 与
  `Prefs.ActiveGroup` 不再一真一假。
- 不在 `SetDataDir` 里解析：加载时组列表还不知道。等 `applyGroups` → 
  `rebuildProxies` 时再解析，覆盖「首次启动」与「会话中途换配置」两条路径。
- 排序/密度/筛选/作用域的加载与保存沿用既有闭环：`SetDataDir` 读
  `ui_state.json` → `proxiesPrefsFromState`（枚举非法回退）→ 各 setter 用
  `saveProxiesUIState` 读改写只更新自己的字段，保留连接偏好与未知键。
- `EnterProxyGroup`（US4，会话内导航、不持久化）与 `SetProxyActiveGroup`
  （组栏选择、持久化）分工未变；重启恢复走持久化入口组，不会回到子组。

### T045 测试

`internal/ui/page_proxies_test.go`

- 扩展 `TestProxiesPage_LocateActivatesGroupAndHighlightsFor2Seconds`：定位后
  标题出现「已定位」徽标，1.5 秒仍在，2.1 秒后高亮与徽标一起消失。
- 新增 `TestProxiesPage_LocateClearsConflictingFiltersAndScrollsRail`：30 个组
  让组栏可滚动；目标任务组全部成员不可用，并通过 app 的
  `SetProxyQuery`/`SetProxyRegion`/`SetProxyFilter` 制造三重冲突（直接改快照
  不够——`NewWithState` 会把当时的成员深拷贝进 `allGroups`）。定位后断言
  三项筛选全部放宽、搜索框文本清空、活动组为目标组、组栏 `Visible()` 覆盖
  目标行、目标组成员重新出现、标题显示定位徽标。

`internal/app/usecase_proxies_test.go`

- 把启动助手拆成 `newProxyPrefsApp`（新临时目录）与 `newProxyPrefsAppAt`
  （指定目录，用于模拟重启）。
- 新增 `TestProxiesPrefs_RestartRestoresViewPreferences`：持久化五项偏好 →
  同一目录重新建 App → 快照偏好逐字段相等，活动组恢复为持久化组。
- 新增 `TestProxiesPrefs_MissingActiveGroupFallsBackToFirstGroup`：持久化一个
  已不存在的组 → 快照 `ActiveGroup` 与 `Prefs.ActiveGroup` 都回退首组，其余
  偏好不变；磁盘上的原值仍保留（回退不写回）。

`internal/config/uistate/uistate_test.go`

- 新增 `TestResolveActiveGroup_FallsBackToFirstKnownGroup`：存在 / 缺失 / 空
  偏好 / 空组清单四组表驱动用例。
- 新增 `TestLoad_CorruptProxiesSegment_FallsBackToDefaultsAndLeavesFileUntouched`：
  `{"proxies":{"sort":123}}` 时整体回退默认并保留原文件，不崩溃。
- **两个损坏文件用例改为串行（去掉 `t.Parallel`）**：它们替换进程级
  `slog` 默认处理器，与其他会写日志的并行用例共存时会被 `-race` 判为竞争。
  这是本切片跑 `go test -race ./internal/...` 时发现的，见「验证结果」。

### T046 规则页 / 连接页定位复核

- `usecase_connections_view.go` 的 `pickLocateGroup`/`ConnectionItem.LocateGroup`
  未改：定位目标仍从最外层链路取首个非内置组。
- `usecase_rules_test.go` 的定位用例现在先制造
  `Query`/`Region`/`Filter` 三重冲突，再定位并断言三者被放宽、
  `Prefs.ActiveGroup == "PROXY"`、`LocatedGroup` 与 `LocateSeq` 正常推进。
- `page_connections_actions_test.go` 的连接页右键定位用例同样先写入冲突偏好，
  断言 `LocatedGroup`、`LocateSeq`、三项筛选与 `ActiveGroup`，再检查路由切到
  `/proxies`。

## 视图状态与不变量（US6 直接使用）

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
  filter      string      搜索框文本（Shell 字段，与 app 的 Prefs.Query 同步）

App
  allGroups   []GroupView  未过滤的唯一数据源；活动组回退按它解析
  uistatePath string       空表示测试/预览不写偏好
```

- 新 UI 只读 `Groups/Regions/Chain/Prefs/Testing`，**不读 `Rows`/`Filter`**。
- `nav` 不进快照、不持久化；定位会清空 `nav`（重新确定入口组）。
- 定位放宽筛选只改内存；`SetProxyFilter` 等 setter 才会写 `ui_state.json`。
- 快照偏好中的 `ActiveGroup` 在组列表非空时**总是实际生效组**，不再保留
  不存在的名字；原始持久化值仍在文件里。

## 当前快照契约（US6 直接使用）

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
  Rows/Filter   旧页面兼容镜像（UI 已不再读取）
```

- **本切片没有新增快照字段**；定位与视图记忆全部复用既有字段。
- `Prefs.ActiveGroup` 的语义比之前更紧：组列表非空时它一定存在于 `Groups`。
  若后续需要「记住子组」或「组暂缺时不回退」，要重新设计而不是改回退点。
- `EnterProxyGroup` 与 `SetProxyActiveGroup` 都改 `Prefs.ActiveGroup`，差别只在
  是否调用 `saveProxiesUIState`；`LocateProxyGroup` 也不持久化。

## 关键决策 / 与原文的偏差

1. **筛选放宽放在 app 层，且不持久化**：视图层已有 `syncLocateState` 骨架，
   但筛选属于业务偏好，在绘制期间改它会让「谁写状态」更模糊。`LocateProxyGroup`
   一次清三项，UI 只清搜索框文本与导航栈。不写回文件是为了不替用户丢弃
   筛选选择（FR-017 要求恢复上次筛选）。
2. **组栏高亮必须叠加在选中态之上**：定位必然把目标组设为活动组，而
   `drawRailRow` 的 `switch` 中 `active` 先于 `highlighted`。只保留原分支的话
   组栏高亮永远不可见；现在统一在底色之后补一圈 `AccentBorder` 描边。
3. **标题定位用「强调色 + 已定位徽标」**：测试渲染器没有取色 API，纯颜色变化
   无法断言；徽标同时满足契约 §6「颜色不是唯一信息载体」，读屏器也能读到
   「已定位」。徽标与高亮共用同一个 2 秒窗口，不额外引入计时器。
4. **活动组回退放在 `rebuildProxies`，不在加载时**：`SetDataDir` 时还没有组
   列表，无法判断存在性。回退只改内存 `Prefs`，不写回文件，因此持久化的
   原始选择一直保留；配置切回含该组的订阅时仍能恢复。
5. **不新增快照字段**：`LocatedGroup`/`LocateSeq`/`Prefs` 已足够；标题高亮
   完全由 `Shell.locate` + 现有 `LocateSeq` 派生。
6. **损坏偏好用例串行**：`slog.SetDefault` 是进程级状态，并行用例会竞争。
   修法是最小化的（仅这两个用例去掉 `t.Parallel`），没有给生产代码加锁。
7. **US4 导航分工保持**：重启仍回到持久化入口组，不会恢复子组；如果将来要
   「重启恢复到上次所在组（含子组）」，需要把 `nav` 纳入持久化并单独设计，
   不能直接把 `EnterProxyGroup` 改成写偏好。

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

- 第一次 `go test -race ./internal/...` 在 `internal/config/uistate` 报数据竞争：
  `TestLoad_CorruptJSON_...` 替换全局 `slog` 处理器，而新增的损坏 proxies 用例
  同时写日志。将两个损坏用例改为串行后复跑通过；生产代码未改。
- 本切片没有重测帧预算：改动集中在定位一次性动作与组栏/标题绘制，未触及
  网格虚拟化。T054/T055 仍需按 quickstart 记录 74/11 与 500/50 帧数据，并
  建议补「11 组 × 74 成员」的现网形状。
- `go build` 仍会在 stderr 打一条 `writing stat cache` 警告，退出码为 0。

## 未完成 / 下一章（Phase 8 US6，T047–T049 + Phase 9）

目标：900×600 与内容宽 < 760 时可用；五类空态/错误态各有说明与动作。

建议顺序：

1. **T047** `internal/ui/page_proxies_rail.go` 与 `page_proxies_grid.go`：
   内容宽 < 760 隐藏组栏，工作台头部改为组选择下拉。注意头部现在比 US4 多了
   「返回 + 面包屑 + 已定位徽标 + 类型徽标 + 只读说明 + 测速按钮」，窄窗下要
   重新排布，别让标题列被压到 0；`proxiesColumns`/`proxiesCardWidth` 的
   下限 184 与 2 列规则也要覆盖。可用 `proxiesGridWidth` 或父容器实测宽度
   判断 `< 760`。
2. **T048** `page_proxies_nodes.go`：`proxiesEmpty` 已有启动中 / 失败 /
   搜索无结果 / 无订阅 / 已导入未运行五个分支，`proxiesGridEmpty` 已有
   搜索、地区/状态筛选、组为空三类；本任务重点是按新双栏布局复核文案与
   可执行入口（无订阅 → 导入、失败 → 重启内核/查看日志、筛选无结果 →
   清除筛选），并确认「组为空」与服务信息类节点不混淆。
3. **T049** `page_proxies_test.go`：900×600 全流程、窄窗折叠、五类空态与
   组为空的视图测试。现有 `proxiesTester` 支持任意宽高；窄窗断言用
   `tt.Find`/`Texts` 而不是取色。
4. **Phase 9**：T050 键盘、T051 删除旧 `ProxyRow/Rows`/`flattenGroups`/
   `filterGroups`/`collapsedNodes`/`expanded`、T052 预览、T053 文档、T054/T055
   完整门禁与 quickstart。注意：
   - T051 删除 `Rows`/`Filter` 后，`LocateProxyGroup` 里 `len(a.allGroups)==0`
     的兼容分支（写 `s.Proxies.Filter`）也要一起清理；
   - T051 删除 `filterGroups` 前确认 `snapshot_groups.go` 的新过滤路径不依赖它；
   - 键盘任务要把「组栏上下键」与已有的 `ListState` 键盘行为对齐，避免双份
     处理。

注意事项：

- US6 会继续改 `page_proxies*.go`；保留 `EnterProxyGroup`（会话内）与
  `SetProxyActiveGroup`（持久化）的分工，别把定位或进入子组改成持久化。
- 标题在窄窗下多了徽标，`headTitle` 的 `MaxWidth(420)` 与徽标数量要一起
  重新算；`proxiesBreadcrumbSep` 仍是 `" › "`。
- 定位高亮的 2 秒计时用 `c.After(2*time.Second)`，不要改成轮询；测试推进
  用 `tt.Advance`。
- 夹具仍是手工构造、不经过 app 过滤：UI 测试要制造筛选时用 app setter
  （`SetProxyQuery`/`SetProxyRegion`/`SetProxyFilter`），否则
  `NewWithState` 的 `allGroups` 会与快照一起被改掉。
- `ui_state.json` 不在仓库内；`NewWithState` 不会写偏好（`uistatePath` 为空）。
- `locales/catalog_gen.go` 是生成物，不要手改；新增文案后跑
  `go tool mygo generate`。

## 恢复方式

1. 读 `specs/004-proxies-master-detail/tasks.md` Phase 8–9、`plan.md` 的
   Source Code 布局、`contracts/proxies-ui.md` 的布局/可达性两节与
   `quickstart.md`。
2. 先跑基线：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app \
     ./internal/config/uistate ./internal/ui
   ```
3. 从 T047 开始；每完成一个任务跑 `go test ./internal/ui -run Proxies`，
   故事结束再跑 `go test ./...`、`go test -race ./internal/...` 与
   `golangci-lint run ./...`。
4. 提交前 `export GOCACHE=/tmp/myclash-go-cache`（pre-commit 会跑 `go build`）。

## 工作区注意

- 夹具仍只有 `internal/app/testdata/proxies_large.yaml`（11 组/74 节点，脱敏）。
  UI 测试用 `proxiesScaleSnapshot`（US1）、`proxiesRichSnapshot`（US2）、
  `proxiesDelaySnapshot`（US3）、只读/嵌套/循环三个夹具（US4），本切片新增的
  定位用例直接用 `proxiesScaleSnapshot(30, 210)`。
- **可达性**：`tt.Access(name)` 按可访问名精确匹配；带 Label 的按钮是叶子，
  其子元素不会出现在可达性树里。`tt.Find` 能拿到按钮/卡片的矩形。
- **滚动测试**：`shell.proxies.grids[组名].ScrollTo(row, mygoui.Start)` 后
  再 `tt.Frame()`，用 `Visible()` 断言首行；组栏用
  `shell.proxies.rail.ScrollTo(idx, Center)` + `Visible()`。定位用例里断言
  组栏 `Visible()` 覆盖目标下标即可，不要假设具体的首行号。
- `tt.Find` 只返回第一个匹配，`tt.Texts()`/`HasText` 会包含读屏名：组栏会显示
  组的当前成员与全部组名，嵌套组卡片的名字必然与组栏重名，所以卡片定位用
  读屏名（`nestedCardA11y`）而不是裸名字。
- 控件点击建议用读屏名（「排序」「筛选」「搜索范围」「全部测速」「进入组」
  「返回」），避免「全部/全部地区」这类可见文字重名。
- UI 测试若启动真实测速（会从后台 goroutine publish），app 的 16ms 定时器可能
  与 `tt.Frame()` 并发提交；`NewWithState` 深拷贝成员切片，快照只读安全，
  但断言前仍要 `FlushForTest()` + 轮询。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`。
- `.agents/worktrees/exp-tray-popover` 是另一份实验工作树，不要在其中改动。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `a6ae7ca feat(ui/proxies)` | 定位放宽筛选与不持久化、组栏描边高亮、标题强调色 + 已定位徽标、`uistate.ResolveActiveGroup` 与 `rebuildProxies` 活动组回退、五项偏好重启恢复/组消失/损坏回退/规则与连接定位测试、`proxiesLocated` 文案与生成物、uistate 损坏用例串行化 |
| `docs(specs)` | tasks 勾选 T043–T046 与本进度文档 |
