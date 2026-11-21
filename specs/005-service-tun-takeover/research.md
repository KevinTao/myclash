# Phase 0 Research：服务模式接管（提权服务 + TUN + 守卫与网络监视）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-17

本文件记录本切片的技术调研结论、实测依据与备选方案取舍，直接约束 `data-model.md`、`contracts/` 与 `tasks.md`。

---

## R1. 服务模式的内核托管形态：复用应用二进制的 `--core` 隐藏子命令

**Decision**: 服务模式下，helper 以管理员身份启动内核时，exec 的**就是应用自身的可执行文件**，并带隐藏参数 `--core`：

```text
<AppExecutable> --core --config <data>/clash-verge.yaml --socket <data>/core.sock --secret <随机> --log <data>/logs/core.log
```

`main.go` 在**单实例锁与任何 UI/托盘/窗口初始化之前**处理 `--core`（与既有 `--script-sandbox` 同层），进入 `internal/mihomo/corehost`：解析配置、应用配置、在指定 socket 上提供 REST、从 stdin 读取控制行（`reload`/`shutdown`），stdin EOF 即退出。helper 通过 stdin 管道对内核下指令，并以此感知父进程存活。

**Rationale**:

- 应用二进制已内嵌 mihomo（实测 49MB）。若再打包一份独立 sidecar 二进制，安装包会接近 100MB，直接违反 `NFR-03`；helper 内嵌 mihomo 则让「内核崩溃」变成「服务崩溃」，失去崩溃隔离（`NFR-06`）。
- 复用同一可执行文件只保留一份 mihomo，不需要新增构建产物、签名条目与资源目录清单；`mygo build` 的 helper 签名能力已能覆盖（`docs/distribution.md` §Helper executables）。
- 内核仍是**独立进程**（root），与应用进程隔离；helper 只做监督，不做内核。
- `--script-sandbox` 已经验证「同一二进制按参数进入无 UI 模式」在本项目可行（`main.go` 既有分支），`--core` 复用同一模式，认知成本低。

**Alternatives considered**:

| 方案 | 否决理由 |
|---|---|
| 新增 `cmd/myclash-core` 独立二进制 | 安装包 +40MB；多一个构建、签名、打包与升级一致性面 |
| helper 内嵌 mihomo，同进程跑内核 | 无崩溃隔离；helper 体积与内存翻倍；helper 升级会中断内核 |
| 运行时下载 mihomo 官方二进制 | 违反离线可用与签名校验（`FR-006`）；GPL 分发与版本锁定复杂 |

**约束**: helper 安装时记录「应用可执行文件绝对路径 + 数据目录 + 安装用户 UID/GID（Windows 为 SID）」，`startCore` 只接受与记录值完全匹配的路径；任何来自其他用户的请求在鉴权阶段即被拒绝（R3）。

---

## R2. helper 的安装、状态探测与三平台差异

**Decision**:

| 平台 | 安装位置 | 注册方式 | 提权方式 |
|---|---|---|---|
| macOS | `/Library/PrivilegedHelperTools/io.github.myclash.myclash.helper` | `/Library/LaunchDaemons/io.github.myclash.myclash.helper.plist` + `launchctl bootstrap system` | `osascript -e 'do shell script ... with administrator privileges'` |
| Linux | `/usr/local/libexec/myclash-helper` | `/etc/systemd/system/myclash-helper.service` + `systemctl daemon-reload && enable --now` | `pkexec`（无 `pkexec` 时提示手动命令） |
| Windows | `%ProgramFiles%\MyClash\myclash-helper.exe` | `sc create myclash-helper ...`（`golang.org/x/sys/windows/svc/mgr`） | `ShellExecuteW(..., "runas", ...)` 启动 `myclash-helper install` |

- 安装动作 = 复制 helper 到稳定路径 + 记录 `install.json`（root 所有、0644：app 路径、data 目录、UID/GID 或 SID、版本）+ 注册并启动服务；全部动作由**被提权的 helper 自身**完成，应用只负责发起提权调用。
- **幂等**：`install --force` 覆盖旧二进制与注册项（用于修复/重装）；`uninstall` 先让运行中的内核停止，再停服务、删注册项、删二进制与 `install.json`。
- **状态探测**：优先通过 socket/管道握手（返回服务版本与协议版本）判定「运行中」；握手失败时检查注册项与二进制是否存在，判定「已安装未运行」；都不存在为「未安装」。版本取握手返回值与 `install.json`，与 `mygo.App.Version()` 比较得出「需要修复」。
- **失败兜底**：任一步失败返回分类错误（权限、已安装、文件占用、注册失败、启动超时），并保证不留下「注册项存在但二进制缺失」的半安装状态（回滚顺序：删注册项 → 删文件）。

**Alternatives considered**: 引入 `kardianos/service`（多一层黑盒、Linux 只支持 systemd 子集、Windows 仍需自行处理 UAC）；使用 macOS SMJobBless（需要独立签名证书与授权插件，超出本切片）。否决。

**平台文件约定**（`docs/04` F-6）：`internal/privilege/install/install_darwin.go` / `_linux.go` / `_windows.go` / `_other.go` 成对存在，`_other.go` 返回 `KindUnsupported`，保证任意 `GOOS` 可编译。

---

## R3. 本机 IPC：unix socket / 命名管道 + 对端身份校验 + 长度前缀帧

**Decision**:

- **传输**：macOS/Linux 使用 unix socket；Windows 使用命名管道 `\\.\pipe\myclash-helper`。
- **身份**：unix 侧在 `accept` 后取对端凭据（darwin `LOCAL_PEERCRED`/`Xucred.Uid`，linux `SO_PEERCRED`/`Ucred.Uid`），只允许安装用户 UID 与 root；Windows 侧用 `GetNamedPipeClientProcessId` 取 PID，打开进程令牌比对 TokenUser SID，只允许安装用户 SID 与 SYSTEM。命名管道 ACL 在创建时限制为 SYSTEM + 安装用户 SID。
- **帧格式**（`internal/privilege/proto`）：固定 20 字节头 + JSON body：

```text
magic "MCS1" (4) | version uint16 (2) | kind uint8 (1) | flags uint8 (1) | id uint64 (8) | length uint32 (4)
```

  `kind`：1=request、2=response、3=event。单帧 body ≤ 1 MiB（运行配置走文件路径，不进 body）。未知 magic/version/kind、超长帧、重复 id 一律断开并计入错误。
- **操作白名单**：`ping`、`status`、`version`、`startCore`、`stopCore`、`replaceCore`、`setProxy`、`clearProxy`。不提供任意命令、任意路径、任意 URL。
- **超时**：默认 10 秒；`startCore` 单独 90 秒（与既有 `kernelStartTimeout` 一致）。客户端超时即关闭连接；服务端为每个请求设 deadline，超时返回分类错误。
- **鉴权失败语义**：不返回任何内部信息，直接关闭连接并写一条脱敏审计日志（UID/SID、时间、操作名）。

**Rationale**: unix socket + `SO_PEERCRED` 是内核提供的、不可伪造的调用方身份，比 token 文件更可靠；命名管道 ACL + SID 比对是 Windows 上等价机制。长度前缀 JSON 易于调试、可用标准库实现、无需引入 gRPC/HTTP 栈。

**Alternatives considered**:

| 方案 | 否决理由 |
|---|---|
| HTTP over unix socket | 表面积更大（方法/头/路径解析），仍需自建鉴权；帧协议更小更严 |
| gRPC / protobuf | 新增依赖与代码生成链，收益不匹配 8 个操作 |
| 文件 token 鉴权 | 本机其他进程可读；无法绑定调用方身份 |

**覆盖率**: `internal/privilege/proto` 属于 `docs/03` §8.2 的核心包，必须 ≥ 80%（编解码、坏帧、超时、版本不匹配、重复 id 全部有表驱动测试）。

---

## R4. 内核进程监督、孤儿回收与「应用退出即停内核」

**Decision**:

1. **启动**：`startCore` 校验路径与属主后，以新进程组启动 `<app> --core ...`，把 stdin 设为管道；等待 core socket 可连接（≤ 90s）后返回 PID 与版本。相同 `configPath + mtime + socket` 的重复请求是幂等的：直接返回现有 PID（用于应用重启后接管已在运行的内核）。
2. **停止**：向 stdin 写 `shutdown` → 等待 5s → unix 发 `SIGKILL` 给进程组 / Windows `TerminateProcess`；确认 socket 文件与子进程都消失后返回。
3. **父进程死亡**（应用崩溃/被强杀）：内核是 helper 的子进程，不受影响；但 helper 记录了「拥有该内核的客户端连接」。当所有客户端连接关闭后启动 **10 秒宽限期**，期间若没有新连接接管则停止内核——正好满足 `FR-012` 的 10 秒回收，也允许应用重启后接管。
4. **reload**：`replaceCore` 校验收到的配置路径后，向 stdin 写 `reload`；corehost 重新读取并 `ApplyConfig`，不重启进程（TUN 设备保持）。失败时返回分类错误，由应用决定回滚。
5. **helper 重启**：启动时读取自身状态文件（运行内核的 PID + 可执行路径 + 启动时间），若进程仍在且路径匹配则继续监督，否则清理状态文件；不误杀其他进程（校验 PID + 启动时间 + 路径三元组）。
6. **helper 停止**（服务被停/系统关机）：先停内核，再退出；`launchd`/`systemd`/SCM 的停止顺序由本进程实现保证。
7. **日志脱敏**：内核的 stdout/stderr 不直接重定向到 `core.log`，而是由 corehost 逐行交给 `internal/core/logger.Sanitize` 后再写，避免订阅地址/节点密码进入新日志文件（`FR-010`）。

**Alternatives considered**: 仅靠 pid 文件与启动时扫进程（易误杀、跨平台进程信息不一致）；`Pdeathsig`/`kqueue`/Job Object（三平台三套且 Windows 仍需额外逻辑）。stdin EOF 是跨平台统一且零依赖的父进程存活信号。

---

## R5. 运行模式、健康检查与自动降级

**Decision**:

- `App` 新增运行模式状态：`Preference`（`service` / `embedded`，持久化到 `ui_state.json` 的 `system.mode`）与 `Actual`（`service` / `embedded` / `starting`）、`Degraded`、`DegradeReason`、`Since`。
- **健康检查**：每 10 秒对 helper 发 `ping`（超时 2 秒）。连续 2 次失败（约 20 秒）判定服务不可用，进入降级；成功一次即恢复候选。
- **降级流程**：停止使用服务内核（若它在跑，尝试 `stopCore`，失败只记日志）→ 以同一份运行配置启动进程内内核 → 保持系统代理不变 → 把 `Actual=embedded`、`Degraded=true`、原因写入快照 → 发一次系统通知（`FR-013`）→ TUN 偏好强制关闭（否则界面会显示「已开启」而实际没有接管）。
- **恢复流程**：服务恢复且用户偏好为 `service` 时，自动切回服务模式：停止进程内内核 → `startCore` → 成功后 `Actual=service`、清除降级标记；失败则保持降级并累计失败项，不反复重启。
- **单飞**：模式切换用互斥 + 状态机（`starting`）保护，避免健康检查与用户点击交叉触发两次内核启动；后到的请求合并为「以最后一次意图为准」。

**Rationale**: 与既有 `Run.Phase` 状态机同构，UI 只读快照；10 秒检查周期对 30 秒内可见状态的要求（`FR-001`/`SC-003`）留 3 倍余量。

---

## R6. TUN 配置来源、白名单、状态核实与回滚

**Decision**:

- **存储**：`verge.yaml` 新增顶层 `enable_tun_mode`（与 Clash Verge 同名兼容）与 `tun` 子映射（`stack`、`device`、`auto-route`、`route-exclude-address`、`strict-route`、`auto-detect-interface`、`dns-hijack`、`dns-mode`、`mtu`，Linux 额外 `auto-redirect`）。`tun` 是本项目的**追加键**，Clash Verge 读取时忽略未知键，因此不破坏 `DM-01` 的「未知字段保留」与双向兼容。
- **默认值**：`stack=mips`、`dns-hijack=[any:53]`、`auto-route=true`、`auto-detect-interface=true`、`mtu` 留空（由内核默认）。与 `docs/01` §6.3 一致。
- **管道**：`stageTun` 从「强制 `enable=false`」改为按输入写入白名单键；**只覆盖白名单键**，用户配置里其余 `tun.*`（如 `include-uid`、`exclude-package`）原样保留，避免「GUI 静默删除高级配置」。`enable` 始终以 GUI 为准（权威字段）。
- **状态核实**：开启成功与否**不以设置文件为准**：读内核 `GET /configs` 断言 `tun.enable == true`，并以 `net.Interfaces()` 存在 TUN 网卡（`device` 非空按名匹配；为空时按平台前缀 `utun`/`Meta`/`tun` 匹配）作为佐证；两者不一致视为失败。
- **回滚**：开启前保存「运行配置字节 + 模式 + TUN 偏好」；任一步失败按「停止当前内核 → 恢复运行配置 → 以非 TUN 模式重启 → 恢复偏好为关闭 → 写失败项 → 通知」执行，全程只允许一次在途切换。
- **关闭**：写偏好关闭 → 重建配置 → 以非 TUN 模式重启内核（`stopCore` + `startCore`）→ 断言 TUN 网卡消失；不触碰系统代理设置。
- **启动自愈**：启动时若 `enable_tun_mode=true` 但服务不可用，改写为 `false`、记录失败项、通知一次（`FR-021`），**不自动弹授权**。

**Rationale**: `/configs` 是内核真实生效状态的唯一权威；仅比对 YAML 会在「配置写成功、内核拒绝」时给出假阳性。白名单 + 保留其他键同时满足 `ST-02` 与「用户数据不可损坏」。

**风险**: TUN 网卡名在 macOS 上由内核分配（`utunN`），因此名称匹配只作佐证、不作唯一判据；若接口检测不可用（容器/权限受限），以 `/configs` 为准并在日志中标注降级判断。

---

## R7. 系统代理守卫、特权写入回退与网络变化监视

**Decision**:

- **守卫**：独立于既有 5 秒只读刷新（`RefreshSysproxy`），新增周期循环（`proxy_guard_duration`，默认 30s，下限 5s）。每拍读取系统真实值，与本应用期望（`host:port` + enabled）不一致则重写；连续 3 次失败停止并通知，快照保留 `StoppedReason` 与手动重启入口（`FR-024`）。
- **离线豁免**：`mygo.Network.Status().Online == false` 时跳过本拍，不重写、不累计失败（`FR-025`）。
- **特权写入回退**：`sysproxy.Manager.Enable/Disable` 返回 `errs.KindNoPrivilege` 且服务运行中时，改走 helper 的 `setProxy`/`clearProxy`（helper 以 root 执行同一套平台命令）。其它错误不重试到 helper，避免把「参数错误」变成「权限问题」。
- **网络监视**：`mygo.Network.OnChanged` + `mygo.Power.OnResume` 两个事件源，合并到 1 秒防抖窗口；窗口结束后依次执行「刷新系统代理状态（必要时重写）→ 若 TUN 偏好为开则核实 TUN → 服务健康检查」。事件源不可用的平台由守卫周期兜底。
- **与既有刷新的关系**：5 秒只读刷新继续负责界面回显；守卫负责「自动恢复」。两者共用 `sysproxyManager`，但守卫是唯一的写入口（除用户手动开关外），避免双写。

**Rationale**: 需求 `BG-02`/`PL-06` 明确要求「周期重设」与「换网后重校验」；把它们拆成「回显」与「守卫」两条路径，可以保持 001 已验收的界面行为不变，只增加写路径。

---

## R8. 迁移向导、失败项队列与「不再提示」

**Decision**:

- **触发条件**（任一满足即候选）：① 服务已安装但版本 ≠ 应用版本；② `enable_tun_mode=true` 且服务不可用；③ 服务协议版本不匹配。启动完成、首次进入可交互态时检查一次。
- **向导内容**：说明现状 + 两个动作（`切换到服务模式`＝安装/修复并保持 TUN；`继续普通模式`＝关闭 TUN 偏好并重建配置）+ `不再提示`。选择写入 `ui_state.json` 的 `system.migrationAck`（指纹 = `触发条件:v<服务版本或 none>`），指纹不变则不再弹出（`FR-029`）。
- **失败项队列**：`ui_state.json` 的 `system.failures[]`，字段 `{kind, message, at, action, resolved}`，上限 50 条，新压旧；启动时恢复，解决后移除，界面在设置页「待处理」区展示（`FR-026`）。
- **持久化位置理由**：二者都是「界面/会话状态」而非订阅或内核配置，放 `ui_state.json` 与既有列偏好、代理页偏好一致；`Unknown` 字段原样保留，跨版本不丢数据。

---

## R9. 退出、强杀与卸载的零残留

**Decision**:

- **正常退出**（`App.Shutdown` 扩展）：停后台任务 → 守卫 → 停止内核（服务模式走 `stopCore`，进程内走 `engine.Stop`）→ 清系统代理（仅当由本应用设置）→ 删除 `sysproxy.active` 与 `tun.active` 标记 → 关闭 helper 连接 → flush 日志；每步独立容错并记录脱敏日志。
- **强杀**：下次启动时：① `adoptLeftoverSysproxy`（既有）还原系统代理；② 连接 helper 查询 `status`，若内核仍在跑但无客户端拥有者，走 10 秒回收（R4）或直接 `stopCore`；③ 若存在 `tun.active` 标记但内核不在跑：尝试通过 helper 清理；服务不可用则提示「可能残留 TUN 网卡，重启系统可清除」，不静默。
- **卸载服务**：先 `stopCore`，再停服务、删注册项、删二进制与 `install.json`；TUN 与系统代理在停内核/清代理时一并处理（`FR-033`）。卸载失败保留可再次执行的状态，不删一半。
- **标记文件**：`tun.active` 由应用在 TUN 成功后写入、关闭/退出时删除；它只用于「异常残留检测」，不作为状态真相。

**诚实边界**: 强杀发生在内核已创建 TUN 网卡之后、且服务本身也不可用时，非 root 的应用无法删除内核创建的网卡；此时只能提示重启。该边界写入 quickstart 与用户文案，不假装能清理。

---

## R10. 数据兼容与新增配置项

**Decision**:

| 文件 | 新增内容 | 兼容策略 |
|---|---|---|
| `verge.yaml` | `enable_tun_mode`、`tun.*`（白名单）、`enable_proxy_guard`、`proxy_guard_duration` | 追加键；写入走 `MergeYAMLKeepingUnknown`；Clash Verge 忽略未知键；读取时未知字段保留 |
| `ui_state.json` | `system` 段：`mode`、`migrationAck`、`failures[]`、`serviceVersionSeen` | 与既有 `uistate` 的 `Unknown` 保留机制一致；坏值归一化到默认 |
| helper `install.json` | app 路径、data 目录、UID/GID/SID、版本、安装时间 | 仅 root 可写（0644，owner root）；读取失败视为未安装 |
| `<data>/core.sock` | 服务模式内核 REST socket | 启动前清理残留；权限 0600 且 chown 给安装用户 |
| `<data>/logs/core.log` | 服务模式内核日志 | root 写入；应用只读；轮转沿用内核自身策略 |

**兼容性检查**: 现有 `verge.yaml` 无 `tun` 键时按默认值渲染；`enable_tun_mode` 缺失等价 `false`；`proxy_guard_duration` 缺失等价 30。

---

## R11. UI 落点（不新建全量设置页）

**Decision**:

- **顶栏**：把既有 TUN 分段（当前 `Disabled(true)`）改为可交互：点击 TUN → 若服务未就绪，弹出「安装/修复服务」内联引导（不是静默失败）；就绪则执行开启流程并显示进行中态；TUN 生效时选中态为 TUN（`FR-016`）。
- **设置页**：本切片只建「系统与权限」一组（运行模式、服务状态与四个动作、TUN 开关与「TUN 设置」、代理守卫开关与周期、网络监视说明、待处理失败项、卸载服务）。其余设置组归 M5，路由 `/settings` 从占位页转为真实页面（首个分组）。
- **TUN 设置对话框**：stack（下拉：mips/gvisor/system/mixed）、MTU（数字，空为默认）、auto-route、strict-route、auto-detect-interface、DNS 劫持（多值文本）。保存即重建配置并提示「会重启内核」。
- **迁移向导**：`internal/ui/dialog/service_migration.go`，非阻塞、可关闭。
- **首页**：不新增九宫格卡片（归 M5），但顶栏状态胶囊与设置页徽标必须一致（`FR-014`）。

**空/异常态**: 服务未安装、已安装未运行、版本不匹配、授权被拒、TUN 不可用、离线、守卫已停止 —— 每种都有「原因 + 可执行动作」，动作直接嵌在空态里（沿用 004 的空态规范）。

---

## 未决风险与应对

| 风险 | 影响 | 应对 |
|---|---|---|
| macOS 对「root 运行 GUI 二进制」的 TCC/沙箱行为 | 服务模式内核起不来 | `--core` 分支在 UI 初始化前返回；不访问 WindowServer；quickstart 列为真机必测项；失败走降级 |
| Windows 命名管道 ACL 与 UAC 组合的边角 | 服务不可用或鉴权过宽 | 以 `GetNamedPipeClientProcessId` + SID 比对为最终判据，ACL 为纵深防御；单测覆盖 SID 不匹配 |
| Linux 无 `pkexec` 或仅 Wayland 无 polkit agent | 无法安装服务 | 返回 `KindUnsupported` 并给出平台命令（`sudo systemctl ...`），TUN 禁用但应用可用 |
| TUN 与用户自定义 `tun.*` 冲突 | 配置被意外改写 | 只覆盖白名单键；运行时配置 diff 提示；失败项记录 |
| 强杀后 TUN 网卡残留且服务不可用 | 非 root 无法清理 | 提示重启；文档与 quickstart 明示边界 |
| 服务安装包体积 | 超出 NFR-03 | 复用应用二进制（R1），helper 仅 ~5MB；包体积在 Polish 实测并记录 |
