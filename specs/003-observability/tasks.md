# Tasks: 运行态观测（连接 + 规则 + 日志）

**Input**: `/specs/003-observability/` 下的全部设计文档  
**Prerequisites**: [plan.md](./plan.md)（必需）、[spec.md](./spec.md)（必需）、[research.md](./research.md)、[data-model.md](./data-model.md)、[quickstart.md](./quickstart.md)

**Tests**: 遵循项目质量门禁与宪章 §VI，为每个基础设施子包与用户故事编写**失败先行**的单元测试、无窗口 `ui.NewTester` 测试与性能基准测试（使用可注入 `now`、`logStreamer`、`openPath`、`writeClipboard`、`httptest.NewServer` 与短超时参数，零外部网络、零系统权限、零 5 秒墙钟睡眠）。

**Organization**: 任务按用户故事组织（P1：`US1` 连接页 → `US2` 规则与跨页定位 → `US3` 日志页与应用日志 → `US4` 自动断连；P2：`US5` 列定制与快捷复制），确保每个故事均可独立开发、独立测试与增量交付。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可并行执行（操作互不重叠的文件，且不依赖同批次尚未完成的任务）
- **[Story]**: 所属用户故事编号（`US1`～`US5`）；Phase 1（Setup）、Phase 2（Foundational）与 Phase 8（Polish）不标注故事标签
- 每条任务描述均包含精确仓库文件路径与需要落地的约束细节

## Path Conventions

- 单仓 Go 模块布局：`main.go`、`locales/`、`internal/{config,core,mihomo,app,ui}/`、`tools/preview/`、`docs/`
- 代码红线（F-1～F-8）：所有新增与修改的非生成 `.go` 文件严格 `≤ 500` 行；单函数 `≤ 50` 行、`gocyclo ≤ 12`；包/类型/函数必须具备中文注释（`tools/checkdoc`）；严格保持 `ui → app → {config, core, mihomo}` 单向依赖；不得在 `shell.go`（492 行）、`page_home.go`（483 行）、`usecase_profiles.go`（475 行）、`engine.go`（436 行）直接堆积超出余量的代码。

---

## Phase 1: Setup（共享基础设施与规范登记）

**Purpose**: 落盘 M3 架构决策与规范登记，建立配置开关（`verge.yaml`）、连接列持久化（`internal/config/uistate`）与全链路隐私脱敏轮转日志基础设施（`internal/core/logger`）。

- [X] T001 [P] 编写 M3 运行态观测架构决策记录，新建 `docs/adr/0003-observability-streaming-and-ui-state.md`（记录 `internal/config/uistate` 原子持久化、`internal/core/logger` 4 类脱敏轮转与 5000 行错保缓冲、500ms 激活连接采样、独立无总超时 HTTP `/logs` 流客户端、`usecase_runtime.go`/`shell_observability.go` 拆分设计）
- [X] T002 [P] 按编码规范 F-5 规则同步登记新子包与拆分文件，更新 `docs/02-technical-architecture.md`（§4 补齐 `internal/config/uistate` 与 `internal/core/logger` 职责及 M3 数据流）与 `docs/04-coding-standards.md`（§2.5 文件归属表登记 `uistate`、`logger`、`usecase_runtime.go`、`shell_observability.go`、`page_connections_actions.go` 及观测页文件并标明单文件 `≤ 500` 行约束）
- [X] T003 [P] ⚠️ 先写失败测试并运行确认失败：编辑 `internal/config/verge/model_test.go`（覆盖 `auto_close_connection` 缺省 `nil` 等价 `true`、显式 `false` 保留以及经 `store.MergeYAMLKeepingUnknown` 写回保留全部未知键用例）
- [X] T004 实现 `verge.yaml` 自动断连偏好字段，编辑 `internal/config/verge/model.go`（在 `Config` 新增 `AutoCloseConnection *bool` 标签 `yaml:"auto_close_connection,omitempty"` 与 `ShouldAutoCloseConnection() bool` 方法，缺省 `nil` 返回 `true`；运行 `go test -v ./internal/config/verge/...` 确认 T003 转绿）
- [X] T005 [P] 定义界面偏好模型并先写失败测试，新建 `internal/config/uistate/model.go` 与 `internal/config/uistate/uistate_test.go`（定义 13 个 `ConnColumnID`：`host`、`type`、`rule`、`chains`、`process`、`src`、`dst`、`dstPort`、`dlSpeed`、`ulSpeed`、`dlTotal`、`ulTotal`、`time`；`ColumnPref{ID string, Visible bool}`；**默认 7 列可见** `host`/`process`/`rule`/`chains`/`dlSpeed`/`ulSpeed`/`time`；`ConnSortKey`：`default`/`dlSpeed`/`ulSpeed`；`State{Connections, Unknown}`；编写 `Normalize`/`Load`/`Save` 失败测试覆盖：过滤未知或重复列 ID 并保持合法列顺序、缺失新列按默认位置追加末尾、外部修改致全部 `Visible == false` 时强制第一列（默认 `host`）`Visible = true`、JSON 损坏记录警告并回退 `Default()` 且不立即覆盖坏文件、保留未知字段 `unknown` 与 `0600` + `.bak` 原子写校验）
- [X] T006 实现 `<AppData>/ui_state.json` 原子加载与持久化，新建 `internal/config/uistate/store.go`（通过 `internal/config/store.WriteFileAtomic` 以 `0600` + `.bak` 原子写入，读写保留 `unknown` 未知字段，JSON 损坏时记录警告日志并回退 `Default()`；运行 `go test -v ./internal/config/uistate/...` 确认 T005 转绿）
- [X] T007 [P] 定义全链路隐私脱敏器并先写失败测试，新建 `internal/core/logger/sanitize.go` 与 `internal/core/logger/logger_test.go`（定义包级可复用 `Sanitize(s string) string` 覆盖全部 4 类规则为 `***`：① URL query 参数 `?token=`/`?key=`/`?secret=`/`?password=`/`?auth=`/`?sig=`；② URL `user:pass@` 用户凭据；③ 订阅与接口 URL 路径高熵令牌段如 `/sub/<token>`、`/link/<token>`；④ HTTP `Authorization:` 头及 YAML/JSON `password`/`secret`/`token`/`uuid`/`private-key` 键值；编写脱敏、启动读取 `<AppData>/logs/myclash.log` 尾部最多 `5000` 行预载、5000 行错保淘汰（区分记录 `DroppedNonErrors` 与全 `error` 风暴下 `DroppedErrors`）、`5 MiB` 单文件上限轮转至 `myclash.log.1`、目录 `0700`/文件 `0600` 权限及订阅导出失败测试）
- [X] T008 实现结构化应用日志器与错误保全环形缓冲，新建 `internal/core/logger/logger.go`（实现 `slog.Handler`、容量 `5000` 行的 `AppRing` 缓冲——初始化从 `myclash.log` 尾部预载最多 `5000` 行；满 `5000` 行写入新条目前优先从最早下标删除第一条 `Level != error` 条目计入 `DroppedNonErrors`，全为 `error` 时再按 FIFO 淘汰最早一条计入 `DroppedErrors`——入缓冲与落盘前统一调用 `Sanitize`，单文件 `5 MiB` 上限轮转 `myclash.log.1`，目录 `0700`/文件 `0600`，提供 `Flush`/`Close`/`SnapshotEntries`/`Clear`/`Subscribe`；运行 `go test -v ./internal/core/logger/...` 确认 T007 转绿）

---

## Phase 2: Foundational（内核客户端、快照 ViewModel、测试 Seam 与公共支撑 —— 阻塞所有用户故事）

**Purpose**: 扩展 `internal/mihomo/client` REST/流式接口、声明 `internal/app` 观测与定位快照、补全全局图标/中英文案、在 `App` 注入无权限测试 seam 与 `RestartKernel()`，以及通用表格行回调。

**⚠️ CRITICAL**: 所有用户故事均依赖本阶段提供的数据源、测试 seam 与快照定义，必须先完成 Phase 2 再进入用户故事阶段。

- [X] T009 [P] ⚠️ 先写失败测试并运行确认失败：扩展 `internal/mihomo/client/connections_test.go`（使用 `httptest.NewServer` 覆盖 `GET /connections` 连接明细与元数据解析、`DELETE /connections/{id}` 单条关闭、`DELETE /connections` 全部关闭以及非 2xx 响应错误分类）
- [X] T010 [P] ⚠️ 先写失败测试并运行确认失败：新建 `internal/mihomo/client/rules_test.go`（使用 `httptest.NewServer` 按真实 mihomo `v1.19.33` 语义覆盖：`GET /rules` 含 `GEOIP`/`GEOSITE` 的 `size >= 0` 与 `RULE-SET`/单规则的 `-1`、`GET /providers/rules` 含 `HTTP`/`File`/`Inline`/`Compatible` 与 `Inline` 空 `format`/零值 `updatedAt`、以及 `PUT /providers/rules/{name}` 成功及错误响应）
- [X] T011 [P] ⚠️ 先写失败测试并运行确认失败：新建 `internal/mihomo/client/logs_test.go`（使用 `httptest.NewServer` 流式推送 `format=structured` 与兼容 `{type,payload}` JSON 行，通过注入短常规请求超时配置（如 `20ms` 超时 vs `60ms` 持续流，**零 5 秒墙钟等待**）验证长流不被短超时中断、`warn` 级别统一归一为 `warning` 以及 `ctx.Done()` 立即终止连接）
- [X] T012 扩展连接明细与关闭客户端，编辑 `internal/mihomo/client/connections.go`（定义 `ConnectionSnapshot`、`ConnectionRaw`、`ConnectionMetadata`，实现 `ConnectionsDetail(ctx)`、`CloseConnection(ctx, id)`、`CloseAllConnections(ctx)`，统一 `errs.Wrap` 错误分类；运行 `go test -v ./internal/mihomo/client/... -run Test.*Connection` 确认 T009 转绿）
- [X] T013 [P] 实现规则与规则集客户端，新建 `internal/mihomo/client/rules.go`（定义 `RuleRaw`、`RuleProviderRaw`，实现 `Rules(ctx)`、`RuleProviders(ctx)`、`UpdateRuleProvider(ctx, name)`；运行 `go test -v ./internal/mihomo/client/... -run Test.*Rule` 确认 T010 转绿）
- [X] T014 [P] 实现独立流式内核日志客户端，新建 `internal/mihomo/client/logs.go`（构造无总 `Timeout` 的流式 `http.Client`（可注入 `Transport`/短头超时选项便于单测），实现 `StreamLogs(ctx, level, onLine)` 消费 `GET /logs?level=debug&format=structured` 并兼容回退 `{type,payload}`，由 `ctx` 控制退出；运行 `go test -v ./internal/mihomo/client/... -run Test.*Log` 确认 T011 转绿）
- [X] T015 [P] 扩展应用快照与定位视图模型，编辑 `internal/app/snapshot.go`、`internal/app/snapshot_groups.go` 并新建 `internal/app/snapshot_observability.go`（在 `Snapshot` 新增 `Home.RulesCount`、`Verge.AutoCloseConnection`、`Conns`（`ConnectionsVM`）、`Rules`（`RulesVM`，含 `Error`）、`Logs`（`LogsVM`，含 `DroppedNonErr`/`DroppedErr`/`StreamError`）；在 `ProxiesView` 新增 `LocatedGroup string` 与 `LocateSeq uint64`；在 `ConnectionItem` 新增预格式化 `MatchedRuleText`/`RuleSnippetText`；在 `RuleProviderItem` 新增 `CanUpdate bool`；确保快照深拷贝只读不可变）
- [X] T016 [P] 补充观测 UI 图标与中英文案并更新译文生成文件，编辑 `internal/ui/icons/icons.go`、`internal/ui/icons/icons_test.go`、`locales/en.json` 与 `locales/zh-Hans.json`（补齐暂停/继续/清空/复制/列管理/目录/重连/上下箭头图标及连接、规则、日志、首页规则数、4 空态动作、失败重试与极端错误丢弃提示文案，运行 `go tool mygo generate` 更新 `locales/catalog_gen.go`）
- [X] T017 挂载 `App` 观测底座、外部测试 Seam 与 `RestartKernel()` 用例，编辑 `internal/app/app.go`、`internal/app/lifecycle.go`、`internal/app/usecase_runtime.go`、`internal/app/engine.go` 与 `internal/ui/widget/table.go`（在 `App` 注册 `uistatePath`、`appLogger`、`logDir`、`openPath func(string) error`、`writeClipboard func(string) error`（默认绑定 `mygo.Shell` 与 `mygo.Clipboard`，提供测试注入方法）与观测控制柄，在 `stopRuntime` 安全停止观测协程/流；在 `usecase_runtime.go` 新增 `RestartKernel()` 与 `onKernelReady(cli)` 并在 `engine.go` 单行挂接，保证 `engine.go ≤ 500` 行；在 `widget.Table` 与 `internal/ui/widget/table_test.go` 增强通用行点击/右键菜单回调且补全 `RestartKernel` 单元测试；依赖 T006、T008、T012、T013、T014、T015）

**Checkpoint**: 客户端、快照模型、脱敏器、外部系统 Seam 与 `RestartKernel` 已就位，可并行或按优先级推进 US1～US5。

---

## Phase 3: User Story 1 - 实时查看、搜索、排序与关闭网络连接 (Priority: P1) 🎯 MVP

**Goal**: 交付 `/connections` 连接观测与管控 MVP：全球唯一口径 4 统计卡、500ms 激活单飞采样、500 条已关闭归档及「清空已关闭」、80ms 防抖搜索与确定性排序（`StartTime`+`ID` 兜底，严禁依赖内核未排序 map）、乐观关闭 ≤ 200ms 与失败回滚、4 种未就绪空态可执行动作、拉取失败保留旧数据重试，及 2,000 行 `≤ 16ms` 虚拟化（覆盖 FR-001～FR-004、FR-006～FR-008、FR-024～FR-027、SC-001、SC-002、SC-008）。

**Independent Test**: 注入模拟内核连接快照并开启 `ui.NewTester`，独立验证 500ms 固定单飞采样与响应 ≤ 50ms 发布、`Conns.Stats` 不受搜索词和已关闭切换影响且不受 1s `traffic.go` 覆盖、激活期+主动关闭 500 条归档、「清空已关闭」触发清空、`default` 排序按 `StartTime`/`ID` 不抖动、乐观关闭 ≤ 200ms 与失败回滚、4 种未就绪空态动作与拉取失败重试，以及 2,000 行单帧 `≤ 16ms`。

- [X] T018 [P] [US1] ⚠️ 先写失败测试并运行确认失败：新建 `internal/app/usecase_connections_test.go`（使用可注入 `now` 与模拟客户端验证：`ConnectionItem` 活跃/已关闭不变量、首拍速率 0 且计数回落不为负、500ms 激活单飞采样独占 `Conns.Stats` 全局数值（不受搜索词与 `traffic.go` 覆写影响）、激活期消失+主动/自动关闭归档进 `closed` 严格 `len <= 500` 新关在前、`default` 排序按 `StartTime` 降序 + `ID` 字典序（已关闭按 `ClosedAt` 降序 + `StartTime` 降序 + `ID`）不依赖内核切片序、`dlSpeed`/`ulSpeed` 已关闭视图回退按 `DownloadTotal`/`UploadTotal` 降序、80ms 防抖搜索、乐观关闭 `≤ 200ms` 移入已关闭并在 `DELETE` 报错时回滚原连接写 `Error`、`CloseAllConnections` 不受搜索过滤限制、就绪态拉取失败保留旧列表写 `Error` 及 `ClearClosedConnections`）
- [X] T019 [P] [US1] ⚠️ 先写失败测试并运行确认失败：新建 `internal/ui/page_connections_test.go`（使用 `ui.NewTester` 验证：4 统计卡全球总计不变、活动/已关闭切换、**「已关闭」视图工具栏「清空已关闭」按钮调用 `ClearClosedConnections`**、80ms 防抖搜索与排序下拉、「关闭全部」按钮、**4 种未就绪空态（「未导入配置」打开导入弹窗、「内核启动中」提示、「内核启动失败」显示重启内核与查看应用日志按钮、「内核已停止」显示重启内核按钮）**、就绪态 `Conns.Error` 重试横幅、以及 2,000 条活动连接下虚拟化断言「视口外行不构建」与 `BenchmarkConnectionsPage_2000Rows` 单帧耗时 `≤ 16ms`）
- [X] T020 [US1] 实现连接采样、速率差分、归档、确定性排序与乐观关闭用例，新建 `internal/app/usecase_connections.go` 并编辑 `internal/app/traffic.go`（实现 `SetConnectionsActive(bool)` 门控 500ms 单飞明细采集并独占写入 `Snapshot.Conns.Stats`、`traffic.go` 在连接页激活时仅更新 `Snapshot.Traffic` 不覆写 `Conns.Stats`、在 `app` 层预格式化所有速率/字节/时长文本与解析 `LocateGroup`、80ms 搜索防抖、稳定排序器、乐观关闭与失败回滚、`ClearClosedConnections` 与就绪态错误保留旧列表；运行 `go test -v ./internal/app/... -run Test.*Connection` 确认 T018 转绿；依赖 T012、T015、T017、T018）
- [X] T021 [US1] 实现 `/connections` 连接观测页面 UI，新建 `internal/ui/page_connections.go`（顶部搜索栏、活动/已关闭分段切换、默认/下载速率/上传速率排序、活动视图「关闭全部」与**已关闭视图工具栏「清空已关闭」**；4 张全局统计卡；基于 `widget.Table` + `ui.ListState` 启用 `KeepOffset` 与稳定 `ID` 键展示默认 7 列与行关闭按钮；实现 4 种内核空态可执行按钮与 `Conns.Error` 重试横幅，严格控制单文件 `≤ 500` 行；运行 `go test -v ./internal/ui/... -run 'Test.*Connections'` 与 `go test -bench=BenchmarkConnectionsPage_2000Rows ./internal/ui/...` 确认 T019 转绿；依赖 T016、T019、T020）

**Checkpoint (US1 / MVP)**: 至此 US1 连接观测页可独立运行并通过 2,000 行帧预算与无窗口全量验证，具备交付 MVP 能力。

---

## Phase 4: User Story 2 - 检索分流规则、更新规则集并跨页定位策略组 (Priority: P1)

**Goal**: 交付 `/rules` 规则与规则集管理页，同步更新首页首屏 `Home.RulesCount` 状态胶囊（与 `Rules.Total` 完全一致），打通通过 `Snapshot.Proxies`（`LocatedGroup`/`LocateSeq`）触发跨页跳转至 `/proxies` 清搜索、自动展开、滚动并高亮 **2 秒** 的完整闭环（覆盖 FR-011～FR-016、FR-024～FR-027、SC-001、SC-006、SC-007、SC-008）。

**Independent Test**: 注入 10,000 条规则（含 `GEOIP` 与 `RULE-SET`）及含 `HTTP`/`File`/`Inline`/`Compatible` 的规则集，独立测试 1-based 保序与 80ms 搜索、全部更新跳过内联项并**全部结束后统一刷新一次**、首页 `page_home.go` 首屏胶囊与 `Rules.Total` 同步、就绪态失败保留旧规则且可重试、4 种空态动作以及点击策略组跨页滚动高亮 2 秒，同时通过 10,000 行 `≤ 16ms` 基准。

- [X] T022 [P] [US2] ⚠️ 先写失败测试并运行确认失败：新建 `internal/app/usecase_rules_test.go`（验证内核就绪自动刷新规则且 `Snapshot.Home.RulesCount == Rules.Total`、1-based `Index` 搜索过滤（80ms 防抖）后保持原序、真实 `Size` 语义（仅 `GEOIP`/`GEOSITE` `>= 0`，`RULE-SET` `-1`）、`RuleProviderItem` 按名称升序且 `Inline`/`Compatible` 标记 `CanUpdate == false`、空 `Format`/零值 `UpdatedAt` 映射为 `—`、`UpdateRuleProvider` 单个完成刷新规则且失败写入 `LastError`、`UpdateAllRuleProviders` 跳过内联项并隔离单条失败且**全部更新结束后仅统一刷新一次规则/规则集**、就绪态 `/rules` 失败保留旧列表写 `Rules.Error`、以及 `LocateProxyGroup` 更新 `Proxies.LocatedGroup`/`LocateSeq` 并清代理过滤词，对 `DIRECT`/`REJECT`/`PASS` 仅发通知）
- [X] T023 [P] [US2] ⚠️ 先写失败测试并运行确认失败：新建 `internal/ui/page_rules_test.go`，扩展 `internal/ui/page_proxies_test.go` 与 `internal/ui/page_home_test.go`（验证：规则总条数展示且 **`page_home_test.go` 验证首页首屏状态胶囊展示 `Home.RulesCount` 与规则页完全一致**；80ms 搜索保 1-based 序、`Inline` 规则集不可刷新、更新中/错误重试、`Rules.Error` 保留列表错误横幅、4 种未就绪空态可执行按钮；触发 `LocateProxyGroup` 后 `page_proxies` 自动清过滤、展开组、`ScrollTo` 滚动到位且呈现 **2 秒**高亮状态；内置策略不跳转；10,000 条规则下 `TestRulesPage_Virtualized` 与 `BenchmarkRulesPage_10000Rows` `≤ 16ms`）
- [X] T024 [US2] 实现规则与规则集编排、跨页定位信号与就绪刷新，新建 `internal/app/usecase_rules.go` 并编辑 `internal/app/usecase_runtime.go` 与 `internal/app/engine.go`（实现 `RefreshRules`、`SetRulesSearch` 80ms 防抖、`UpdateRuleProvider`、`UpdateAllRuleProviders`（跳过内联且全完成后统一刷新一次）与 `LocateProxyGroup`；在 `usecase_runtime.go` 的 `onKernelReady` 与配置切换后刷新规则并同步 `Home.RulesCount`，确保 `engine.go ≤ 500` 行；运行 `go test -v ./internal/app/... -run Test.*Rule` 确认 T022 转绿；依赖 T013、T015、T017、T022）
- [X] T025 [US2] 实现 `/rules` 规则页、首页规则数胶囊联动与 `/proxies` 2s 高亮定位，新建 `internal/ui/page_rules.go`，编辑 `internal/ui/page_proxies.go` 与 `internal/ui/page_home.go`（`page_rules.go` 展示总条数、80ms 搜索、规则集卡片区（含 `Inline` 跳过态、单个/全部更新、错误重试）、万行 `widget.Table`、4 种空态动作与 `Rules.Error` 重试条，单文件 `≤ 500` 行；`page_home.go` 在 `heroPills` 新增 `Home.RulesCount` 胶囊展示（或抽取微助手保持 `page_home.go ≤ 500` 行）；`page_proxies.go` 监听 `snap.Proxies.LocateSeq` 变更后展开 `LocatedGroup`、调用 `proxyList.ScrollTo` 并设置 2 秒高亮截止时间（交互提前取消）；运行 `go test -v ./internal/ui/... -run 'Test.*(Rules|Proxies|Locate|Home)'` 与 `BenchmarkRulesPage_10000Rows` 确认 T023 转绿；依赖 T016、T023、T024）

**Checkpoint (US2)**: 用户可在 `/rules` 毫秒级检索万级规则、统一刷新规则集、在首页看到同步规则数并一键跨页 2s 高亮定位 `/proxies` 策略组。

---

## Phase 5: User Story 3 - 实时观测内核日志、双端脱敏与应用日志 (Priority: P1)

**Goal**: 交付 `/logs` 实时内核日志流与应用结构化日志页，落实 **`StreamLogs → CoreRing` 与 `slog → AppRing/磁盘` 双链路全脱敏**、流断线指数退避重连与配置切换重建、5,000 行错保缓冲与极端全错提示、200ms 批推送、暂停+清空组合语义、全应用关键事件 `slog` 埋点、应用日志启动尾部预载、打开 `<AppData>/logs/` 目录及 1,000 行/秒高频 UI 压测（覆盖 FR-017～FR-023、FR-025～FR-027、SC-001、SC-003、SC-008）。

**Independent Test**: 注入含 4 类敏感凭据与 1,000 行/秒混合/全错风暴内核流、模拟流意外断线、执行全链路业务事件，验证双端脱敏、退避重连、SC-003 混合与极端淘汰边界、暂停+清空保留暂停态、重启后切换「应用日志」与磁盘尾部一致、注入 `openPath` 打开目录，以及 `page_logs` 1,000 行/秒压力 `≤ 200ms` 交互响应与 `BenchmarkLogsPage_5000Rows` `≤ 16ms`。

- [X] T026 [P] [US3] ⚠️ 先写失败测试并运行确认失败：新建 `internal/app/usecase_logs_test.go`（使用可注入 `logStreamer`、`openPath` fake 与可控时钟验证：**`StreamLogs` 入 `CoreRing` 前强制经 `logger.Sanitize` 屏蔽全部 4 类敏感模式**；`PhaseReady` 下流意外 EOF/断开按指数退避重连并刷新 `StreamConnected`/`StreamError` 与支持 `ReconnectCoreLogs`；内核重启/`ActivateProfile` 重新就绪时干净重建流；1,000 行/秒注入下缓冲 `<= 5000`、优先淘汰最早非 `error` 条目（混合负载 `error` 丢失率 0%）、极端 5000 全 `error` 按 FIFO 淘汰并精确更新 `DroppedErr`；200ms 批推送；「暂停+清空」清除缓冲区同时保持 `Paused == true`；80ms 搜索防抖、正倒序、来源 `core`/`app` 与级别过滤，及 `OpenLogDir` 调用注入 `openPath`）
- [X] T027 [P] [US3] ⚠️ 先写失败测试并运行确认失败：新建 `internal/ui/page_logs_test.go`（使用 `ui.NewTester` 验证：来源切换「内核/应用」、级别分段、80ms 搜索、暂停冻结 `FollowEnd` 与暂停态点击清空仍保持暂停、正倒序切换、流重连失败提示与手动重连按钮、极端 `DroppedErr > 0` 淘汰告警提示条、**全部 4 种内核非就绪态（未导入/启动中/启动失败/已停止）下始终保留切换「应用日志」与「打开日志目录」可用**、级别语义着色、**1,000 行/秒高频流写入下页签与按钮交互响应 ≤ 200ms 压力测试**以及 `BenchmarkLogsPage_5000Rows` `≤ 16ms`）
- [X] T028 [US3] 实现内核流收集、双端脱敏、退避重连与 `main.go` 日志器初始化，新建 `internal/app/usecase_logs.go` 并更新 `internal/app/usecase_runtime.go`、`internal/app/engine.go` 与 `main.go`（`usecase_logs.go` 在收到内核行进入 `CoreRing` 前强制调用 `logger.Sanitize`，维护 5,000 错保与 `DroppedNonErr`/`DroppedErr`、200ms 批推送、指数退避 `200ms→5s` 重连与 `ReconnectCoreLogs`、暂停/清空/正倒序、读取 `internal/core/logger` 预载与增量缓冲及通过 `openPath` seam 实现 `OpenLogDir`；`usecase_runtime.go`/`engine.go` 在就绪与重启后重启内核日志流；`main.go` 初始化 `logger` 为全局 `slog` handler、挂载退出 `Flush/Close` 并注入 `LogDir`；运行 `go test -v ./internal/app/... -run Test.*Log` 确认 T026 转绿；依赖 T008、T014、T015、T017、T024、T026）
- [X] T029 [US3] 补齐应用全链路关键事件 `slog` 埋点并验证日志页可见，编辑 `main.go`、`internal/app/importer.go`、`internal/app/usecase_profile_update.go`、`internal/app/usecase_profile_edit.go`、`internal/app/usecase_profiles.go`、`internal/app/usecase_sysproxy.go`、`internal/app/engine.go`（通过单行 `slog.Info`/`Warn`/`Error` 记录应用启动/退出、配置导入、订阅更新（含经 `logger.Sanitize` 脱敏 URL）、配置保存与索引持久化、配置切换激活、系统代理应用/关闭、内核启动/失败/重启与停止，确保修改后全部文件严格 `≤ 500` 行），并新建 `internal/app/app_logging_test.go` 验证上述事件在 `LogsVM(Source="app")` 与落盘文件均可检索且无敏感泄露（依赖 T028）
- [X] T030 [US3] 实现 `/logs` 日志观测页 UI，新建 `internal/ui/page_logs.go`（顶部来源分段（内核/应用）、级别分段（All/Debug/Info/Warning/Error）、80ms 搜索框、暂停/继续、正序/倒序、清空、打开日志目录；流断线重连引导条、极端 `DroppedErr` 警告条；4 种内核未就绪状态提示及一键切到「应用日志」/「打开日志目录」；基于 `widget.List` + 稳定 `Seq` 键实现等宽着色日志虚拟化渲染并在 `!Paused && !Descending` 时联动 `FollowEnd`，单文件 `≤ 500` 行；运行 `go test -v ./internal/ui/... -run 'Test.*Logs'` 与 `BenchmarkLogsPage_5000Rows` 确认 T027 转绿；依赖 T016、T027、T029）

**Checkpoint (US3)**: 内核实时日志、全链路脱敏应用日志与高频压测全部就位并转绿。

---

## Phase 6: User Story 4 - 链路变化时自动清理旧连接 (Priority: P1)

**Goal**: 在策略组切节点、切换代理模式、切换生效配置及开关系统代理后，按 `verge.yaml` `auto_close_connection` 偏好（默认 `true`）自动触发 `CloseAllConnections`，关闭偏好时应用层 0 调用且失败绝不阻断或回滚原切换（对齐源需求 `CN-06` P1；覆盖 FR-010、SC-004）。

**Independent Test**: 覆盖 4 个入口的单元测试与针对 `ActivateProfile` + `embed` 的集成边界验证，确认默认开启清理触发率 100%、关闭时应用层 0 调用率 100% 及失败不阻断。

- [X] T031 [US4] ⚠️ 先写失败测试并运行确认失败：新建 `internal/app/usecase_autoclose_test.go` 与 `internal/app/autoclose_integration_test.go`（单测覆盖 `SelectProxy`、`SetMode`、`ActivateProfile`、`ApplySysproxy` 4 个入口：默认开启触发一次 `CloseAllConnections`，失败仅脱敏告警不阻断；显式 `false` 时应用层对 4 类动作均 0 次调用 `CloseAllConnections`；集成测试小范围实测 `embed.Engine` 在 `ActivateProfile → ApplyConfig(force=true)` 下连接生命周期真实表现以标定 SC-004 切配置边界）
- [X] T032 [US4] 实现共享自动断连助手并接入 4 类链路切换入口，编辑 `internal/app/usecase_connections.go`、`internal/app/engine.go`、`internal/app/usecase_profiles.go` 与 `internal/app/usecase_sysproxy.go`（`usecase_connections.go` 新增 `maybeAutoCloseConnections(reason string)` 检查偏好并 2s 超时调用 `CloseAllConnections`，失败仅脱敏 `slog.Warn` 不返错；同步发布 `Snapshot.Verge.AutoCloseConnection`；4 个入口仅新增单行调用，控制 `engine.go` 与 `usecase_profiles.go` 严格 `≤ 500` 行；运行 `go test -v ./internal/app/... -run 'Test.*AutoClose'` 确认 T031 转绿；依赖 T004、T020、T029、T031）

**Checkpoint (US4)**: 全部 P1 核心功能（US1～US4）完成闭环。

---

## Phase 7: User Story 5 - 自定义连接 13 列显隐排序与快捷复制 (Priority: P2)

**Goal**: 交付连接表默认 7 列 / 全 13 列管理弹窗（显隐勾选 + 上移/下移调序 + UI 禁用取消最后 1 列 + 恢复默认 + `ui_state.json` 持久化），以及连接行 4 种快捷复制（「复制主机」「复制进程」「复制命中规则」「复制为规则片段」，经脱敏与注入 `writeClipboard`）和代理链跨页定位策略组（覆盖 FR-005、FR-009、SC-005、SC-006）。

**Independent Test**: 打开列管理弹窗显隐与上/下调序、验证仅剩 1 列可见时取消勾选禁用、重启重构 `App` 确认列顺序与可见性 100% 保持；触发 4 种复制（域名、IPv4 `/32,no-resolve`、IPv6 `/128,no-resolve`、进程名）验证 `writeClipboard` fake 收到准确脱敏文本，触发代理链定位跳转代理页。

- [X] T033 [US5] ⚠️ 先写失败测试并运行确认失败：新建 `internal/ui/dialog/conn_columns_test.go` 与 `internal/ui/page_connections_actions_test.go`（测试列管理弹窗默认 7 列与 13 全列开关、上移/下移按钮调序、仅剩 1 列可见时禁用取消勾选保护、恢复默认、保存写入 `ui_state.json` 重载还原；测试连接行 4 种快捷复制：「复制主机」「复制进程」「复制命中规则」（`<RuleType>,<RulePayload>,<Outbound>` 或 `MATCH,<Outbound>`）「复制为规则片段」（`DOMAIN-SUFFIX,<host>,<group>`、`IP-CIDR,<ip>/32,<group>,no-resolve`、`IP-CIDR6,<ip>/128,<group>,no-resolve`、`PROCESS-NAME,<process>,<group>`）经 `logger.Sanitize` 写入注入 `writeClipboard` fake 及通知提示，以及代理链跨页定位策略组触发）
- [X] T034 [US5] 实现连接列配置持久化与 4 种复制格式化用例，编辑 `internal/app/usecase_connections.go`（启动载入 `uistate.Load` 还原 13 列配置与排序偏好；实现 `SetConnectionColumns` 归一化并原子保存、`ResetConnectionColumns`、`FormatConnectionRuleSnippet` 构造 `MatchedRuleText`/`RuleSnippetText`、`CopyConnectionText` 经 `logger.Sanitize` 调用 `writeClipboard` seam 并发送通知；运行 `go test -v ./internal/app/... -run 'Test.*Connection'`；依赖 T006、T020、T033）
- [X] T035 [US5] 实现连接列管理弹窗与行快捷操作，新建 `internal/ui/dialog/conn_columns.go` 与 `internal/ui/page_connections_actions.go` 并编辑 `internal/ui/page_connections.go`（`conn_columns.go` 基于 `ui.Dialog` 与 `widget.List` 展示 13 列开关、仅剩 1 列禁用取消保护、上移/下移调序、恢复默认与保存；`page_connections_actions.go` 实现行操作菜单、4 种复制与代理链定位调用；`page_connections.go` 挂载「列管理」入口与按 `Snapshot.Conns.Columns` 动态映射可见列；保持全部文件 `≤ 500` 行；运行 `go test -v ./internal/ui/... -run 'Test.*(Columns|Connections)'` 确认 T033 转绿；依赖 T021、T033、T034）

**Checkpoint (US5)**: 全部 5 个用户故事独立完备，列持久化与规则复制功能完整。

---

## Phase 8: Polish & Cross-Cutting Concerns（路由启用、Shell 分发集成、预览与覆盖率全量门禁）

**Purpose**: 激活正式路由、按 `shell_observability.go` 控制 `shell.go` 行数不超限并完成全局挂载、补全设计预览工具及执行含覆盖率阈值的全量工程门禁。

- [X] T036 启用 `/connections`、`/rules`、`/logs` 正式路由并完成全局外壳集成，编辑 `internal/ui/router.go`、`internal/ui/shell.go`、`internal/ui/shell_test.go` 并新建 `internal/ui/shell_observability.go`（移除 `router.go` 中 3 页 `Planned: "v0.3"` 保留 `/unlock` 与 `/settings` 占位；将观测页渲染分发、跨页定位跳转及列管理弹窗装配提取至 `shell_observability.go`，保证 `shell.go ≤ 500` 行——仅补充 `Navigate` 进离 `/connections` 联动 `app.SetConnectionsActive(bool)` 及 `page()`/`overlay()` 分发调用；在 `shell_test.go` 补充导航门控与跨页定位回归测试；依赖 T021、T025、T030、T035）
- [X] T037 [P] 扩展设计走查预览工具与示例观测快照，编辑 `tools/preview/main.go` 与新建 `tools/preview/sample_observability.go`（支持 `-page connections`、`-page rules`、`-page logs` 及 `-dark` 模式输出高保真静态预览）
- [X] T038 按 [quickstart.md](./quickstart.md) 执行全量工程门禁、基准、预览生成与覆盖率阈值校验（依次运行 `gofmt -l .`、`go vet ./...`、`go vet -tags mygo_noinspector ./...`、`go run ./tools/checkdoc -root ./internal`、`golangci-lint run ./...`、`go test -count=1 -timeout 60s ./...`、`go test -race -count=1 ./internal/...`、**`go test -count=1 -coverprofile=coverage.out ./internal/... && go tool cover -func=coverage.out` 验证核心包（`internal/config`、`internal/enhance`、`internal/mihomo`、`internal/privilege/proto`、`internal/core/logger`）≥ 80%、`internal/ui ≥ 50%` 且整体覆盖率不下降**、`CGO_ENABLED=0 GOOS=linux go build ./...`、`CGO_ENABLED=0 GOOS=windows go build ./...`、`go tool mygo generate && git diff --exit-code locales/`、`BenchmarkConnectionsPage_2000Rows` / `BenchmarkRulesPage_10000Rows` / `BenchmarkLogsPage_5000Rows`、`tools/preview` 生成 6 张浅深色截图确认视觉一致，以及 `wc -l` 门禁核查所有新增与修改非生成 `.go` 文件严格 `≤ 500` 行；依赖 T036、T037）

---

## Dependencies & Execution Order

### Phase Dependencies

```text
Phase 1 (Setup: ADR/规范 + verge + uistate + logger 4类脱敏/尾载/轮转)
   └──► Phase 2 (Foundational: mihomo/client + Snapshot + icons/locales + Seam + RestartKernel + Table)
           ├──► Phase 3 (US1 P1 MVP: 连接页) ──┬──► Phase 6 (US4 P1: 自动断连)
           │                                   └──► Phase 7 (US5 P2: 列管理 + 4种复制)
           ├──► Phase 4 (US2 P1: 规则页 + 首页胶囊计数 + 2s跨页定位)
           └──► Phase 5 (US3 P1: 日志页 + 重连 + 双端脱敏 + 全链路应用日志事件)
                                                    │
                                                    ▼
           Phase 3 + Phase 4 + Phase 5 + Phase 6 + Phase 7 ──► Phase 8 (Polish: 路由/shell_observability/预览/覆盖率门禁)
```

- **Phase 1 (Setup)**: 无前置依赖；T001、T002、T003、T005、T007 可并行。
- **Phase 2 (Foundational)**: 依赖 Phase 1；**阻塞所有用户故事**。
- **Phase 3 (US1, P1)** / **Phase 4 (US2, P1)** / **Phase 5 (US3, P1)**: 均在 Phase 2 完成后即可启动；涉及共有文件 `internal/app/engine.go` 与 `internal/app/usecase_runtime.go` 时按 `T024 → T028 → T029 → T032` 顺序合入避免冲突。
- **Phase 6 (US4, P1)** 与 **Phase 7 (US5, P2)**: 依赖 Phase 3（连接用例/连接页基础设施）及 Phase 1（`verge.AutoCloseConnection` / `uistate`）。
- **Phase 8 (Polish)**: 依赖全部用户故事完成；其中 T037 可提前与后期 UI 并行，T036 与 T038 串行收尾。

### Within Each User Story

- 严格遵循「先写失败测试并运行确认失败 → 再实现生产代码 → 验证转绿」；
- 业务逻辑（采样、独占 `Stats`、确定性排序、80ms 防抖、规则 `Size` 映射、流重连、双端 `Sanitize`、规则片段构造）全部收敛在 `internal/app` / `internal/core` / `internal/config`；
- UI 视图层保持纯函数渲染并在文件余量紧张处拆出 `shell_observability.go` 与 `page_connections_actions.go` 守住 `≤ 500` 行底线。

### Parallel Opportunities

- **Phase 1 并行组**: `T001`、`T002`、`T003`、`T005`、`T007` 互不冲突；
- **Phase 2 并行组**: `T009`、`T010`、`T011` 三组客户端测试可并行，`T012`/`T013`/`T014`（对应实现）、`T015`、`T016` 可在各自测试后并行推进；
- **故事内测试并行组**: `T018` & `T019`、`T022` & `T023`、`T026` & `T027` 均可并行编写；
- **Phase 8**: `T037` 可与 `T035` / `T036` 并行推进。

---

## Implementation Strategy

### MVP First（仅 User Story 1）

1. 完成 **Phase 1: Setup**（T001～T008）与 **Phase 2: Foundational**（T009～T017）
2. 完成 **Phase 3: User Story 1**（T018～T021），先行打通 `/connections` 观测闭环
3. **STOP and VALIDATE**: 运行连接应用层与无窗口 UI 测试及 `BenchmarkConnectionsPage_2000Rows` 确认 `≤ 16ms` 帧预算

### Incremental Delivery

1. Setup + Foundational → 观测底座与脱敏/测试 Seam 就绪
2. **US1（连接页, P1）** → MVP 独立验证
3. **US2（规则 + 首页胶囊计数 + 2s 跨页定位, P1）** → 规则到代理策略组闭环
4. **US3（内核流重连 + 双端脱敏 + 全链路应用日志 + 压力测试, P1）** → 排障闭环
5. **US4（4 类链路变化自动断连, P1）** → 切链即生效闭环
6. **US5（13/7 列管理持久化 + 4 种快捷复制, P2）** → 效率闭环
7. **Phase 8（`shell_observability.go`、预览走查、覆盖率与单文件门禁）** → M3 观测完整交付

---

## Format Validation

| 阶段 / 范围 | 任务 ID 范围 | 任务数 | 故事标签 |
|---|---|---|---|
| Phase 1: Setup | T001～T008 | 8 | 无（基础设施与规范） |
| Phase 2: Foundational | T009～T017 | 9 | 无（阻塞性通用底座） |
| Phase 3: US1（P1 MVP） | T018～T021 | 4 | `[US1]` |
| Phase 4: US2（P1） | T022～T025 | 4 | `[US2]` |
| Phase 5: US3（P1） | T026～T030 | 5 | `[US3]` |
| Phase 6: US4（P1） | T031～T032 | 2 | `[US4]` |
| Phase 7: US5（P2） | T033～T035 | 3 | `[US5]` |
| Phase 8: Polish | T036～T038 | 3 | 无（收尾与门禁） |
| **合计** | **T001～T038** | **38** | **全覆盖 FR-001～FR-027 / SC-001～SC-008 与全部 36 项审查修复** |

## Notes

- 所有 `- [ ] Txxx` 条目严格遵守 `- [ ] [TaskID] [P?] [Story?] Description with file path` 语法；
- 所有外部网络、文件管理器（`openPath`）、剪贴板（`writeClipboard`）与超时控制均有测试替身，无需真实外网、系统权限或 5s 墙钟等待。
