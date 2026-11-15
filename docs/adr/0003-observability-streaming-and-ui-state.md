# ADR-0003: 运行态观测（流式日志、连接采样、双端脱敏与 UI 状态持久化）

- 状态：已接受
- 日期：2026-11-14
- 决策者：项目维护者
- 关联需求：CN-01～07、RL-01～04、LG-01～03、PX-10、HM-07（规则计数）、NFR-04、NFR-05、NFR-10

## 背景

在 001（核心外壳与代理）与 002（多配置与管道）之上，M3 里程碑需要完整交付 `/connections`、`/rules`、`/logs` 三个运行态观测页面以及跨页定位策略组、链路变化自动断连、连接列配置持久化与全局日志隐私脱敏。核心工程挑战包括：

1. 连接页（2,000 条连接）与规则页（10,000 条规则）要求 `≤ 16ms` 单帧构建；
2. 内核 `/logs` 是持续输出的分块 HTTP JSON 流，不能共用 5 秒短超时 `http.Client`，且必须在高频 1,000 行/秒压力下保全 `error` 日志并完成双端敏感凭据脱敏；
3. `ui_state.json` 需独立于用户配置持久化连接列显隐/顺序与排序，保留未知键且损坏时安全兜底；
4. 既有高水位文件（`internal/ui/shell.go` 492 行、`internal/app/engine.go` 436 行）迫近 F-3（`≤ 500` 行/文件）红线。

## 决策

1. **新增 `internal/config/uistate` 子包（F-5 登记）**：
   - 原子持久化 `<AppData>/ui_state.json`（走 `store.WriteFileAtomic`、`0600` + `.bak`），保存 13 列模型（默认 7 列可见：`host`/`process`/`rule`/`chains`/`dlSpeed`/`ulSpeed`/`time`）与排序偏好 `default`/`dlSpeed`/`ulSpeed`，读取/写回保留未知 JSON 字段；
   - 双层防全隐藏保护：UI 仅剩 1 列可见时禁止取消，配置文件 `Normalize` 在过滤未知/重复列并补齐新列后若全 `false` 强制第 1 列可见，JSON 损坏记录告警并回退 `Default()`。
2. **启用 `internal/core/logger` 子包（`docs/02` §4 已规划 + F-5 登记）**：
   - 统一导出包级脱敏函数 `Sanitize(s string) string`，覆盖 4 类敏感模式（URL query 敏感参数、`user:pass@`、订阅/接口 URL 路径高熵令牌段、`Authorization:` 头与 YAML/JSON 敏感键）；
   - 实现结构化 `slog.Handler`，启动时读取 `<AppData>/logs/myclash.log` 尾部最多 5,000 行预载至 `AppRing`，实时维护 5,000 行错误保全缓冲（优先淘汰最早非 `error` 计 `DroppedNonErr`，全错风暴再 FIFO 淘汰计 `DroppedErr`），按 5 MiB 单文件上限轮转为 `myclash.log.1`（目录 `0700`、文件 `0600`）。
3. **双端统一脱敏与流式通道分离**：
   - `internal/mihomo/client/logs.go` 使用无总 `Timeout` 的流式 `http.Client`，消费 `GET /logs?level=debug&format=structured`（兼容 `{type,payload}` 且将 `"warn"` 映射为 `"warning"`）；
   - `internal/app/usecase_logs.go` 在收到内核行写入 `CoreRing` 前**强制先走 `logger.Sanitize`**，支持指数退避重连与 200ms 批推送；`App` 剪贴板写入同走 `logger.Sanitize`。
4. **连接页激活门控采样与独占统计源**：
   - 仅在用户查看 `/connections` 时启用 500ms 单飞明细采样并独占写入 `Snapshot.Conns.Stats`（全局口径，不受搜索与已关闭切换影响），未查看连接页时仅由 `traffic.go` 1s 维持图表采样；
   - 默认排序固定为 `StartTime` 降序 + `ID` 字典序（已关闭按 `ClosedAt`/`StartTime`/`ID`），严禁依赖内核无序 map 返回序；
   - 手动/自动关闭采用乐观移除 `≤ 200ms` 响应并支持接口报错自动回滚。
5. **跨页定位与测试 Seam**：
   - 跨页定位目标（`LocatedGroup`/`LocateSeq`）收敛进 `Snapshot.Proxies`，驱动 `page_proxies.go` 清过滤、展开、滚动与 2 秒高亮（既有 `expanded`/滚动继续受控维持于 UI）；
   - 在 `App` 注入 `openPath` 与 `writeClipboard` 测试替身（默认绑定 `mygo.Shell` 与 `mygo.Clipboard`）与可注入短超时客户端选项，保障零权限、零网络、零 5s 墙钟睡眠测试。
6. **单文件 ≤ 500 行拆分子文件**：
   - 新增 `internal/app/usecase_runtime.go`（承接 `RestartKernel` 与就绪后观测联动）、`internal/ui/shell_observability.go`（承接观测页分发与弹窗挂载）、`internal/ui/page_connections_actions.go`（承接复制与行菜单），避免修改后突破 500 行。

## 后果

- 满足宪章 I～VI 及 `docs/04` F-1～F-8 全部工程门禁；
- M4 切向独立 `sidecar` 进程时，观测与日志协议（基于 HTTP REST + `/logs` 流）可直接复用无需推翻。

## 验证方式

- `go test -coverprofile=coverage.out ./internal/...` 核心包 `≥ 80%`、`internal/ui ≥ 50%`；
- `BenchmarkConnectionsPage_2000Rows`、`BenchmarkRulesPage_10000Rows`、`BenchmarkLogsPage_5000Rows` 单帧 `≤ 16ms`；
- `wc -l` 门禁检查所有非生成 `.go` 文件严格 `≤ 500` 行；
- `go vet`、`golangci-lint run ./...`、`go run ./tools/checkdoc -root ./internal`、`CGO_ENABLED=0` 交叉构建全绿。

