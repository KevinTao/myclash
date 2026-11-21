# Phase 1 Data Model：服务模式接管（提权服务 + TUN + 守卫与网络监视）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Research**: [research.md](./research.md) | **Date**: 2026-11-17

本文件固定本切片的实体、状态机、持久化格式与快照契约。实现必须以此为准；偏离需在同一 PR 更新本文件。

---

## 1. 实体总览

| 实体 | 生命周期 | 真相来源 | 持久化 |
|---|---|---|---|
| `ServiceStatus` | 运行期（每次探测刷新） | helper 握手 + 注册项探测 | 否（`serviceVersionSeen` 例外） |
| `RuntimeMode` | 运行期 | 应用状态机 | 偏好持久化于 `ui_state.json` |
| `TunSettings` | 长期 | `verge.yaml` | 是 |
| `TunState` | 运行期 | 内核 `/configs` + 网卡探测 | 否（`tun.active` 标记仅用于残留检测） |
| `GuardState` | 运行期 | 守卫循环 | 停止原因持久化于 `ui_state.json` |
| `PendingFailure` | 跨重启 | 应用事件 | 是（`ui_state.json`，上限 50） |
| `MigrationDecision` | 长期 | 用户选择 | 是（`ui_state.json`） |
| `InstallRecord` | 长期（root） | 安装助手写入 | 是（helper 的 `install.json`） |
| `Frame` / 请求响应 | 单次调用 | 协议 | 否 |

---

## 2. 服务状态（ServiceStatus）

### 2.1 字段

```text
ServiceStatus
  Installed        bool       # 注册项/二进制存在
  Running          bool       # 握手成功
  Version          string     # 握手返回的服务版本；未知为空
  ExpectedVersion  string     # 应用版本
  VersionMatch     bool       # Version == ExpectedVersion
  ProtoVersion     uint16     # 服务报告的协议版本
  Busy             bool       # 安装/卸载/修复/重装进行中
  BusyAction       string     # install / uninstall / repair / reinstall
  ErrorKind        string     # errs.Kind：permission / unsupported / timeout / ...
  Error            string     # 已本地化、可直接展示的原因
  CheckedAt        time.Time  # 最近一次探测时间
```

### 2.2 派生界面状态

| 条件 | 展示 | 主动作 |
|---|---|---|
| `!Installed && !Running` | 未安装 | 安装 |
| `Installed && !Running` | 已安装，未运行 | 修复（重装并启动） |
| `Running && !VersionMatch` | 版本不匹配，需要修复 | 修复 |
| `Running && VersionMatch` | 运行中（显示版本） | 卸载 / 重装 |
| `Busy` | 安装中 / 卸载中 / 修复中 | 全部禁用 |
| `ErrorKind != ""` | 上一条动作失败 + 原因 | 重试 |

### 2.3 状态转移

```text
未安装 --install(授权成功)--> 运行中
未安装 --install(授权被拒)--> 未安装 + ErrorKind=permission
运行中 --服务被停/崩溃--> 已安装未运行（≤ 30s 探测）
已安装未运行 --repair--> 运行中
运行中 --版本升级--> 版本不匹配 --repair--> 运行中
任意 --uninstall--> 未安装（先停内核）
Busy 期间不允许并发动作；动作结束必须刷新一次探测
```

### 2.4 探测规则

1. 连接 helper socket（超时 2s）→ `ping`（超时 2s）→ 成功则 `Running=true`，再取 `version`。
2. 连接失败：检查平台注册项（plist 文件 / `systemctl cat` / `sc query`）与 helper 二进制 → `Installed`。
3. 两次探测间隔：设置页可见时 10s；不可见时 30s；动作结束后立即探测。
4. 探测不能阻塞主线程：网络/文件系统动作在后台 goroutine，结果经 `publish` 合并。

---

## 3. 运行模式（RuntimeMode）

```text
RuntimeMode
  Preference   string  # "service" | "embedded"；默认 "embedded"
  Actual       string  # "service" | "embedded" | "starting"
  Degraded     bool
  DegradeReason string # permission / notInstalled / notRunning / protoMismatch / timeout / coreStartFailed
  Since        time.Time
```

### 3.1 不变量

- `Preference=service` 不代表 `Actual=service`：只有 `startCore` 成功且 `/configs` 可读时才置 `Actual=service`。
- `Degraded=true` 时 `Actual` 必须是 `embedded`，且 `TunSettings.Enable=false`（降级不得保留 TUN 假开启）。
- 切模式是单飞操作：`Actual=starting` 期间拒绝新的切换请求，后到请求合并为「最后一次意图」。
- 服务恢复后若 `Preference=service`，自动回到 `service`；失败则保持 `embedded` 并累计失败项，不循环重启。

### 3.2 转移

```text
embedded --用户选择 service / 启动时偏好 service--> starting --startCore 成功--> service
starting --失败--> embedded + Degraded + DegradeReason
service --健康检查连续 2 次失败--> embedded + Degraded（TUN 关闭 + 通知）
embedded --服务恢复且偏好 service--> starting --成功--> service
```

---

## 4. TUN 设置与状态

### 4.1 `verge.yaml` 追加字段

```yaml
enable_tun_mode: false          # 与 Clash Verge 同名；GUI 权威
enable_proxy_guard: true        # 默认开启
proxy_guard_duration: 30        # 秒；下限 5，上限 300
tun:                            # 追加键；Clash Verge 读取时忽略
  stack: mips                   # mips | gvisor | system | mixed
  device: ""                    # 空表示由内核分配
  auto-route: true
  route-exclude-address: []     # CIDR 列表
  strict-route: false
  auto-detect-interface: true
  dns-hijack: ["any:53"]
  dns-mode: ""                  # 空表示内核默认
  mtu: 0                        # 0 表示内核默认
  auto-redirect: false          # 仅 Linux 生效；其他平台忽略
```

### 4.2 校验规则

| 字段 | 规则 | 违反时 |
|---|---|---|
| `stack` | 必须属于 4 个枚举值 | 归一化为 `mips`，写一条失败项 |
| `mtu` | `0` 或 `576–9000` | 归一化为 `0` |
| `dns-hijack` | 每项形如 `any:53` / `tcp://any:53` | 丢弃非法项并保留其余 |
| `route-exclude-address` | 合法 CIDR | 丢弃非法项 |
| `proxy_guard_duration` | `5–300` 秒 | 钳制到边界 |
| `device` | 仅 `[A-Za-z0-9._-]{0,32}` | 置空（内核分配） |

### 4.3 TUN 运行状态（TunState）

```text
TunState
  Enabled        bool      # 用户偏好（verge.enable_tun_mode）
  Active         bool      # 内核实际接管（/configs tun.enable && 网卡存在）
  Starting       bool      # 切换进行中
  FailureKind    string    # permission / service / config / timeout / kernelRejected / verify
  Failure        string    # 可读原因
  Interface      string    # 探测到的网卡名；空表示未知
```

`Enabled != Active` 是合法的中间态（切换中/失败），但**界面主标签必须显示 `Active`**，并在不一致时给出原因（`FR-022`）。

### 4.4 开启流程状态机

```text
off --点击--> validatingService
validatingService --服务不可用--> off + 引导安装（不改变任何设置）
validatingService --就绪--> writingSettings
writingSettings --写失败--> off + 回滚设置
writingSettings --成功--> rebuildingConfig
rebuildingConfig --管道/校验失败--> rollback
rebuildingConfig --成功--> startingKernel
startingKernel --startCore 超时/拒绝--> rollback
startingKernel --成功--> verifying
verifying --/configs 或网卡不符--> rollback
verifying --通过--> on（写 tun.active；通知可选）
rollback --完成--> off + Failure + 失败项（内核恢复到开启前配置）
```

任何状态都只允许一次在途切换；`on` 状态下再次点击进入 `closing`，流程对称。

---

## 5. 守卫（GuardState）

```text
GuardState
  Enabled          bool      # verge.enable_proxy_guard
  IntervalSeconds  int       # verge.proxy_guard_duration
  LastCheck        time.Time
  LastRestore      time.Time
  Failures         int       # 连续失败
  Stopped          bool
  StopReason       string    # permission / repeatedFailure / disabled
```

- 判定不一致：`Current.Enabled == false` 或 `Current.Host/Port` 与 `proxyHost/proxyPort` 不同。
- 离线（`Network.Status().Online == false`）时跳过：不写、不累计、不更新 `LastCheck`。
- 连续失败 ≥ 3 → `Stopped=true`，写 `StopReason=repeatedFailure`，发一次通知，持久化到 `ui_state.system.guardStopped`。
- 用户手动重新启用或手动开关系统代理成功后，`Failures=0`、`Stopped=false`。

---

## 6. 待处理失败项（PendingFailure）

```text
PendingFailure
  ID        string    # 稳定标识：kind + 触发对象（如 core:start / tun:enable / service:install）
  Kind      string    # core / service / tun / guard / network
  Message   string    # 已本地化、可读
  Detail    string    # 脱敏技术细节（可为空）
  At        time.Time
  Action    string    # 可执行动作：retryService / retryTun / restartCore / reenableGuard
  Resolved  bool
```

- 去重：同 `ID` 未解决时不新增，只更新 `At`/`Message`（计数不单独暴露）。
- 上限 50：超过按时间淘汰最旧的非 `core`/`service` 类；`core`/`service` 类最多各保留 5 条。
- 解决判定：对应动作成功（如服务握手成功、TUN `Active=true`、内核 `PhaseReady`）→ 置 `Resolved=true` 并从界面移除，保留记录到本次运行结束（下次启动清理已解决项）。

---

## 7. 迁移决定（MigrationDecision）

```yaml
system:
  mode: embedded | service          # 运行模式偏好
  migrationAck: "<fingerprint>"     # 不再提示的指纹；空表示未确认
  serviceVersionSeen: "0.1.0"       # 最近一次成功握手的服务版本
  guardStopped: false               # 守卫是否因失败停止
  failures: []                      # PendingFailure 列表
```

- 指纹 = `trigger + ":" + version`，`trigger ∈ {versionMismatch, tunWithoutService, protoMismatch}`，`version` 为服务版本或 `none`。
- 触发条件变化（如再次出现版本不匹配）指纹变化 → 允许再次提示一次。
- 用户选择「继续普通模式」→ `mode=embedded`、`enable_tun_mode=false`、写指纹。
- 用户选择「切换到服务模式」→ 安装/修复成功后 `mode=service`、写指纹。

---

## 8. 安装记录（InstallRecord，helper 侧）

```json
{
  "version": "0.1.0",
  "proto": 1,
  "app_path": "/Applications/MyClash.app/Contents/MacOS/MyClash",
  "data_dir": "/Users/<user>/Library/Application Support/io.github.myclash.myclash",
  "uid": 501,
  "gid": 20,
  "sid": "",
  "installed_at": "2026-11-17T01:00:00+08:00"
}
```

- 写入位置：macOS `/Library/Application Support/io.github.myclash.myclash/install.json`；Linux `/etc/myclash-helper/install.json`；Windows `%ProgramData%\MyClash\install.json`。
- 权限：目录 `0755`、文件 `0644`、owner root（Windows SYSTEM）。内容不含密钥。
- 用途：`startCore` 的路径白名单、`setProxy` 的用户目标、状态探测的版本来源。

---

## 9. 协议实体（与 `contracts/helper-protocol.md` 对应）

```text
Frame
  Magic    [4]byte  # "MCS1"
  Version  uint16   # 当前 1
  Kind     uint8    # 1 request | 2 response | 3 event
  Flags    uint8    # 保留，必须为 0
  ID       uint64   # 每连接单调递增；响应回填同值
  Length   uint32   # body 长度，≤ 1 MiB

Request  = Frame{Kind:1}
Response = Frame{Kind:2, Body: {"ok":bool,"code":string,"message":string,"data":{...}}}
Event    = Frame{Kind:3, Body: {"event":"coreExited","data":{...}}}  # 预留，本切片仅记录
```

请求体（按 op 展开的字段见契约）：`startCore`、`stopCore`、`replaceCore`、`status`、`version`、`ping`、`setProxy`、`clearProxy`。

---

## 10. 快照契约（`Snapshot` 新增字段）

```text
Snapshot.System
  Service       ServiceStatus      # 见 §2.1
  Mode          RuntimeMode        # 见 §3
  Tun           TunState           # 见 §4.3
  Guard         GuardState         # 见 §5
  Failures      []PendingFailure   # 已解决项不出现
  Migration     MigrationView      # 是否需要向导 + 两个动作
  Notes         []string           # 降级/离线/残留等一次性提示（界面渲染后消费）
```

- 所有字段由 `app.publish` 写入，UI 只读；不得在视图函数里探测服务或读文件。
- `Notes` 仅承载非阻塞提示；阻塞性错误走既有 `Snapshot.Sysproxy.Error` / `Run.Failure` 风格。
- 顶栏与设置页必须读取同一 `Snapshot.System.Mode`，禁止各自维护状态。

---

## 11. 文件与目录

```text
<AppData>/
├── verge.yaml                 # + enable_tun_mode / tun / enable_proxy_guard / proxy_guard_duration
├── ui_state.json              # + system { mode, migrationAck, serviceVersionSeen, guardStopped, failures[] }
├── clash-verge.yaml           # 管道产物；TUN 白名单写入这里
├── core.sock                  # 服务模式内核 REST socket（0600，chown 安装用户）
├── sysproxy.active            # 既有：系统代理残留标记
├── tun.active                 # 新增：TUN 残留标记
└── logs/core.log              # 服务模式内核日志（root 写，应用只读）

macOS:
  /Library/PrivilegedHelperTools/io.github.myclash.myclash.helper
  /Library/LaunchDaemons/io.github.myclash.myclash.helper.plist
  /Library/Application Support/io.github.myclash.myclash/install.json
  /var/run/myclash-helper/state.json          # 仅 root；记录运行内核 PID
Linux:
  /usr/local/libexec/myclash-helper
  /etc/systemd/system/myclash-helper.service
  /etc/myclash-helper/install.json
  /run/myclash-helper/state.json
Windows:
  %ProgramFiles%\MyClash\myclash-helper.exe
  %ProgramData%\MyClash\install.json
  %ProgramData%\MyClash\state.json
```

> 写入一律复用 `internal/config/store` 的原子写（临时文件 → fsync → rename → `.bak`）；helper 侧实现同一语义的本地原子写。

---

## 12. 与既有实体的关系

| 既有实体 | 关系 |
|---|---|
| `RunState`（`Phase`） | TUN/模式切换会驱动 `Phase=starting/ready/failed`；本切片不新增 Phase 值 |
| `SysproxyView` | 守卫写系统代理后必须刷新它；`Enabled` 以系统真实值为准 |
| `Snapshot.Verge`（`Settings`） | 新增 TUN/守卫偏好字段，供 UI 显示当前设置 |
| `errs.Kind` | 所有服务/TUN/守卫错误必须映射到既有 Kind：权限用 `KindNoPrivilege`、服务缺失用 `KindServiceAbsent`、超时用 `KindTimeout`、平台不支持用 `KindUnsupported`、配置被拒用 `KindInvalidConfig`、冲突用 `KindConflict`；不新增 Kind |
| `uistate.Store` | 复用其 `Unknown` 保留与归一化机制，新增 `system` 段 |
