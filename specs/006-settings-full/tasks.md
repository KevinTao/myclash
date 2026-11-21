---
description: "M5 设置全量实施任务清单（006-settings-full）"
---

# Tasks: M5 设置全量（006-settings-full）

**Input**: `/specs/006-settings-full/` 下的 `spec.md`、`plan.md`、`research.md`、`data-model.md`、`contracts/settings-ui.md`  
**Prerequisites**: 建议先提交工作区中 004/005 既有改动再进入 Phase 1 编码

## Format: `[ID] [P?] [Story] Description`
- **[P]**: 可并行执行（不同文件、无前置依赖）
- **[Story]**: 对应用户故事（US1～US5）

---

## Phase 1: Setup（文档登记与结构基座）

**Purpose**: 在架构与代码规范中登记新包位置并准备国际化占位

- [ ] T001 在 `docs/02-technical-architecture.md` §4 与 `docs/04-coding-standards.md` §2.5 登记 `internal/net/pac` 与 `internal/config/dns` 的包职责与依赖边界
- [ ] T002 [P] 新增 `docs/adr/0005-settings-schema-and-pac.md` 记录 ADR-013 设置目录 schema、PAC 本地服务、DNS 覆写与轻量模式生命周期决策
- [ ] T003 [P] 核对 `internal/ui/page_settings*.go` 既有结构，确保扩展 7 分组后单文件严格 `≤ 500` 行

---

## Phase 2: Foundational（阻塞性底层数据与引擎能力）

**Purpose**: 补齐配置模型、增强管道、PAC 服务、日志清理与快照视图，完成后所有 US 可并行推进

**⚠️ CRITICAL**: 所有用户故事均依赖本阶段完成

- [ ] T004 扩展 `internal/config/verge/model.go` 与新建 `internal/config/verge/settings_defaults.go`，补齐 `data-model.md` §1 全部字段、默认值、归一化与 `MergeYAMLKeepingUnknown` 兼容
- [ ] T005 [P] 编写 `internal/config/verge/settings_test.go`，覆盖全部新字段默认值、非法值回落、YAML 往返与未知键保留
- [ ] T006 [P] 新建 `internal/config/dns/model.go` 与 `internal/config/dns/store.go`，实现 `dns_config.yaml` 模型校验与 `0600` 原子读写
- [ ] T007 [P] 编写 `internal/config/dns/dns_test.go`，覆盖默认回落、字段校验、原子写入与未知键保留
- [ ] T008 [P] 扩展 `internal/config/uistate/model.go`（`LastPage`、`SettingsGroup`）与 `internal/config/profiles/model.go`（`Option.UseDNSOverride *bool`）并补单测
- [ ] T009 新建 `internal/net/pac/server.go` 与 `internal/net/pac/server_test.go`，实现仅监听 `127.0.0.1` 的 PAC HTTP 服务（开启返回 200 并替换 `%mixed-port%`，关闭返回 503）
- [ ] T010 扩展 `internal/net/sysproxy/sysproxy.go` 及三平台实现，新增 `EnablePAC(ctx, pacURL)`、`Status.PACURL`、`Status.Bypass` 并补单测
- [ ] T011 扩展 `internal/enhance/stage_defaults.go` 与新建 `internal/enhance/stage_dns.go`，接入 `allow-lan`/绑定地址/IPv6/统一延时/日志级别/多端口/外部控制器/CORS/隧道/DNS 覆写及 `BuiltinEnhanced` 开关（`ST-29a`）
- [ ] T012 [P] 编写 `internal/enhance/stage_dns_test.go` 与更新 `internal/enhance/pipeline_test.go`，覆盖 DNS 开关切换、外部控制器默认关闭、`ST-29a` 开关前后差异
- [ ] T013 [P] 新建 `internal/core/logger/cleanup.go` 与 `internal/core/logger/cleanup_test.go`，支持动态更新日志级别/大小/保留数及按天清理历史日志（绝不删除当日文件）
- [ ] T014 新建 `internal/app/snapshot_settings.go` 与 `internal/app/usecase_settings.go`，挂载 `Snapshot.Settings` 并提供统一设置读改写与重载触发机制

**Checkpoint**: 底层配置、管道、PAC、日志清理与 `Snapshot.Settings` 全部就绪且单测通过

---

## Phase 3: User Story 1 - 设置导航、即时搜索与系统代理细节/PAC（Priority: P1）🎯 MVP

**Goal**: 交付 7 分组设置页、`Cmd/Ctrl+K` 即时搜索、开机自启、静默启动、系统代理只读状态详情与 PAC/绕过列表编辑

**Independent Test**: `ui.Tester` 可切换 7 分组并搜索跳转高亮任意项；开机自启与静默启动通过注入 seam 验证；PAC 开启返回 200 替换端口、关闭返回 503；打开系统页不触发写系统代理

### Tests for User Story 1
- [ ] T015 [P] [US1] 编写 `internal/app/usecase_autostart_test.go` 与 `internal/app/usecase_pac_test.go`（覆盖登录项失败回滚、静默启动判定、PAC 端口联动与 503）
- [ ] T016 [P] [US1] 编写 `internal/ui/dialog/sysproxy_detail_test.go` 与扩展 `internal/ui/page_settings_test.go`（覆盖 7 分组切换、`Cmd/Ctrl+K` 搜索定位高亮、窄窗折叠、系统代理只读展示）

### Implementation for User Story 1
- [ ] T017 [P] [US1] 实现 `internal/app/usecase_autostart.go`（`autostartManager` seam、`SetAutoLaunch`、`SetSilentStart`、`ShouldStartSilently`）
- [ ] T018 [P] [US1] 实现 `internal/app/usecase_pac.go`（管理 `pac.Server` 生命周期、`SaveSysproxyDetail`、绕过列表校验、混合端口变化自动刷新 PAC）
- [ ] T019 [US1] 新建 `internal/ui/settings_schema.go`，建立 7 分组与全部设置项的声明式目录和搜索索引（ADR-013）
- [ ] T020 [US1] 升级 `internal/ui/page_settings.go`，实现 7 分组左栏（窄窗折叠下拉）、顶部 `SearchField`、`Cmd/Ctrl+K` 快捷键、搜索结果扁平列表与 2 秒高亮定位
- [ ] T021 [US1] 扩展 `internal/ui/page_settings_system.go`，增加开机自启、静默启动开关、系统代理「当前生效状态」只读卡与「系统代理细节…」弹窗入口
- [ ] T022 [US1] 实现 `internal/ui/dialog/sysproxy_detail.go`（代理主机、绕过列表编辑与恢复默认、PAC 模式开关与脚本编辑器）
- [ ] T023 [US1] 在 `main.go` 接入 `mygo.App.OpenAtLogin`/`SetOpenAtLogin`/`WasOpenedAtLogin` 与静默启动分支，并在 `locales/*.json` 补齐 US1 词条后执行 `go tool mygo generate`

**Checkpoint**: US1 独立可用并通过 `go test -race ./internal/net/pac ./internal/app ./internal/ui/...`

---

## Phase 4: User Story 2 - Clash 内核设置、端口、外部控制器与 DNS 覆写（Priority: P1）

**Goal**: 交付「Clash 内核」分组全部表单项及 6 个配套对话框（端口、外部控制器、Web UI、隧道、网络接口、DNS 覆写）与 Geo 数据更新

**Independent Test**: 修改内核参数后运行配置与内核重载生效；端口冲突阻断保存并推荐可用端口；外部控制器默认关闭且首次启用生成随机 secret 并全程脱敏；DNS 覆写开关可切回订阅自带 DNS

### Tests for User Story 2
- [ ] T024 [P] [US2] 编写 `internal/app/usecase_clash_settings_test.go`（覆盖端口冲突与推荐、外部控制器默认关闭/自动 secret/脱敏、Web UI 占位符渲染、Geo 更新、隧道校验、网卡枚举、DNS 覆写切换）
- [ ] T025 [P] [US2] 编写 `internal/ui/dialog/{ports,controller,webui,tunnels,interfaces,dns}_test.go` 与 `internal/ui/page_settings_clash_test.go`

### Implementation for User Story 2
- [ ] T026 [US2] 实现 `internal/app/usecase_clash_settings.go`（`UpdateClashBasic`、`SavePorts` 含冲突检测与推荐、`SaveExternalController` 含随机 secret、`OpenWebUI`、`UpdateGeoData`、`SaveTunnels`、`ListNetworkInterfaces`、`SaveDNSOverride`）
- [ ] T027 [P] [US2] 在 `internal/mihomo/client` 扩展 Geo 更新端点调用（`POST /configs/geo`）并补客户端单测
- [ ] T028 [P] [US2] 实现 `internal/ui/dialog/ports.go`（mixed/socks/http/redir/tproxy + 随机端口 + 冲突行内提示与一键采用推荐端口）
- [ ] T029 [P] [US2] 实现 `internal/ui/dialog/controller.go`（启用开关、监听地址、非回环安全警告、生成/复制 secret、CORS 配置）
- [ ] T030 [P] [US2] 实现 `internal/ui/dialog/webui.go`（内置面板模板、增删改、占位符说明、调用系统浏览器打开）
- [ ] T031 [P] [US2] 实现 `internal/ui/dialog/tunnels.go`（隧道规则增删改与协议/地址校验）
- [ ] T032 [P] [US2] 实现 `internal/ui/dialog/interfaces.go`（只读网卡表：名称/IPv4/IPv6/MAC、刷新与复制）
- [ ] T033 [P] [US2] 实现 `internal/ui/dialog/dns.go`（按配置独立启用、nameserver/fallback/enhanced-mode/fake-ip/hosts 表单与校验）
- [ ] T034 [US2] 实现 `internal/ui/page_settings_clash.go`（`allow-lan`/绑定地址、IPv6、统一延时、日志级别、Geo 更新、UWP 入口[仅 Windows] 与 6 个弹窗挂载）并更新 `locales/*.json`

**Checkpoint**: US2 全部内核配置项与 6 个弹窗独立通过单测与 UI 测试

---

## Phase 5: User Story 3 - 外观、主题定制、多语言与布局选项（Priority: P2）

**Goal**: 交付「外观与布局」分组、多语言切换、主题预设与定制弹窗、布局细节弹窗及窗口失焦暂停流量渲染

**Independent Test**: 切换语言与主题模式同一帧生效；自定义主题色/圆角/密度持久化且重启恢复；窗口失焦时流量图暂停渲染，获焦恢复

### Tests for User Story 3
- [ ] T035 [P] [US3] 编写 `internal/ui/theme/custom_test.go`（覆盖预设色板、hex 校验、圆角/密度缩放与恢复默认）
- [ ] T036 [P] [US3] 编写 `internal/ui/dialog/{theme_custom,layout}_test.go` 与 `internal/ui/page_settings_appearance_test.go`（覆盖语言切换、主题即时变化、失焦暂停流量开关）

### Implementation for User Story 3
- [ ] T037 [US3] 实现 `internal/ui/theme/custom.go`（内置主题预设表、`ApplyCustom` 令牌覆盖、hex 解析与回落）
- [ ] T038 [US3] 在 `internal/app/usecase_settings.go` 与 `internal/app/traffic.go` 接入语言/主题/布局保存、托盘图标风格/网速联动与失焦暂停流量渲染开关
- [ ] T039 [P] [US3] 实现 `internal/ui/dialog/theme_custom.go`（预设卡片、主/辅/语义色输入与预览、圆角/密度选择、恢复默认）
- [ ] T040 [P] [US3] 实现 `internal/ui/dialog/layout.go`（系统标题栏、流量图、内存占用、组图标、通知位置、导航折叠、托盘风格与网速、失焦暂停流量渲染）
- [ ] T041 [US3] 实现 `internal/ui/page_settings_appearance.go` 并在 `tray.go`/`main.go` 接线托盘图标风格、网速标题与窗口失焦回调；同步 `locales/*.json`

**Checkpoint**: US3 外观、主题与布局改动即时可见并持久化

---

## Phase 6: User Story 4 - 基础交互、全局热键与杂项设置（Priority: P2）

**Goal**: 交付「基础与热键」分组、托盘点击行为、启动页记忆、启动脚本、全局热键注册与冲突检测、杂项设置（含日志自动清理与 `ST-29a`）

**Independent Test**: 托盘点击行为与启动页持久化并按预期生效；全局热键冲突拦截与注册失败提示准确；日志清理保留当日文件；关闭 `ST-29a` 后运行时配置不改写 hysteria `alpn`

### Tests for User Story 4
- [ ] T042 [P] [US4] 编写 `internal/app/usecase_hotkeys_test.go`（覆盖 6 类动作绑定、重复冲突拦截、系统注册失败提示、总开关关闭反注册与退出清理）
- [ ] T043 [P] [US4] 编写 `internal/ui/dialog/{hotkeys,misc}_test.go` 与 `internal/ui/page_settings_general_test.go`

### Implementation for User Story 4
- [ ] T044 [US4] 实现 `internal/app/usecase_hotkeys.go`（`hotkeyRegistrar` seam、冲突检测、6 类动作回调与 `UnregisterAll` 退出清理）
- [ ] T045 [US4] 在 `internal/app/usecase_autostart.go` 与 `internal/app/usecase_settings.go` 补齐启动页记忆（`uistate.LastPage`）、托盘点击行为、启动脚本异步执行（失败仅记日志）与杂项保存（联动 `logger` 轮转/清理、`AutoCloseConnection`、代理列数、默认测速参数、`EnableBuiltinEnhanced`）
- [ ] T046 [P] [US4] 实现 `internal/ui/dialog/hotkeys.go`（总开关、6 项快捷键编辑/清除、冲突与注册失败行内提示）
- [ ] T047 [P] [US4] 实现 `internal/ui/dialog/misc.go`（日志级别/大小/保留数/清理周期、自动关闭连接、自动检查更新、策略组列数、自动延时检测、默认测速 URL/超时、内置增强开关）
- [ ] T048 [US4] 实现 `internal/ui/page_settings_general.go` 并在 `main.go`/`tray.go`/`shell.go` 接入热键注册、启动页恢复、托盘点击策略与启动脚本；同步 `locales/*.json`

**Checkpoint**: US4 基础、热键与杂项全部打通并可独立测试

---

## Phase 7: User Story 5 - 高级设置、轻量模式、环境命令复制与诊断关于（Priority: P3）

**Goal**: 交付「高级」「备份占位」「关于」分组、轻量模式销毁/重建窗口、5 种 shell 代理环境变量复制、脱敏诊断信息复制、目录入口与重启内核/重启应用区分

**Independent Test**: 5 种 shell 环境变量均反映当前生效混合端口；诊断信息无敏感泄漏；轻量模式销毁窗口后内核存活且托盘可重建；重启内核与重启应用走不同回调

### Tests for User Story 5
- [ ] T049 [P] [US5] 编写 `internal/app/usecase_diagnostics_test.go`（覆盖 5 种 shell 语法、端口动态取值、诊断摘要字段与脱敏断言）
- [ ] T050 [P] [US5] 编写 `internal/app/usecase_lightweight_test.go`（覆盖自动进入计时、重新打开取消计时、立即进入销毁与托盘重建恢复路由）
- [ ] T051 [P] [US5] 编写 `internal/ui/dialog/lightweight_test.go` 与 `internal/ui/page_settings_advanced_test.go`

### Implementation for User Story 5
- [ ] T052 [P] [US5] 实现 `internal/app/usecase_diagnostics.go`（`FormatProxyEnv`、`CopyProxyEnv`、`BuildDiagnostics`、`CopyDiagnostics`、打开配置/内核/日志目录）
- [ ] T053 [P] [US5] 实现 `internal/app/usecase_lightweight.go`（自动轻量模式延时调度、取消、立即进入、窗口工厂重建回调）
- [ ] T054 [P] [US5] 实现 `internal/ui/dialog/lightweight.go`（自动进入开关、延时分钟数校验、立即进入按钮）
- [ ] T055 [US5] 实现 `internal/ui/page_settings_advanced.go`（高级组、M6 备份占位组、关于组：版本复制/内核版本/GPL-3.0/外链、重启内核 vs 重启应用）
- [ ] T056 [US5] 在 `main.go` 接线轻量模式窗口销毁/重建工厂与 `mygo.App.Relaunch()` 重启应用入口；同步 `locales/*.json` 并执行 `go tool mygo generate`

**Checkpoint**: US5 全部高级与关于功能就绪，7 个分组与 12 个对话框全部落地

---

## Phase 8: Polish & Cross-Cutting Concerns（收尾、预览与全量门禁）

**Purpose**: 预览截图、性能基准、代码规模与全量 CI 门禁验证、文档同步

- [ ] T057 [P] 更新 `tools/preview/sample_settings.go` 与 `tools/preview/main_test.go`，生成浅色/深色设置页及关键分组预览图到 `docs/design-preview/`
- [ ] T058 [P] 扩展 `internal/ui/page_settings_perf_test.go`，实测 7 分组全量渲染与搜索过滤帧耗时（验证 `≤ 4ms`）
- [ ] T059 检查全仓非测试/非生成 `.go` 文件行数（严格 `≤ 500` 行）与函数长度（`≤ 50` 行），必要时拆分超限文件
- [ ] T060 执行全量质量门禁：`gofmt -l .`、`go vet ./...`、`go vet -tags mygo_noinspector ./...`、`tools/checkdoc -root .`、`golangci-lint run ./...`、`go tool mygo generate`、三平台 `CGO_ENABLED=0` 构建、`go test -count=1 ./... -p 1`、`go test -race -count=1 -p 1 ./internal/...` 与覆盖率门禁（核心包 `≥ 80%`、UI 包 `≥ 50%`）
- [ ] T061 [P] 更新 `docs/02-technical-architecture.md` §12、`README.md` 与 `specs/006-settings-full/{quickstart.md,progress.md}`，记录实测数据、验收结论与分批提交哈希

---

## Dependencies & Execution Order

- **Phase 1 (Setup)** → **Phase 2 (Foundational)**：严格串行，Phase 2 阻塞全部用户故事。
- **Phase 3 (US1)**：作为设置页 7 分组骨架与搜索底座，优先完成（MVP）。
- **Phase 4 (US2) / Phase 5 (US3) / Phase 6 (US4) / Phase 7 (US5)**：在 US1 完成后互相解耦，可按优先级 `US2 → US3 → US4 → US5` 顺序或并行推进（各占独立 `page_settings_<group>.go`、`usecase_*.go` 与 `dialog/*.go`）。
- **Phase 8 (Polish)**：全部目标故事完成后统一执行。
