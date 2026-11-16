# Contract: 代理页界面与快照

**Feature**: `004-proxies-master-detail` | **Date**: 2026-11-16

本契约约束 app 层与 UI 层之间的数据形状、交互语义与布局参数。实现时若需偏离，必须同步更新本文件与 `data-model.md`。

## 1. 快照消费契约

UI 每帧只读取 `Snapshot.Proxies`，不得自行排序、筛选、聚合或解析名称。

```text
ProxiesView
  Groups        []GroupView     全部组（顺序不变）；成员按 Prefs.Sort 排序、按 Prefs.Filter/Query/Region 过滤
  Regions       []RegionFacet   当前活动组（由 Prefs.ActiveGroup 指定）的地区计数
  Prefs         ProxiesPrefs    ActiveGroup / Sort / Density / Filter / Scope / Query / Region
  Chain         ChainView       当前活动组解析到具体节点的路径（Loop/Truncated 表示异常）
  Testing       TestProgress    Testing / Done / Total
  ActiveGroup   string          当前活动组名（回退后的值，供 UI 显示）
  ActiveNode    string          活动组的当前成员
  Total/Online  int             全局节点总数与可用数（供页面摘要）
  LocatedGroup  string          跨页定位目标（既有）
  LocateSeq     uint64          定位序号（既有）
  Run.Phase / Run.Failure       内核状态（既有）
```

`Groups[].Nodes` 只包含通过筛选与搜索的成员：本组作用域只过滤活动组，全部作用域同时过滤所有组；组本身不会被删除。`Groups[].Stats` 始终基于**未过滤**的成员计算（组行概览不能因为搜索而失真）。`Groups[].MatchCount` 只在「全部」作用域且有搜索词时填充，供组栏标注每组命中数。

## 2. app 命令契约

| 命令 | 参数 | 行为 | 失败处理 |
|---|---|---|---|
| `SetProxyQuery(q)` | string | 更新搜索词，重算命中组与节点 | 无 |
| `SetProxyScope(s)` | `group`/`all` | 切换搜索作用域，重算 | 非法值回退 `group` |
| `SetProxySort(s)` | `default`/`delay`/`name`/`region` | 重排组内节点 | 非法值回退 `default` |
| `SetProxyDensity(d)` | `detailed`/`compact` | 仅持久化与广播 | 非法值回退 `detailed` |
| `SetProxyFilter(f)` | `all`/`available`/`untested`/`attention` | 重新过滤 | 非法值回退 `all` |
| `SetProxyRegion(r)` | string | 按地区名过滤活动组成员，仅内存 | 空串清除筛选 |
| `SetProxyActiveGroup(g)` | string | 更新活动组、重算地区与链路、持久化 | 组不存在时回退首个组 |
| `SelectProxy(group, node)` | string,string | 写回内核并记忆选择 | 组不可手动选择时不发起请求，返回明确原因；内核拒绝时沿用 `errs.Kind` 提示 |
| `TestGroup(group)` | string | 测该组成员并扇出结果 | 内核不可用时不标记测速，提示原因 |
| `TestNode(group, node)` | string,string | 只测该节点 | 同上 |
| `TestAll()` | — | 去重后测全部唯一节点，维护 `TestProgress` | 同上；失败节点单独标记，不中断整体 |

**持久化时机**: `Sort`/`Density`/`Filter`/`Scope`/`ActiveGroup` 变更成功后立即把 `ProxiesState` 写入 `ui_state.json`；`SetProxyQuery` 与 `SetProxyRegion` 仅更新内存，不落盘。写入失败不阻塞界面，但按既有约定记录日志。

## 3. 布局契约

| 元素 | 参数 |
|---|---|
| 页面左右内边距 | 22 |
| 组栏宽度 | 248（内容宽 < 760 时改为顶部下拉） |
| 组栏行高 | 44 |
| 两栏间距 | 16 |
| 工作台头部高度 | 64 |
| 卡片最小宽度 | 200（窄窗下限 184） |
| 卡片间距 | 10 |
| 详细卡片高度 | 60 |
| 紧凑卡片高度 | 36 |
| 网格左右内边距 | 10 / 10 |

**列数公式**: `cols = clamp(floor((W - 20 + 10) / (200 + 10)), 1, 4)`，其中 `W` 为工作台可用宽度。

900 宽窗口减去页面内边距（44）、组栏（248）与两栏间距（16）后 `W = 592`，按 200 只能排 2 列；验收要求 900 宽为 3 列，因此窄窗把卡片下限降到 **184**（`572 = 3×184 + 2×10`）。实现在 `page_proxies_grid.go` 用 184 统一计算并 clamp 到 4 列：1180 窗口 → 4 列（卡片约 206）；900 窗口 → 3 列（卡片 184）；工作台宽 < 592 → 2 列；< 398 → 1 列。1180 及更宽的默认窗口里卡片仍不小于 200。

**降级**: 页面内容宽 < 760 时，隐藏组栏，工作台头部显示组选择下拉（含类型图标与健康摘要）；下拉展开时列出全部组，行为与组栏一致。

## 4. 交互契约

### 组行

- 单击：切换活动组；不改变任何节点的选择。
- 双击/回车：同上（不做额外行为）。
- 上下键：切换活动组；焦点在组栏时生效。
- 行内容：类型图标、组名、当前成员或“未选择”、健康条、成员数、只读标识（自动组）。
- 健康条：可用/总数比例；全部不可用时整条置红并在右侧显示“不可用”。

### 节点卡片

- 卡片主体单击：若组可手动选择 → `SelectProxy`；若不可选择 → 无操作（不触发网络请求）。
- 延时胶囊单击：`TestNode`，不改变选择；事件不冒泡到卡片。
- 嵌套组卡片主体单击：把该组设为父组当前成员。
- 嵌套组卡片“进入”按钮单击：切换活动组到该子组；不改变任何选择。
- 只读组卡片：不显示选中勾，悬停不显示“可选择”提示，但仍可测速。
- 键盘：Tab 进入网格后，方向键移动焦点，Enter 选择，Space 测速；焦点环不低于 2px。

### 工具条

- 搜索框：输入改变 `Query`；右侧 segmented 切换 `Scope`；`Cmd/Ctrl+F` 聚焦；`Esc` 清空并退出焦点。
- 排序/密度/筛选：下拉或 segmented；变更后保持当前组与滚动位置。
- 地区条：`全部` + 前 6 个地区（按 Count 降序）+ “其他 N”下拉；单选，点击已选中的地区取消筛选。
- 全部测速：进行中显示 `Done/Total` 并禁用重复触发；完成后恢复。

### 链路条

- 显示 `模式 · 组1 › 组2 › … › 节点 · 延时`；末端不可用时显示“不可用”，未测显示“未测”。
- 链路过深或循环时显示“链路异常”并保留前 8 层，不阻塞页面。

## 5. 空态与错误态契约

| 状态 | 判定 | 展示 | 动作 |
|---|---|---|---|
| 无订阅 | `!Profile.HasProfile` | 说明 + 导入入口 | 打开导入 / 选择文件 |
| 内核启动中 | `Run.Phase == starting` | 进度说明 | 无（自动重试） |
| 内核失败 | `Run.Phase == failed` | 原因 + 重试 | 重启内核 |
| 有配置未运行 | 其他无节点情况 | 说明 | 查看日志 |
| 过滤无结果 | 有节点但过滤后为空 | 说明 + 当前关键词 | 清空搜索/筛选 |
| 组为空 | 活动组成员为 0 | “该组暂无成员” | 切换组 |

## 6. 可达性契约

- 组行读屏名: `组名，类型，当前成员，可用数/总数，成员数`；自动组追加“只读”。
- 卡片读屏名: `节点名，协议，地区，延时，状态`（选中/可用/不可用/测速中）。
- 嵌套组卡片读屏名: `子组名，组，当前成员`；进入按钮单独可聚焦，读屏名“进入组”。
- 所有下拉与 segmented 提供可读标签；颜色不是唯一信息载体（同时有文字或图标）。

## 7. 性能契约

- 74 节点/11 组与 500 节点/50 组：切组、滚动、搜索、测速刷新帧耗时 ≤ 16ms（测试渲染器口径）。
- 网格只构建可视行；组栏只构建可视行；地区统计与链路解析在 app 层每次快照计算一次，不在视图重复。
- 全部测速请求数 = 唯一节点数；同一节点只发起一次延时请求。

## 8. 持久化契约

- 文件: 现有 `ui_state.json`，新增 `proxies` 段，字段见 `data-model.md`。
- 兼容: 保留未知字段；旧版本文件无 `proxies` 段时使用默认值。
- 原子性: 临时文件 → fsync → rename → 备份，沿用现有实现。
- 失效: 枚举非法或 `activeGroup` 不存在时回退，不删除用户的其余偏好。
