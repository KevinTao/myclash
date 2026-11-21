---
description: "Task list for 005-service-tun-takeover"
---

# Tasks: 服务模式接管（提权服务 + TUN + 守卫与网络监视）

**Input**: Design documents from `specs/005-service-tun-takeover/`

**Prerequisites**: [plan.md](./plan.md)（必需）、[spec.md](./spec.md)（用户故事）、[research.md](./research.md)、[data-model.md](./data-model.md)、[contracts/](./contracts/)

**Tests**: 本项目把测试作为门禁（`docs/03` §8），因此每个用户故事都包含测试任务；测试先写、先失败、再实现。

**Organization**: 任务按用户故事分组，每个故事可独立实现与验收。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可并行（不同文件、无未完成依赖）
- **[Story]**: 所属用户故事（US1–US5）；Setup/Foundational/Polish 不带
- 每条任务都给出确切的文件路径

## Path Conventions

单项目、单模块：实现位于 `internal/`、`cmd/`、`tools/`，测试与被测文件同目录同包（`docs/04` F-7）。

---

## Phase 1: Setup（共享基础设施）

**Purpose**: 目录、依赖、文档骨架、舞台准备

- [X] T001 更新 `docs/02-technical-architecture.md` §4 包结构：登记 `internal/mihomo/corehost`、`internal/mihomo/sidecar`、`internal/net/guard`，并补 §5.7/§5.8 的实现口径
- [X] T002 新建 `docs/adr/0004-service-mode-and-tun.md`：记录「复用应用二进制 `--core` 托管内核」「`verge.yaml` 追加 `tun` 子映射」「helper 鉴权与路径白名单」三项决策与替代方案
- [X] T003 在 `docs/04-coding-standards.md` §2.5 文件归属表登记 `corehost`、`sidecar`、`guard`、`usecase_service` 等新增位置
- [X] T004 [P] 把 `golang.org/x/sys` 提升为直接依赖：在协议/鉴权代码中 import 后执行 `go mod tidy`，确认 `go.mod` 与 `go.sum` 无多余变更，并在 `THIRD_PARTY_NOTICES.md` 登记（BSD-3-Clause）
- [X] T005 [P] 新建 `tools/buildhelper/main.go`：交叉编译 `./cmd/myclash-helper` 到 `resources/<goos>-<goarch>/bin/`，打印路径与大小；补 `tools/buildhelper/main_test.go`（目标路径推导）
- [X] T006 [P] 从 `internal/ui/shell.go` 迁出顶栏到 `internal/ui/shell_topbar.go`（`topbar`/`proxyMode`/`powerButton`/`statusPill`/`runStatus`），保持行为不变，使 `shell.go` 为后续改动留出 ≤ 500 行余量
- [X] T007 [P] 在 `internal/config/verge/model.go` 增加 `EnableTunMode`、`Tun`、`EnableProxyGuard`、`ProxyGuardDuration` 与 `TunSettings` 类型、默认值与钳制函数（`stack` 枚举、`mtu` 576–9000、守卫周期 5–300）
- [X] T008 [P] 在 `internal/config/uistate/model.go` 增加 `SystemState`（`mode`/`migrationAck`/`serviceVersionSeen`/`guardStopped`/`failures[]`）与归一化，保留未知键；补 `internal/config/uistate/uistate_test.go` 往返/坏值用例

**Checkpoint**: 目录与依赖就绪，可以开始协议与客户端。

---

## Phase 2: Foundational（阻塞所有用户故事）

**Purpose**: 协议、客户端、服务端、内核托管与应用 seam —— 任何用户故事都依赖它们

**⚠️ CRITICAL**: 本阶段完成前不得开始 US1–US5。

### 协议与客户端

- [X] T009 实现 `internal/privilege/proto/frame.go`：20 字节头（`MCS1` + version + kind + flags + id + length）、读写帧、≤ 1 MiB 上限、坏帧分类（`invalidRequest`/`protoMismatch`）
- [X] T010 [P] 实现 `internal/privilege/proto/startcore.go`、`stopcore.go`、`setproxy.go`、`status.go`：8 个 op 的请求/响应结构与字段校验（路径、secret 长度、bypass 列表）
- [X] T011 [P] 写 `internal/privilege/proto/frame_test.go` 与 `ops_test.go`：表驱动覆盖坏 magic/version/kind/flags、超长、重复 id、并发读写、每个 op 的 JSON 往返（覆盖率 ≥ 80%）
- [X] T012 实现 `internal/privilege/client/client.go`：拨号、`ping` 握手、请求/响应按 id 复用、10s/90s 超时、断线重连、`versionMismatch` 映射
- [X] T013 [P] 实现 `internal/privilege/client/dial_unix.go`、`dial_windows.go`、`dial_other.go`（`_other` 返回 `KindUnsupported`）
- [X] T014 [P] 写 `internal/privilege/client/client_test.go`：`net.Pipe` 替身覆盖握手、超时、版本不一致、并发请求、断线（不依赖墙钟，用毫秒级超时）

### 服务端与内核监督

- [X] T015 实现 `internal/privilege/server/auth_unix.go`（`LOCAL_PEERCRED`/`SO_PEERCRED` UID）、`auth_windows.go`（命名管道 PID → SID）、`auth_other.go`
- [X] T016 [P] 实现 `internal/privilege/server/installrecord.go`：`install.json` 原子读写信封、UID/GID/SID 校验、版本字段
- [X] T017 实现 `internal/privilege/server/supervisor.go`：启动内核（新进程组 + stdin 管道 + 日志重定向）、`reload`/`shutdown` 控制、5s 后强杀、10s 孤儿回收计时、PID+启动时间+路径三元组校验
- [X] T018 实现 `internal/privilege/server/server.go` 与 `handler.go`：accept 循环、每连接 id 分发、8 个 op 的分发、路径白名单（`EvalSymlinks` 前缀校验）、并发串行化、审计日志脱敏
- [X] T019 [P] 写 `internal/privilege/server/server_test.go` 与 `supervisor_test.go`：鉴权拒绝、越权 op、路径逃出、幂等 startCore、孤儿回收、超时（覆盖率 ≥ 70%）；另加 `auth_unix_test.go`（darwin/linux 构建标签，无权限环境自动 skip）验证真实 socket 的 UID 校验
- [X] T020 新建 `cmd/myclash-helper/main.go`：`serve` / `install` / `uninstall` / `status` 子命令；`serve` 走 `server.Serve`，安装/卸载委托 `internal/privilege/install`
- [X] T021 [P] 实现 `internal/mihomo/corehost/corehost.go`：解析 `--core` 参数、复用 `embed.Engine`、stdin 读 `reload`/`shutdown`、EOF 退出、`/configs` 就绪等待，内核 stdout/stderr 经 `logger.Sanitize` 写入 `core.log`；补 `corehost_test.go`（含脱敏断言）
- [X] T022 在 `main.go` 增加 `--core` 分支（在 `RequestSingleInstanceLock` 与任何 UI 初始化之前），并补一条「`--core` 不启动 UI、不抢单实例锁」的测试或集成断言

### 服务模式引擎与状态

- [X] T023 实现 `internal/mihomo/sidecar/engine.go`：实现 `Start/Stop/SetMode/Mode`，通过 privilege client 调用 `startCore`/`stopCore`/`replaceCore`，返回 `client.NewUnix` 供应用读取；补 `engine_test.go`（注入假客户端）
- [X] T024 [P] 新建 `internal/app/snapshot_system.go`：`SystemView`（`Service`/`Mode`/`Tun`/`Guard`/`Failures`/`Migration`/`Notes`）与 `PendingFailure`、`MigrationView` 类型；在 `Snapshot` 挂载
- [X] T025 [P] 在 `internal/app/app.go` 增加 seam：`serviceClient`、`installer`、`now`、`notify`、`ifaceLister`，并提供测试注入入口；补 `app_test.go` 断言默认实现可空安全
- [X] T026 [P] 实现 `internal/app/usecase_failures.go`：失败项去重、上限 50、`core`/`service` 类各保留 5 条、解决判定、持久化到 `uistate.SystemState.Failures`；补 `usecase_failures_test.go`
- [X] T027 [P] 实现 `internal/app/usecase_notifications.go`：系统通知封装 + 10 分钟事件键去重 + 语言目录；补 `usecase_notifications_test.go`（注入 notifier）

### TUN 管道

- [X] T028 从 `internal/enhance/stage_defaults.go` 拆出 `internal/enhance/stage_tun.go`：按 `Input.Tun` 写入白名单键（`stack`/`device`/`auto-route`/`route-exclude-address`/`strict-route`/`auto-detect-interface`/`dns-hijack`/`dns-mode`/`mtu`，Linux `auto-redirect`），`enable` 以 GUI 为准，非白名单键保留
- [X] T029 扩展 `internal/enhance/pipeline.go` 的 `Input` 增加 `Tun TunSettings`，删除「始终关闭 TUN」逻辑；补 `stage_tun_test.go`（白名单写入、非白名单保留、非法 stack/MTU 归一化、Linux 专属键）

**Checkpoint**: 协议、服务端、内核托管、TUN 管道与状态骨架可独立测试；US1–US5 可以并行开始。

---

## Phase 3: User Story 1 - 安装提权服务并随时知道它是否可用（Priority: P1）🎯 MVP

**Goal**: 用户能安装/卸载/重装/修复服务，界面准确显示四种状态与版本，授权被拒时零改动、应用仍可用。

**Independent Test**: 按 quickstart S1/S2 完成「未安装 → 安装（1 次授权）→ 运行中 → 停服务 → 30s 内未运行 → 修复 → 运行中 → 卸载」；授权取消路径不产生任何系统改动。

### Tests for US1

- [X] T030 [P] [US1] 写 `internal/privilege/install/install_test.go`：注入 Runner 断言三平台命令序列、幂等安装、卸载顺序（停内核→停服务→删注册项→删文件）、半安装回滚
- [X] T031 [P] [US1] 写 `internal/app/usecase_service_test.go`：四种状态推导、动作单飞、授权被拒映射 `KindNoPrivilege`、版本不匹配 → 修复
- [X] T032 [P] [US1] 写 `internal/ui/page_settings_test.go` 的服务分组用例：四状态渲染、禁用原因可读、动作触发正确

### Implementation for US1

- [X] T033 [US1] 实现 `internal/privilege/install/install.go`：统一安装流程（提权 → 复制 helper → 写 `install.json` → 注册 → 启动 → 校验）、`--force` 修复/重装、卸载、失败回滚
- [X] T034 [P] [US1] 实现 `internal/privilege/install/elevate_darwin.go`（`osascript ... with administrator privileges`）、`elevate_linux.go`（`pkexec`，缺失时给手动命令）、`elevate_windows.go`（`ShellExecuteW runas`）、`elevate_other.go`
- [X] T035 [P] [US1] 实现 `internal/privilege/install/service_darwin.go`（LaunchDaemon plist + `launchctl bootstrap`）、`service_linux.go`（systemd unit + `daemon-reload`/`enable --now`）、`service_windows.go`（`svc/mgr` 创建/删除）、`service_other.go`
- [X] T036 [US1] 实现 `internal/privilege/install/probe.go`：注册项/二进制/socket 探测 → `ServiceStatus` 四态与版本；与 `internal/privilege/client` 握手结果合并
- [X] T037 [US1] 在 `cmd/myclash-helper/main.go` 接通 `install`/`uninstall`/`status` 子命令（被提权时由 helper 自身完成全部动作）
- [X] T038 [US1] 实现 `internal/app/usecase_service.go`：`InstallService`/`RepairService`/`ReinstallService`/`UninstallService`/`RefreshServiceStatus`，动作单飞、后台探测（10s/30s）、结果写 `Snapshot.System.Service`
- [X] T039 [US1] 新建 `internal/ui/page_settings.go`（路由 `/settings` 的真实页面骨架：分组栏 + 内容区）与 `page_settings_system.go` 的服务分组（状态行、四个动作、最近错误、查看日志）
- [X] T040 [US1] 在 `internal/ui/router.go` 去掉 `/settings` 的 `Planned`，并让 `shell.go` 路由到新页面
- [X] T041 [P] [US1] 在 `locales/en.json` 与 `zh-Hans.json` 增加服务状态/动作/错误分类文案，执行 `go tool mygo generate`
- [X] T042 [US1] 在 `main.go` 装配 `install` 与 `client` 的真实实现；设置页的卸载按钮调用 `UninstallService`（清理校验由 US5 补齐）

**Checkpoint**: US1 可独立交付：服务能装、能停、能修、能卸，状态如实。

---

## Phase 4: User Story 2 - 用服务模式托管内核，失败时自动降级（Priority: P1）

**Goal**: 服务模式由 helper 托管内核，应用退出/崩溃后内核被回收；服务不可用时 10 秒内降级到进程内并保持代理可用；服务恢复后自动切回。

**Independent Test**: quickstart S3/S4：服务模式启动 → 退出停止内核 → 强杀后 10s 回收 → 停服务 10s 内降级且代理可用 → 恢复服务 30s 内自动回到服务模式。

### Tests for US2

- [X] T043 [P] [US2] 写 `internal/app/usecase_runtime_mode_test.go`：切服务模式成功/失败、降级（连续 2 次 ping 失败）、恢复、偏好持久化、降级时强制关闭 TUN
- [X] T044 [P] [US2] 写 `internal/mihomo/sidecar/engine_test.go` 的集成用例：注入假 helper 客户端，断言 `Start`→`startCore`、`Stop`→`stopCore`、`SetMode` 走 REST

### Implementation for US2

- [X] T045 [US2] 实现 `internal/app/usecase_runtime_mode.go`：模式偏好读写（`uistate.SystemState.Mode`）、切换状态机（`starting` 单飞）、健康检查（10s/2 次失败）、降级与恢复流程
- [X] T046 [US2] 改造 `internal/app/engine.go`：启动/停止内核时按 `Mode.Actual` 选择 `embed.Engine` 或 `sidecar.Engine`；内核失败写入失败项并触发降级判定
- [X] T047 [US2] 在 `internal/app/lifecycle.go` 的 `stopRuntime` 中按模式停止内核（服务模式先 `stopCore`），并保留「降级后进程内内核可用」的清理顺序
- [X] T048 [US2] 在设置页增加「运行模式」分段（`进程内`/`服务模式`），服务未就绪时禁用并解释；在顶栏状态胶囊追加「（已降级）」
- [X] T049 [P] [US2] 补充 `internal/ui/shell_topbar_test.go`：降级徽标、模式分段禁用原因、与服务状态同源
- [X] T050 [P] [US2] 增加运行模式/降级/恢复文案到 `locales/*.json` 并 `go tool mygo generate`
- [X] T051 [US2] 在 `main.go` 启动顺序中接入健康检查与模式恢复（`Restore` 之前确定引擎，之后再启动观测）

**Checkpoint**: US1 + US2 交付后，服务模式可用且失败可自愈；TUN 仍未开放。

---

## Phase 5: User Story 3 - 开启 TUN，让不认代理的应用也走代理（Priority: P1）

**Goal**: TUN 开关按「校验服务 → 写偏好 → 重建配置 → 服务模式重启 → 核实接管」执行；失败自动回滚；顶栏与设置页状态一致；启动时服务缺失自动关闭并通知。

**Independent Test**: quickstart S5/S6/S7：成功开启（≤ 15s、网卡存在、出口 IP 变化）、失败回滚、服务缺失启动自愈。

### Tests for US3

- [X] T052 [P] [US3] 写 `internal/app/usecase_tun_test.go`：开启成功、服务不可用、内核拒绝、等待超时四种路径；断言回滚后配置/模式/偏好全部还原
- [X] T053 [P] [US3] 写 `internal/ui/shell_topbar_test.go` 的 TUN 用例：服务未就绪点击 → 不改变设置 + 引导卡片；就绪 → 进行中 → 成功；失败 → 回滚 + 失败项
- [X] T054 [P] [US3] 写 `internal/ui/dialog/tun_settings_test.go`：MTU 越界、非法 stack、非法 DNS 劫持、非法 CIDR 的行内错误与保存禁用

### Implementation for US3

- [X] T055 [US3] 实现 `internal/app/usecase_tun.go`：`EnableTun`/`DisableTun`、单飞、开启前快照（配置字节 + 模式 + 偏好）、回滚、`tun.active` 标记、启动自愈（服务不可用则关闭 + 通知）
- [X] T056 [US3] 实现接管核实：读 `GET /configs` 的 `tun.enable` + `net.Interfaces()` 网卡匹配（`device` 名或平台前缀），两者不一致视为失败；写成可注入的 `verifyTun` seam
- [X] T057 [US3] 把 `TunSettings` 接入配置管道调用点（`engine.go`/`usecase_overrides.go` 中构造 `enhance.Input` 的位置），保证偏好变更触发重建
- [X] T058 [US3] 改造 `internal/ui/shell_topbar.go` 的代理方式分段：TUN 可点击、进行中禁用、选中态以 `Tun.Active` 为准；新增内联引导卡片（去安装服务/了解原因）
- [X] T059 [US3] 实现 `internal/ui/dialog/tun_settings.go`：stack/MTU/auto-route/strict-route/auto-detect-interface/DNS 劫持/排除路由/auto-redirect（Linux）与保存流程
- [X] T060 [US3] 在设置页接入 TUN 开关与「TUN 设置…」入口，并展示 `FailureKind` 分类原因
- [X] T061 [P] [US3] 增加 TUN 文案（含四种失败分类）到 `locales/*.json` 并生成

**Checkpoint**: US3 独立交付：TUN 能开、能关、失败能回滚、开机不会假装开启。

---

## Phase 6: User Story 4 - 换网、休眠唤醒或被外部改动后自动恢复接管（Priority: P2）

**Goal**: 网络变化 5 秒内重校验并恢复系统代理/TUN；守卫 30 秒周期重写；连续失败停止并通知；离线不误判；失败项可查可重试。

**Independent Test**: quickstart S8/S12：Wi-Fi 切换与唤醒后恢复、外部改写被守卫改回、连续失败停止、离线不重写、无权限时经 helper 写入成功。

### Tests for US4

- [X] T062 [P] [US4] 写 `internal/net/guard/guard_test.go`：不一致重写、离线跳过、连续 3 次失败停止、周期钳制
- [X] T063 [P] [US4] 写 `internal/net/guard/network_test.go`：事件防抖合并（1s 窗口）、休眠唤醒、连续上下线只触发一次
- [X] T064 [P] [US4] 写 `internal/app/usecase_guard_test.go` 与 `usecase_network_test.go`：守卫启停、停止原因持久化、网络事件触发重校验、失败项去重

### Implementation for US4

- [X] T065 [US4] 实现 `internal/net/guard/guard.go`：周期循环、比对 `Current` 与期望、调用 `Enable`、失败计数与停止回调、单飞
- [X] T066 [US4] 实现 `internal/net/guard/network.go`：`mygo.Network.OnChanged` + `mygo.Power.OnResume` 合并到防抖窗口，向 `app` 投递一个 `Revalidate` 事件
- [X] T067 [US4] 实现 `internal/app/usecase_guard.go`：读偏好启停守卫、停止后写 `uistate.SystemState.GuardStopped`、发一次通知、提供重新启用
- [X] T068 [US4] 实现 `internal/app/usecase_network.go`：网络事件 → 刷新系统代理（必要时重写）+ 核实 TUN + 服务健康检查；离线时跳过写路径
- [X] T069 [US4] 改造 `internal/app/usecase_sysproxy.go`：写失败为 `KindNoPrivilege` 且服务运行中时，经 helper `setProxy`/`clearProxy` 重试一次；其它错误不转投
- [X] T070 [US4] 在 `internal/ui/page_settings_system.go` 增加「代理守卫」开关与周期、「网络监视」说明、失败项列表（重试/查看日志）与空态
- [X] T071 [P] [US4] 增加守卫/网络/失败项文案到 `locales/*.json` 并生成
- [X] T072 [US4] 在 `main.go` 启动守卫与网络监视（`WhenReady` 之后），退出时按顺序停止

**Checkpoint**: US4 独立交付：换网不掉代理、外部改写能自愈、失败不弹窗轰炸。

---

## Phase 7: User Story 5 - 修复/迁移向导与零残留卸载（Priority: P2）

**Goal**: 版本不匹配或 TUN 无服务时出现一次可关闭向导；正常退出、强杀、卸载后四类残留为零（或明确提示）。

**Independent Test**: quickstart S7/S9/S10/S11：向导两种选择与指纹、退出顺序、强杀后启动清理、卸载零残留。

### Tests for US5

- [X] T073 [P] [US5] 写 `internal/app/usecase_migration_test.go`：三种触发条件、指纹去重、两个选择的副作用、条件变化后允许再次提示
- [X] T074 [P] [US5] 写 `internal/ui/dialog/service_migration_test.go`：两个动作、`Esc` 不写指纹、失败保留向导、非阻塞
- [X] T075 [P] [US5] 写 `internal/app/usecase_cleanup_test.go`：退出顺序与单步失败不阻塞、强杀残留检测、服务不可用时的提示

### Implementation for US5

- [X] T076 [US5] 实现 `internal/app/usecase_migration.go`：检测（版本不匹配/TUN 无服务/协议不匹配）、指纹、两个选择、`migrationAck` 持久化、启动时检查一次
- [X] T077 [US5] 实现 `internal/ui/dialog/service_migration.go`：现状说明、两个动作、「不再提示」、`Esc` 语义、失败内联展示
- [X] T078 [US5] 实现 `internal/app/usecase_cleanup.go`：退出顺序（停内核 → 清系统代理 → 拆 TUN → 断 helper → flush 日志）、`tun.active` 标记、启动残留检测与清理
- [X] T079 [US5] 扩展 `internal/app/lifecycle.go` 的 `Shutdown` 调用新清理顺序，并保证每一步独立容错与脱敏日志
- [X] T080 [US5] 扩展 `UninstallService` 为完整清理：先停内核与 TUN、清系统代理、再删服务与注册项；设置页二次确认、卸载后刷新状态，失败保留可重试状态
- [X] T081 [P] [US5] 增加迁移/卸载/清理文案到 `locales/*.json` 并生成
- [X] T082 [US5] 在 `main.go` 的启动流程接入迁移检查（可交互后），并保证向导不阻塞 `Restore`

**Checkpoint**: US1–US5 全部独立可用；系统不留残留。

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: 文档、预览、性能、安全与全量门禁

- [X] T083 [P] 更新 `docs/adr/0004-service-mode-and-tun.md` 为最终版（含协议表、状态机、失败边界）
- [X] T084 [P] 更新 `docs/02-technical-architecture.md` §5.7/§5.8/§12（M4 完成状态）与 `docs/04` §2.5 登记
- [X] T085 [P] 更新 `README.md`：服务/TUN 使用说明、权限提示、`tools/buildhelper` 命令、包体积与服务模式说明
- [X] T086 [P] `tools/preview` 增加 `/settings` 页面的示例数据与截图（浅/深色），并补渲染断言
- [X] T087 [P] 安全走查 `internal/privilege/`、`internal/app/usecase_sysproxy.go`、`internal/core/logger`：协议鉴权、路径白名单、日志/通知脱敏、失败项不含敏感信息；结论写入 `docs/adr/0004-service-mode-and-tun.md`
- [X] T088 [P] 检查所有新增/修改非生成文件 ≤ 500 行、函数 ≤ 50 行、`gocyclo` ≤ 12；超限即拆分
- [X] T089 运行全量门禁：`go test ./...`、`go test -race ./internal/...`、`go vet`、`vet -tags mygo_noinspector`、`checkdoc`、`gofmt`、`mygo generate`、`golangci-lint`
- [X] T090 覆盖率检查：`internal/privilege/proto` ≥ 80%、`client` ≥ 80%、`server` ≥ 70%、`install` ≥ 70%、`enhance` ≥ 80%、`internal/ui` ≥ 50%，总覆盖率不下降
- [X] T091 性能测量并写入 `specs/005-service-tun-takeover/quickstart.md` §6 与 `docs/design-preview/`：主界面 p95 帧耗对比 004 基线（增幅 ≤ 10%）、服务/守卫常驻内存增量 ≤ 10MB、包体积记录
- [ ] T092 按 `quickstart.md` §5 执行 S1–S12，并把结果回填 §8 验收表
- [ ] T093 核对 `Refs: ST-02/ST-05/PL-06/PL-07/PL-10/PL-13/BG-02/BG-08/BG-10` 在提交信息与 PR 描述中完整
- [X] T094 更新 `progress.md` 为完成态并勾选 `tasks.md` 全部任务；记录门禁、覆盖率、性能与遗留项（`docs/03` §5.1）

---

## 需求覆盖（FR → 任务）

| FR | 任务 |
|---|---|
| FR-001～FR-005 | T036、T038、T039、T080 |
| FR-006 | T005、T033 |
| FR-007～FR-009 | T009、T012、T015、T018、T019 |
| FR-010 | T021、T027 |
| FR-011～FR-015 | T045、T046、T047、T048 |
| FR-016～FR-022 | T055、T056、T057、T058、T060 |
| FR-023～FR-027 | T026、T065、T066、T067、T068、T070 |
| FR-028～FR-030 | T076、T077 |
| FR-031～FR-033 | T078、T079、T080 |
| FR-034 | T069 |
| SC-001～SC-008 | T089–T094 |

## Dependencies & Execution Order

### Phase Dependencies

- **Setup（Phase 1）**: 无依赖，可立即开始；T001–T003 与代码并行。
- **Foundational（Phase 2）**: 依赖 Setup；**阻塞所有用户故事**。
- **US1（Phase 3）**: 依赖 Phase 2；MVP。
- **US2（Phase 4）**: 依赖 Phase 2；与 US1 可并行（不同文件），但 `main.go` 装配需在 US1 之后。
- **US3（Phase 5）**: 依赖 Phase 2 + US1（服务可用判定）+ US2（服务模式内核）。
- **US4（Phase 6）**: 依赖 Phase 2 + US3（TUN 核实）；与 US5 可并行。
- **US5（Phase 7）**: 依赖 US1/US3/US4（迁移触发与清理对象）。
- **Polish（Phase 8）**: 依赖全部故事。

### User Story Dependencies

| 故事 | 依赖 | 说明 |
|---|---|---|
| US1 | Foundational | 只有协议/服务端/安装器，不需要 TUN |
| US2 | Foundational + US1 | 需要真实/假服务客户端；可用假客户端并行开发 |
| US3 | US1 + US2 | TUN 需要服务就绪与服务模式内核 |
| US4 | US3 | 需要核实 TUN 状态 |
| US5 | US1 + US3 + US4 | 迁移条件覆盖服务/TUN；清理覆盖守卫 |

### Within Each User Story

测试先写并确认失败 → 模型 → 用例/服务 → UI → 文案 → 集成。每个故事结束跑一次 `go test ./internal/... -run '<Story>'` 与对应 UI 用例。

### Parallel Opportunities

- Phase 1：T004、T005、T006、T007、T008 可并行。
- Phase 2：T010/T011、T013/T014、T016、T019、T021、T024/T025/T026/T027 可并行；T012 依赖 T009，T017/T018 依赖 T015/T016。
- US1：T030/T031/T032 三份测试可并行；T034/T035 平台实现可并行。
- US2：T043/T044 可并行；T045 与 T046 需串行。
- US3：T052/T053/T054 可并行；T055→T056→T057 串行。
- US4：T062/T063/T064 可并行；T065→T067→T068→T069 串行。
- US5：T073/T074/T075 可并行；T076→T077→T078→T079 串行。

---

## Parallel Example: User Story 1

```bash
# 三份测试先行，确认失败
go test ./internal/privilege/install -run TestInstall -count=1     # 期望 FAIL（未实现）
go test ./internal/app -run TestService -count=1                  # 期望 FAIL
go test ./internal/ui -run TestSettingsService -count=1           # 期望 FAIL

# 平台实现可并行
# A: internal/privilege/install/elevate_darwin.go + service_darwin.go
# B: internal/privilege/install/elevate_linux.go + service_linux.go
# C: internal/privilege/install/elevate_windows.go + service_windows.go
```

## Parallel Example: User Story 3

```bash
go test ./internal/app -run TestTun -count=1
go test ./internal/ui -run TestTopbarTun -count=1
go test ./internal/ui/dialog -run TestTunSettings -count=1
```

---

## Implementation Strategy

### MVP First（仅 US1）

1. 完成 Phase 1 + Phase 2。
2. 完成 US1 → 按 quickstart S1/S2 验证。
3. 此时可演示「安装服务、看到状态、修复、卸载」，但还不能 TUN。

### Incremental Delivery

1. US1 → 服务可安装可诊断（Demo 1）。
2. US2 → 服务模式内核 + 降级（Demo 2）。
3. US3 → TUN 全量接管（Demo 3，核心卖点）。
4. US4 → 网络自愈与守卫（Demo 4，长期可靠性）。
5. US5 → 迁移与零残留（可发布候选）。
6. Polish → 门禁、性能、文档、截图。

### 团队并行

- 两人：A 负责 P1–P3（协议/服务端/安装器），B 负责 P4/P6 的 UI 与管道；P5 汇合。
- 三人：第三人负责 P8（守卫/网络）与 P9（迁移/清理），但需在 US3 接口稳定后开始。

---

## Notes

- [P] 任务 = 不同文件、无未完成依赖。
- 每个用户故事必须能独立演示；不得把 US3 的 TUN 逻辑塞进 US1 的安装流程。
- 测试先失败再实现；禁止墙钟等待与真实网络。
- 提交信息必须回答「问题/方案/影响面/验证」并带 `Refs`；单 PR ≤ 400 行、≤ 3 包。
- `--core`、`install.json`、`tun.*` 白名单是安全边界，任何改动都必须同步 `contracts/` 与 ADR。
