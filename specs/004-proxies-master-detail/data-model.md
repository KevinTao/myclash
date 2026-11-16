# Data Model: 代理页双栏工作台

**Feature**: `004-proxies-master-detail` | **Date**: 2026-11-16

本文件描述快照中的视图模型、持久化偏好与派生数据。实现时字段与注释需同步落到 `internal/app/snapshot.go` 与 `internal/config/uistate/model.go`。

## 实体关系

```text
ProxiesView
├── Groups []GroupView          —— 已排序、已筛选的策略组
│   ├── Nodes []NodeView        —— 已排序、已筛选的成员
│   ├── Stats GroupStats        —— 派生：可用数、总数、平均延时
│   └── Selectable bool         —— 派生：Type ∈ {selector, fallback, load-balance, relay}
├── Regions []RegionFacet       —— 派生：当前组的地区计数
├── Prefs ProxiesPrefs          —— 活动组、排序、密度、筛选、作用域、搜索词、地区
├── Chain ChainView             —— 派生：当前组解析到具体节点的链路
├── Testing TestProgress        —— 派生：全部测速进度
└── LocatedGroup / LocateSeq    —— 跨页定位请求（既有）

ProxiesState (ui_state.json)
├── ActiveGroup string
├── Sort string
├── Density string
├── Filter string
└── Scope string
```

## NodeView（扩展）

| 字段 | 类型 | 说明 | 校验 |
|---|---|---|---|
| `Name` | string | 节点名，组内唯一，也是选择与测速的键 | 非空 |
| `Delay` | int | 最近一次延时（毫秒），0 表示未测 | ≥ 0 |
| `Available` | bool | 最近一次检查是否可用 | — |
| `GroupType` | string | 成员本身是组时的内核类型；空表示具体节点 | 与 `Protocol` 互斥 |
| `Protocol` | string | 具体节点的协议短标签（hy2/trojan/anytls/ss/vmess/vless/tuic…） | 可为空；为空时显示占位 |
| `Region` | RegionRef | 地区引用 `{Code, Label, Flag}` | 解析失败为“未标注” |

**派生规则**:

- `Protocol` 来自内核 `/proxies` 中该成员的 `type`；成员是组时为空。
- `Region` 从 `Name` 解析：开头两个 Regional Indicator → ISO 代码与中文名；否则匹配地区关键词表；否则 `{Code:"", Label:"未标注", Flag:""}`。
- 订阅信息类节点不做任何特殊标记，与其他节点走同一套规则（通常得到空的地区）。

## GroupView（扩展）

| 字段 | 类型 | 说明 | 校验 |
|---|---|---|---|
| `Name` | string | 组名，全局唯一 | 非空 |
| `Type` | string | 内核类型名（Selector/URLTest/Fallback/LoadBalance/Relay） | 非空 |
| `Now` | string | 当前成员名；自动组由内核给出 | 可为空 |
| `Nodes` | []NodeView | 成员，按当前排序排列 | 可为空 |
| `Selectable` | bool | 是否允许手动选择 | 由 `Type` 派生 |
| `Stats` | GroupStats | 派生统计 | — |
| `MatchCount` | int | 「全部」搜索作用域下该组命中的成员数 | 无搜索时为 0 |

`GroupStats` 由 `Nodes` 计算：`Total`、`Available`（`Available == true`）、`Untested`（可用但 `Delay == 0`）、`Attention`（不可用或 `Delay > 300`）、`AverageDelay`（仅已测可用节点）。

**类型映射**:

| 内核类型 | 展示分类 | 可手动选择 |
|---|---|---|
| `Selector` | 手动选择 | 是 |
| `URLTest` | 自动测速 | 否 |
| `Fallback` | 故障转移 | 是 |
| `LoadBalance` | 负载均衡 | 否 |
| `Relay` | 链式 | 否 |

## RegionFacet（新增）

| 字段 | 类型 | 说明 |
|---|---|---|
| `Code` | string | ISO 3166-1 alpha-2 或空（未标注） |
| `Label` | string | 中文地区名或“未标注” |
| `Flag` | string | 旗帜 emoji；未标注为空 |
| `Count` | int | 当前组内该地区的节点数 |

`ProxiesView.Regions` 按 `Count` 降序、`Label` 升序排列。界面只平铺前 6 个地区，其余进入“其他 N”入口。

## ChainView（新增）

| 字段 | 类型 | 说明 |
|---|---|---|
| `Steps` | []ChainStep | 从当前组到具体节点的路径（组层 + 末端节点） |
| `Terminal` | NodeView | 末端节点（可能为空） |
| `Depth` | int | 经过的策略组层数，上限 8 |
| `Loop` | bool | 是否检测到循环引用 |
| `Truncated` | bool | 是否因超过 8 层被截断 |

`ChainStep` 包含 `Name`、`Kind`（组/节点）、`Delay`、`Available`。解析规则：从当前组的 `Now` 出发，若成员是组则继续下钻，直到具体节点或达到深度上限；循环时停止并标记 `Loop`，超深时停止并标记 `Truncated`。

## ProxiesPrefs（快照内）

| 字段 | 取值 | 默认 | 持久化 |
|---|---|---|---|
| `ActiveGroup` | 组名 | 空（回退第一个组） | 是 |
| `Sort` | `default` / `delay` / `name` / `region` | `default` | 是 |
| `Density` | `detailed` / `compact` | `detailed` | 是 |
| `Filter` | `all` / `available` / `untested` / `attention` | `all` | 是 |
| `Scope` | `group` / `all` | `group` | 是 |
| `Query` | string | 空 | 否 |
| `Region` | 地区中文名 | 空 | 否 |

`Groups` 的顺序保持内核顺序（组总览不做组间排序）；排序只作用于每个组的成员。组内成员按偏好过滤，但组本身不会被删除：`Groups[].Stats` 始终基于完整成员计算。

排序规则：

- `default`：内核顺序。
- `delay`：已测可用升序 → 未测 → 不可用；同档按名称自然序（数字段按数值比较）。
- `name`：自然序，旗帜与地区词参与比较。
- `region`：先按地区 `Count` 降序，再按名称自然序。

## ProxiesState（`ui_state.json`）

```json
{
  "connections": { "...": "..." },
  "proxies": {
    "activeGroup": "🔰 节点选择",
    "sort": "delay",
    "density": "detailed",
    "filter": "all",
    "scope": "group"
  }
}
```

**校验与回退**:

- 枚举非法 → 回退默认值。
- `activeGroup` 不存在于当前配置 → 回退第一个组；配置为空时保留空串。
- 未知顶层或段内字段 → 原样保留，不丢数据。
- 写入沿用现有原子写（临时文件 → fsync → rename → 备份）。

## TestProgress（新增）

| 字段 | 类型 | 说明 |
|---|---|---|
| `Testing` | bool | 是否有全部测速在进行 |
| `Done` | int | 已完成唯一节点数 |
| `Total` | int | 唯一节点总数（排除组名与内置出口） |

单节点测速沿用既有 `Testing` 行标记；全部测速期间，所有包含待测节点的组都显示进度态。

## 视图模型迁移

- 删除 `ProxyRow` 扁平化模型与 `Rows` 字段，以及 `flattenGroups`、`filterGroups`（其逻辑被新的组内排序/筛选取代）。
- 保留 `LocatedGroup`、`LocateSeq`、`Filter`（兼容定位请求）；`Filter` 由 `ProxiesPrefs.Query` 取代后，旧字段在下一个版本删除。
- 删除 UI 侧 `collapsedNodes`、`expanded`、`rowExpand` 与“显示全部/收起”交互。
- `summarizeGroups` 拆为 `summarizeGroup`（单组统计）与 `summarizeProxies`（总数、在线数、活动节点）。

## 不变量

1. 同一组内 `NodeView.Name` 唯一；跨组可以重名，选择与定位必须带组名。
2. `GroupView.Now` 为空或等于某个成员名；组类成员允许作为 `Now`。
3. 同一节点（按名字）在所有组中的 `Delay`/`Available` 始终一致。
4. 排序、筛选、搜索不得改变 `Now` 指向的成员，也不得删除 `Now` 所在组。
5. 只读组的 `Now` 只由内核更新，客户端不得写入。
6. `Regions.Count` 之和等于当前组节点数。
7. 链路解析深度 ≤ 8；出现循环必须终止并标记，不得递归溢出。
