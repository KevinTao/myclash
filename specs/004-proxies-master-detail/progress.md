# 实施进度与交接（004 代理页双栏工作台）

**更新**：2026-11-16
**分支**：`main`
**最近代码提交**：`0120f47 feat(ui/proxies): 实现双栏工作台数据层与偏好基座`
**任务状态**：`tasks.md` 16/55 已勾选（Phase 1 Setup T001–T005、Phase 2 Foundational T006–T016 完成；US1–US6 与 Polish 未开始）

## 本切片范围

- 只做 Setup + Foundational，对应计划中的 **Checkpoint**：
  `go test ./internal/app ./internal/config/uistate` 全绿，可开始任一用户故事。
- **没有改代理页 UI 结构**：页面仍是旧的单列虚拟化列表，通过兼容字段
  `Proxies.Rows` / `Proxies.Filter` 正常渲染；新数据层已接入
  `applyGroups → buildProxiesView`，所以旧页面也会跟随新的排序/筛选结果。
- 下一章从 **Phase 3 / US1（T017–T024）** 开始。

## 已完成

### Phase 1 Setup

- `internal/app/testdata/proxies_large.yaml`
  - 11 个组（10 个 `select` + 1 个 `url-test`）、74 个节点、29 个地区、
    3 种协议（hy2 9 / anytls 7 / trojan 58）、3 层嵌套
    （`🤖 AI 服务 → 🔰 节点选择 → ♻️ 自动选择 → 🇭🇰 香港 01`）。
  - 服务器全部使用 RFC 5737 文档地址（192.0.2/198.51.100/203.0.113），
    SNI 固定 `example.invalid`，口令固定 `fixture-password-NN`；测试
    `TestLargeFixtureShape` 会强制校验，防止真实订阅数据入库。
- `internal/app/proxies_fixture_test.go`
  - 夹具加载与形状断言、脱敏断言、最大嵌套深度计算、`groupViews` 统计、
    `buildProxiesView` 三层链路与去重总数断言。
- `internal/ui/theme/theme.go`
  - 新增 `ProxiesRailWidth=248`、`ProxiesGroupRowHeight=44`、
    `ProxiesHeaderHeight=64`、`ProxiesCardMinWidth=200`、
    `ProxiesCardGap=10`、`ProxiesCardDetailedHeight=60`、
    `ProxiesCardCompactHeight=36`。
- `internal/ui/icons/icons.go`
  - 新增 16×16 / currentColor 的组类型图标：`GroupSelect`、`GroupAuto`、
    `GroupFallback`、`GroupBalance`、`GroupRelay`。
- `locales/en.json`、`locales/zh-Hans.json`、`locales/catalog_gen.go`
  - 新增 16 个键：排序四项、密度两项、筛选四项、只读说明、地区未标注、
    协议占位、组为空、搜索作用域；已运行 `go tool mygo generate` 刷新生成物。

### Phase 2 Foundational

- `internal/app/snapshot.go`
  - `RegionRef{Code,Label,Flag}`；`NodeView` 增加 `Protocol`、`Region`；
    `GroupView` 增加 `Selectable`、`Stats`、`MatchCount`。
  - 新增 `GroupStats`、`RegionFacet`、`ChainStep`、`ChainView`
    （含 `Truncated`）、`ProxiesPrefs`、`TestProgress`。
  - `ProxiesView` 增加 `Regions`、`Prefs`、`Chain`、`Testing`；`Groups`
    语义改为“全部组，成员已排序/筛选”；`Total/Online` 改为全局唯一节点口径。
  - 旧 `ProxyRow/Rows` 保留为兼容层，任务 T051 删除。
- `internal/app/snapshot_proxies.go`（新）
  - `protocolShort`：Hysteria2→hy2、Trojan→trojan、AnyTLS→anytls、
    Shadowsocks→ss、Vmess/Vless/Tuic→短标签；未知类型保留原文。
  - `parseRegion`：开头双 Regional Indicator → ISO/中文名/旗帜；否则按
    **长关键词优先** 的关键词表匹配（先“印度尼西亚”后“印度”）；失败归
    `未标注`。“家宽 / TR / IEPL / BGP / 流媒体”不识别为地区。
  - `regionFacets`：按 Count 降序、Label 自然序；Count 之和等于该组成员数。
  - `sortNodes`：default / delay / name / region；delay 分三档
    （已测可用升序 → 未测 → 不可用），档内自然序；数字段按数值比较。
  - `filterNodes`：all / available（可用且已测）/ untested（可用未测）/
    attention（不可用或 >300ms）；搜索匹配名称、协议、地区名、地区代码；
    组名命中时整组命中。订阅信息类名称（如“剩余流量：X GB”）不做特殊处理。
  - `buildChain`：沿 `Now` 下钻，组层上限 8；循环置 `Loop`，超深置
    `Truncated`，`Depth` 为经过的组层数。
- `internal/app/snapshot_groups.go`
  - `summarizeGroup`：Total / Available / Untested / Attention / AverageDelay，
    始终基于完整成员。
  - `buildProxiesView`：活动组回退、地区统计、链路、成员过滤/排序、
    `MatchCount`、唯一节点 Total/Online/AverageDelay。
  - `compatRows`：把新视图重新扁平化为旧 `ProxyRow`，供旧页面过渡。
  - 旧 `filterGroups` / `summarizeGroups` 仍在（仅测试与兼容使用），
    `flattenGroups` 已删除；T051 统一清掉剩余旧模型与 UI 折叠逻辑。
- `internal/config/uistate/model.go` / `store.go`
  - 新增 `ProxiesState{ActiveGroup,Sort,Density,Filter,Scope}` 与枚举常量/
    校验/回退；`proxies` 段内未知字段通过自定义 JSON 方法保留。
  - `Default()` 带默认代理偏好；`Save/Load` 同时维护 `connections` 与
    `proxies`，沿用原子写（`0600` + `.bak`）。
- `internal/app/usecase_proxies.go`（新）
  - `SetProxyQuery`、`SetProxyScope`、`SetProxySort`、`SetProxyDensity`、
    `SetProxyFilter`、`SetProxyActiveGroup`，以及内存筛选
    `SetProxyRegion`（T027 使用）。
  - Sort/Density/Filter/Scope/ActiveGroup 变更后读改写 `ui_state.json`，
    保留连接偏好、顶层未知键与 `proxies` 段内未知键；Query/Region 不落盘。
  - `SetFilter` 保留为 `SetProxyQuery` 兼容壳。
- `internal/app/engine.go`
  - `applyGroups` 改为 `a.allGroups → a.rebuildProxies(s)`。
  - `groupViews` 填充 `Protocol`、`Region`、`Selectable`、`Stats`。
  - `SelectProxy` 增加只读组拦截：`!Selectable` 时发一条 `info` 通知并直接
    返回，**不调用内核**；组不存在时保持旧行为。
- `internal/app/usecase_delay.go`
  - 适配新快照：测速标记改为 `testingRows`（按 `组\x00节点`），
    重建后仍能显示“测速中”；`groupNodes` 从 `allGroups` 取完整成员
    （不受搜索/筛选影响）。去重与结果扇出仍留给 US3（T033/T034）。
- `internal/app/usecase_rules.go`
  - `LocateProxyGroup` 清空 `Prefs.Query` 并走 `rebuildProxies`，不再直接
    拼 `Rows`。

### 新增/更新的测试

- `internal/app/snapshot_proxies_test.go`：协议映射、地区解析、地区 facet、
  四种排序与自然序、四种筛选、搜索叠加、地区筛选、订阅信息节点、
  `buildProxiesView` 回退/统计/命中数/唯一节点、链路 3 层/循环/超深。
- `internal/app/proxies_fixture_test.go`：大夹具形状与脱敏、嵌套深度、
  三层链路、唯一节点总数。
- `internal/app/usecase_proxies_test.go`：偏好持久化与未知字段保留、
  非法值回退、活动组缺失回退、本组/全部作用域、地区筛选、选择不被过滤。
- `internal/app/engine_test.go`：`Protocol/Region/Selectable/Stats` 填充、
  只读组零内核请求（并发计数假客户端）。
- `internal/config/uistate/uistate_test.go`：默认值、非法枚举、往返、
  `proxies` 段缺失、段内未知字段、连接偏好不被覆盖。

## 当前快照契约（下一章直接使用）

```text
Snapshot.Proxies
  Groups        []GroupView   全部组；组顺序=内核顺序（不按 Sort 排组）
                              每个组的 Nodes 已按 Prefs 过滤并排序
                              Groups 永不因过滤删除
  Regions       []RegionFacet 活动组的地区计数（基于未过滤成员）
  Prefs         ProxiesPrefs  ActiveGroup/Sort/Density/Filter/Scope/Query/Region
  Chain         ChainView     Steps（组层+末端节点）、Terminal、Depth、Loop、Truncated
  Testing       TestProgress  US3 接管前保持零值
  ActiveGroup   实际生效组（偏好不存在时回退首组）
  ActiveNode    活动组 Now；ActiveDelay/ActiveAvailable 取链路末端
  Total/Online  全局唯一具体节点去重后的总数/可用数（嵌套组不计）
  Rows/Filter   旧页面兼容镜像；T051 删除
```

命令：

| 命令 | 持久化 | 说明 |
|---|---|---|
| `SetProxyQuery(q)` | 否 | 搜索词，`Prefs.Query` |
| `SetProxyRegion(r)` | 否 | 地区名，只过滤活动组；空串清除 |
| `SetProxyScope(s)` | 是 | `group` / `all`，非法回退 `group` |
| `SetProxySort(s)` | 是 | `default`/`delay`/`name`/`region` |
| `SetProxyDensity(d)` | 是 | `detailed`/`compact` |
| `SetProxyFilter(f)` | 是 | `all`/`available`/`untested`/`attention` |
| `SetProxyActiveGroup(g)` | 是 | 组不存在时写入空串，视图回退首组 |

筛选语义要点：

- `group` 作用域只过滤活动组，其他组保留完整成员（首页快捷控制不受影响）。
- `all` 作用域过滤所有组；无命中的组保留但 `Nodes` 为空，并用
  `MatchCount` 标注命中数。
- 地区筛选只作用于活动组；`Regions` 始终基于未过滤成员，切换地区不会
  让筛选条自身缩水。
- `Stats` 永远基于未过滤成员；排序/筛选不改变 `Now`，也不删除组。

## 验证结果

环境：macOS arm64；`go1.27.4`（mise 的 1.27.3 语义兼容）；GOCACHE 使用
`/tmp/myclash-go-cache`（默认缓存目录在沙箱内不可写）。

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -count=1          # 功能包 PASS；UI 帧预算见下
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app ./internal/config/uistate  # PASS
GOCACHE=/tmp/myclash-go-cache go vet ./...                    # PASS
GOCACHE=/tmp/myclash-go-cache go vet -tags mygo_noinspector ./...  # PASS
GOCACHE=/tmp/myclash-go-cache GOLANGCI_LINT_CACHE=/tmp/golangci-cache golangci-lint run ./...  # 0 issues
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root ./internal  # PASS
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root .           # PASS
gofmt -l .                                                    # 无输出
GOCACHE=/tmp/myclash-go-cache go test -cover ./internal/app ./internal/config/uistate
# app 84.9%，uistate 87.9%
```

**完整套件说明**：19:47 基线 `go test ./...` 全部通过；19:52 在系统
load≈6（同期运行 Trae、Antigravity、浏览器等后台进程）复跑时，仅
`TestProxiesPage_300Nodes_FrameBudget` 报 17.6ms（阈值 16ms），其余全部通过。
该用例直接消费旧 `Proxies.Rows`，不经过本切片新数据层；单独复跑 3 次有 2 次
通过。判断为环境抖动而非本切片回归。T054 需在安静环境复测，并按 T024 为
新双栏网格建立正式基准；不要为了过门禁放宽 16ms 阈值。

**其他**：`waitPhase` 测试助手改为 `waitReadyPhase`（只等 `PhaseReady`），
以满足 `unparam` 门禁；调用点已全部更新。

## 关键决策 / 与原文的偏差

1. **`Selectable` 规则以内核能力 + FR-013 为准**：
   仅 `Selector`、`Fallback` 可选；`URLTest`（自动测速）、`LoadBalance`、
   `Relay` 只读。原 `tasks.md` T015 曾写“load-balance/relay 可选”，与
   mihomo `SelectAble` 实现及 FR-013 冲突，已在 `tasks.md` 修正。
2. **新增内存地区筛选**：`ProxiesPrefs.Region` + `SetProxyRegion`。原契约的
   六个 `SetProxy*` 没有地区筛选状态，但 T027 需要单选地区且“视图不得自行过滤”，
   因此补一个不持久化命令；`data-model.md`、`contracts/proxies-ui.md` 已同步。
3. **`ProxiesPrefs.ActiveGroup`**：活动组既要在快照里显示回退后的值，也要在
   命令层持久化，故在偏好结构中显式保留；`ProxiesView.ActiveGroup` 是回退后的
   实际值。
4. **`GroupView.MatchCount`**：用于“全部作用域下组栏命中数”，避免 UI 自行统计。
5. **`ChainView.Truncated`**：区分“循环”和“超过 8 层截断”，供 T021 显示
   “链路异常”；`Depth` 只数组层。
6. **唯一节点口径**：`Total/Online/AverageDelay` 按名字去重，且嵌套组不计入
   具体节点；与 US3 的“全部测速按唯一节点”口径一致。
7. **旧模型暂留**：`ProxyRow/Rows/Filter`、`filterGroups/summarizeGroups` 和
   UI 的 `expanded/collapsedNodes` 仍在，T051 按计划删除；新代码不要新增依赖。

## 未完成 / 下一章（Phase 3 US1，T017–T024）

目标：左侧一屏列出全部组，右侧单组自适应网格，点击即可选择；链路条常驻。

建议顺序：

1. **T017** `internal/ui/page_proxies.go` 页面骨架：工具条、链路条占位、左右两栏；
   保留模式切换与全部测速入口；删除旧单列列表调用。
2. **T018** `page_proxies_rail.go`：行高 44、类型图标、组名、当前成员、健康条、
   成员数、只读标识；点击 `app.SetProxyActiveGroup`。
3. **T019** `page_proxies_grid.go`：头部高度 64、按
   `cols = clamp(floor((W-20+10)/(200+10)),1,4)` 分行、稳定 Key、只建可视行。
4. **T020** `page_proxies_nodes.go`：名称单行截断、延时胶囊、选中竖条/勾、
   hover、失败态；主体点击 `app.SelectProxy`。
5. **T021** `page_proxies_path.go`：`模式 · 组1 › 组2 › … › 节点 · 延时`，
   末端不可用/未测/链路异常（`Chain.Loop || Chain.Truncated`）。
6. **T022** 活动组状态：读 `snap.Proxies.ActiveGroup`；切组保留各网格滚动位置。
   `SetProxyActiveGroup` 已持久化，无需再写偏好。
7. **T023/T024** 视图与帧预算测试：1180→4 列、900→3 列、11 行进入文本树、
   切组/点击/链路条；74/11 与 500/50 两种夹具 ≤16ms。

注意事项：

- **新 UI 只读 `Groups/Regions/Chain/Prefs`**，不要读 `Rows`（兼容层）。
- 默认活动组目前是 `Groups[0]`，即按组名排序后的第一个组，现网常是
  `♻️ 自动选择`。若希望默认落在可手动选择的组，可在 T018/T022 决定：
  优先 `Selectable` 的第一个组，或直接用偏好（US5 补齐）。
- 目前没有 UI 调用 `SetProxySort/Filter/Scope/Density/Region`；US2 接控件时
  直接调用即可，快照会自动重建。
- 旧页面 `s.filter` 与 `SetFilter` 仍存在；US1 替换页面后不要继续新增旧字段。
- 组件与尺寸：`theme.Proxies*` 已就绪；组类型图标 `icons.Group*` 已就绪；
  文案键已生成（`locales.ProxiesSortDefault()` 等）。

## 恢复方式

1. 读 `specs/004-proxies-master-detail/tasks.md` 的 Phase 3、`plan.md` 的
   Source Code 布局、`contracts/proxies-ui.md` 第 3/4 节。
2. 先跑：
   ```bash
   GOCACHE=/tmp/myclash-go-cache go test ./internal/app ./internal/config/uistate
   ```
   基线应全绿。
3. 从 T017 开始；每完成一个故事跑 `go test ./internal/...`，故事结束时再跑
   `go test -race ./internal/...` 与 `golangci-lint run ./...`。
4. 新增 UI 文件后注意单文件 ≤500 行、`internal/ui` 不出现中文字面量或
   `Hex("#`；文案统一走 `locales`。
5. 修改 `locales/*.json` 后必须 `go tool mygo generate` 并提交生成物。

## 工作区注意

- 本切片的代码与规格文档已提交（见下节）；`ui_state.json` 不在仓库内。
- 夹具 `internal/app/testdata/proxies_large.yaml` 是唯一大配置来源；UI 视图
  测试与 `tools/preview` 需要同形数据时，建议沿用夹具或同形 helper，不要复制
  真实节点名。
- 沙箱内默认 `GOCACHE`/`GOMODCACHE` 不可写，统一加
  `GOCACHE=/tmp/myclash-go-cache`；`golangci-lint` 还需
  `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`，否则会误报 “no go files to analyze”。
- `locales/catalog_gen.go` 是生成物，不要手改。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `0120f47 feat(ui/proxies)` | Setup/Foundational 数据层、夹具、偏好、图标/尺寸/文案 |
| `待提交 docs(specs)` | tasks/data-model/contracts 同步与本进度文档 |
