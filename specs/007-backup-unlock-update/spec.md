# Feature Specification: M6 备份同步、解锁检测与应用更新（007-backup-unlock-update）

**Feature Branch**: `007-backup-unlock-update`  
**Created**: 2026-11-25  
**Status**: Draft  
**Input**: User description: "M6 备份/解锁/更新：本地备份与 WebDAV 同步、12 项流媒体与 AI 解锁检测、应用自动更新（复用 mygo.Updater）"  
**Upstream Refs**: `docs/01-product-requirements.md` §5.7（`UL-01`～`UL-03`）、§5.8.6（`ST-32`～`ST-35`、`BG-06`）、§5.8.7（`ST-37`）、§5.8.2（`ST-11`）、`docs/02-technical-architecture.md` §12（M6）

> **边界说明**：
> - M5 中「设置 → 备份与同步」与导航 `/unlock` 均为占位页；本切片将两处占位页替换为完整实现，并在「设置 → 关于」接入真实更新检查与下载安装弹窗。
> - **Clash Verge 迁移向导（`PL-12`）**、无障碍深度审计、RTL 布局与发布签名公证归属 **M7**，不在本切片实现。
> - 应用自动更新直接复用 `mygo.Updater`（`mygo@v0.10.0` 内置签名校验、差分/全量下载与 `mygo.App.Relaunch`）；因 MyClash 采用 `CGO_ENABLED=0` 进程内嵌入 mihomo 内核，内核版本随应用版本统一演进，本切片提供内核版本展示、只读渠道说明与安全重启/回滚保护，不在运行期替换外部二进制。

---

## User Scenarios & Testing *(mandatory)*

### User Story 1 - 本地备份、恢复与自动备份调度（Priority: P1）🎯 MVP

用户在「设置 → 备份与同步」分组中可以一键创建本地 ZIP 备份，查看按时间倒序排列的备份历史列表（含文件名、创建时间、平台标记、大小），对任意备份执行**二次确认后恢复**、删除、导出到指定目录或从外部 ZIP 导入；用户还可以开启「定时自动备份（按小时/天）」与「配置变更即自动备份」，系统使用与手动备份完全一致的 ZIP 格式自动落盘并按上限滚动清理旧备份。

**Why this priority**: 备份与恢复是用户数据安全的底线能力（`ST-32`/`ST-34`/`ST-35`），同时也是后续 WebDAV 云端同步（US2）与 M7 迁移回退的共同底层引擎。

**Independent Test**: 在临时数据目录中创建模拟运行配置、`verge.yaml`、`dns_config.yaml`、`profiles.yaml`、两份全局覆写与多份订阅 YAML，执行 `CreateLocalBackup` 产出 ZIP 并校验清单（7 类文件 + `backup-manifest.json` 含版本号与 SHA-256）；篡改目录后执行 `RestoreLocalBackup`，断言恢复前自动拍快照、恢复后 7 类文件完整还原、内核重载回调被触发；遇到清单格式不是 v2 或含 `../` 路径穿越等非法 ZIP 时，拒绝导入并保留原数据。

**Acceptance Scenarios**:

1. **Given** 用户数据目录包含 `clash-verge.yaml`、`verge.yaml`、`dns_config.yaml`、`profiles.yaml`、自定义规则、链式代理与 2 个订阅 YAML，**When** 点击「立即备份」，**Then** 在 `<dataDir>/backups/` 生成带时间戳与平台标记（如 `myclash-backup-20261125-120000-darwin.zip`）的压缩包，列表立即出现新条目。
2. **Given** 备份历史列表存在一条备份，**When** 点击「恢复」并完成二次确认弹窗，**Then** 先校验 ZIP 完整性与清单版本兼容性，恢复前自动创建回滚快照，原子覆盖目标文件后自动重载内核与刷新界面快照；若中途失败则自动回滚。
3. **Given** 用户开启「配置变更即备份」或「每 24 小时自动备份」，**When** 修改设置、订阅或全局覆写，或到达调度周期，**Then** 后台防抖生成同格式本地备份并出现在历史列表中，且不超过保留份数上限。
4. **Given** 用户尝试导入路径穿越（zip-slip）或缺失清单/校验和不匹配的损坏 ZIP，**When** 执行导入或恢复，**Then** 明确报错阻断，不改写现有任何配置文件。

---

### User Story 2 - WebDAV 云端备份与加密凭据同步（Priority: P1）

用户在「设置 → 备份与同步」分组中打开「WebDAV 配置」弹窗，填写 WebDAV 服务器地址（HTTPS/HTTP）、用户名与密码并测试连接；保存后密码在本地加密存储（绝不明文写入 `verge.yaml` 或日志），用户可一键上传当前备份至 WebDAV、拉取远端备份列表、下载并恢复指定远端备份或删除远端备份。

**Why this priority**: 装机迁移与多设备同步（PRD S6、`ST-33`）高度依赖 WebDAV，复用 US1 的 ZIP 打包/恢复引擎即可快速交付高价值能力。

**Independent Test**: 使用 `httptest.NewServer` 模拟标准 WebDAV（`MKCOL`/`PROPFIND`/`PUT`/`GET`/`DELETE` + Basic Auth），验证连接测试、上传备份、列表解析、下载恢复、删除及 401/404/超时错误提示；断言 `verge.yaml` 中不含明文密码且日志输出经 `logger.Sanitize` 脱敏。

**Acceptance Scenarios**:

1. **Given** 用户在 WebDAV 弹窗填写地址、用户名、密码并点击「测试连接」，**When** 服务器返回 2xx/207，**Then** 提示连接成功；返回 401/403/404/超时时给出清晰可读原因。
2. **Given** 已配置 WebDAV，**When** 保存配置并检查磁盘上的 `verge.yaml`，**Then** 仅存加密密文（如 `enc:v1:...`），不存明文密码，重启后仍可正常解密使用。
3. **Given** 已配置 WebDAV，**When** 点击「备份到 WebDAV」并刷新远端列表，**Then** 远端列表展示新上传的 ZIP（文件名、大小、时间），点击「恢复」经二次确认后下载、验签并还原本地配置。

---

### User Story 3 - 流媒体与 AI 服务解锁检测页 `/unlock`（Priority: P1）

用户点击顶部导航栏「解锁」进入 `/unlock` 页面（替换原占位页），看到 12 个服务的卡片/列表（Netflix、Disney+、YouTube、Prime Video、Bahamut、Bilibili、Spotify、TikTok、ChatGPT、Claude、Gemini、Muse）。用户可点击「检测全部」或针对单个服务点击「检测」；所有探测请求均经当前生效的本机混合端口走代理发起，并发执行并**逐项流式回填**状态（解锁/仅自制剧/未解锁/失败）与地区标识，整体不超过 60 秒；用户可一键复制或导出可读的检测报告用于排障反馈。

**Why this priority**: `UL-01`～`UL-03` 是排障与节点甄别的高频刚需，且 `/unlock` 在导航栏已预留入口，完成后可彻底消除导航栏最后一个占位页。

**Independent Test**: 使用 `httptest.NewServer` 配合本地 HTTP 代理替身模拟 12 个服务的响应（覆盖解锁、仅自制剧、未解锁、超时、网络错误），断言每项探测均经混合端口代理发出、逐项完成即更新 `Snapshot.Unlock`、单项超时不阻塞其他 11 项、复制报告输出可读且无敏感信息。

**Acceptance Scenarios**:

1. **Given** 用户位于 `/unlock` 页且代理内核运行中，**When** 点击「检测全部」，**Then** 12 项立即进入检测中状态，每完成一项即实时刷新其状态徽章（解锁/仅自制剧/未解锁/失败）、地区与耗时，全部在 60s 内结束。
2. **Given** 其中 1 项服务超时或返回 5xx，**When** 全部检测运行中，**Then** 该项标记为「失败」并给出简要原因，其余 11 项不受影响正常产出结果。
3. **Given** 用户仅需验证某一项服务（如 Netflix 或 ChatGPT），**When** 点击该项的「单项检测」，**Then** 仅重新探测该项，保留其余项的已有结果。
4. **Given** 已产生检测结果，**When** 点击「复制报告」，**Then** 剪贴板写入结构化纯文本报告（含时间、当前节点/模式与 12 项状态及地区）。

---

### User Story 4 - 应用自动更新与版本说明（Priority: P0）

用户在「设置 → 关于」分组（或启动自动检查触发时）可执行「检查更新」：调用 `mygo.Updater` 检查新版本，展示新版本号、发布日期与 Markdown 格式版本说明（按警告/提示/常规分级高亮）；用户点击「下载并安装」后实时显示下载进度条与百分比，下载过程中可随时「取消」，安装完成且验签通过后提示「立即重启应用」（调用 `mygo.App.Relaunch`）。若当前为包管理器只读安装或开发构建（`Updater.Enabled() == false`），明确提示原因并提供前往 Release 页面的系统浏览器外链。

**Why this priority**: `ST-37` 为 PRD **P0** 需求，直接复用 `mygo@v0.10.0` 内置的签名验签与差分升级框架，安全性与工程性价比极高。

**Independent Test**: 注入假 `updaterClient` seam 覆盖 5 种场景：已是最新、发现新版本（含进度回调与成功安装后触发重启）、下载中途取消（`context.Canceled` 恢复空闲态）、验签/网络失败提示错误、`Enabled() == false` 展示不可自动更新说明；并在「关于」页验证内核版本展示与安全重启入口。

**Acceptance Scenarios**:

1. **Given** `Updater.Enabled() == true` 且存在新版本，**When** 点击「检查更新」，**Then** 弹出更新对话框展示新版本号、发布时间与分级版本说明（提示/警告/常规）。
2. **Given** 更新对话框已展示新版本，**When** 点击「下载并安装」，**Then** 实时刷新已下载字节/总字节与进度条；点击「取消」立即中止下载并恢复可重试状态；下载验签完成后显示「立即重启」按钮并可调用 `RelaunchApp`。
3. **Given** 当前为开发构建或只读目录安装（`Enabled() == false`），**When** 点击「检查更新」，**Then** 不报错崩溃，清晰提示「当前构建由外部管理或未启用自动更新」并提供浏览器打开发布页入口。
4. **Given** 用户在杂项设置中开启「自动检查更新」，**When** 应用启动完成且距离上次检查超过冷却间隔，**Then** 后台静默检查一次，仅在发现新版本时轻提示通知，不打断用户当前操作。

---

## Functional Requirements

- **FR-001（备份清单）**：本地与 WebDAV 备份包均采用标准 ZIP 格式，包中包括实际存在的配置文件（`clash-verge.yaml`、`verge.yaml`、`dns_config.yaml`、`profiles.yaml`、`profiles/*.yaml`、`rules_config.yaml`、`chains_config.yaml`）及 `backup-manifest.json`（含 `schema_version`、`app_version`、`platform`、`created_at`、各文件 SHA-256）。仅接受清单格式 v2。恢复时，若该备份没有某份全局规则或链式代理覆写，须移除本地对应文件。
- **FR-002（安全恢复）**：恢复前必须校验 ZIP 路径防穿越（zip-slip）、清单版本兼容性与文件 SHA-256；恢复前在临时区创建回滚快照，全部落盘成功后触发内核重载与设置/配置快照刷新；任意一步失败自动回滚。
- **FR-003（自动备份）**：支持按小时/天定时自动备份与「配置变更即备份」（带防抖合并，避免连续保存产生风暴），自动备份落盘到 `<dataDir>/backups/` 并按最大保留份数滚动清理最旧自动备份。
- **FR-004（WebDAV 同步）**：纯 Go `net/http` + `encoding/xml` 实现 `MKCOL`/`PROPFIND`/`PUT`/`GET`/`DELETE` 与 Basic Auth；支持测试连接、上传、列表、下载恢复、删除；超时与鉴权错误转化为清晰中文/英文提示。
- **FR-005（凭据加密与脱敏）**：WebDAV 密码使用 AES-256-GCM 加密后持久化为 `enc:v1:...`（密钥按应用数据目录派生或注入安全存储 seam），永不明文落盘或写入日志/诊断输出。
- **FR-006（12 服务解锁检测）**：`internal/unlock` 实现 12 个独立探测器（Netflix、Disney+、YouTube、Prime Video、Bahamut、Bilibili、Spotify、TikTok、ChatGPT、Claude、Gemini、Muse），均通过当前生效混合端口 HTTP 代理发起请求。
- **FR-007（并发流式与超时隔离）**：全部检测使用并发池，单项超时（默认 12s）与整体超时（60s）严格隔离，每完成一项即回调推进 `Snapshot.Unlock`；支持单项检测与取消。
- **FR-008（检测报告复制）**：支持将当前检测结果格式化为可读纯文本（含时间、模式、12 项状态/地区/说明）并复制到剪贴板。
- **FR-009（应用更新封装）**：`internal/updater` 抽象 `Client` seam 包装 `mygo.Updater`，支持检查更新、预发布通道开关、带进度回调的安装、`context` 取消下载、Markdown 版本说明分级解析与安装后重启。
- **FR-010（导航与占位替换）**：移除 `router.go` 中 `/unlock` 的 `Planned: "v0.4"` 占位标记；替换 `page_settings.go` 中 `settingsGroupBackup` 的 M6 占位态为完整备份与同步面板；在 `page_settings_advanced.go` 的「关于」分组接入更新检查按钮与状态展示。
- **FR-011（代码规模与质量门禁）**：所有新增/修改非测试 `.go` 文件严格 `≤ 500` 行、函数 `≤ 50` 行、`gocyclo ≤ 12`、`lll ≤ 100`、`checkdoc` 0 缺失、`golangci-lint` 0 issues、全仓 `-race` 与 `CGO_ENABLED=0` 三平台构建全绿。
