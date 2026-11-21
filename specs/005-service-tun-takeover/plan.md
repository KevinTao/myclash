# Implementation Plan: 服务模式接管（提权服务 + TUN + 守卫与网络监视）

**Branch**: `main`（主干开发） | **Date**: 2026-11-17 | **Spec**: [spec.md](./spec.md)

## 里程碑序列与本次位置

`docs/03` §5.1 规定「每个里程碑（架构文档 §12）对应一个 `specs/` 目录」。按此序列，本切片是**第 4 个交付里程碑**；`004` 是临时界面优化，不占里程碑位：

| 步骤 | 里程碑（`docs/02` §12） | 交付 | 对应 spec | 状态 |
|---|---|---|---|---|
| 1 | M1 垂直切片 | 外壳 + 首页 + 代理页 + 系统代理 + 托盘 | `001-core-shell-proxy` | 已交付 |
| 2 | M2 配置与内核 | 配置页 + 订阅 + 13 阶段管道 + 覆写 | `002-config-profiles` | 已交付 |
| 3 | M3 观测 | 连接 + 规则 + 日志 + 自动断连 | `003-observability` | 已交付 |
| — | （临时优化，不占位） | 代理页双栏工作台 | `004-proxies-master-detail` | 已交付 |
| **4** | **M4 接管与提权** | **服务安装/迁移 + TUN + 守卫 + 网络监视** | **`005-service-tun-takeover`（本计划）** | **规划中** |
| 5 | M5 设置全量 | 其余设置组 + 对话框 + 设置搜索 | 待规划 | — |
| 6 | M6 备份/解锁/更新 | WebDAV + 备份 + 解锁检测 + 更新 | 待规划 | — |
| 7 | M7 打磨发布 | 无障碍 + RTL + 迁移向导 + 签名公证 | 待规划 | — |

> 目录编号 `005` 只是 spec-kit 的顺序号，不代表「第 5 个里程碑」。本计划的范围严格取自 M4，不提前引入 M5 的设置全量、PAC、外部控制器、开机自启与静默启动。
>
> 旁证：`specs/003-observability/spec.md` 的范围边界明确写着「TUN 与提权服务（M4）」，说明 M3 交付时已把本切片排为下一个里程碑；`004` 只是同期的界面优化。

**范围约定**：本计划覆盖 `docs/02` §12 里程碑 **M4 接管与提权**，把 `docs/01` 的 ST-02/ST-05、PL-06/PL-07/PL-10/PL-13、BG-02/BG-08/BG-10 与 NFR-06/08/09 落成可交付实现：提权服务的安装/卸载/重装/修复与状态、服务模式内核托管与自动降级、TUN 开关全流程与白名单、系统代理守卫与网络变化重设、迁移/修复向导、退出与强杀的零残留清理，以及设置页「系统与权限」首个分组与顶栏 TUN 分段。**不在本计划内**：设置全量（M5）、备份/WebDAV/解锁检测/自动更新（M6）、单实例深链与 PAC（M5/M6）、轻量模式（M5/M7）、14 语言与 RTL（M7，本切片中英）。

## Summary

在 001–003 三个里程碑与 004 临时界面优化交付的「进程内内核 + 系统代理 + 托盘 + 观测三页 + 代理页工作台」之上，新增一层**权限与托管**，不改写既有内核/配置/观测链路：

1. **提权协议与客户端**（`internal/privilege/proto`、`client`）：20 字节头 + JSON body 的长度前缀帧、8 个白名单操作、版本握手、10s/90s 分级超时、坏帧与越权拒绝，覆盖率 ≥ 80%。
2. **提权服务端与内核监督**（`internal/privilege/server`、`cmd/myclash-helper`）：对端 UID/SID 鉴权、路径白名单、幂等 `startCore`、stdin 控制与 EOF 退出、10 秒孤儿回收、`setProxy`/`clearProxy` 特权系统代理。
3. **内核的第二种托管形态**（`internal/mihomo/corehost` + `main.go --core`）：复用应用二进制以 root 运行内核，`internal/mihomo/sidecar` 实现既有 `kernelEngine` 接口，应用与内核仍是独立进程。
4. **安装器与状态探测**（`internal/privilege/install`）：macOS LaunchDaemon / Linux systemd / Windows SCM 的安装、卸载、重装、修复与注册项探测，提权走 `osascript` / `pkexec` / `runas`，全程幂等并可回滚半安装。
5. **应用编排**（`internal/app/usecase_service.go`、`usecase_runtime_mode.go`、`usecase_tun.go`、`usecase_guard.go`、`usecase_network.go`、`usecase_migration.go`、`usecase_failures.go`、`usecase_notifications.go`、`usecase_cleanup.go`、`snapshot_system.go`）：服务状态与动作、运行模式与降级/恢复、TUN 开关与回滚、守卫与网络监视、失败项队列、迁移指纹。
6. **TUN 配置管道**（`internal/config/verge` + `internal/enhance`）：`enable_tun_mode` + `tun.*` 白名单写入、非白名单键保留、`/configs` 与网卡双重核实。
7. **界面**（`internal/ui/page_settings.go`、`page_settings_system.go`、`shell_topbar.go`、`dialog/tun_settings.go`、`dialog/service_migration.go`）：设置页首个分组、顶栏 TUN 分段、TUN 设置对话框、迁移向导、内联安装引导。
8. **持久化与清理**（`internal/config/uistate`）：`ui_state.json` 的 `system` 段（模式偏好、迁移指纹、守卫停止、失败项）；`tun.active` 标记与启动残留清理。

**关键取舍**：内核进程复用应用二进制（`--core`），不新增第二份 mihomo；TUN 细节存 `verge.yaml` 的追加键 `tun`；服务状态与内核状态分离，避免「服务在跑=内核在跑」的假象。

## Technical Context

**Language/Version**: Go 1.27.3（`go.mod` 固定；纯 Go，`CGO_ENABLED=0`）

**Primary Dependencies**:
- `github.com/egoist/mygo` v0.8.3（`App.OnBeforeQuit`、`mygo.Network.OnChanged`、`mygo.Power.OnResume`、`NewNotification`、`ui.Tester`；不新增 UI 框架）
- `github.com/metacubex/mihomo` v1.19.33（`executor.ParseWithBytes`/`ApplyConfig`、`route.ReCreateServer`、`GET /configs` 的 `tun.enable`；TUN 由 root 下的 sing-tun 提供）
- `golang.org/x/sys`（由间接依赖提升为直接依赖：`unix.GetsockoptUcred`/`GetsockoptXucred`、`windows/svc/mgr`、`windows` 令牌与命名管道 API；许可证 BSD-3-Clause，兼容 GPL-3.0）
- `gopkg.in/yaml.v3`（`verge.yaml` 保留未知字段）
- 标准库：`net`、`os/exec`、`encoding/json`、`crypto/rand`、`log/slog`、`context`、`sync`、`time`

**Storage**:
- `<AppData>/verge.yaml`：追加 `enable_tun_mode`、`tun.*`、`enable_proxy_guard`、`proxy_guard_duration`；继续用 `store.MergeYAMLKeepingUnknown` 原子写并保留未知键。
- `<AppData>/ui_state.json`：追加 `system { mode, migrationAck, serviceVersionSeen, guardStopped, failures[] }`；沿用 `uistate` 的 `Unknown` 保留与归一化。
- helper 侧：`install.json`（路径/UID/SID/版本，root 0644）与 `state.json`（运行内核 PID/启动时间/可执行路径，root 0600），原子写。
- 标记：`sysproxy.active`（既有）、`tun.active`（新增）；`core.sock`（0600，chown 安装用户）；`logs/core.log`（root 写，应用只读）。

**Testing**:
- 单元：`internal/privilege/proto`（表驱动帧编解码）、`client`（`net.Pipe` 替身）、`install`（注入 Runner 的命令构造）、`guard`（注入 sysproxy）、`enhance`（TUN 阶段）。
- 视图：`ui.NewTester` 覆盖 `contracts/system-ui.md` §7 的 7 条；无窗口、无真实服务。
- 应用：注入 `serviceClient`/`installer`/`sysproxy`/时钟 seam，覆盖降级/恢复/回滚/守卫/失败项；禁止墙钟等待。
- 集成（手工）：真机授权、真实 TUN、真实服务安装见 `quickstart.md` §5 的 S1–S12。

**Target Platform**: macOS 13+（LaunchDaemon）、Windows 10 1809+（SCM + 命名管道）、Linux（systemd + polkit）；`_other.go` 兜底保证任意 `GOOS` 可编译。

**Project Type**: 桌面应用（单模块、单二进制 + 一个 ~5MB helper）。

**Performance Goals**:
- 服务/TUN 探测全部在后台 goroutine，首帧不阻塞；状态变化 ≤ 30s 反映，健康检查 10s，网络变化恢复 ≤ 5s。
- TUN 开启到回显 ≤ 15s（`SC-001` 路径 ≤ 60s，含一次授权）。
- 服务/守卫常驻内存增量 ≤ 10MB；主界面 p95 帧耗增幅 ≤ 10%（`SC-007`）。
- 协议单请求开销：帧头 20B，`status` 往返 ≤ 5ms（本机 socket），不进入 UI 帧路径。

**Constraints**:
- **单文件 ≤ 500 行**（`docs/04` F-3）。`internal/ui/shell.go` 当前 495 行，本切片必须先把顶栏相关函数迁到 `internal/ui/shell_topbar.go` 再改 TUN 分段；`internal/app/app.go`、`engine.go` 也不得继续膨胀，新增状态放 `snapshot_system.go`、新增用例独立文件。
- **函数 ≤ 50 行、`gocyclo` ≤ 12**；全部包/类型/函数/导出字段中文注释（`checkdoc`）。
- **严格单向依赖**：`ui → app → {config, enhance, core, mihomo, net, privilege}`；`privilege` 不 import `app`/`ui`；`mihomo/sidecar` 只 import `privilege/client` 与 `mihomo/client`。
- **提交/PR**：单 PR ≤ 400 行（不含测试与生成物）、≤ 3 个包；本切片拆 10 个 PR（见 §PR 切片）；每个 `feat` 提交带 `Refs: ST-02/ST-05/...`。
- **新增子包**：`internal/privilege/{proto,client,server,install}` 已在 `docs/02` §4 与 `docs/04` §2.5 登记；`internal/mihomo/corehost`、`internal/mihomo/sidecar`、`internal/net/guard` 为新增，必须同步 `docs/02` §4 并提交 **ADR-0004**（服务模式与 TUN 的托管边界）。
- **安全**：helper 不提供任意命令/路径/URL；配置正文只从记录的数据目录读取；日志与失败项不含 secret、订阅 URL、节点密码；socket/管道只允许安装用户。
- **兼容**：`verge.yaml`/`ui_state.json` 只做追加键；旧版本数据直接可读；Clash Verge 读取时忽略追加键。

**Scale/Scope**: 34 条 FR / 8 条 SC / 5 个用户故事（US1–US3 为 P1，US4–US5 为 P2）；新增约 25 个实现文件与对应测试（合计约 45 个 Go 文件）；10 个 PR，每 PR ≤ 400 行、≤ 3 包。

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 判定 | 依据 / 落实方式 |
|---|---|---|
| I. 单进程、纯 Go、无 WebView | ✅ PASS（拓扑边界见 ADR-0004） | 界面与业务仍是单一 Go 进程、无 WebView、无前端构建链；服务模式额外启动的是**同一二进制的 `--core` 内核进程**与 ~5MB helper，这正是 `docs/02` §5.5/§5.7 与 M4 已批准的托管模型。本切片用 ADR-0004 把「谁以什么权限启动内核」固化，不改变「UI 单进程」这一原则的实质 |
| II. 状态即真相，界面是状态的函数 | ✅ PASS | 服务/模式/TUN/守卫/失败项全部经 `app.publish` 写入 `Snapshot.System`；UI 只读；探测在后台 goroutine，视图内无网络/文件/进程调用；唯一的视图态是对话框草稿（TUN 表单），保存才落库 |
| III. 错误必须分类、可恢复、可解释 | ✅ PASS | 协议 `code` 映射到既有 `errs.Kind`（`KindNoPrivilege`/`KindServiceAbsent`/`KindTimeout`/`KindUnsupported`/`KindInvalidConfig`/`KindConflict`）；每类错误都有「原因 + 下一步」；TUN 失败自动回滚；服务不可用自动降级；失败项可重试 |
| IV. 用户数据不可损坏，兼容不可破坏 | ✅ PASS | `verge.yaml`/`ui_state.json` 只追加键并保留未知字段；helper 侧 `install.json`/`state.json` 原子写；`tun.*` 只覆盖白名单键，用户其他 TUN 高级键保留；旧数据可直接读取 |
| V. 安全默认、隐私默认 | ✅ PASS | 对端 UID/SID 鉴权 + 路径白名单 + 8 个操作白名单；socket 0600/管道 ACL；配置正文只从记录目录读；secret 仅内存传递；日志/失败项/通知脱敏；授权被拒零改动；默认监听仅本机 |
| VI. 可测量的质量门禁 | ✅ PASS | 协议/客户端/安装器 ≥ 80% 或 70% 覆盖；UI 7 条契约用例；`quickstart.md` 的 S1–S12、帧耗/内存/体积表格；`go test -race`、`vet`、`checkdoc`、`golangci-lint`、`mygo generate` 全绿 |

> **F-5 工程化核对**：新增 `internal/mihomo/corehost`、`internal/mihomo/sidecar`、`internal/net/guard` 三个子包，将 ① 更新 `docs/02` §4 包结构；② 提交 `docs/adr/0004-service-mode-and-tun.md`；③ 在 `docs/04` §2.5 表登记。`internal/privilege/*` 与 `cmd/myclash-helper` 已在架构文档中预留，无需新增 ADR，但需补实现细节。

## Project Structure

### Documentation (this feature)

```text
specs/005-service-tun-takeover/
├── spec.md                  # 规格（33 FR / 8 SC / 5 US）
├── checklists/
│   └── requirements.md      # 规格质量检查表
├── research.md              # Phase 0：11 项技术决策
├── data-model.md            # Phase 1：实体、状态机、持久化、快照契约
├── contracts/
│   ├── helper-protocol.md   # 提权服务协议 v1（帧、鉴权、8 个操作、超时）
│   └── system-ui.md         # 顶栏/设置页/TUN 对话框/向导/通知/测试锚点
├── quickstart.md            # 构建、门禁、S1–S12 手工验收、性能与排查
├── plan.md                  # 本文件（含里程碑映射与 10 个 PR 切片）
├── progress.md              # 规划/实现交接（docs/03 §5.1 要求）
└── tasks.md                 # Phase 2 输出（/speckit-tasks 生成）
```

### Source Code (repository root)

> 所有新增及修改的非生成 `.go` 文件严格 ≤ 500 行。

```text
myclash/
├── main.go                                   # 新增 --core 分支（在单实例/UI 之前）；装配 helper 客户端、安装器、守卫、TUN 用例
├── cmd/
│   └── myclash-helper/
│       └── main.go                           # helper 入口：serve | install | uninstall | status
├── tools/
│   └── buildhelper/
│       └── main.go                           # 构建当前平台 helper 到 resources/<goos>-<goarch>/bin/
├── resources/
│   └── <goos>-<goarch>/bin/myclash-helper     # 构建产物（不提交；由 buildhelper 生成）
├── internal/
│   ├── privilege/
│   │   ├── proto/
│   │   │   ├── frame.go                      # 20 字节头编解码、读帧/写帧、坏帧分类
│   │   │   ├── startcore.go                  # StartCoreRequest/Response
│   │   │   ├── stopcore.go                   # StopCoreRequest/Response（含 replaceCore）
│   │   │   ├── setproxy.go                   # SetProxy/ClearProxy 请求
│   │   │   ├── status.go                     # Status/Version/Ping 响应
│   │   │   ├── codec_test.go / frame_test.go # 表驱动：坏 magic/version/kind/flags/超长/id
│   │   │   └── ops_test.go                   # 每个 op 的 JSON 往返与字段校验
│   │   ├── client/
│   │   │   ├── client.go                     # 拨号、握手、请求/响应、并发 id、超时
│   │   │   ├── dial_unix.go / dial_windows.go / dial_other.go
│   │   │   └── client_test.go                # net.Pipe 替身 + 超时 + 版本不一致 + 断线
│   │   ├── server/
│   │   │   ├── server.go                     # accept 循环、连接生命周期、请求分发
│   │   │   ├── handler.go                    # 8 个 op 的实现与路径白名单
│   │   │   ├── supervisor.go                 # 内核进程启动/停止/重载/孤儿回收
│   │   │   ├── auth_unix.go / auth_windows.go / auth_other.go
│   │   │   ├── installrecord.go              # install.json 读写与校验
│   │   │   └── server_test.go / supervisor_test.go
│   │   └── install/
│   │       ├── install.go                    # 统一流程：提权 → 复制 → 注册 → 启动 → 校验
│   │       ├── elevate_darwin.go / elevate_linux.go / elevate_windows.go / elevate_other.go
│   │       ├── service_darwin.go / service_linux.go / service_windows.go / service_other.go
│   │       ├── probe.go                      # 注册项/二进制探测与状态推导
│   │       └── install_test.go               # 注入 Runner 的命令与顺序断言
│   ├── mihomo/
│   │   ├── corehost/
│   │   │   ├── corehost.go                   # --core 模式：解析参数、启动内核、stdin 控制（reload/shutdown）、EOF 退出、日志经 logger.Sanitize 落 core.log
│   │   │   └── corehost_test.go
│   │   └── sidecar/
│   │       ├── engine.go                     # 实现 Start/Stop/SetMode/Mode 的服务模式引擎
│   │       └── engine_test.go
│   ├── net/
│   │   └── guard/
│   │       ├── guard.go                      # 守卫循环：比对 → 重写 → 连续失败停止
│   │       ├── network.go                    # 网络/唤醒事件合并与防抖调度
│   │       └── guard_test.go / network_test.go
│   ├── config/
│   │   ├── verge/model.go                    # + EnableTunMode、Tun、EnableProxyGuard、ProxyGuardDuration 与默认/钳制
│   │   └── uistate/model.go                  # + SystemState（mode/migrationAck/serviceVersionSeen/guardStopped/failures）
│   ├── enhance/
│   │   ├── stage_tun.go                      # 从 defaults 拆出：TUN 白名单写入（含 dns-hijack/CIDR 归一化）
│   │   ├── stage_defaults.go                 # 删除强制 TUN off，改用 stage_tun
│   │   ├── pipeline.go                       # Input 扩展 TunSettings
│   │   └── stage_tun_test.go
│   ├── app/
│   │   ├── snapshot_system.go                # SystemView：Service/Mode/Tun/Guard/Failures/Migration
│   │   ├── usecase_service.go                # 安装/卸载/重装/修复、状态探测、动作单飞
│   │   ├── usecase_runtime_mode.go           # 模式切换、降级、恢复、健康检查
│   │   ├── usecase_tun.go                    # TUN 开关、校验、回滚、网卡核实、启动自愈
│   │   ├── usecase_guard.go                  # 守卫启停、失败计数、停止通知
│   │   ├── usecase_network.go                # 网络/唤醒事件 → 重校验
│   │   ├── usecase_migration.go              # 触发检测、指纹、两个选择
│   │   ├── usecase_failures.go               # 待处理失败项：去重、上限、解决判定、持久化
│   │   ├── usecase_notifications.go          # 系统通知封装与 10 分钟事件键去重
│   │   ├── usecase_cleanup.go                # 退出顺序、启动残留清理（sysproxy/TUN/core）
│   │   ├── app.go                            # + serviceClient/installer/guard seam、System 状态字段
│   │   ├── lifecycle.go                      # Shutdown 扩展为「内核→代理→TUN→helper→日志」
│   │   ├── engine.go                         # 内核启动/停止走当前模式的引擎；失败进入失败项
│   │   └── usecase_*_test.go                 # 降级/恢复/回滚/守卫/失败项/清理
│   ├── ui/
│   │   ├── page_settings.go                  # /settings 页面骨架：左分组 + 内容区
│   │   ├── page_settings_system.go           # 「系统与权限」分组：状态、动作、TUN、守卫、失败项
│   │   ├── shell_topbar.go                   # 从 shell.go 迁出：topbar/proxyMode/powerButton/statusPill
│   │   ├── shell.go                          # 路由 /settings → 新页面；顶栏调用迁出后的函数
│   │   ├── dialog/tun_settings.go            # TUN 设置对话框
│   │   ├── dialog/service_migration.go       # 迁移向导
│   │   └── page_settings_test.go / shell_topbar_test.go / dialog/*_test.go
│   └── core/logger/                          # 既有；只新增脱敏断言用例，不新增实现
├── locales/en.json / zh-Hans.json            # 约 45 个新键（服务、TUN、守卫、向导、失败项）
├── docs/
│   ├── adr/0004-service-mode-and-tun.md      # 托管边界、TUN 字段归属、协议与鉴权
│   ├── 02-technical-architecture.md          # §4 包结构、§5.7/5.8 实现补充、§12 M4 状态
│   ├── 04-coding-standards.md                # §2.5 登记新子包
│   └── ui/                                   # settings 页面走查（可选）
└── README.md                                 # 状态：M4 交付、服务/TUN 使用与权限说明、截图
```

**Structure Decision**: 单模块单项目（无前端）。新增子包严格按 `docs/04` §2.5 的「提权协议一条消息 → `internal/privilege/proto/<op>.go`」「系统代理平台实现 → `_<goos>.go` + `_other.go`」放置；`app` 只编排、`privilege` 只碰系统、`ui` 只读快照。

## PR 切片（每片 ≤ 400 行、≤ 3 包）

| # | 主题 | 主要文件 | 独立验收 |
|---|---|---|---|
| P1 | 协议与客户端 | `internal/privilege/proto/*`、`internal/privilege/client/*` | A1/A2；覆盖率 ≥ 80% |
| P2 | helper 服务端与内核监督 | `internal/privilege/server/*`、`cmd/myclash-helper/main.go`、`internal/mihomo/corehost/*` | A3；`--core` 手动启动/停止/重载 |
| P3 | 安装器与状态探测 | `internal/privilege/install/*`、`tools/buildhelper/*` | 三平台命令构造 + S1/S10 |
| P4 | 服务状态与设置页骨架 | `snapshot_system.go`、`usecase_service.go`、`page_settings.go`、`page_settings_system.go` | S1/S2；UI 用例 3 |
| P5 | 服务模式内核与降级 | `mihomo/sidecar/*`、`usecase_runtime_mode.go`、`engine.go` | S3/S4 自动化 |
| P6 | TUN 管道与开关 | `stage_tun.go`、`verge/model.go`、`usecase_tun.go`、`shell_topbar.go` | A6 + S5/S6 |
| P7 | TUN 设置与回滚 UI | `dialog/tun_settings.go`、失败项展示 | UI 用例 4/6 |
| P8 | 守卫与网络监视 | `net/guard/*`、`usecase_guard.go`、`usecase_network.go` | A5 + S8/S12 |
| P9 | 迁移向导与清理 | `usecase_migration.go`、`usecase_cleanup.go`、`dialog/service_migration.go` | S7/S9/S11 |
| P10 | 文档、预览、门禁 | ADR、`docs/02`/`04`、README、locales 生成、全量门禁 | quickstart §8 全表 |

依赖：P1 → P2 → P3 → P4 → P5 → P6 → P7；P8 依赖 P5；P9 依赖 P4/P6/P8；P10 最后。P1–P3 可并行于 P4 的 UI 骨架（用假客户端）。

### 需求覆盖（FR → 切片 → 验收）

| 需求 | 切片 | 验收 |
|---|---|---|
| FR-001～FR-006（服务生命周期与状态） | P3、P4 | A3、S1、S2、S10 |
| FR-007～FR-010（安全边界与日志） | P1、P2、P8 | 协议/服务端单测、S11 脱敏检查 |
| FR-011～FR-015（服务模式与降级） | P5 | A4、S3、S4 |
| FR-016～FR-022（TUN） | P6、P7 | A6、S5、S6、S7 |
| FR-023～FR-027（守卫/网络/失败项/通知） | P8 | A5、S8、S12 |
| FR-028～FR-030（迁移向导） | P9 | S9 |
| FR-031～FR-033（退出/残留/卸载） | P9 | S10、S11 |
| FR-034（特权系统代理回退） | P8 | S12 |
| SC-001～SC-008 | P10 汇总 | quickstart §8 |


## Risks & Mitigations

| 风险 | 应对 |
|---|---|
| macOS root 运行应用二进制的 TCC/沙箱行为 | `--core` 在 UI 初始化前返回；S3 真机必测；失败自动降级（P5） |
| Windows 命名管道 ACL + UAC 组合 | 以 SID 比对为最终判据；单测覆盖拒绝路径；S1 真机验证 |
| Linux 无 polkit agent | 返回 `KindUnsupported` 并给出手动命令；TUN 禁用但应用可用 |
| TUN 白名单覆盖用户高级键 | 只覆盖白名单；`stage_tun_test` 断言非白名单键保留；运行时 diff 提示 |
| 强杀后 TUN 残留且服务不可用 | 明确提示重启；不假装能清理（quickstart S11 记录边界） |
| 包体积超 NFR-03 | 复用应用二进制；P10 实测并写入 README |
| 设置页与 M5 冲突 | 本切片只建「系统与权限」一组，页面骨架可扩展；M5 增组不改路由 |

## Complexity Tracking

> 无宪章违规需要豁免。下表记录四项需要评审知情的复杂性决定；新增 3 个子包属于 F-5 要求（更新架构 + ADR + 登记），不在此列。

| 决定 | 为什么非它不可 | 更简单的替代为何不足 |
|---|---|---|
| 服务模式引入 helper + 内核子进程 | TUN 需要 root，而 UI 必须在用户会话运行；两者的权限模型不可合并（`docs/02` §5.7） | 整体以 root 运行 UI：安全上不可接受（宪章 V）；仅用 setuid 小工具做单次操作：无法长期监督内核与回收孤儿 |
| 新增 `internal/mihomo/corehost` | 服务模式需要 root 内核进程，且不能打包第二份 mihomo | 独立 sidecar 二进制 +40MB；helper 内嵌失去崩溃隔离 |
| 新增 `internal/net/guard` | 守卫是「写路径」，与既有 5s 只读刷新职责不同 | 合进 `app` 会让周期重写与 UI 回显耦合，且难注入测试 |
| `verge.yaml` 追加 `tun` 子映射 | 用户需要持久化 TUN 细节，且不能被 Clash Verge 误读 | 放 `ui_state.json` 会让内核配置依赖界面状态；放运行配置会被管道覆盖 |

## Post-Design Constitution Re-check

Phase 1 设计完成后复核：

- **I**：无 WebView；`--core` 与 helper 都是 Go，`CGO_ENABLED=0`；`_other.go` 保证三平台可编译 → PASS。
- **II**：`contracts/system-ui.md` 明确 UI 只读 `Snapshot.System`；TUN 表单草稿只在对话框内，保存才落库 → PASS。
- **III**：`contracts/helper-protocol.md` 的 code 表与 `errs.Kind` 一一映射；TUN 回滚、降级、失败项三条恢复路径齐全 → PASS。
- **IV**：数据模型 §11 只做追加键与原子写；`stage_tun` 保留非白名单键 → PASS。
- **V**：§7 鉴权与路径白名单、日志脱敏、授权拒绝零改动 → PASS。
- **VI**：quickstart 的门禁表与 S1–S12 可执行 → PASS。

结论：无违规，无需 Complexity 豁免。
