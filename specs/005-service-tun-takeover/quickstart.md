# Quickstart & 验收指南：服务模式接管（提权服务 + TUN + 守卫与网络监视）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-17

本文件是运行、验证与验收的唯一入口。实现完成后，把实测结果回填到文末 §8 的表格。

---

## 1. 前置条件

```bash
# 仓库根目录
# 受限环境（沙箱 / 只读缓存）里 Go 默认构建缓存可能不可写，先指向可写目录；
# 使用 mise 时本仓库的 .mise.toml [env] 已自动设为 .tmp/，无需手动 export。
export GOCACHE=${GOCACHE:-$PWD/.tmp/go-cache}
export GOLANGCI_LINT_CACHE=${GOLANGCI_LINT_CACHE:-$PWD/.tmp/golangci-cache}

go version           # 期望 go1.27.3 或更高（go.mod 固定 1.27.3）
git config core.hooksPath .githooks
```

- 手工验收需要一台**可授权管理员**的 macOS（主）/ Windows / Linux（systemd + polkit）机器。
- 自动化测试**不需要**真实授权、真实 TUN 或真实服务：协议、安装、TUN 流程、守卫全部通过注入替身覆盖。
- 真实 TUN 需要内核可创建 `utun`/`Meta`/`tun` 网卡；容器（无 `/dev/net/tun` 或 `CAP_NET_ADMIN`）中跳过 S6–S8 并记录原因。

---

## 2. 构建 helper 与应用

```bash
# 1) 构建当前平台 helper 到 resources/<goos>-<goarch>/bin/
go run ./tools/buildhelper

# 2) 开发运行（helper 在 go run 下从 resources 目录读取）
go tool mygo dev

# 3) 打包（helper 随包分发并签名）
go tool mygo build
```

- `tools/buildhelper` 只做一件事：`go build -trimpath -ldflags "-X main.version=<mygo.json 版本>" -o resources/<goos>-<goarch>/bin/myclash-helper ./cmd/myclash-helper`，并打印产物路径与大小；`-all` 一次编译五个发布目标。
- `resources/*/bin/` 是构建产物目录，不提交二进制；CI 在打包前执行同一命令（见 `docs/03` 构建流程）。
- **不要**把 helper 提交进仓库；`mygo build` 会在打包时按平台目录取用并签名。

---

## 3. 自动化门禁（每个 PR 必跑）

```bash
go test ./... -count=1
go test -race ./internal/... -count=1
go vet ./...
go vet -tags mygo_noinspector ./...
go run ./tools/checkdoc -root .
gofmt -l .                    # 无输出
go tool mygo generate         # 幂等
golangci-lint run ./...       # 0 issues

# 覆盖率（核心包 ≥ 80%，UI ≥ 50%）
go test -coverprofile=/tmp/cover.out ./internal/...
go tool cover -func=/tmp/cover.out | tail -1
go test -coverprofile=/tmp/ui.out ./internal/ui/...
go tool cover -func=/tmp/ui.out | tail -1
```

新增/修改包的最低覆盖要求：

| 包 | 最低 | 必须覆盖 |
|---|---|---|
| `internal/privilege/proto` | 80% | 编解码、坏 magic/version/kind、超长帧、重复 id、并发写、超时 |
| `internal/privilege/client` | 80% | 握手、超时、`versionMismatch`、断线重连、并发请求 |
| `internal/privilege/server` | 70% | 鉴权拒绝、白名单 op、路径校验、幂等 startCore、孤儿回收计时 |
| `internal/privilege/install` | 70% | 命令构造（注入 Runner）、幂等安装、卸载顺序、半安装回滚 |
| `internal/enhance` | 80% | TUN 白名单写入、非白名单键保留、`enable` 权威 |
| `internal/app`（新增用例） | 70% | 降级、恢复、TUN 回滚、守卫停止、失败项去重 |
| `internal/ui` | 50% | 见 `contracts/system-ui.md` §7 的 7 条 |

> 测试硬规则（`docs/03` §8.3）：不依赖墙钟、不连真实网络、不共享可变全局；超时类测试注入毫秒级参数。

---

## 4. 自动化验收场景（无需真机授权）

| # | 命令 | 期望 |
|---|---|---|
| A1 | `go test ./internal/privilege/proto -run 'TestFrame|TestReadFrame' -count=1` | 全部表驱动用例通过；坏帧被拒绝 |
| A2 | `go test ./internal/privilege/client -run TestClient -count=1` | 握手/超时/版本不一致/断线重连通过 |
| A3 | `go test ./internal/privilege/install -run TestInstall -count=1` | 三平台命令构造与回滚顺序符合契约 |
| A4 | `go test ./internal/app -run 'TestService|TestSwitchRuntimeMode|TestEnableTun|TestDisableTun|TestSaveTunSettings|TestRecoverTunPreference' -count=1` | 降级、恢复、TUN 回滚用例通过 |
| A5 | `go test ./internal/net/guard -count=1` | 不一致重写、离线跳过、连续失败停止 |
| A6 | `go test ./internal/enhance -run TestStageTun -count=1` | 白名单写入 + 非白名单保留 |
| A7 | `go test ./internal/ui -run 'TestSettings|TestTopbarTun|TestMigration' -count=1` | 7 条 UI 契约用例通过 |
| A8 | `go test ./internal/config/uistate -count=1` | `system` 段往返、未知键保留、坏值归一化 |
| A9 | `go run ./cmd/myclash-helper status --record /tmp/x.json --socket /tmp/x.sock` | 输出 JSON：`installed:false`、`running:false`、`errorKind:serviceAbsent`（不需要 root） |

---

## 5. 手工验收场景（真机）

> 每个场景记录：开始时间、耗时、授权弹窗次数、最终状态截图或状态文本。**授权弹窗次数**是本切片的关键体验指标（`SC-001`）。

### S1 安装服务

1. 干净机器（或先执行 S10 卸载）启动应用 → 设置 → 系统与权限。
2. 状态应为「未安装」；点击「安装服务」。
3. 期望：恰好 **1 次**管理员授权；授权后 ≤ 3 秒状态变为「运行中 <版本>」；系统服务列表可见 `io.github.myclash.myclash.helper` / `myclash-helper`。
4. 授权时选择「取消」重试一次：期望状态仍为「未安装」，应用可正常代理（进程内模式），无崩溃、无残留 plist/unit。

### S2 服务被杀后的状态与修复

1. `sudo launchctl bootout system/io.github.myclash.myclash.helper`（Linux：`sudo systemctl stop myclash-helper`；Windows：`sc stop myclash-helper`）。
2. 期望：≤ 30 秒状态变为「已安装，未运行」，出现「修复服务」。
3. 点击修复 → 期望 ≤ 3 秒回到「运行中」，授权弹窗 ≤ 1 次。

### S3 服务模式内核

1. 设置 → 运行模式 → 服务模式。
2. 期望：`ps` 可见 `<App> --core ...` 且父进程为 helper；顶栏状态胶囊与设置页徽标均为「服务模式」。
3. 退出应用（Cmd+Q）：期望 `ps` 中 `--core` 进程消失，无残留 socket。
4. 启动应用后 `kill -9 <app pid>`（模拟崩溃）：期望 10 秒内 `--core` 进程消失；再次启动应用可正常接管。

### S4 服务不可用自动降级

1. 服务模式下 `sudo launchctl bootout ...`（或 `systemctl stop`）。
2. 期望：≤ 10 秒内应用自动回到进程内模式，浏览器仍可经代理上网；出现一次「已降级」通知；徽标显示「进程内（已降级）」。
3. 重新启动服务：期望 ≤ 30 秒自动回到服务模式（若偏好为服务模式），无需重启应用；不重复弹通知。

### S5 TUN 开启/关闭（服务就绪）

1. 顶栏点击「TUN 模式」。
2. 期望：≤ 15 秒完成；开关选中；`ifconfig`/`ip addr` 出现 `utun`/`tun` 网卡；`curl https://ifconfig.me` 显示代理出口 IP。
3. 关闭 TUN：期望网卡消失，浏览器恢复正常直连；系统代理开关状态未被改变。

### S6 TUN 失败回滚

1. 在 `verge.yaml` 写入非法 `tun.stack: bogus`（或让服务在开启瞬间停止）。
2. 开启 TUN。
3. 期望：开关自动回到关闭；内核以非 TUN 模式恢复；代理 10 秒内可用；失败项显示分类原因与重试；不出现「显示已开启但无网卡」。

### S7 TUN 开机自愈

1. 开启 TUN 后退出应用；卸载服务（`S10` 前先记录）。
2. 重新启动应用。
3. 期望：TUN 偏好被自动关闭；出现一次「TUN 需要提权服务，已关闭」通知；应用在进程内模式可用；**不**自动弹授权。

### S8 网络切换与守卫

1. 开启系统代理（并开启 TUN）。
2. 关闭 Wi-Fi 再打开；等待 5 秒 → 期望系统代理与 TUN 仍生效，`curl` 10 秒内可用。
3. 手工把系统代理改为「关闭」→ 期望 ≤ 30 秒被守卫改回；界面状态保持开启。
4. 把系统代理改为一个不可写的非法值（或断网 3 个周期）→ 期望守卫连续 3 次失败后停止，出现一次通知与「重新启用守卫」。

### S9 迁移向导

1. 构造：`verge.yaml` 中 `enable_tun_mode: true` 且服务未安装。
2. 启动应用 → 期望出现一次向导；选择「继续普通模式」→ TUN 关闭、配置重建、向导不再出现；重启后仍不出现。
3. 再次手动开启 TUN 并卸载服务 → 条件变化，向导允许再次出现一次。

### S10 卸载与零残留

1. 设置 → 卸载服务 → 确认。
2. 期望：`--core` 进程消失；TUN 网卡消失；系统代理被清除；plist/unit/service 注册项不存在；helper 二进制与 `install.json` 不存在。
3. 应用仍可用（进程内模式），再次安装服务无冲突。

### S11 强杀后的残留清理

1. 开启 TUN + 系统代理，`kill -9` 应用（服务仍在）。
2. 重新启动应用。
3. 期望：系统代理被还原或按偏好重设；服务状态正确；TUN 若残留则给出明确提示（服务可用时由 helper 清理；不可用时提示重启系统）。
4. `grep -r "secret\|password\|token" <AppData>/logs/core.log` 无命中。

### S12 特权系统代理回退

1. 以普通用户运行，系统代理写入需要授权（macOS）。
2. 开启系统代理。
3. 期望：若用户态写入失败且服务就绪 → 自动经 helper 写入成功并回显开启；若服务不可用 → 展示权限分类原因与「安装服务」入口，不静默失败。

---

## 6. 性能与资源（`SC-007`）

```bash
# 主界面帧耗时（沿用 004 的基线口径）
go test ./internal/ui -run XXX -bench . -benchmem

# 常驻内存：服务模式 + 空闲 1 分钟
ps -o rss= -p <app pid>        # 期望增量 ≤ 10MB
```

| 指标 | 基线 | 本切片目标 | 实测（2026-11-17，macOS arm64） |
|---|---|---|---|
| 主界面 p95 帧耗时 | 004 记录（74/11 与 500/50） | 增幅 ≤ 10% | 未改动主界面帧路径；见下方基准 |
| 服务/守卫常驻内存 | — | 增量 ≤ 10MB | 真机项，待 `ps` 测量 |
| 应用包体积 | 49MB（含 mihomo） | + helper ≤ 6MB；总量记录在 README | 应用 66.0MB（`-s -w`）；helper 5.6MB |
| 冷启动 | 004 基线 | 服务探测不得阻塞首帧（后台探测） | 探测在 `WhenReady` 后的 goroutine，不进入首帧 |

**基准（`go test ./internal/ui -bench . -benchtime=50x`，单次 Frame）**：

| 页面 | ns/op | B/op | allocs/op |
|---|---|---|---|
| 连接页 2000 行 | 396,882 | 49,206 | 485 |
| 规则页 10000 行 | 274,502 | 27,775 | 167 |
| 日志页 5000 行 | 223,718 | 30,080 | 237 |
| **设置页（新增）** | **100,858** | **17,003** | **252** |

设置页每帧 ≤ 0.11ms，远低于 16ms 预算；服务/TUN/守卫状态探测全部在后台
goroutine，视图内无系统调用。

---

## 7. 故障排查

### `ping: dial unix /var/run/myclash-helper/helper.sock: connect: no such file or directory`

这是**服务未安装或未运行**时的正常探测结果，不是崩溃：

1. 开发环境先构建 helper：`go run ./tools/buildhelper`；
2. 启动应用 → 设置 → 系统与权限 → 点击「安装服务」（需要一次管理员授权）；
3. 安装成功后状态变为「运行中 <版本>」，该报错消失。

界面上未安装时不会把这条原始 socket 错误当成「最近错误」展示（只显示分类原因）；
若状态已是「运行中」但仍出现该错误，请查看 helper 日志与 `install.json` 的 socket 路径。

### TUN 开启失败：`未核实到 TUN 接管` / `内核未启用 TUN`

`GET /configs` 的 `tun.enable` 反映的是**监听器当前状态**，TUN 监听是异步建立的：
刚重启内核时它可能短暂为 `false`，而网卡稍后才出现；只查一次会误判。现在核实逻辑
改为在预算内（默认 8 秒）轮询，并同时接受两种证据：

- 开启前后**新出现**的 TUN 网卡（`utun*`/`Meta*`/`tun*`…，或偏好里的 `device`）；
- 或 `/configs` 报告 `tun.enable=true` 且存在匹配网卡。

若 8 秒后仍无新网卡且 `enable=false`，才判定失败并回滚。真实失败时可在
`logs/core.log`（root 所有）里搜索 `[TUN]`：
有 `Tun adapter listening at: utunN` 说明内核成功建卡，应检查核实逻辑而非权限；
出现 `operation not permitted` 则说明内核没有 root 权限（确认运行的是服务模式）。

### 点击「安装服务」没有弹出授权框

早期实现把 `do shell script` 的参数拼成了多个相邻字符串，`osascript` 直接报
`-2740 语法错误`，不会弹窗。现已成为单个 AppleScript 字符串，并有回归测试
（`elevate_darwin_test.go` 会真实调用 `osascript` 验证）。确认运行的是最新构建后重试。

### 安装失败：`复制服务程序: open ...: operation not permitted`

提权后的 helper 以 root 读取来源文件，但 macOS TCC 同样会拦截 `~/Documents`、
`~/Desktop`、`~/Downloads` 等受保护目录。应用现在会先把 helper 复制到临时目录
再提权安装；若仍失败，请把应用放到 `/Applications` 后重试。

### 安装失败：`Bootstrap failed: 5: Input/output error`

`launchctl` 里该 label 处于持久化 `disabled` 状态（旧实现的卸载会执行
`launchctl disable`）。现改为「`bootout` → `enable` → `bootstrap`」，卸载也只
`bootout`。已卡住的机器可直接重装（修复）一次；必要时手动：

```bash
sudo launchctl enable system/io.github.myclash.myclash.helper
```

### 安装成功但界面仍显示「提权服务未运行」

安装记录里的 `uid` 变成了 0（helper 以 root 运行后取到自己的身份），应用以普通
用户 ping 时被鉴权拒绝。现在安装参数会显式传 `--uid`/`--gid`（Windows 为 `--sid`）。
检查并修复：

```bash
grep '"uid"' "/Library/Application Support/io.github.myclash.myclash/install.json"  # 应为登录用户 UID
# 重新点「修复服务」即可重写记录
```

### `open .../go-build/...: operation not permitted`

Go 默认构建缓存（macOS `~/Library/Caches/go-build`）在当前 shell 不可写。
`go run ./tools/buildhelper` 会在编译 helper 之前就失败，与工具本身无关。修复：

```bash
export GOCACHE="$PWD/.tmp/go-cache"
export GOLANGCI_LINT_CACHE="$PWD/.tmp/golangci-cache"
# 或使用 mise（仓库 .mise.toml 已配置），然后重试：
go run ./tools/buildhelper
```

| 现象 | 检查 |
|---|---|
| 安装总失败 | `launchctl print system/io.github.myclash.myclash.helper` / `systemctl status myclash-helper` / `sc query myclash-helper`；看应用日志「服务安装失败」条目 |
| 服务在跑但应用显示未运行 | socket 权限与属主；`ls -l /var/run/myclash-helper/helper.sock`；UID 是否与安装用户一致 |
| TUN 显示开启但无网卡 | 内核 `/configs` 的 `tun.enable`；`logs/core.log`；是否 `stack` 非法 |
| 降级反复发生 | 健康检查日志；helper 是否被系统节流/杀软拦截 |
| 守卫停止 | 设置页「待处理」的原因；是否被其他 VPN/安全软件持续改写 |
| 卸载后仍有代理 | 系统设置 → 网络 → 代理；`sysproxy.active` 标记；重启后仍未清除则运行 S10 再确认 |

---

## 8. 验收记录（实现完成后回填）

| 项 | 结果 | 证据 |
|---|---|---|
| A1–A9 自动化 | ✅ 通过 | A1 4 例、A2 11 例、A3 5 例、A4 23 例、A5 17 例、A6 8 例、A7 25 例、A8 16 例；A9 输出 `installed:false / running:false / serviceAbsent`。全量门禁见 §3 |
| S1 安装（授权次数/耗时） | ⏳ 真机待执行 | 需管理员授权与安装到 `/Library/Launched...`；代码路径见 `install_test.go` |
| S2 状态更新与修复 | ⏳ 真机待执行 | 状态推导与检测由 `RefreshServiceStatus` 单测覆盖；真机需 `launchctl bootout` |
| S3 服务模式与孤儿回收 | ⏳ 真机待执行 | 服务端孤儿回收由 `supervisor_test.go`（含 10s 宽限）覆盖；真机需 `--core` 进程观察 |
| S4 降级与恢复 | ⏳ 真机待执行 | 降级/恢复由 `usecase_runtime_mode_test.go` 覆盖（2 次失败、自动恢复） |
| S5 TUN 开启/关闭 | ⏳ 真机待执行 | 开关/回滚由 `usecase_tun_test.go` 覆盖；需真实网卡与出口 IP |
| S6 TUN 失败回滚 | ⏳ 真机待执行 | 四种失败路径由 `usecase_tun_test.go` 覆盖 |
| S7 TUN 开机自愈 | ⏳ 真机待执行 | `RecoverTunPreference` 单测覆盖；需真实服务卸载 |
| S8 网络切换与守卫 | ⏳ 真机待执行 | 守卫/防抖由 `guard_test.go`、`network_test.go` 覆盖；需真实 Wi-Fi 切换 |
| S9 迁移向导 | ⏳ 真机待执行 | 三种触发与指纹由 `usecase_migration_test.go`、`dialog/service_migration_test.go` 覆盖 |
| S10 卸载零残留 | ⏳ 真机待执行 | 卸载顺序与清理由 `usecase_cleanup_test.go`、`install_test.go` 覆盖 |
| S11 强杀清理与日志脱敏 | ⏳ 真机待执行 | 标记清理由 `usecase_cleanup_test.go` 覆盖；日志脱敏由 `logger`/`corehost` 测试覆盖 |
| S12 特权系统代理回退 | ⏳ 真机待执行 | 回退逻辑由 `usecase_guard_test.go`（`KindNoPrivilege` 转投服务）覆盖 |
| 覆盖率（核心/UI） | ✅ 通过 | proto 85.9%、client 80.3%、server 77.8%、install 75.6%、enhance 84.0%、guard 92.6%、sidecar 85.1%、corehost 80.3%、ui 84.9% |
| 帧耗时 / 内存 / 体积 | ⚠️ 部分 | 帧耗时与包体积见 §6；常驻内存需真机 `ps` 测量 |

> 说明：S1–S12 需要管理员授权、真实 TUN 网卡与系统服务注册，沙箱内无法执行；
> 上表把自动化可覆盖的部分标注为证据，剩余项按 §5 在真机补测后回填。
