# Phase 1 Data Model：运行态观测（连接 + 规则 + 日志）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-14

本文件定义本切片的数据实体、文件布局、配置持久化模型与界面快照视图模型（ViewModel）。Go 符号及精确所属文件见 [plan.md](./plan.md) 与 [tasks.md](./tasks.md)。

---

## 1. 领域实体与配置模型

### 1.1 连接明细与统计（`ConnectionItem` / `ConnectionStats`）

| 字段 | 类型 | 约束 / 默认 | 说明 |
|---|---|---|---|
| `ID` | string | 非空，稳定唯一 | 内核返回的连接 UUID |
| `Host` | string | 可空（无域名时回退目的 IP） | 展示用目标域名或 SNI / `RemoteDst` / `DstIP` |
| `Network` | string | `tcp` \| `udp` \| 小写原样 | 传输层协议 |
| `Type` | string | 非空（如 `TCP / Mixed`、`UDP / HTTP`、`TUN`） | 传输协议与入站类型组合展示 |
| `Inbound` | string | 可空 | 入站名（如 `inboundName`） |
| `Process` | string | 可空 | 进程名（优先 `Process`，缺失显示 `—`） |
| `ProcessPath` | string | 可空 | 进程完整路径（复制/详情辅助） |
| `Src` | string | `<ip>:<port>` | 源地址与端口 |
| `Dst` | string | `<ip>:<port>` | 目的地址 |
| `DstPort` | string | 端口号文本 | 目的端口（CN-02 独立列） |
| `Rule` | string | 可空（如 `DomainSuffix(youtube.com)` 或原始拼接） | 命中规则展示文本 |
| `RuleType` | string | 可空 | 原始规则类型（如 `DOMAIN-SUFFIX`、`MATCH`） |
| `RulePayload` | string | 可空 | 原始规则匹配参数 |
| `MatchedRuleText` | string | 预格式化规则行 | 「复制命中规则」输出（`<RuleType>,<RulePayload>,<Outbound>` 或 `MATCH,<Outbound>`） |
| `RuleSnippetText` | string | 预格式化标准规则片段 | 「复制为规则片段」输出：域名 `DOMAIN-SUFFIX,<host>,<group>`、IPv4 `IP-CIDR,<ip>/32,<group>,no-resolve`、IPv6 `IP-CIDR6,<ip>/128,<group>,no-resolve`、进程 `PROCESS-NAME,<process>,<group>`（生成前经过隐私脱敏） |
| `Chains` | []string | 旧到新或内核原序 | 完整代理链 |
| `ChainsText` | string | 预格式化字符串 | 用 ` → ` 连接的代理链展示文本 |
| `LocateGroup` | string | 可空 | 可跳转的最近用户策略组名；无则空 |
| `UpSpeed` | int64 | ≥ 0，字节/秒 | 最近采样周期的上行速率 |
| `DownSpeed` | int64 | ≥ 0，字节/秒 | 最近采样周期的下行速率 |
| `UpSpeedText` | string | 预格式化文本 | 例如 `84 KB/s` |
| `DownSpeedText` | string | 预格式化文本 | 例如 `3.8 MB/s` |
| `UploadTotal` | int64 | ≥ 0，字节 | 累计上传字节数 |
| `DownloadTotal` | int64 | ≥ 0，字节 | 累计下载字节数 |
| `UpTotalText` | string | 预格式化文本 | 例如 `12.4 MB` |
| `DownTotalText` | string | 预格式化文本 | 例如 `128 MB` |
| `StartTime` | int64 | Unix 秒 | 连接建立时间 |
| `ClosedAt` | int64 | 0 表示活跃 | 连接关闭时间（已关闭视图用） |
| `DurationText` | string | 预格式化文本 | 持续时长（如 `02m 18s`） |
| `Active` | bool | `true` \| `false` | 是否活动连接 |

**不变量**：
- 活跃连接 `Active == true` 且 `ClosedAt == 0`；已关闭连接 `Active == false`、`ClosedAt > 0`、`UpSpeed == 0`、`DownSpeed == 0`。
- 归档来源限定为：`/connections` 激活观测期间消失的活动连接，以及应用层主动关闭 / 自动关闭动作所终止的活动连接；已关闭环形队列严格限制 `len(closed) <= 500`，新关闭连接排在队列前端。
- `Speed`/`Total`/`Duration`/`MatchedRuleText`/`RuleSnippetText` 文本均在 `app` 层预格式化写入快照，UI 层不做数值格式化或规则拼装。

### 1.2 连接 13 列 ID 与稳定排序定义（`ConnColumnID` / `ConnSortKey`）

全部 13 列 ID（严格对齐 `FR-004` 与 `CN-02`）：
1. `host`（主机，**默认可见**）
2. `type`（类型：网络与入站类型）
3. `rule`（命中规则，**默认可见**）
4. `chains`（代理链，**默认可见**）
5. `process`（进程，**默认可见**）
6. `src`（源地址）
7. `dst`（目的地址）
8. `dstPort`（目的端口）
9. `dlSpeed`（下载速率，**默认可见**）
10. `ulSpeed`（上传速率，**默认可见**）
11. `dlTotal`（下载流量）
12. `ulTotal`（上传流量）
13. `time`（时长，**默认可见**）

> 默认可见严格共 **7 列**：`host`、`process`、`rule`、`chains`、`dlSpeed`、`ulSpeed`、`time`；其余 6 列默认隐藏。

**排序枚举（`ConnSortKey`）**：
- `default`（**严禁依赖内核未排序 `xsync.Map` 返回序**）：
  - 活动视图：按 `StartTime` 降序，同秒按 `ID` 字典序升序；
  - 已关闭视图：按 `ClosedAt` 降序，其次 `StartTime` 降序与 `ID` 字典序升序；
- `dlSpeed`：活动视图按 `DownSpeed` 降序（其次 `DownloadTotal` 降序、`StartTime` 降序、`ID` 字典序）；已关闭视图回退按 `DownloadTotal` 降序（其次 `ClosedAt` 降序、`StartTime` 降序、`ID` 字典序）；
- `ulSpeed`：活动视图按 `UpSpeed` 降序（其次 `UploadTotal` 降序、`StartTime` 降序、`ID` 字典序）；已关闭视图回退按 `UploadTotal` 降序（其次 `ClosedAt` 降序、`StartTime` 降序、`ID` 字典序）。

### 1.3 界面偏好存储模型（`<AppData>/ui_state.json`，包 `internal/config/uistate`）

| JSON 路径 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `connections.columns` | `[]ColumnPref` | 13 列按默认顺序；`host`/`process`/`rule`/`chains`/`dlSpeed`/`ulSpeed`/`time` 为 `true`，其余 6 列 `false` | `ColumnPref{ID string, Visible bool}` |
| `connections.sort` | string | `"default"` | `"default"` \| `"dlSpeed"` \| `"ulSpeed"` |
| `unknown` | `map[string]json.RawMessage` | 空 | 读写保留其余未来界面状态字段 |

**防止全隐藏的双层机制 & `Normalize` 规则**：
- **UI 交互层**：在列管理弹窗中当可见列仅剩 1 列时禁用该列的勾选取消，阻止用户操作至 0 列；
- **文件归一化层（`Normalize`）**：
  1. 过滤未知或重复列 ID，保留已有合法列顺序；
  2. 版本新增而文件中缺失的列按默认位置追加末尾；
  3. 若外部修改导致全部列均 `Visible == false`，强制将第一列（默认 `host`）置 `Visible = true`；
  4. 若 JSON 损坏不可解析，记录警告日志并回退 `Default()`（不覆盖坏文件直到下次用户显式保存）。

### 1.4 分流规则与规则集（`RuleItem` / `RuleProviderItem`）

| 结构 | 字段 | 类型 | 说明 |
|---|---|---|---|
| `RuleItem` | `Index` | int | 固定 **1-based** 生效序号（搜索过滤后保持原值不变） |
| | `Type` | string | `DOMAIN-SUFFIX`、`IP-CIDR`、`GEOIP`、`RULE-SET`、`MATCH` 等 |
| | `Payload` | string | 匹配条件表达式（`MATCH` 等空参时展示 `—`） |
| | `Proxy` | string | 目标策略或策略组名 |
| | `Size` | int | 仅 `GEOIP`/`GEOSITE` 等内置库规则返回 `>= 0` 条目数；`RULE-SET` 与常规规则为 `-1`（UI 展示 `—`） |
| | `Extra` | string | 可选命中统计摘要 |
| | `TargetGroup` | string | 可跳转用户策略组名；目标为内置策略（`DIRECT`/`REJECT`/`PASS` 等）则为空 |
| `RuleProviderItem` | `Name` | string | 规则集唯一名称（按名称升序稳定排列） |
| | `Behavior` | string | `domain` \| `ipcidr` \| `classical` |
| | `Format` | string | `yaml` \| `text` \| `mrs` \| `""`（`Inline` 等为空时展示 `—`） |
| | `Vehicle` | string | `HTTP` \| `File` \| `Inline` \| `Compatible` |
| | `CanUpdate` | bool | 仅 `HTTP` / `File` 为 `true`；`Inline`/`Compatible` 跳过手动全部更新 |
| | `RuleCount` | int | 已加载规则数 |
| | `UpdatedAt` | string | 格式化最近更新时间（零值/未知时展示 `—`） |
| | `Updating` | bool | 是否正在更新 |
| | `LastError` | string | 最近更新失败的可读原因；成功则清空 |

### 1.5 日志条目、脱敏与缓冲（`LogEntry`）

| 字段 | 类型 | 约束 / 默认 | 说明 |
|---|---|---|---|
| `Seq` | uint64 | 单调递增 | 用于虚拟列表稳定 `Key` |
| `Time` | string | `HH:MM:SS` | 时间戳展示 |
| `Level` | `LogLevel` | `debug` \| `info` \| `warning` \| `error` | 标准化级别（内核 `"warn"` 统一映射 `"warning"`） |
| `Source` | `LogSource` | `core` \| `app` | 内核日志或应用日志 |
| `Message` | string | 非空，已脱敏 | 不含凭据、Token、Secret、密码或认证头 |

**缓冲、轮转、尾载与双端脱敏不变量**：
- `CoreRing` 与 `AppRing` 容量各为 `5000` 行；
- `logger.New` 初始化 `AppRing` 时读取已有 `<AppData>/logs/myclash.log` 尾部最多 `5000` 行预载入缓冲，确保重启后切换到「应用日志」与磁盘文件内容一致；
- 达到 `5000` 行写入新条目前：优先从最早下标查找并删除第一条 `Level != LogError` 条目（计入 `DroppedNonErrors`）；若缓冲内 5000 条全为 `LogError` 极端风暴，再按 FIFO 淘汰最早一条 `LogError`（计入 `DroppedErrors` 并在 UI 状态提示栏明示）；
- `CoreRing` 批处理窗口 `200ms`；流因内核重启或异常中断时在 `PhaseReady` 下按指数退避（`200ms → 5s`）自动重连；
- 脱敏管线 `logger.Sanitize` **同时作用于 `StreamLogs → CoreRing`、`slog → AppRing/落盘` 及剪贴板复制**：屏蔽 4 类模式为 `***`：
  1. URL query 参数：`token`、`key`、`secret`、`password`、`auth`、`sig`；
  2. URL `user:pass@` 用户凭据；
  3. 订阅/接口 URL 路径中的高熵令牌/秘钥段（如 `/sub/<token>`、`/link/<token>` 等）；
  4. `Authorization:` 请求头及 YAML/JSON 键值对 `password`、`secret`、`token`、`uuid`、`private-key`；
- 应用日志文件 `<AppData>/logs/myclash.log`（目录 `0700`、文件 `0600`），单文件 `5 MiB` 上限轮转保留 `myclash.log.1`。

### 1.6 `verge.yaml` 扩展字段

| 字段 | YAML 键 | 类型 | 默认 | 说明 |
|---|---|---|---|---|
| `AutoCloseConnection` | `auto_close_connection` | `*bool` | `nil`（等价 `true`） | 切换节点/模式/配置/系统代理时是否自动关闭活动连接 |

- 通过 `store.MergeYAMLKeepingUnknown` 写回，保留所有未知键。

---

## 2. 快照视图模型（`internal/app`）

在 `Snapshot` 中新增/扩展以下字段：

| `Snapshot` 字段 | 类型 | 职责 |
|---|---|---|
| `Home.RulesCount` | int | 首页首屏状态胶囊展示的有效规则总数（与 `Rules.Total` 同步） |
| `Verge.AutoCloseConnection` | bool | 链路变化是否自动断连（同步自 `verge.yaml`） |
| `Proxies.LocatedGroup` / `LocateSeq` | string / uint64 | 跨页定位目标用户策略组名与单调定位序号（驱使代理页清除过滤、展开滚动并显示 2 秒高亮） |
| `Conns` | `ConnectionsVM` | 连接页全部视图数据 |
| `Rules` | `RulesVM` | 规则页全部视图数据 |
| `Logs` | `LogsVM` | 日志页全部视图数据 |

### 2.1 `ConnectionsVM`

- `View`: `"active"` \| `"closed"`
- `Search`: string（80ms 防抖同步）
- `Sort`: `ConnSortKey`
- `Columns`: `[]ConnColumnConfig`（13 列按当前顺序，含 `ID`、`Label`、`Visible`）
- `Stats`: `{UpRateText, UpRateUnit, DownRateText, DownRateUnit, ActiveCount int, MemoryText string, MemoryUnit string}`（始终反映全局活动连接总计，激活连接页时由 500ms 明细采集独占更新）
- `Rows`: `[]ConnectionItem`（已按 `View` + `Search` + `Sort` 投影的只读切片）
- `TotalActive`: int、`TotalClosed`: int
- `Closing`: bool、`Error`: string

### 2.2 `RulesVM`

- `Search`: string（80ms 防抖同步）
- `Total`: int（过滤前规则总数）
- `Rows`: `[]RuleItem`（已按 `Search` 过滤、保持 1-based 原 `Index` 的只读切片）
- `Providers`: `[]RuleProviderItem`（按名称升序稳定排列）
- `UpdatingAll`: bool
- `Loading`: bool
- `Error`: string（拉取失败/超时非阻塞提示，保留旧 `Rows` 与 `Providers`）

### 2.3 `LogsVM`

- `Source`: `LogSource`（`"core"` \| `"app"`）
- `Level`: string（`"all"` \| `"debug"` \| `"info"` \| `"warning"` \| `"error"`）
- `Search`: string（80ms 防抖同步）
- `Paused`: bool
- `Descending`: bool（`false` 正序旧→新，`true` 倒序新→旧）
- `LogDir`: string（`<AppData>/logs`）
- `Entries`: `[]LogEntry`（已过滤并按顺序排好的只读切片）
- `DroppedNonErr`: int（被淘汰的非错误条数）
- `DroppedErr`: int（极端全错误风暴下被迫淘汰的错误条数，用于界面提示）
- `StreamConnected`: bool
- `StreamError`: string（内核日志流连续重连失败提示）

---

## 3. 文件布局

```text
<AppData>/
├── verge.yaml               # 新增可选键 auto_close_connection（兼容保留未知键）
├── ui_state.json            # 新增：连接表 13 列可见性/列序与排序偏好（原子写 + .bak）
└── logs/
    ├── myclash.log          # 新增：应用结构化运行日志（单文件上限 5MiB）
    └── myclash.log.1        # 新增：轮转保留上一份应用日志
```

**权限与写入安全**：
- `ui_state.json` 一律走 `internal/config/store.WriteFileAtomic`（临时文件 → `fsync` → `rename` → `.bak`），权限 `0600`；
- `<AppData>/logs/` 目录权限 `0700`，日志文件权限 `0600`。
