# 实施进度与交接（005 服务模式接管）

**更新**：2026-11-17（实现与自动化门禁完成；剩余两项依赖真机/提交）
**分支**：`main`
**阶段**：Phase 1–7 与 Polish 的自动化部分完成（92/94），**T092（真机 S1–S12）与 T093（提交 Refs 核对）待人工执行**

## 0. 本次切片的位置

按 `docs/02` §12 与 `docs/03` §5「每个里程碑对应一个 specs/ 目录」：

| 步骤 | 里程碑 | spec | 状态 |
|---|---|---|---|
| 1 | M1 垂直切片 | 001 | 已交付 |
| 2 | M2 配置与内核 | 002 | 已交付 |
| 3 | M3 观测 | 003 | 已交付 |
| — | 临时界面优化（不占位） | 004 | 已交付 |
| **4** | **M4 接管与提权** | **005（本切片）** | **实现与门禁完成（92/94），真机验收待执行** |

目录编号 005 是 spec-kit 顺序号，不是「第 5 个里程碑」。

## 1. 已完成（规划产物）

| 产物 | 内容 |
|---|---|
| `spec.md` | 5 个用户故事、34 条 FR、8 条 SC |
| `checklists/requirements.md` | 16 项全部通过 |
| `plan.md` | 里程碑序列、技术上下文、宪章核对、源码结构、10 个 PR 切片 |
| `research.md` | 11 项技术决策 |
| `data-model.md` | 实体、状态机、持久化格式、快照契约 |
| `contracts/helper-protocol.md`、`contracts/system-ui.md` | 协议与界面契约 |
| `quickstart.md`、`tasks.md` | 构建/验收手册与 94 条任务 |

## 2. 已完成（实现，92/94 条任务）

### Phase 1 Setup（T001–T008，全部完成）

| 任务 | 产物 |
|---|---|
| T001/T003 | `docs/02` §4 登记 `mihomo/corehost`、`mihomo/sidecar`、`net/guard` 并补 §5.7/§5.8 实现口径；`docs/04` §2.5 登记新增位置 |
| T002 | `docs/adr/0004-service-mode-and-tun.md`（托管边界、TUN 归属、helper 鉴权与路径白名单、状态机与失败边界） |
| T004 | `golang.org/x/sys` 提升为直接依赖（`go.mod`）；`THIRD_PARTY_NOTICES.md` 登记 BSD-3-Clause；同时把 `x/image` 转为直接依赖（`internal/profile/icon.go` 早已 import，属 `go mod tidy` 补齐） |
| T005 | `tools/buildhelper`（交叉编译 helper 到 `resources/<goos>-<goarch>/bin/`）+ 路径推导测试 |
| T006 | 顶栏迁出为 `internal/ui/shell_topbar.go`；`shell.go` 495 → 356 行 |
| T007 | `verge.Config` 增加 `enable_tun_mode`、`tun`、`enable_proxy_guard`、`proxy_guard_duration` 与 `TunSettings`、默认值、归一化与钳制（stack 枚举、MTU 576–9000、守卫 5–300） |
| T008 | `uistate.SystemState`（mode/migrationAck/serviceVersionSeen/guardStopped/failures[]）与未知键保留、坏值容错；`ui_state.json` 读写已接入 `system` 段 |

### Phase 2 Foundational（T009–T019、T021–T029 完成；T020 待做）

| 任务 | 产物 |
|---|---|
| T009–T011 | `internal/privilege/proto`：20 字节帧（MCS1/version/kind/flags/id/length ≤ 1 MiB）、结果码 → `errs.Kind` 映射、8 个 op 的请求/响应与字段校验、表驱动测试 |
| T012–T014 | `internal/privilege/client`：拨号、ping 握手（协议/版本校验）、按 id 复用、2s/10s/90s 分级超时、断线重连（只读操作重试一次）、`Code → errs.Kind`；平台拨号 `dial_unix.go`/`dial_windows.go`（命名管道）/`dial_other.go` |
| T015–T018 | `internal/privilege/server`：`LOCAL_PEERCRED`/`SO_PEERCRED`/Windows SID 鉴权、`install.json` / `state.json` 原子读写、内核监督（新进程组、stdin 控制、5s 强杀、10s 孤儿回收、PID 复用防护）、accept 循环、路径白名单（`EvalSymlinks` 前缀校验）、busy 串行化、审计日志 |
| T019 | 服务端测试：真实 unix socket 鉴权、端到端 8 op、越权路径、幂等 startCore、并发 busy、孤儿回收、超时回滚、真实脚本进程启停 |
| T021/T022 | `internal/mihomo/corehost`（`--core`：stdin 首行 secret、reload/shutdown、EOF 退出、日志脱敏）；`main.go` 在单实例锁与 UI 之前分流 `--core` |
| T023 | `internal/mihomo/sidecar`：实现 `kernelEngine`（Start/Stop/SetMode/Mode），经 privilege client 调用 startCore/stopCore/replaceCore；模式切换写回运行配置后重载 |
| T024 | `internal/app/snapshot_system.go`：`SystemView`（Service/Mode/Tun/Guard/Failures/Migration/Notes）、四态派生、TUN 失败分类，挂载到 `Snapshot.System` |
| T025 | `app` seam：`serviceClient`、`installer`、`expectedVersion`、`notify`、`ifaceLister` 与注入入口；默认实现可空安全 |
| T026 | `internal/app/usecase_failures.go`：去重、50 条上限、core/service 各 5 条、解决判定、持久化到 `uistate.SystemState.Failures` |
| T027 | `internal/app/usecase_notifications.go`：系统通知封装 + 10 分钟事件键去重 + 重置入口 |
| T028/T029 | `internal/enhance/stage_tun.go`：只写白名单键、`enable` 以界面为准、非白名单键保留、非法 stack/MTU 归一化、Linux 专属 `auto-redirect`；`Input` 增加 `Tun TunSettings`，删除「始终关闭 TUN」 |

### Phase 3 US1（T020、T030–T042，全部完成）

| 任务 | 产物 |
|---|---|
| T020/T037 | `cmd/myclash-helper/main.go`：`serve`（走 `server.Serve` + 孤儿回收 + 信号退出）、`install`/`uninstall`（委托 `install.LocalInstall`/`LocalUninstall`，`--force` 先清理旧注册）、`status`（JSON：版本/协议/已安装/运行中/记录版本/失败分类）、`version` |
| T030/T033–T036 | `internal/privilege/install`：统一安装流程（复制 helper → 写 `install.json` → 注册服务 → 等待就绪，失败按步回滚）、卸载顺序（停内核 → 停服务 → 删注册项 → 删文件，停内核失败保留服务）、三平台提权命令（osascript / pkexec / ShellExecuteEx runas）、三平台服务命令（launchctl / systemctl / sc.exe）与 unit 文件（plist / systemd）、`Probe`（socket 握手 + 记录/二进制/注册项合并） |
| T031/T038 | `internal/app/usecase_service.go`：`InstallService`/`RepairService`/`ReinstallService`/`UninstallService`（单飞、进行中态、失败分类 + 失败项、成功后立即刷新）、`RefreshServiceStatus`、`StartServiceWatcher`（10s 周期）、`serviceVersionSeen` 持久化 |
| T032/T039/T040 | `internal/ui/page_settings.go`（分组栏 + 内容区骨架）与 `page_settings_system.go`（四态状态行、动作按钮、最近错误 + 查看日志、安装说明、卸载二次确认）；`/settings` 去掉 `Planned` 并由 `shell.go` 路由 |
| T041 | `locales/en.json` 与 `zh-Hans.json` 新增 27 个键并执行 `go tool mygo generate` |
| T042 | `main.go` 装配 `install.Installer`、`privilege/client`、期望版本与周期探测；卸载按钮调用 `UninstallService` |

### Phase 4 US2（T043–T051，全部完成）

| 任务 | 产物 |
|---|---|
| T043/T045 | `internal/app/usecase_runtime_mode.go`：偏好持久化（`ui_state.system.mode`）、切换状态机（`starting` 单飞 + `ErrModeBusy`）、服务健康检查（10s 一次、连续 2 次失败降级）、降级（关 TUN + 异步重启进程内内核 + 一次通知 + 失败项）、按偏好自动恢复、启动时 `RestoreRuntimeMode` |
| T044 | `internal/mihomo/sidecar/engine_test.go` 覆盖 `Start→startCore`、`Stop→stopCore`、`SetMode→配置写回 + replaceCore`（见 §3 偏差 7） |
| T046 | `internal/app/engine.go`：`SetServiceKernel` 登记服务模式引擎；`activateRuntimeMode` 交换激活引擎与 REST 客户端；`failRun` 写 `core:start` 失败项并在服务模式下触发降级 |
| T047 | `stopRuntime`/`stopKernelOnly` 按激活引擎停止（服务模式下由 `sidecar.Stop` 调 `stopCore`），降级后进程内引擎仍可用 |
| T048 | 设置页「运行模式」分段（进程内/服务模式、不可用时禁用 + 提示 + 原因文案）；顶栏状态胶囊追加「（已降级）」 |
| T049 | `internal/ui/shell_topbar_test.go`：降级徽标、无服务时禁用、可服务时切换到服务模式、降级说明与设置页同源 |
| T050 | `locales/*.json` 新增 14 个运行模式/降级键并重新生成 |
| T051 | `main.go`：注入 `sidecar.Engine` 与服务 REST 客户端；`WhenReady` 中先 `RestoreRuntimeMode` 再 `Restore` |

### Phase 5 US3（T052–T061，全部完成）

| 任务 | 产物 |
|---|---|
| T052/T055 | `internal/app/usecase_tun.go`：开启（校验服务 → 写偏好 → 服务模式重建内核 → 核实）与关闭（写偏好 → 非 TUN 重启 → 核实关闭）、单飞、开启前快照（偏好/模式/设置）、回滚（还原偏好与模式、非 TUN 重启、清 `tun.active`、失败分类 + 失败项）；`RecoverTunPreference` 启动自愈（服务不可用 → 强制关闭 + 一次通知） |
| T056 | `internal/app/usecase_tun_verify.go`：`verifyTun` 可注入；默认实现读 `GET /configs` 的 `tun.enable` 并按 `device` 或平台前缀（`utun`/`Meta`/`mihomo`/`tun`…）匹配 `net.Interfaces()`；失败分类 permission/service/config/timeout/kernelRejected/verify |
| T057 | `internal/app/runtime_config.go`：`runPipeline` 从 `verge.yaml` 读取 TUN 偏好并写入 `enhance.Input{TUNEnabled, Tun}`；开关与「TUN 设置」保存都会触发重建 |
| T053/T058 | 顶栏代理方式分段：TUN 可点击、进行中禁用、选中态以 `Tun.Active` 为准；服务未就绪点击只展开内联引导（去安装服务/了解原因/关闭），不改变设置；系统代理段在 TUN 开启时点击关闭 TUN |
| T054/T059 | `internal/ui/dialog/tun_settings.go`：协议栈下拉、MTU、自动/严格路由、自动检测接口、DNS 劫持多行、排除路由（CIDR）、Linux `auto-redirect`；行内错误 + 保存禁用；保存走异步重建 |
| T060 | 设置页新增「TUN 模式」开关 + 「TUN 设置…」入口 + 服务缺失原因 + 失败分类文案 |
| T061 | `locales/*.json` 新增 36 个 TUN 键并重新生成 |

### Phase 6 US4（T062–T072，全部完成）

| 任务 | 产物 |
|---|---|
| T062/T065 | `internal/net/guard/guard.go`：周期比对（`Current` vs 期望）、不一致重写、离线跳过、连续失败阈值（默认 3）停止并回调一次、周期钳制 5–300s、单飞循环与 `State()` |
| T063/T066 | `internal/net/guard/network.go`：尾部防抖合并（默认 1s），事件只保留最后在线状态并在窗口结束后投递一次；`guard` 包不依赖 mygo，订阅由应用层注入，便于测试 |
| T064/T067 | `internal/app/usecase_guard.go`：按 verge 偏好启停守卫、周期更新、停止原因持久化（`system.guardStopped`）、`guard:stopped` 失败项 + 一次性通知、`ReenableProxyGuard`；`CheckProxyGuardOnce` 供网络事件与测试复用 |
| T068 | `internal/app/usecase_network.go`：`mygo.Network.OnChanged` + `Power.OnResume` → 防抖 → `RevalidateNetworkState`（刷新并重写系统代理、核实 TUN、服务健康检查）；离线只给非阻塞提示、不写系统设置 |
| T069 | `internal/app/usecase_sysproxy.go`：权限不足（`KindNoPrivilege`）且服务可用时经 helper `setProxy`/`clearProxy` 重试一次；其它错误不转投；权限失败写失败项 |
| T070 | 设置页新增「代理守卫」开关 + 周期步进、「网络监视」说明、待处理失败项列表（重试 / 查看日志），空列表隐藏 |
| T071 | `locales/*.json` 新增 14 个守卫/网络/失败项键并重新生成 |
| T072 | `main.go` 在 `WhenReady` 后启动守卫与网络监视；`stopRuntime` 先停止守卫与订阅再停内核 |

### Phase 7 US5（T073–T082，全部完成）

| 任务 | 产物 |
|---|---|
| T073/T076 | `internal/app/usecase_migration.go`：三种触发（版本不匹配 / 协议不匹配 / TUN 无服务）、指纹 `trigger:version`、`migrationAck` 持久化、两个选择（切换服务模式 = 安装或 force 修复；继续普通模式 = 关 TUN + 偏好 embedded）、条件变化后可再次提示 |
| T074/T077 | `internal/ui/dialog/service_migration.go`：现状说明、两个动作、「不再提示」、`Esc` 不写指纹（`Dismissed` 仅由「稍后处理」设置）、失败内联展示、进行中禁用；外壳 `shell_migration.go` 负责同步与关闭语义 |
| T075/T078/T079 | `internal/app/usecase_cleanup.go`：退出顺序（停内核 → 清系统代理 → 拆 TUN → 断开 helper → flush 日志）、单步失败不阻塞并写脱敏日志；`CleanupResidue` 清理 `tun.active` 并在服务不可用时提示重启；`lifecycle.Shutdown` 改走新顺序 |
| T080 | `uninstallServiceWithCleanup`：卸载前关闭 TUN 与系统代理、卸载后回到进程内模式；设置页沿用二次确认，动作结束刷新状态 |
| T081 | `locales/*.json` 新增 13 个迁移/残留键并重新生成 |
| T082 | `main.go` 在 `Restore` 前清理残留、恢复之后调用 `CheckMigration`（非阻塞） |

### Phase 8 Polish（T083–T091、T094 完成；T092/T093 待人工）

| 任务 | 产物 |
|---|---|
| T083/T087 | ADR-0004 补「实现落点」与「安全走查结论」：鉴权、操作白名单、路径白名单、令牌暴露、特权回退、日志脱敏逐项结论 + 3 条平台边界 |
| T084 | `docs/02` §5.7 补实现状态、§12 补 M0–M4 交付状态；`docs/04` §2.5 的文件归属已在实现期同步 |
| T085 | `README.md`：设置页截图、预览命令、`tools/buildhelper`、M1–M4 状态、服务/TUN 使用与权限说明、包体积（应用 66MB / helper 5.6MB） |
| T086 | `tools/preview/sample_settings.go` + `-page settings`（浅/深色），生成 `docs/design-preview/settings{,-dark}.png`；新增 3 条渲染断言（状态真实、四个分组、深浅色不同） |
| T088 | 文件/函数长度检查：修掉 `engine.go`（502→462 并拆出 `engine_views.go`）、`page_proxies_nodes.go`（578→468 并拆出 `page_proxies_errors.go`）；后续又把 `theme.LightPalette/DarkPalette`（88 行 → 三个分段 helper，渲染 PNG 逐字节一致）、`SaveProfileBody`（53→36 + `commitEditedBody`）、`tools/preview.main`（51→26 + `parseFlags`/`previewTester`）拆分。**全仓非测试 Go 文件已无 >500 行文件、无 >50 行函数** |
| T089 | 全量门禁：`go test ./...`、`go test -race ./internal/...`、`go vet`、`go vet -tags mygo_noinspector`、`checkdoc`、`gofmt`、`mygo generate`、`golangci-lint` 全绿（期间修掉 `TestService_RejectsUnauthorizedPeer` 的测试数据竞争） |
| T090 | 覆盖率：proto 85.9%、client 80.3%、server 77.8%、install 75.6%、enhance 84.0%、guard 92.6%、sidecar 85.1%、corehost 80.3%、ui 84.9%、app 84.9%；`internal/...` 合计 83.3% |
| T091 | `quickstart.md` §6 补实测表与基准（设置页单帧 100.9µs；连接 396.9µs、规则 274.5µs、日志 223.7µs）；应用 66.0MB（`-s -w`）、helper 5.6MB；内存项标注为真机待测 |
| T094 | 本文件与 `tasks.md` 更新为完成态（92/94），记录门禁、覆盖率、性能与剩余两项 |

### 仍未完成（人工项）

| 任务 | 阻塞原因 | 下一步 |
|---|---|---|
| T092 | S1–S12 需要管理员授权、真实 TUN 网卡与系统服务注册；沙箱内无法执行 | 在 macOS 真机按 `quickstart.md` §5 逐项执行并把结果回填 §8（表中已列好自动化证据） |
| T093 | 本切片尚未提交任何 commit（工作区同时含 004 未提交改动）；无法核对 Refs | 提交时使用 `Refs: ST-02/ST-05/PL-06/PL-07/PL-10/PL-13/BG-02/BG-08/BG-10`，并按「Setup/协议与服务端/安装器/US2–US5/Polish」拆分提交 |

### 门禁结果（本批）

| 门禁 | 结果 |
|---|---|
| `go build ./...` | 通过（含 `GOOS=windows`、`GOOS=linux` 交叉编译） |
| `go test ./...` | 全部通过 |
| `golangci-lint run ./...` | 0 issues |
| `checkdoc -root .` | 通过（补齐 12 处导出字段注释；此前的 `-root ./cmd ./internal` 只扫描了第一个目录） |
| A1–A9 自动化验收 | 通过：A1 4、A2 11、A3 5、A4 23、A5 17、A6 8、A7 25、A8 16 例；A9 helper `status` JSON 正确（无需 root） |
| `go test -race ./internal/...` | 通过（修复 1 处测试数据竞争） |
| `internal/...` 总覆盖率 | 83.3% |
| `go vet ./...`、`gofmt -l`、`tools/checkdoc` | 全部通过 |
| 覆盖率 | proto 85.9%、client 80.3%、server 77.8%、install 75.2%、enhance 84.0%、sidecar 85.1%、corehost 80.3%、uistate 90.0%、verge 92.5% |

## 3. 与规划不一致的实现细节（已同步文档）

1. **secret 传递方式**：契约与 ADR 原写「`--core --secret <s>`」，实现改为 **stdin 第一行 `secret <s>`**，避免令牌出现在 `ps`/argv；`docs/02` §5.7、ADR-0004、`contracts/helper-protocol.md` §4.4 已同步。
2. **`SOCKS/TUN` 管道类型**：`internal/enhance` 自带 `TunSettings`（与 `verge.TunSettings` 同构），避免 `enhance → config` 的新依赖；`app` 侧用 `tunSettingsView`/`vergeTunSettings` 互转（T057 接线时使用）。
3. **helper 的 PAC**：`setProxy` 收到非空 `pac` 时返回 `unsupported`（`internal/net/pac` 属 M5），契约已注明本切片只透传，实际落地为显式不支持。
4. **`go mod tidy`**：沙箱内 `GOMODCACHE` 不可写，`go.mod` 的 `x/sys`/`x/image` 直接依赖为手工调整，语义与 tidy 一致；`go.sum` 无变化。
5. **Windows 传输**：命名管道客户端/服务端与 SID 鉴权已实现并交叉编译通过，但**未在真机验证**（本阶段只做 macOS 自动化）。
6. **服务模式 `SetMode` 的实现**：任务 T044 期望「SetMode 走 REST」，但 mihomo 在 embed 模式下禁用 `PATCH /configs`；服务模式改为把 `mode` 写回运行配置再 `replaceCore`（语义等价、不新增协议操作）。`docs/02` §5.5 已记录该口径。
7. **代理方式分段的互斥语义**：契约原写「切换到系统代理时 TUN 保持不变」，但那样会出现「选中系统代理却仍由 TUN 接管」。实现改为「点击系统代理即关闭 TUN」，并已同步 `contracts/system-ui.md` §1。
8. **守卫与 mygo 的依赖方向**：`guard` 包不 import mygo（保持 net 层可独立测试）；`mygo.Network.OnChanged` 与 `mygo.Power.OnResume` 的订阅放在 `app/usecase_network.go`，事件只负责 `Notify`。
9. **迁移向导的关闭语义**：`Esc` 与「稍后处理」在对话框里都用 `Open=false` 表示关闭，但只有「稍后处理」会置 `Dismissed`；外壳据此决定是否写指纹，保证 `Esc` 永不写 `migrationAck`（契约 §5）。
10. **服务探测错误不回显原始路径**：`install.Probe` 只返回失败分类，界面按分类给本地化文案（未安装时不留错误行），避免 `ping: dial unix /var/run/...` 这类内部信息直接出现在设置页；安装前还会预检 helper 源存在，缺失时提示 `go run ./tools/buildhelper`。
11. **构建脚本与忽略规则**：`tools/buildhelper` 实际注入 `-X main.version=<mygo.json 版本>`（不是 `-s -w`），quickstart §2 已按实现改写；新增 `.gitignore` 的 `/resources/*/bin/`，避免 helper 产物入库。
12. **真机安装四个缺陷（已修复）**：① macOS `do shell script` 原先把命令拼成多个字符串，`osascript` 语法错误导致不弹授权框；② 提权后的 root 读取 `~/Documents` 下的 helper 被 TCC 拒绝，现先复制到临时目录再安装；③ `launchctl` label 被卸载时的 `disable` 持久禁用，`bootstrap` 返回 `Input/output error`，现改为 `bootout → enable → bootstrap`，卸载不再 `disable`；④ 安装记录 `uid/gid` 被写成 0（root 自身身份），应用被鉴权拒绝，现由应用侧显式传 `--uid/--gid`（Windows `--sid`）。四项均有回归测试，并在真机验证到 helper 运行、用户级 ping、`startCore`/`stopCore` 成功。
13. **TUN 核实改为轮询 + 双证据**：真机出现「内核日志已建 `utun6`，但 `GET /configs` 仍报 `tun.enable=false`」导致开启被误判并回滚。`GET /configs` 返回的是 TUN 监听器的当前状态，监听建立是异步的；现改为预算内（默认 8s）轮询，并接受「新出现的 TUN 网卡」或「`/configs` 为真且网卡匹配」任一证据；关闭核实同样轮询到 `enable=false`。新增 4 条单测覆盖新网卡/配置为真/两者皆无/关闭轮询。
14. **安装器的平台文件组织**：任务书写的是 `elevate_<goos>.go` / `service_<goos>.go`，实现改为「平台差异用 `runtime.GOOS` 纯函数（`buildElevateSpec`、`unitFile`、`registerCommands`）集中表达 + `elevate_windows.go`/`elevate_other.go` 兜底」，这样三平台命令序列可在同一台机器上用表驱动测试断言；`docs/04` §2.5 已同步实际布局。

## 4. 未完成（仅人工项）

1. **T092 真机验收**：按 `quickstart.md` §5 执行 S1–S12（授权安装、服务被杀、服务模式回收、降级恢复、TUN、换网守卫、迁移、卸载、强杀、特权代理），回填 §8。
2. **T093 提交核对**：提交信息与 PR 描述带 `Refs: ST-02/ST-05/PL-06/PL-07/PL-10/PL-13/BG-02/BG-08/BG-10`；建议先提交 004，再按 10 个切片提交 005。
3. 代码规模门禁已全仓达标：文件 ≤500 行、函数 ≤50 行、`gocyclo` ≤12（`golangci-lint` 0 issues）；`theme` 调色板拆分后渲染结果与拆分前逐字节一致。

## 5. 关键决策（只记结论，细节见 `research.md` / ADR-0004）

- 服务模式内核复用应用二进制的 `--core`，不新增第二份 mihomo（R1）。
- 鉴权用内核提供的对端 UID/SID，不用 token 文件（R3）。
- 内核生命期用 stdin EOF + 10 秒宽限回收孤儿（R4）。
- TUN 细节存 `verge.yaml` 追加键 `tun`，只覆盖白名单键（R6）。
- 守卫与 5 秒只读回显分离，守卫是唯一自动写入口（R7）。
- 强杀后 TUN 残留且服务不可用时只能提示重启，不假装能清理（R9）。

## 6. 环境 / 工作区注意

- 受限环境下默认 `GOCACHE`（`~/Library/Caches/go-build`）不可写，`go run ./tools/buildhelper` 会在编译前报 `operation not permitted`。仓库 `.mise.toml` 已加 `[env]` 指向 `.tmp/go-cache` 与 `.tmp/golangci-cache`（mise 激活的 shell 自动生效）；未用 mise 时手动 export 同名变量。`tools/buildhelper` 在子构建遇到同类错误时会打印修复提示。
- unix socket 路径在 macOS 上限约 104 字节：服务端测试统一用 `/tmp/mc*` 短目录（`shortTempDir`），不要用 `t.TempDir()` 直接 bind。
- 004 的部分改动仍在工作区未提交（`internal/ui/page_proxies*`、`tools/preview` 等）；005 的新增/修改尚未提交，提交时按「Setup/协议与服务端/US1…」拆分，并带 `Refs`。
- `.specify/feature.json` 已指向 `specs/005-service-tun-takeover`（本地忽略，不提交）。

## 6.5 提交清单（T093 用）

代码与文档已就绪但尚未提交（工作区同时含 004 的未提交改动）。建议按 `plan.md`
的 10 个切片提交，每条正文含「问题 / 方案 / 影响面 / 验证」，并带同一行 Refs：

| # | 提交信息首行 | 主要路径 |
|---|---|---|
| 1 | `feat(privilege): 帧协议与 helper 客户端` | `internal/privilege/{proto,client}` |
| 2 | `feat(helper): 提权服务端与内核监督` | `internal/privilege/server`、`internal/mihomo/corehost`、`main.go`（`--core`） |
| 3 | `feat(install): 服务安装器与状态探测` | `internal/privilege/install`、`cmd/myclash-helper`、`tools/buildhelper` |
| 4 | `feat(settings): 服务状态与设置页骨架` | `internal/app/{usecase_service,snapshot_system}.go`、`internal/ui/page_settings*.go` |
| 5 | `feat(sidecar): 服务模式内核与自动降级` | `internal/mihomo/sidecar`、`internal/app/usecase_runtime_mode.go` |
| 6 | `feat(tun): TUN 管道与开关回滚` | `internal/enhance/stage_tun.go`、`internal/app/usecase_tun*.go` |
| 7 | `feat(tun-ui): TUN 设置、顶栏分段与引导` | `internal/ui/dialog/tun_settings.go`、`shell_topbar.go` |
| 8 | `feat(guard): 代理守卫与网络监视` | `internal/net/guard`、`internal/app/usecase_{guard,network}.go` |
| 9 | `feat(migration): 迁移向导与零残留清理` | `internal/app/usecase_{migration,cleanup}.go`、`internal/ui/dialog/service_migration.go` |
| 10 | `docs: ADR-0004、架构/README、预览与门禁` | `docs/**`、`README.md`、`specs/005/**`、`tools/preview` |

每条提交正文末尾固定一行：

```text
Refs: ST-02/ST-05/PL-06/PL-07/PL-10/PL-13/BG-02/BG-08/BG-10
```

> 提交前先单独提交 004 的未提交改动，避免两个切片混进同一 diff。

## 7. 恢复方式

1. 读 `tasks.md`（T020 与 Phase 3 起）→ `data-model.md` §2/§3 → `contracts/helper-protocol.md`。
2. 代码与门禁已完成；剩余为真机验收（T092）与提交（T093）。先提交 004 的既有改动，再按 `plan.md` 的 10 个 PR 切片提交 005。
3. 真机验收前先运行 `go run ./tools/buildhelper` 生成 helper，再 `go tool mygo build` 打包并签名；Windows/Linux 需各自跑一遍 S1/S2/S3/S5。
3. 每完成一个故事，更新本文件与 `tasks.md`，并跑 `go test ./internal/... -run '<Story>'` 与 `golangci-lint`。
4. 任何实现与规格不一致，先改 `spec.md`/`plan.md` 并同步契约，再写代码（`docs/03` §5 规则 2）。
