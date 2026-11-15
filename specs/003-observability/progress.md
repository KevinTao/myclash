# 实施进度与交接（003 运行态观测）

**更新**：2026-11-15
**分支**：`main`
**最近代码提交**：`016ce7d feat(tray): 按平台使用模板或彩色托盘图标`
**任务状态**：`tasks.md` 38/38 已勾选（T001～T038 全部完成）

## 已完成

### Setup + Foundational + US1～US5 + Polish

- `internal/config/uistate`
  - `ui_state.json` 原子读写（`store.WriteFileAtomic`、`0600` + `.bak`），保留未知字段
  - 13 列连接模型（默认 7 列可见）、`ConnSortKey`，`Normalize` 过滤未知/重复列并补齐新列
  - JSON 损坏时告警并回退 `Default()` 且不立即覆盖坏文件；全隐藏时强制首列可见
- `internal/config/verge`
  - `auto_close_connection` 三态字段（`*bool`，缺省 `nil` 等价 `true`）与
    `ShouldAutoCloseConnection()`
- `internal/core/logger`
  - `Sanitize` 覆盖 4 类敏感模式：URL query 敏感参数、`user:pass@`、订阅/接口
    路径高熵令牌、`Authorization:` 与 YAML/JSON 敏感键
  - `slog.Handler` 落盘 `<AppData>/logs/myclash.log`；启动尾部预载最多 5000 行；
    5MiB 轮转 `myclash.log.1`；目录 `0700` / 文件 `0600`
  - `AppRing` 5000 行错保：优先淘汰最早非 `error`（`DroppedNonErr`），全错风暴
    再 FIFO（`DroppedErr`）；`Flush`/`Close`/`SnapshotEntries`/`Clear`/`Subscribe`
- `internal/mihomo/client`
  - `ConnectionsDetail`/`CloseConnection`/`CloseAllConnections`
  - `Rules`/`RuleProviders`/`UpdateRuleProvider`（真实 `size >= 0` / `-1` 语义）
  - `StreamLogs`：独立无总超时流式客户端，兼容 `structured` 与旧 `{type,payload}`，
    `warn` 归一 `warning`，`ctx` 取消立即断开
- `internal/app`
  - `snapshot_observability.go`：`Conns`/`Rules`/`Logs`/`Home.RulesCount`/
    `Verge.AutoCloseConnection` 与 `Proxies.LocatedGroup`/`LocateSeq`
  - `usecase_connections`：连接页激活门控 500ms 单飞采样并独占 `Conns.Stats`；
    500 条已关闭归档；`StartTime` + `ID` 确定性排序；80ms 搜索；乐观关闭
    ≤ 200ms 与失败回滚；`ClearClosedConnections`
  - `usecase_connections_actions`：13 列读写/恢复默认、4 种复制（经 `Sanitize`
    与 `writeClipboard` seam）、规则片段构造
  - `usecase_rules`：1-based 保序与 80ms 搜索、单个/全部规则集更新（跳过 Inline，
    全部结束后统一刷新一次）、`LocateProxyGroup`
  - `usecase_logs`：双端 `Sanitize`、5000 行错保、200ms 批推送、指数退避
    `200ms→5s` 重连、暂停+清空保持暂停、正倒序、`OpenLogDir`
  - `usecase_runtime`：`RestartKernel`、`onKernelReady` 重启观测与规则刷新
  - `maybeAutoCloseConnections` 接入 `SelectProxy`/`SetMode`/`ActivateProfile`/
    `ApplySysproxy`，失败仅脱敏告警不阻断
  - `openPath`/`writeClipboard` 测试 Seam；全链路关键事件 `slog` 埋点
- `internal/ui`
  - `/connections`：4 统计卡、活动/已关闭切换、默认/下载/上传排序、关闭单条/全部、
    已关闭视图「清空已关闭」、80ms 搜索、列管理与 4 种复制、4 种内核空态与重试
  - `/rules`：总条数、1-based 虚拟表、规则集卡片（Inline 跳过、单个/全部更新、
    错误重试）、4 种空态、点击策略组跨页定位
  - `/logs`：内核/应用双源、级别分段、80ms 搜索、暂停/继续、正倒序、清空、
    打开日志目录、断线重连引导、`DroppedErr` 告警、4 种内核空态仍可切应用日志
  - 路由启用与 `shell_observability.go` 分发；进入/离开 `/connections` 联动
    `SetConnectionsActive`；`page_proxies` 2 秒高亮定位与交互提前取消
  - 首页首屏新增 `Home.RulesCount` 胶囊，与规则页总数同源
- 配套工程
  - `docs/adr/0003-observability-streaming-and-ui-state.md` 记录流式日志、连接
    采样、双端脱敏与 UI 状态持久化决策
  - `docs/02` §4 与 `docs/04` §2.5 登记 `uistate`、`logger`、`usecase_runtime.go`、
    `shell_observability.go`、`page_connections_actions.go`
  - `tools/preview` 支持 `-page connections|rules|logs|tables` 与 `-dark`，
    生成 7 页 × 2 主题共 14 张走查图

### UI 设计系统配套（非 003 功能需求，与三页共用组件同批交付）

- `internal/ui/theme` 拆分 `palette.go`，补齐圆角/间距/字号/表格令牌与 Liquid Glass
  澄清度；`internal/ui/widget` 新增 `Table`、`List`、`DocRow`、`Select`，重做卡片、
  图表、胶囊、空态与环形进度
- 首页改为出口概览 + 快捷控制 + 实时网速/流量双图；代理页与配置页迁移到通用
  `List`；全部对话框同步新令牌
- `docs/desgin/index.html`、`docs/ui/list.md`、`docs/ui/table.md` 与
  `docs/design-preview/*` 同步；README 补充列表/表格与预览生成说明
- 该部分不在 `spec.md` 的 003 范围内（完整九宫格首页仍归后续 Dashboard 切片），
  但 Table/List 是观测三页的公共底座，故随本切片一起提交

### 测试与门禁

环境：macOS arm64；Go `1.27.3`（mise，与 CI `GO_VERSION` 一致）；golangci-lint
`2.15.0`；`GOCACHE=/tmp/myclash-go-cache`，跨平台构建使用
`GOMODCACHE=/tmp/myclash-gomodcache`（沙箱内模块缓存只读，复制后可写）。

```bash
gofmt -l .                                              # 无输出
go vet ./...                                            # PASS
go vet -tags mygo_noinspector ./...                     # PASS
golangci-lint run ./...                                 # 0 issues
go run ./tools/checkdoc -root ./internal                # PASS
go run ./tools/checkdoc -root .                         # PASS
go test -count=1 -timeout 60s ./...                     # PASS（全部包）
go test -race -count=1 ./internal/...                   # PASS
CGO_ENABLED=0 GOOS=linux   go build ./...               # PASS
CGO_ENABLED=0 GOOS=windows go build ./...               # PASS
CGO_ENABLED=0 GOOS=darwin  go build ./...               # PASS
go tool mygo generate                                   # 幂等（前后 diff 哈希一致）
go test -coverprofile=coverage.out ./internal/...       # 整体 81.8%
```

- `go run ./tools/checkdoc -root ./cmd` 未执行：仓库当前没有 `cmd/`（入口为根
  `main.go`），以 `-root .` 覆盖。
- 行数门禁：非生成 `.go` 文件最大 `internal/ui/shell.go` 497 行，
  `internal/app/usecase_connections.go` 492 行，全部 ≤ 500；`locales/catalog_gen.go`
  为生成物不计入。
- 硬编码扫描：`internal/ui` 非测试代码无中文字面量、无 `Hex("#`（除 `theme`）；
  `app` 不 import `ui`，依赖方向保持 `ui → app → {config, core, mihomo}`。
- 基准（Apple M4 Pro，非 race）：
  `BenchmarkConnectionsPage_2000Rows` 0.419ms/帧、
  `BenchmarkRulesPage_10000Rows` 0.290ms/帧、
  `BenchmarkLogsPage_5000Rows` 0.235ms/帧，均远低于 16ms 预算。

**覆盖率与 002 收尾基线 `9234c98` 对比**

| 范围 | 本次 | 基线 |
|---|---|---|
| `internal/app` | 84.2% | 81.0% |
| `internal/config/profiles` | 87.6% | 87.5% |
| `internal/config/store` | 73.5% | 73.5% |
| `internal/config/uistate` | 89.2% | — |
| `internal/config/verge` | 81.0% | 75.0% |
| `internal/core/logger` | 88.2% | — |
| `internal/enhance` | 81.5% | 81.2% |
| `internal/mihomo/client` | 81.2% | 76.5% |
| `internal/mihomo/embed` | 89.6% | 54.9% |
| `internal/profile` | 80.9% | 80.7% |
| `internal/ui` | 81.3% | 79.3% |
| `internal/ui/dialog` | 81.4% | 80.2% |
| `internal/ui/theme` | 78.5% | 100.0% |
| `internal/ui/widget` | 57.5% | 73.9% |
| **整体 `internal/...`** | **81.8%** | **80.4%** |

核心包口径：`internal/config` 子树 84.6%、`internal/enhance` 81.5%、
`internal/mihomo` 81.2%/89.6%、`internal/core/logger` 88.2%，均 ≥ 80%；
`internal/ui` 81.3%、`widget` 57.5%，均 ≥ 50%。`theme`/`widget` 因新增大量绘制与
布局代码而低于基线，但整体覆盖率相对 002 基线上升 1.4 个百分点，
`config/store` 73.5% 为 002 遗留值、本次未改动。

**已知偏差：发布体积**

- 发布参数：`-trimpath -tags mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1"`。
- macOS arm64 产物 68,038,322 字节（约 64.9MiB），超过 NFR-03 的 60MiB。
- 002 收尾基线同参数为 63.1MiB；本切片增加约 1.8MiB（+2.8%），在 §9 的 3%
  对比阈值内。超限根因仍是内嵌内核与工具链体积，后续通过裁剪内核特性或拆分
  sidecar 处理，不阻塞 003 功能验收。

## 未完成 / 后续

- **真机手工验收**：托盘、系统代理真实开关、TUN/提权（M4 范围）、14 语言与 RTL
  （M7 范围）尚未人工走查；自动化已覆盖对应逻辑，发布前需按 `quickstart.md`
  场景 1～5 做一次人工确认。
- **发布体积**：见上，需单独切片处理。
- **`config/store` 覆盖率**：73.5% 低于核心包 80% 口径，属 002 遗留；本切片未改动
  该包，后续补写锁与回滚分支用例。
- **完整首页卡片化**：本切片只同步规则数；九宫格卡片、Clash 信息卡全量字段归
  后续 Dashboard 里程碑。

## 关键决策

- 连接采样只在 `/connections` 激活时进行，且独占 `Conns.Stats`，避免被 1s 流量
  采样覆盖；离开页面立即停采。
- 默认排序固定 `StartTime` 降序 + `ID` 字典序，已关闭按 `ClosedAt`/`StartTime`/`ID`，
  不依赖内核 map 返回顺序。
- 关闭单条/全部采用乐观移除（≤ 200ms），接口失败回滚并写 `Conns.Error`。
- 日志流与短超时 REST 分离：`StreamLogs` 无总超时，由 `ctx` 控制；断线按指数退避
  重连，内核重启/配置切换时干净重建。
- 内核日志进入 `CoreRing` 前、应用日志入缓冲与落盘前均强制 `Sanitize`；剪贴板
  写入同样脱敏。
- `ui_state.json` 与 `verge.yaml`/索引分离；未知键保留、损坏回退，双层防全隐藏。
- 自动断连失败只告警不阻断切换；`auto_close_connection` 显式 `false` 时应用层
  0 次调用。
- 跨页定位信号收敛进 `Snapshot.Proxies`，2 秒高亮在 UI 侧计时，手动选节点或
  离开页面提前取消。
- 大文件按职责拆分（`shell_observability.go`、`page_connections_actions.go`、
  `usecase_runtime.go`），守住单文件 ≤ 500 行。

## 恢复方式

1. 读 `specs/003-observability/tasks.md`、`plan.md`、`data-model.md` 与
   `quickstart.md`；
2. 003 功能任务已全部完成，后续从「真机手工验收」「发布体积」或「日志/连接
   长期观测」继续；
3. 新增改动仍先写失败用例，再实现；每个故事/切片提交一次，提交信息带 `Refs`；
4. 复跑门禁时使用 mise 的 Go 1.27.3 与 golangci-lint 2.15.0，并设置可写
   `GOCACHE`/`GOMODCACHE`，否则沙箱会因缓存目录只读误报构建失败。

## 提交清单（本切片）

| 提交 | 范围 |
|---|---|
| `eb98eb0 feat(core)` | 全链路脱敏与轮转应用日志 |
| `121cd28 feat(config)` | `ui_state.json` 界面偏好与 `auto_close_connection` |
| `be19034 fix(config)` | 配置文件名/订阅正文校验与 URL 脱敏 |
| `913136d feat(mihomo)` | 连接、规则、流式日志客户端与内核配置串行化 |
| `d5f9b69 feat(core)` | 连接/规则/日志用例、自动断连与内核重启 |
| `eda3809 feat(ui/shell)` | 观测三页、全局 UI 设计重构与预览图 |
| `a22aeba docs(specs)` | 本文件、ADR-0003、`docs/02` 与 `docs/04` 登记 |
| `016ce7d feat(tray)` | 托盘模板/彩色图标按平台切换（收尾补交） |

## 工作区注意

- `tray.go` 与 `resources/mygo-proxy-tray.svg`、`resources/tray-template.png`
  已在 003 收尾时单独提交（`016ce7d`），不再作为遗留改动；模板着色仍需
  macOS/Windows 真机目视确认。
- `locales/catalog_gen.go` 为生成物；修改 `locales/*.json` 后必须运行
  `go tool mygo generate` 并提交生成结果。
- 真实内核/帧预算用例在 `-race` 下可能被放大耗时，非 race 模式单独跑基准。
