# ADR-0004: 服务模式与 TUN 的托管边界

- 状态：已接受
- 日期：2026-11-17
- 决策者：项目维护者
- 关联需求：ST-01/02/05/30、PL-06/07/10/13、BG-02/08/10、NFR-06/08/09
- 关联规格：`specs/005-service-tun-takeover/`（`spec.md`、`plan.md`、`contracts/helper-protocol.md`、`data-model.md`）

## 背景

M1–M3 与 004 交付的形态是「单一 UI 进程 + 进程内内嵌内核 + 系统代理」。TUN 需要 root 才能创建网卡与路由，而 UI 必须留在用户会话：两者的权限模型不能合并。「所有应用走代理」还要求内核在应用窗口关闭、崩溃、被强杀后不留下僵尸进程或残留网卡。

本 ADR 固定三件事：**谁以什么权限运行内核**、**TUN 细节存在哪里**、**提权服务对外开放什么**。它们是安全边界，任何改动都必须同步 `contracts/helper-protocol.md` 与本文件。

## 决策

### 1. 服务模式内核复用应用二进制的 `--core` 模式

- 新增 `internal/mihomo/corehost`：应用二进制以 `--core` 启动时，在**单实例锁与任何 UI 初始化之前**返回，直接以内核身份运行 —— 读 `--config/--socket/--log`，stdin 第一行接收 `secret`（不经 argv，避免被 `ps` 看到），随后接收 `reload`/`shutdown`，EOF 即退出。
- 新增 `internal/mihomo/sidecar`：实现既有 `app.kernelEngine`（`Start`/`Stop`/`SetMode`/`Mode`），通过 `privilege/client` 调用 `startCore`/`stopCore`/`replaceCore`，并返回 `client.NewUnix` 供应用读取内核 REST。
- 提权服务（`cmd/myclash-helper`）只负责**启动与监督**这个进程：新进程组、stdin 管道、日志重定向、5s 强杀、10s 孤儿回收。
- 生命周期：应用退出 → `stopCore`（stdin `shutdown`）→ 内核退出；应用崩溃 → stdin EOF → 内核自行退出，helper 的 10s 计时兜底回收。

**替代方案与不选的理由**：

| 替代 | 不选的理由 |
|---|---|
| 打包第二份 mihomo 作为独立 sidecar 二进制 | 包体积 +40MB 量级，且与应用版本容易漂移（NFR-03） |
| helper 内嵌内核（同进程） | helper 崩溃会带走内核，失去崩溃隔离；helper 也不该链接整套 mihomo |
| 整个 UI 以 root 运行 | 违反宪章 V（安全默认）；UI 处理订阅与剪贴板，不应有 root |
| setuid 小工具只做单次操作 | 无法长期监督内核、无法回收孤儿、无法持有 socket |

### 2. TUN 细节存 `verge.yaml` 的追加键 `tun`

- 开关写 `enable_tun_mode`，细节写 `tun` 子映射，只包含白名单键（`stack`/`device`/`auto-route`/`route-exclude-address`/`strict-route`/`auto-detect-interface`/`dns-hijack`/`dns-mode`/`mtu`，Linux 另有 `auto-redirect`）。
- 配置管道新增 `internal/enhance/stage_tun.go`：只覆盖白名单键，`tun.enable` 以 GUI 偏好为准，用户在配置里写的其他 TUN 高级键原样保留；`stage_defaults` 不再强制关闭 TUN。
- 「实际是否接管」不落盘为偏好：由 `GET /configs` 的 `tun.enable` 与 `net.Interfaces()` 网卡探测共同核实（FR-022）。

**替代方案与不选的理由**：

| 替代 | 不选的理由 |
|---|---|
| 放 `ui_state.json` | 内核配置会依赖界面状态，命令行与预览无法独立生成配置 |
| 放运行配置 `clash-verge.yaml` | 每次重建都会被管道覆盖，用户改动无法留存 |
| 全量透传内核 `tun` 块 | 与 Clash Verge 的高级键冲突，且无法做归一化与失败分类 |

### 3. helper 只提供 8 个白名单操作，鉴权用内核提供的对端身份

- 传输：macOS/Linux unix socket（`0660`，root + 安装用户主组）、Windows 命名管道（ACL：SYSTEM + 安装用户 SID）。
- 鉴权：macOS `LOCAL_PEERCRED`、Linux `SO_PEERCRED` 比较 UID；Windows 由 `GetNamedPipeClientProcessId` 取进程令牌 SID。**只允许安装用户与 root/SYSTEM**，其他身份直接关闭连接且不返回数据。
- 操作白名单：`ping`、`version`、`status`、`startCore`、`stopCore`、`replaceCore`、`setProxy`、`clearProxy`。不提供任意命令执行、任意路径读写、任意 URL 请求。
- 路径白名单：配置与日志/socket 路径必须位于 `install.json.data_dir` 之下，`appPath` 必须等于 `install.json.app_path`，`secret` 限长限字符集；所有路径 `EvalSymlinks` 后前缀校验，逃出即 `invalidRequest`。
- 审计：鉴权失败记录时间/UID(SID)/操作/结果码，不记录请求体；状态变更记录操作/结果/耗时，不记录 secret、配置正文与订阅 URL。

**替代方案与不选的理由**：

| 替代 | 不选的理由 |
|---|---|
| token 文件（安装时生成，应用读取） | root 侧令牌文件任何本地用户可读即失效；UID 校验由内核保证，更简单 |
| TCP 回环 + 口令 | 本机任意进程可尝试连接，攻击面大于 unix socket/命名管道 |
| 仅靠文件权限（0660） | 同组用户可能不是安装用户；显式身份比对才符合 FR-007 |

## 状态机与失败边界

### 服务状态（四态 + 动作中）

```text
未安装 --install(授权成功)--> 运行中
未安装 --install(授权被拒)--> 未安装 + permission（系统零改动）
运行中 --服务被停/崩溃--> 已安装未运行（≤ 30s 探测）
已安装未运行 --repair--> 运行中
运行中 --版本不一致--> 版本不匹配 --repair--> 运行中
任意 --uninstall--> 未安装（先 stopCore 再删注册项与文件）
动作中（Busy）禁止并发动作；动作结束立即刷新一次探测
```

### 运行模式（偏好 ≠ 实际）

```text
embedded --用户选 service / 启动偏好 service--> starting --startCore 成功--> service
starting --失败--> embedded + Degraded + 原因（permission/notInstalled/protoMismatch/timeout/coreStartFailed）
service --健康检查连续 2 次失败--> embedded + Degraded（强制关 TUN + 一次性通知）
embedded --服务恢复且偏好 service--> starting --成功--> service（无需重启应用）
```

### TUN 开关

```text
off --点击--> validatingService --服务不可用--> off + 引导安装（不改设置）
validatingService --> writingSettings --> rebuildingConfig --> startingKernel --> verifying
任一失败 --> rollback（配置字节/模式/偏好全部还原，内核非 TUN 重启）--> off + Failure + 失败项
on --点击--> closing（对称流程）--> off（移除网卡与路由，不改系统代理）
```

## 安全边界清单

| 边界 | 约束 | 违反后果 |
|---|---|---|
| `--core` 分支位置 | 必须在 `RequestSingleInstanceLock` 与 UI 初始化之前 | 内核进程抢单实例锁、创建窗口 |
| `install.json` | root 写、应用只读；不含密钥 | 路径白名单失效 |
| `data_dir` 前缀 | `EvalSymlinks` 后前缀校验 | symlink 逃出读到任意配置 |
| `secret` | 16–128，`[A-Za-z0-9_-]` | 注入非法参数或日志泄漏 |
| `tun.*` 白名单 | 只覆盖白名单键 | 覆盖用户高级键、与 Clash Verge 冲突 |
| 日志与失败项 | 只存脱敏摘要 | 泄漏订阅地址/节点密码（宪章 V、FR-010） |
| 授权被拒 | 不写注册项、不留临时文件、不改系统设置 | 半安装残留（FR-003、SC-002） |

## 后果

- 新增三个子包（`mihomo/corehost`、`mihomo/sidecar`、`net/guard`），已按 F-5 更新 `docs/02` §4 与 `docs/04` §2.5。
- 应用仍只有「一个 UI 进程 + 一个可选 helper + 一个内核进程」；`--core` 与 helper 都是同一套纯 Go 代码（`CGO_ENABLED=0`），可用 `tools/buildhelper` 交叉编译。
- 服务模式与进程内模式共享同一 `kernelEngine` 接口，降级只需换引擎，不需要重写配置/观测链路。
- TUN 与系统代理是独立开关，互不强制改变对方；冲突时整体回滚到开启前状态。
- 已知边界：强杀后若服务同时不可用，TUN 残留只能提示重启，不假装能清理（见 `quickstart.md` S11）。

## 验证方式

- 单元：`internal/privilege/proto`、`client` ≥ 80%；`server` ≥ 70%；`install` ≥ 70%；`enhance` ≥ 80%；`internal/ui` ≥ 50%。
- 视图：`ui.NewTester` 覆盖 `contracts/system-ui.md` §7 的 7 条。
- 真机：`quickstart.md` §5 的 S1–S12（安装/修复/卸载、服务模式回收、TUN 开关与回滚、换网与唤醒、迁移向导、零残留）。
- 门禁：`go test ./...`、`go test -race ./internal/...`、`go vet`（含 `-tags mygo_noinspector`）、`checkdoc`、`gofmt`、`mygo generate`、`golangci-lint`。

## 实现落点（终稿）

| 关注点 | 实现 | 关键测试 |
|---|---|---|
| 帧与操作 | `internal/privilege/proto`（20 字节头、8 个 op、结果码→`errs.Kind`） | `frame_test.go`、`ops_test.go`（85.9%） |
| 客户端 | `internal/privilege/client`（握手、分级超时、断线重连、平台拨号） | `client_test.go`（80.3%） |
| 服务端 | `internal/privilege/server`（UID/SID 鉴权、路径白名单、内核监督、孤儿回收） | `server_test.go`、`supervisor_test.go`、`auth_unix_test.go`（77.8%） |
| 安装器 | `internal/privilege/install`（提权命令、服务注册、回滚、探测） + `cmd/myclash-helper` | `install_test.go`、`service_spec_test.go`、`elevate_test.go`（75.2%） |
| `--core` | `internal/mihomo/corehost` + `main.go` 提前分流（早于单实例锁与 UI） | `corehost_test.go`（80.3%） |
| 服务模式引擎 | `internal/mihomo/sidecar`（`kernelEngine` 四方法；`SetMode` 写配置后 `replaceCore`） | `engine_test.go`（85.1%） |
| 模式/降级 | `internal/app/usecase_runtime_mode.go`（偏好≠实际、单飞、2 次健康检查失败降级、自动恢复） | `usecase_runtime_mode_test.go` |
| TUN | `internal/app/usecase_tun{,_verify}.go` + `internal/enhance/stage_tun.go` | `usecase_tun_test.go`、`stage_tun_test.go` |
| 守卫/网络 | `internal/net/guard` + `internal/app/usecase_guard.go`、`usecase_network.go` | `guard_test.go`、`network_test.go`、`usecase_guard_test.go` |
| 迁移/清理 | `internal/app/usecase_migration.go`、`usecase_cleanup.go`、`ui/dialog/service_migration.go` | `usecase_migration_test.go`、`usecase_cleanup_test.go`、`dialog/service_migration_test.go` |

## 安全走查结论（T087）

范围：`internal/privilege/**`、`internal/app/usecase_sysproxy.go`、`internal/core/logger`。

| 检查项 | 结论 | 证据 |
|---|---|---|
| 调用方鉴权 | 通过：unix socket 用 `LOCAL_PEERCRED`/`SO_PEERCRED`，Windows 用命名管道客户端进程令牌 SID；只允许安装用户与 root/SYSTEM | `auth_*.go`、`auth_unix_test.go` |
| 操作白名单 | 通过：仅 8 个 op，未知 op 返回 `invalidRequest` | `proto/status.go` `KnownOps`、`handler.go` |
| 路径白名单 | 通过：`appPath` 必须等于安装记录、配置/socket/日志必须在 `data_dir` 下、`EvalSymlinks` 后前缀校验、`clash-verge*.yaml` 限定 | `installrecord.go`、`supervisor.go:validateRequest`、`installrecord_test.go`（含符号链接逃逸） |
| 令牌暴露 | 通过：secret 只经受保护 socket 传输与 stdin 首行下发，不进 argv/环境变量 | `child.go`、`docs/02` §5.7 |
| 系统代理特权回退 | 通过：只在 `KindNoPrivilege` 且服务可用时经 helper 重试一次，其它错误不转投 | `usecase_sysproxy.go:applySysproxyWithFallback` |
| 日志/通知脱敏 | 通过：内核 stdout/stderr、服务端审计、失败项 Detail 均先过 `logger.Sanitize`；通知只用固定文案 | `server/logfile.go`、`handler.go`、`usecase_failures.go`、`usecase_guard.go` |
| PAC | 显式不支持：`setProxy` 收到非空 `pac` 返回 `unsupported`（PAC 服务归 M5），不会静默降级 | `handler.go`、进度 §3 |
| 已知边界 | ① Windows 命名管道/SID 未真机验证；② 非 root 环境下 socket `chown` 失败只记日志（安装后由 root 运行，真机路径不受影响）；③ 强杀且服务不可用时 TUN 残留只提示重启 | `progress.md` §3 |

结论：未发现需要豁免的宪章风险；上述三个边界均为环境或平台验收项，不是实现缺陷。
