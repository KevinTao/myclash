# Phase 0 Research：运行态观测（连接 + 规则 + 日志）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-14

本文件记录本切片的技术调研结论、接口实测依据与备选方案取舍。所有决策直接约束 `data-model.md` 与 `tasks.md`。

---

## R1. 连接明细拉取、速率差分、排序稳定性与已关闭归档

**Decision**: 扩展 `internal/mihomo/client/connections.go`，在保留轻量汇总方法 `Connections(ctx)` 的基础上新增：
- `ConnectionsDetail(ctx) (ConnectionSnapshot, error)`：解析内核 `GET /connections` 返回的 `downloadTotal`、`uploadTotal`、`memory` 与 `connections[]`（对应 mihomo `statistic.TrackerInfo` 与 `constant.Metadata`）；
- `CloseConnection(ctx, id string) error`：调用 `DELETE /connections/{id}`；
- `CloseAllConnections(ctx) error`：调用 `DELETE /connections`。

应用层采样、统计口径、关闭归档与排序策略：
1. **唯一统计源与周期解耦**：
   - `internal/app/traffic.go` 的 1s 轻量轮询专责驱动首页 60 秒折线图与 60 分钟柱状图（写入 `Snapshot.Traffic`）；未在 `/connections` 页时也可附带刷新 `Snapshot.Conns.Stats` 的基础数值；
   - 当界面处于 `/connections` 路由时（由 `Shell.Navigate` 通知 `App.SetConnectionsActive(true)`），启动 500ms 固定周期（单飞防重入，上次未结束不重叠）拉取 `ConnectionsDetail`：根据相邻两次快照同一 `ID` 的 `Upload`/`Download` 累计字节差除以实际间隔 `dt` 计算瞬时速率 `UpSpeed`/`DownSpeed`（钳制 `>= 0`）；同时**连接页激活期间以 500ms 明细采集作为 `Snapshot.Conns.Stats` 的唯一权威写入口**（此时 `traffic.go` 不覆写 `Snapshot.Conns.Stats`），确保 `Stats`（全局上行速率、下行速率、活动连接总数、内核内存占用）不受搜索词或已关闭视图切换影响。
2. **乐观关闭与失败恢复**：
   - 用户触发 `CloseConnection(id)` 或 `CloseAllConnections()`（固定作用于全部活动连接，不受搜索过滤限制）时，立即在内存中执行乐观移除并同步将条目归档至 `closedConns`、调用 `publish`，保障 ≤ 200ms 界面反馈；随后后台短超时调用 `DELETE` 接口，若返回失败则回滚恢复原连接并在 `Snapshot.Conns.Error` 给出非阻塞重试条。
3. **已关闭连接归档边界**：
   - 仅在 `/connections` 激活观测期间比对上一拍与当前拍 `ID` 差集自动归档自然结束的连接，加上应用生命周期内主动关闭（手动关闭或 `auto_close_connection`）触发的归档；统一进入上限 500 条的 `closedConns` 环形队列（新关在前，超出淘汰最早一条），归档时 `ClosedAt = now`、`UpSpeed = 0`、`DownSpeed = 0` 并保留最终累计流量。
4. **严格稳定默认排序**：
   - 实测 mihomo `/connections` 遍历内部 `xsync.Map`，每次返回顺序不保证稳定；因此 **`default` 排序严禁依赖内核切片返回序**：
     - 活动视图 `default`：按 `StartTime` 降序，其次 `ID` 字典序升序；
     - 已关闭视图 `default`：按 `ClosedAt` 降序，其次 `StartTime` 降序与 `ID` 字典序升序；
     - 已关闭视图选择 `dlSpeed` / `ulSpeed` 时，因已关闭连接速率均归零，回退按 `DownloadTotal` / `UploadTotal` 降序（再按 `ClosedAt` / `StartTime` / `ID` 兜底）。

**Resolution**: 采用激活门控 500ms HTTP over Unix socket 采样 + 单一 `Conns.Stats` 写入口 + 乐观关闭回滚 + 全稳定确定性排序。

---

## R2. 分流规则与规则集（Rule Providers）真实内核语义与刷新策略

**Decision**: 新增 `internal/mihomo/client/rules.go`，基于已查验的 mihomo `v1.19.33` `hub/route` 实现：
- `Rules(ctx) ([]RuleRaw, error)`：请求 `GET /rules`，解析 `type`、`payload`、`proxy`、`size` 及可选 `extra`。**实测内核语义**：mihomo 仅对 `GEOIP` / `GEOSITE` 等内建集合规则填充 `size >= 0`，`RULE-SET` 与常规单条规则均返回 `-1`；应用层与 UI 对 `< 0` 统一渲染为 `—`。规则列表严格保持 1-based 原下标 `Index`，搜索筛选不改序号。
- `RuleProviders(ctx) (map[string]RuleProviderRaw, error)`：请求 `GET /providers/rules`，解析 `name`、`type`、`behavior`、`format`、`ruleCount`、`vehicleType`、`updatedAt`。**实测内核语义**：`vehicleType` 可能为 `HTTP`、`File`、`Inline` 或 `Compatible`，且 `Inline` 规则集的 `format` 可为空、`updatedAt` 可为零值；设置 `CanUpdate = (Vehicle == "HTTP" || Vehicle == "File")`，空格式或零时间展示 `—`。
- `UpdateRuleProvider(ctx, name string) error`：请求 `PUT /providers/rules/{name}`。

应用层同步与容错策略：
1. 内核就绪（`PhaseReady`）及配置切换后自动刷新规则与规则集，同步写 `Snapshot.Rules.Total` 与 `Snapshot.Home.RulesCount`，并在 `page_home.go` 首屏状态胶囊区渲染规则条数以落实两页一致性（完整多卡片式 `HM-07` 信息卡归后续 Dashboard 切片）。
2. 单个更新成功后立即重新拉取一次 `/providers/rules` 与 `/rules`；「全部更新」自动跳过不可更新项（`Inline`/`Compatible`），受限并发执行各可更新项并隔离单个错误至 `LastError`，待**全部更新尝试全部结束后统一重新拉取一次**规则集与规则列表，避免中途多次刷新导致画面闪烁。
3. 就绪态下拉取 `/rules` 或 `/connections` 失败时，保留上一次有效切片（过期数据）并在视图中显示 `Error` 重试提示条。

**Resolution**: 严格按 mihomo `v1.19.33` 实际 JSON 字段与 `Inline` 语义建模，全部更新采用结束统一单次刷新。

---

## R3. 内核日志实时流（断线重连 + 错保）、双端全脱敏与应用日志尾载

**Decision**:
1. **内核日志流（`internal/mihomo/client/logs.go`）**：通过 `GET /logs?level=debug&format=structured`（兼顾回退 `{type, payload}`）流式消费。实测 `format=structured` 输出的警告级别字符串为 `"warn"`，在接入应用前统一映射为 `"warning"`。流式方法使用无总 `Timeout`（仅保留拨号与响应头超时）的专用 `http.Client`，受调用方 `context.Context` 取消控制。**测试约束**：单元测试 `logs_test.go` 验证「流存活期不受默认 REST 短超时截断」时，通过可注入短客户端超时配置（如 `20ms` 超时 vs `60ms` 持续流，零真实 5s 等待）测试，严禁使用 `time.Sleep(5s)`。
2. **断线重连、批处理、错保淘汰与「暂停+清空」**：
   - 若内核仍处于 `PhaseReady` 而 `/logs` 流意外 EOF 或报错，后台以指数退避（`200ms → 500ms → 1s → 2s → 5s` 上限）自动重连，每次重连或内核重启/`ActivateProfile` 重新进入 `PhaseReady` 时干净重建流；连续重连失败时写入 `LogsVM.StreamError` 提示用户并提供手动重连按钮；
   - 维护 5,000 行环形缓冲 `CoreRing` 与 `AppRing`；满 5,000 行写入新条目前优先从最早下标删除第一条 `Level != error`；若全为 `error` 达到 5,000 条极端风暴，则按 FIFO 淘汰最早一条 `error` 并累计 `DroppedErr` 在界面提示；
   - 200ms 批量节流发布 `Snapshot.Logs`；当 `Paused == true` 时冻结视图列表并停用 `FollowEnd`；若暂停期间执行 `ClearLogs`，则清空当前来源缓冲区并保持 `Paused == true`，待点击「继续」后展现新到达日志。
3. **双链路统一脱敏（`internal/core/logger`）与日志文件尾载**：
   - 抽出包级 `logger.Sanitize(s string) string`，覆写全部 4 类敏感模式：
     1. URL query 参数：`token`、`key`、`secret`、`password`、`auth`、`sig`（`?` 或 `&` 开头，大小写不敏感）；
     2. URL `userinfo`：`scheme://user:pass@host` → `scheme://***@host`；
     3. 订阅/接口 URL 路径中的高熵令牌或分段凭据（如 `/sub/<token>`、`/link/<secret>`、`/api/.../<long_token>` 等常见机场订阅凭据路径段）；
     4. HTTP `Authorization:` 头及结构化 YAML/JSON 键 `password`、`secret`、`token`、`uuid`、`private-key`；
   - **关键规定**：不仅 `internal/core/logger` 写 `AppRing` 与磁盘文件前调用 `Sanitize`，`internal/app/usecase_logs.go` 在将 `StreamLogs` 行写入 `CoreRing` 前**也必须统一调用 `logger.Sanitize`**；剪贴板复制同样经过脱敏；
   - `logger.New` 初始化时从 `<AppData>/logs/myclash.log` 尾部读取最多最近 5,000 行装入 `AppRing`（支持跨重启回溯历史应用日志，对齐 `LG-03`），随后实时追加运行态事件并按 `5 MiB` 轮转为 `myclash.log.1`（目录 `0700`、文件 `0600`）；
   - 在 `main.go`、`importer.go`、`usecase_profile_update.go`、`usecase_profile_edit.go`、`usecase_profiles.go`、`usecase_sysproxy.go`、`engine.go` 补齐关键业务事件的 `slog` 埋点。

**Resolution**: 内核流 + 应用日志双链路共走 `logger.Sanitize`，`AppRing` 启动预载磁盘尾部 5,000 行，流断开自动退避重连，无墙钟 5s 睡眠测试。

---

## R4. 界面状态持久化（`ui_state.json`）与 7 默认列 / 13 全列定制

**Decision**: 新增 `internal/config/uistate` 子包读写 `<AppData>/ui_state.json`：
- 经 `store.WriteFileAtomic` 原子写入（`0600` + `.bak`），读取先解析为原始 map 保留未知 JSON 键；
- 统一全量 13 列与 **默认 7 可见列**（`host`、`process`、`rule`、`chains`、`dlSpeed`、`ulSpeed`、`time`），其余 6 列（`type`、`src`、`dst`、`dstPort`、`dlTotal`、`ulTotal`）默认隐藏；
- 双层防全隐藏保护：UI 层在当前仅剩 1 列可见时禁用取消勾选按钮；文件加载层 `Normalize` 在过滤未知/重复列、末尾追加版本新列后，若检测到全 `false` 则强制第一列（默认 `host`）置 `Visible = true`；JSON 损坏时记录警告并回退 `Default()`（保留损坏文件至下次用户保存）；
- 列序重排采用列管理弹窗中的「上移 / 下移」按钮（相对 `CN-03` 拖拽排序为有意识的键盘无障碍与可测性替代决策）。

---

## R5. 链路变化自动关闭连接（`CN-06`）

**Decision**: `internal/config/verge/model.go` 新增 `AutoCloseConnection *bool`（`yaml:"auto_close_connection,omitempty"`）与 `ShouldAutoCloseConnection() bool`（`nil` 等价 `true`）。
- 在 `SelectProxy`、`SetMode`、`ActivateProfile`、`ApplySysproxy` 4 个成功路径调用 `a.maybeAutoCloseConnections(reason)`（开启时用 2 秒超时执行 `CloseAllConnections`，失败仅 `slog.Warn` 脱敏记录不阻断或回滚原切换）；
- **对 `ActivateProfile` 与底层连接行为的实测与边界结论**：经查验 `mihomo/hub/executor/executor.go:84-123`，`embed.Engine.Start` 调用 `executor.ApplyConfig(parsed, true)`（`force=true` 会执行 `updateListeners`、`tunnel.OnSuspend/OnRunning` 与 `resolver.ResetConnection`）。因此当 `auto_close_connection == false` 时，应用层在全部 4 类动作均做到 **0 次主动调用 `CloseAllConnections`**（节点/模式/系统代理场景下底层活动连接 100% 保留；配置切换场景则同步增加集成验证标定 `embed` 重载后底层连接实际行为，不在规格中做未验证夸大宣称）。

---

## R6. 跨页定位收敛至快照、`80ms` 搜索防抖与外部能力测试 Seam

**Decision**:
1. **跨页定位收口（Constitution II 边界）**：
   - 将 `LocatedGroup string` 与 `LocateSeq uint64` 收敛进 `Snapshot.Proxies`（新增 `App.LocateProxyGroup(target string) bool`，解析命中用户策略组后清空代理页 `Filter`、递增 `LocateSeq`、发布快照；未命中或内置策略发布非阻塞通知提示并返回 `false`）；
   - `page_proxies.go` 沿用已有 `expanded` 映射处理 `LocateSeq` 变更事件（自动展开 `LocatedGroup`、调用 `proxyList.ScrollTo` 居中或顶对齐并展示持续 2 秒的 `locatedUntil` 高亮），`plan.md` 对既有 `expanded`/`scroll` UI 局部控件状态作受控例外记录；
   - `FR-007` / `FR-013` / `FR-018` 搜索框统一使用 `80ms` 输入防抖（确保输入停顿后 ≤ 100ms 生效）。
2. **重启内核与测试 Seam（SC-008 无权限可测性）**：
   - 新增 `App.RestartKernel()` 用例复用当前激活配置重新拉起内核（供 `PhaseFailed`/`PhaseStopped` 空态「重启内核」按钮使用）；
   - 在 `App` 注入 `openPath func(string) error`（默认调用 `mygo.Shell` / 平台打开）与 `writeClipboard func(string) error`（默认调用 `mygo.Clipboard`，经 `logger.Sanitize` 脱敏），并对外暴露 `OpenLogDir()` 与 `CopyText(text)`，使 `app` 与 `ui.NewTester` 无窗口测试可在零系统权限、零窗口环境下替换 fake 100% 验证。
