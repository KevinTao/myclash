# Phase 1 Data Model：配置与订阅管理

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-12

本文件描述用户可见语义的数据、文件与状态机；Go 类型由 `tasks.md` 实现。字段命名与 `docs/01` §6 及 Clash Verge 的 `PrfItem` 保持可映射。

---

## 1. 实体

### 1.1 配置项（ProfileItem）

| 字段 | 类型 | 约束 / 默认 | 说明 |
|---|---|---|---|
| `uid` | string | 12 位 hex，创建后不变 | 文件名与引用标识 |
| `name` | string | 非空；导入时取订阅名/URL 主机/文件名 | 展示名，可重命名，不要求唯一 |
| `desc` | string | 空 | 描述 |
| `type` | `remote` \| `local` | 必填 | 远程订阅或本地配置 |
| `url` | string | remote 必须 http(s)；local 为原始路径 | 来源 |
| `file` | string | 默认 `<uid>.yaml` | 正文相对 `profiles/` 的文件名 |
| `status` | `active` \| `pending` \| `failed` | active | 与当前项无关的可用性状态 |
| `last_error` | string | 空 | 最近失败的可读原因（不含凭据） |
| `last_failed_at` | int64 | 0 | 最近失败时间（Unix 秒） |
| `updated` | int64 | 0 | 最近成功获取时间（Unix 秒） |
| `selected` | map[string]string | 空 | 各策略组上次选择（001 已有） |
| `home` | string | 空 | 订阅主页 |
| `icon` | string | 空 | 图标 URL 或缓存文件名 |
| `editable` | bool | false | 远程订阅是否解锁编辑 |
| `option` | Option | 默认值 | 见 1.2 |
| `extra` | map[string]string | 空 | `subscription-userinfo` / 其他元数据 |

**不变量**：
- `uid` 全局唯一；`file` 不与索引项冲突。
- `Index.Current` 为空或指向一个存在的 `uid`。
- 远程项 `url` 非空；本地项 `file` 必须存在（`url` 仅作来源记录）。
- `editable=true` 只允许出现在远程项；本地项恒为可编辑语义，不使用该字段。

### 1.2 订阅字段（Option）

| 字段 | 类型 | 默认 | 约束 |
|---|---|---|---|
| `update_interval` | int（分钟） | 1440 | ≥ 1440；上限 43200（30 天） |
| `user_agent` | string | 空（用默认 UA） | ≤ 256 字符 |
| `timeout` | int（秒） | 30 | 5～120 |
| `with_proxy` | bool | false | 走系统代理 |
| `self_proxy` | bool | false | 走内核代理 |
| `ignore_cert` | bool | false | 忽略证书错误 |
| `allow_auto_update` | bool | true（远程）/false（本地） | 关闭后不参与调度 |
| `enable_merge` | bool | 文件存在即 true | 配置级 merge 启用 |
| `enable_script` | bool | 文件存在即 true | 配置级 script 启用 |

### 1.3 配置索引（ProfileIndex）

| 字段 | 类型 | 说明 |
|---|---|---|
| `current` | string | 当前生效 uid；空表示无 |
| `items` | []ProfileItem | 顺序即界面顺序 |

**操作语义**：
- `Activate(uid)`：仅当项存在且正文可读；失败不改变 `current`。
- `Remove(uid)`：删除条目与正文/merge/script/icon；若删的是 `current`，优先选原下标的下一条，否则上一条；列表空则 `current=""`。
- `RemoveMany(uids)`：先确认（含当前项），再逐个删除；任一失败回滚索引到操作前快照。
- `Move(from,to)`：切片重排，持久化顺序。
- `Upsert(item)`：按 uid 替换，保留原位置；新项追加到末尾。

### 1.4 覆写规则（Override）

| 字段 | 类型 | 说明 |
|---|---|---|
| `scope` | `global` \| `profile` | 层级 |
| `uid` | string | profile 级非空；global 为空 |
| `kind` | `merge` \| `script` | 类型 |
| `enabled` | bool | 启用状态 |
| `path` | string | 文件路径（见 §3） |
| `content` | string | 文件文本（编辑时读入） |

**顺序**（固定，不可调）：内置默认 → 全局 Merge → 全局 Script → 配置 Merge → 配置 Script → 权威字段回填。

### 1.5 运行时配置（RuntimeConfig）

| 字段 | 类型 | 说明 |
|---|---|---|
| `text` | string | 最终 YAML |
| `hash` | string | sha256(text)，用于与内核 bytes 比对 |
| `generated_at` | int64 | 生成时间 |
| `discarded` | []string | 被回填覆盖的字段路径 |
| `stage` / `line` | string/int | 失败时的位置；成功为空 |

**不变量**：`text` 必须同时是写入 `clash-verge.yaml` 的 bytes 与传给内核的 bytes；失败时不更新 `text`。

### 1.6 通知（Notice）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 去重键（如 `update:<uid>:<ts>`） |
| `kind` | `success` \| `error` \| `warning` | 展示样式 |
| `title` / `body` | string | 文案（本地化键 + 参数） |
| `action` | string | 可选动作：`retry` / `open-profiles` / `open-runtime` |
| `created_at` | int64 | 排序与 TTL |

**生命周期**：写入快照 → UI 以 `id` 去重调用 `c.Toast` → 4s 后从快照移除（`action` 类 8s）。

### 1.7 UI 视图模型

| 结构 | 字段 |
|---|---|
| `ProfilesVM` | `Rows []ProfileRow`、`Current string`、`Busy map[string]string`、`Selection []string`、`Filter string`、`EmptyKind` |
| `ProfileRow` | `UID/Name/Desc/Type/URL/Status/UpdatedAt/NextUpdate/LastError/IconBytes/Usage/Expire/IsCurrent/Editable/AutoUpdatePaused/Updating` |
| `EditorVM` | `Open/UID/Title/Text/ReadOnly/Editable/Dirty/Diagnostics/Busy/Error` |
| `OverridesVM` | `Scope/UID/GlobalMerge/GlobalScript/ProfileMerge/ProfileScript/Enabled/Errors` |
| `RuntimeVM` | `Available/Text/Hash/GeneratedAt/Discarded` |

> 大文本（正文、运行时 YAML）在 `Snapshot` 中只放 string 头；复制到视图不产生深拷贝。编辑器缓冲仍由 `Shell` 持有，首次打开从 `EditorVM.Text` 初始化。

---

## 2. 状态机

### 2.1 配置项状态

```text
           导入成功
  (none) ───────────► active
     ▲                  │  ▲
     │ 删除最后一项     │  │ 更新成功 / 切换成功
     │                  ▼  │
     └────────────── failed?（正文仍可用时保持 active + last_error）
```

- `pending`：导入中/正文尚未写入（仅瞬时，界面用 `Busy` 表达）。
- `active`：正文可用；`last_error` 非空表示最近一次更新失败，但旧正文仍生效。
- `failed`：正文不可用（首次导入失败或正文丢失）；不可切换，只能重试/删除。
- 远程解锁编辑：`editable=true` 不改变 `status`，但调度器跳过；界面显示「更新已暂停」。

### 2.2 更新状态（单条）

```text
idle → fetching → validating → writing → idle(success)
                        │
                        └→ failed(last_error, last_failed_at, 正文不变)
```

规则：
- `fetching`/`validating` 期间同一 uid 的再次点击合并为一次（single-flight）。
- 失败不清空 `updated`；成功才更新 `updated` 与 `ETag`。
- 手动成功：`updated = now`（下次 = now + interval）。
- 自动失败：10 分钟后重试一次；再失败等下个周期。

### 2.3 编辑器状态

```text
closed → clean(readonly?) → dirty ⇄ clean
                   │            │
                   └── save ────┘（失败留在 dirty，显示诊断）
```

- `readonly=true` 且未解锁：不可输入；解锁后 `editable=true`，暂停自动更新。
- 关闭/切换/退出：`dirty` 时弹保存/放弃/取消；取消保持打开。
- 保存成功：正文写入 + 管道 + 内核成功后才置 `clean`；失败保持 `dirty`。

### 2.4 列表空态

| 条件 | 展示 | 动作 |
|---|---|---|
| `Rows` 为空 | 导入引导 | 导入 / 新建本地配置 |
| 有配置但当前项不可用 | 失败横幅 | 重试 / 切换其他 / 查看日志 |
| 内核未就绪 | 提示「配置已保存，内核未运行」 | 重启内核 |
| 全部为本地配置 | 不显示「更新全部」 | — |

---

## 3. 文件布局

```text
<AppData>/
├── verge.yaml                     # 仅新增 enable_global_merge / enable_global_script（保留未知键）
├── profiles.yaml                  # Index（items 顺序 + 扩展字段）
├── merge.yaml                     # 全局 Merge（可选）
├── script.js                      # 全局 Script（可选）
├── profiles/
│   ├── <uid>.yaml                 # 正文
│   ├── <uid>-merge.yaml           # 配置级 Merge（可选）
│   └── <uid>.js                   # 配置级 Script（可选）
├── clash-verge.yaml               # 本切片起落盘的运行时配置
├── icons/
│   └── <uid>.<png|jpg|webp>
└── logs/                          # 既有；本切片只写应用日志
```

**写入顺序**：
1. 正文/覆写：临时文件 → fsync → rename → `.bak`
2. `clash-verge.yaml`：同上
3. `profiles.yaml`：最后写，保证索引不指向缺失正文

**权限**：目录 `0700`，文件 `0600`（沿用 `store`）。

---

## 4. 校验规则

| 对象 | 规则 | 失败类别 |
|---|---|---|
| URL | 必须 `http`/`https` 且有主机 | `invalidConfig` |
| 超时 | 5～120 秒 | `invalidConfig` |
| 更新间隔 | 1440～43200 分钟 | `invalidConfig` |
| 名称 | 去空白后非空，≤ 128 字符 | `invalidConfig` |
| 正文 | YAML 顶层为映射；经管道后 `executor.ParseWithBytes` 通过 | `invalidConfig`（带行号） |
| 脚本 | 可编译；存在 `main` 函数；运行 ≤3s、≤128MB | `script` |
| 图标 | png/jpeg/webp；≤1MiB；文件名安全 | `invalidConfig` |
| 覆写 | Merge 顶层为映射；Script 同脚本规则 | `invalidConfig` / `script` |

**错误文案**：所有失败必须映射为 `internal/errs.Kind` + 本地化文案；`Detail` 只用于日志/展开，不直接展示原始堆栈。

---

## 5. 迁移规则（001 → 002）

| 情况 | 处理 |
|---|---|
| 001 的 `profiles.yaml` 只有基础字段 | `Normalize` 补 `option`（interval=1440、timeout=30、auto=true）、`extra={}`、`editable=false` |
| `current` 指向不存在 uid | 清空 `current`，界面进入「无生效配置」 |
| 正文缺失但索引存在 | 标记 `failed`，保留条目供用户重试/删除 |
| 001 无 `clash-verge.yaml` | 首次切换/启动时由管道生成 |
| 001 的 `selected` | 原样保留，切换后回放 |
| 上游 `merge.yaml`/`script.js` 已存在 | 默认启用（`enable_*` 缺省为 true） |
| 未知字段（上游未来字段） | 读取时忽略，写入时按原始 `yaml.Node` 保留（索引做节点级补丁，正文/覆写原样保留注释） |

---

## 6. 并发与一致性

- 所有写路径由 `App.writeMu` 串行；读路径可并发（`RWMutex` 保护快照）。
- 更新/保存/切换/删除同一 uid 时，后到者等待前者完成；不产生交叉写。
- 删除与批量删除在索引快照上计算，成功后一次性写；失败回滚内存与磁盘。
- 内核 apply 与 `clash-verge.yaml` 写入必须在同一临界区，确保查看内容 = 已应用内容。
- 强杀恢复：启动时若 `clash-verge.yaml` 与 `current` 正文不一致，以索引 + 正文重新生成；不信任残留 runtime。

---

## 7. 容量与性能假设

| 项 | 假设 | 验证 |
|---|---|---|
| 配置数量 | 3～50 | 列表基准 50 行 |
| 单份正文 | 500～3000 行 | 编辑基准 3000 行 |
| 策略组/节点 | 30 组 / 500 节点 | 沿用 001 基准 |
| 覆写文件 | ≤ 2000 行 | 管道基准 |
| 图标 | ≤ 1MiB，≤ 50 个 | 内存预算 |
| 快照文本 | 正文/运行时各 ≤ 8MiB | 上限沿用 `MaxBodyBytes` |
