# Contract: 提权服务协议（helper protocol v1）

**Feature**: [spec](../spec.md) | **Plan**: [plan](../plan.md) | **Research**: [R3/R4](../research.md)

本契约是应用进程与提权服务之间**唯一的**调用面。任何新增操作都必须先更新本文件与 `data-model.md` §9，再实现。

---

## 1. 传输与连接

| 项 | macOS | Linux | Windows |
|---|---|---|---|
| 传输 | unix socket `AF_UNIX` | unix socket `AF_UNIX` | 命名管道 |
| 地址 | `/var/run/myclash-helper/helper.sock` | `/run/myclash-helper/helper.sock` | `\\.\pipe\myclash-helper` |
| 文件权限 | `0660`，owner root，group = 安装用户主组 | 同左 | ACL：SYSTEM + 安装用户 SID |
| 对端校验 | `LOCAL_PEERCRED` → `Uid` | `SO_PEERCRED` → `Uid` | `GetNamedPipeClientProcessId` → 进程令牌 `TokenUser` SID |

- 只允许**安装用户**与 root/SYSTEM 调用；其他 UID/SID 一律关闭连接，不返回数据。
- 一个连接上允许多个在途请求（按 `ID` 复用），但实现可以对同一 op 串行化。
- 连接空闲 60 秒后服务端可关闭；客户端重连即可。

---

## 2. 帧格式

```text
offset  size  field
0       4     magic = "MCS1"
4       2     version = 1 (big-endian)
6       1     kind: 1=request 2=response 3=event
7       1     flags: 必须为 0
8       8     id (big-endian)
16      4     length (big-endian)
20      N     body = UTF-8 JSON
```

- `length ≤ 1 MiB`；超长、magic/version 不符、`flags != 0`、body 非法 JSON → 关闭连接并记录 `proto_invalid`。
- `ID` 在单连接内由客户端单调递增；服务端响应必须回填同 `ID`。
- 客户端收到未知 `ID` 的响应 → 丢弃并记录。
- 协议版本不匹配：服务端返回 `code=protoMismatch` 后关闭；客户端据此把服务标记为「需要修复」。

---

## 3. 响应包

```json
{
  "ok": false,
  "code": "permission",
  "message": "用户取消授权或没有管理员权限",
  "data": {}
}
```

`code` 取值（与 `errs.Kind` 对齐）：

| code | 含义 | 客户端行为 |
|---|---|---|
| `ok` | 成功 | 继续 |
| `permission` | 无权限/授权被拒 | 标记服务不可用但已安装；引导重试 |
| `notInstalled` | 未安装 | 展示安装入口 |
| `versionMismatch` / `protoMismatch` | 版本不匹配 | 展示「需要修复」 |
| `invalidRequest` | 参数/路径/大小非法 | 记录失败项，不重试 |
| `busy` | 已有在途操作 | 合并/排队（客户端串行化） |
| `coreStartFailed` | 内核启动失败 | 回滚并进入失败项 |
| `coreNotRunning` | 内核不在跑 | 更新状态 |
| `timeout` | 超时 | 降级/重试一次 |
| `unsupported` | 平台不支持 | 禁用相关入口 |
| `internal` | 其他 | 记录脱敏细节 |

`message` 只放可读原因，**不得**包含配置正文、secret、订阅 URL 或路径以外的敏感信息。

---

## 4. 操作

所有请求体为 JSON 对象；未列出的字段一律忽略但不得导致失败。

### 4.1 `ping`

请求：`{}` → 响应 `data: {"version":"0.1.0","proto":1}`。
用途：健康检查（2 秒超时）、状态探测。

### 4.2 `version`

请求：`{}` → 响应 `data: {"version":"0.1.0","proto":1,"installedAt":"..."}`。

### 4.3 `status`

请求：`{}` →
```json
{"service":{"running":true,"version":"0.1.0","proto":1},
 "core":{"running":true,"pid":1234,"config":"/…/clash-verge.yaml","startedAt":"…"}}
```

### 4.4 `startCore`

```json
{
  "appPath": "/Applications/MyClash.app/Contents/MacOS/MyClash",
  "configPath": "/Users/u/Library/Application Support/…/clash-verge.yaml",
  "socketPath": "/Users/u/Library/Application Support/…/core.sock",
  "logPath": "/Users/u/Library/Application Support/…/logs/core.log",
  "secret": "32-hex-chars",
  "mode": "service"
}
```

- 校验（任一失败 → `invalidRequest`，且不启动进程）：
  1. `appPath` 与 `install.json.app_path` 完全一致；
  2. `configPath` 位于 `install.json.data_dir` 之下且 basename 匹配 `clash-verge*.yaml`；
  3. `socketPath`、`logPath` 位于 `data_dir` 之下；
  4. `secret` 长度 16–128 且仅 `[A-Za-z0-9_-]`；
  5. 路径解析后不允许经 symlink 逃出 `data_dir`（`EvalSymlinks` 后前缀校验）。
- 幂等：若已有内核在跑且 `configPath`/`socketPath` 相同，则发送 `reload` 并返回现有 PID。
- 响应：`data: {"pid":1234,"version":"0.1.0"}`；等待 socket 可连接（≤ 90 秒），超时 → `coreStartFailed`。
- 副作用：socket 文件 `chown` 给安装用户、`chmod 0600`；stdout/stderr 经脱敏重定向到 `logPath`。
- 内核启动方式（实现口径）：服务以新进程组执行 `appPath --core --config <configPath> --socket <socketPath> --log <logPath>`，**secret 只经 stdin 第一行 `secret <s>` 传递**，不进入 argv/环境变量；随后 stdin 接收 `reload`/`shutdown`，EOF 等价于 shutdown。

### 4.5 `stopCore`

请求：`{}` → 响应 `data: {"stopped":true}`。
语义：stdin `shutdown` → 5 秒 → 强杀进程组；清理 socket 与状态文件。无内核时返回成功。

### 4.6 `replaceCore`

```json
{"configPath": "/…/clash-verge.yaml"}
```
校验同 `startCore` 的路径规则；向内核 stdin 写 `reload`；5 秒内未返回成功视为失败。内核不在跑 → `coreNotRunning`。

### 4.7 `setProxy`

```json
{"host":"127.0.0.1","port":7897,"bypass":["127.0.0.1","192.168.0.0/16"],"pac":""}
```

以 root 执行平台系统代理写入（与 `internal/net/sysproxy` 同一套命令语义）。`pac` 非空时设置自动配置 URL（本切片只透传，PAC 服务归 M5）。

### 4.8 `clearProxy`

请求：`{}` → 关闭系统代理（不改变用户其它网络设置）。

---

## 5. 超时与并发

| 操作 | 服务端 deadline | 客户端超时 |
|---|---|---|
| `ping` / `version` / `status` | 2s | 2s |
| `startCore` | 95s | 90s |
| `stopCore` / `replaceCore` | 15s | 10s |
| `setProxy` / `clearProxy` | 10s | 10s |

- 同一连接上 `startCore`/`stopCore`/`replaceCore` 串行；`status`/`ping` 可与它们在途并行。
- 并发 `startCore`：后到者返回 `busy`，由客户端合并。

---

## 6. 审计与隐私

- 每次鉴权失败记录：时间、UID/SID、操作名、结果码；不记录请求体。
- 每次状态变更记录：操作名、结果码、耗时；不记录 secret、配置正文、订阅 URL。
- 日志位置：macOS/Linux 走系统日志（`log/slog` → stderr 由 launchd/systemd 收集）；Windows 走 Event Log（`x/sys/windows/svc/eventlog`）。

---

## 7. 版本策略

- `proto` 是协议版本（本契约 v1），只在**不兼容**变更时递增；新增可选字段不递增。
- `version` 是服务构建版本，跟随应用版本；应用发现 `proto != 1` 或 `version != 自身版本` → 标记「需要修复」，不尝试兼容调用。
- 兼容窗口：应用可以只读调用旧版本的 `status`/`ping` 以展示状态，但 `startCore` 等变更操作在版本不匹配时一律拒绝（`versionMismatch`），避免「新版应用 + 旧版服务」产生半可用状态。
