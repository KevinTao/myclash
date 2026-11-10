# Phase 1 Data Model：本切片的实体与状态机

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-11

本文件只描述**用户可见语义**的数据与状态，不含 Go 类型定义（实现见 `tasks.md` 拆解后的任务）。命名与 `docs/01` §6 的配置字段保持可映射关系，便于后续与 Clash Verge 的数据格式对接。

---

## 1. 实体

### 1.1 应用设置（AppSettings）

用户可配置且需要持久化的偏好，跨重启保留。

| 字段 | 说明 | 取值 / 约束 |
|---|---|---|
| `theme` | 外观 | `light` / `dark` / `system`（默认 `system`） |
| `language` | 界面语言 | BCP 47 标签；首版 `en`、`zh-Hans`；默认跟随系统，无匹配回退 `en` |
| `startPage` | 启动时显示页面 | 路由标识；默认「首页」 |
| `trayClick` | 托盘点击行为 | `showWindow` / `menu` / `none`；默认 `showWindow` |
| `lastPage` | 上次停留页面 | 路由标识；用于「记住上次页面」 |

**校验**：`theme`、`language`、`trayClick` 非法值一律回落到默认值并记录一条 Warn（不得崩溃）；`startPage`/`lastPage` 指向不存在的路由时回落到首页。

**持久化**：`ui_state.json`（原子写）。

---

### 1.2 订阅配置（Subscription）

一份用户导入的配置来源。

| 字段 | 说明 | 约束 |
|---|---|---|
| `id` | 稳定标识 | 创建时生成，永不变更；用于文件名与引用 |
| `name` | 显示名 | 非空；默认取导入时的文件名或域名 |
| `source` | 来源 | `remote`（URL）或 `local`（文件路径） |
| `location` | URL 或路径 | `remote` 必须是 http/https；`local` 必须是存在的文件 |
| `updatedAt` | 最近一次成功获取时间 | 时间戳；从未成功则为空 |
| `status` | 状态 | `pending` / `importing` / `active` / `failed` / `disabled` |
| `lastError` | 最近一次失败原因 | 仅 `failed` 时存在；含 `Kind` 与用户可读描述 |
| `isCurrent` | 是否当前生效 | 全局至多一个为真 |

**校验**：
- 导入前校验 URL 协议与可达性；本地文件校验存在性与可读性。
- 内容非空且能被识别为配置（阶段 B 起用内核解析校验；阶段 A 只校验非空与基本结构）。
- 失败时**不得**修改已有 `isCurrent` 指向。

**不变量**：任意时刻 `isCurrent == true` 的条目数 ∈ {0, 1}。

---

### 1.3 策略组（ProxyGroup）

配置中定义的一组可选出口。

| 字段 | 说明 | 约束 |
|---|---|---|
| `name` | 组名 | 配置内唯一 |
| `type` | 组类型 | `select` / `url-test` / `fallback` / `load-balance` / `relay` / 其他（原样展示，未知类型按只读处理） |
| `members` | 成员节点名 | 可为空（空组显示空态） |
| `now` | 当前选中节点 | 必须在 `members` 中；否则显示「未选择」 |
| `collapsed` | 界面折叠状态 | 仅本地界面状态，不写入配置 |

---

### 1.4 节点（Node）

| 字段 | 说明 | 约束 |
|---|---|---|
| `name` | 名称 | 组内唯一 |
| `type` | 协议类型 | 原样展示（不在此层校验） |
| `delay` | 最近一次延迟（毫秒） | 0 表示未测；测试失败用 `unavailable` 标记而非 0 |
| `testedAt` | 最近测试时间 | 用于判断是否过期（30 分钟） |
| `available` | 是否可用 | 未知 / 可用 / 不可用 |

---

### 1.5 运行状态（RunState）

应用对外暴露的唯一状态视图，首页与托盘都读它。

| 字段 | 说明 | 取值 |
|---|---|---|
| `phase` | 内核阶段 | `notRunning` / `starting` / `ready` / `failed` |
| `mode` | 代理模式 | `rule` / `global` / `direct`；未知原样展示 |
| `currentSubscription` | 当前配置 id | 可为空（无配置） |
| `currentGroup` / `currentNode` | 首页展示的当前出口 | 可为空 |
| `traffic` | 实时速率 | `up` / `down`（字节/秒）+ `upTotal` / `downTotal` |
| `connections` | 活跃连接数 | ≥ 0 |
| `failure` | 失败信息 | `kind` + `detail`；仅 `failed` 时存在 |
| `updatedAt` | 状态更新时间 | 时间戳 |

**状态机**：

```
notRunning ──start──> starting ──ok──> ready
                          │
                          └──error──> failed ──retry──> starting
ready ──reload/config change──> starting
ready ──stop/quit──> notRunning
failed ──stop/quit──> notRunning
```

**规则**：
- `starting` 超过阈值（阶段 C 定为 10s）必须转 `failed` 并给出 `KindTimeout`，不得无限等待（FR-026）。
- `failed` 时首页与代理页都必须显示原因与「重试」入口。
- 任何状态下，界面都必须可操作（不得整窗阻塞）。

---

### 1.6 系统代理状态（SysproxyState）

| 字段 | 说明 | 约束 |
|---|---|---|
| `enabled` | 是否启用 | 以**系统实际值**为准，不是用户意图 |
| `host` / `port` | 代理地址与端口 | 默认 `127.0.0.1` + 混合端口 |
| `pacUrl` | PAC 地址 | 仅在 PAC 模式存在 |
| `bypass` | 绕过列表 | 字符串数组；空表示不绕过 |
| `mode` | 代理形式 | `manual` / `pac` / `off` |
| `lastError` | 最近一次失败 | 含 `Kind`（如 `KindNoPrivilege`） |

**不变量**：界面展示的 `enabled` 必须来自一次真实读取（应用启动、切换后、以及周期性校验）；用户手动在系统设置中修改后，应用在下一次校验时必须如实反映（FR-019）。

**状态机**：

```
off ──enable──> enabling ──ok──> on
                    └──error(privilege/other)──> off + 错误提示
on ──disable──> disabling ──ok──> off
                    └──error──> on + 错误提示（保持原状，不假装成功）
on/off ──系统外部修改──> 下一次校验时纠正视图
```

---

### 1.7 提示（Notice）

一次性的用户反馈（Toast 或对话框）。

| 字段 | 说明 | 约束 |
|---|---|---|
| `level` | 级别 | `info` / `success` / `warning` / `error` |
| `messageKey` | 文案键 | 必须存在于 i18n 目录（禁止自由文本） |
| `params` | 文案参数 | 与 `messageKey` 的占位符匹配 |
| `action` | 可选动作 | 如「重试」「打开日志」「去设置」 |

**规则**：同一 `messageKey` 在 5 秒内不重复弹出；`error` 级别的提示必须可被用户主动关闭。

---

## 2. 关系

```
AppSettings 1 ──── 0..1 Subscription (isCurrent)
Subscription 1 ──── * ProxyGroup
ProxyGroup  1 ──── * Node
RunState    * ──── 引用 Subscription / ProxyGroup / Node（只读快照）
SysproxyState 独立（反映系统真实状态）
Notice       独立（一次性）
```

**关键约束**：`RunState`、`SysproxyState`、`Notice` 都是**派生数据**，不得反向成为配置来源。配置文件（`verge.yaml` / `profiles.yaml`）才是用户意图的唯一来源；两者冲突时以「用户意图 + 系统真实状态」共同决定展示（例如用户开了开关但系统被外部关闭 → 显示为关闭并提示）。

---

## 3. 与配置文件的映射（供阶段 B 使用）

| 实体字段 | 落盘位置 | 说明 |
|---|---|---|
| `Subscription.*` | `profiles.yaml` 的 `items[]` | 与 Clash Verge 的 `PrfItem` 字段对齐 |
| `Subscription.location`（local） | `profiles/<id>.yaml` | 内容本体 |
| `AppSettings.theme/language/startPage/trayClick` | `verge.yaml` 的 `theme_mode` / `language` / `start_page` / `tray_event` | 沿用原字段名 |
| `AppSettings.lastPage`、列的显隐与宽度 | `ui_state.json` | 原生 UI 无 localStorage，单独存放 |
| `SysproxyState` | 不落盘 | 每次从系统读取 |
| `RunState` | 不落盘 | 运行时派生 |

> 阶段 A 只需实现 `AppSettings`（含 `ui_state.json` 读写）与 `Notice`；其余实体在阶段 B/C 落地，但字段与状态机现在就定下来，避免后续返工。
