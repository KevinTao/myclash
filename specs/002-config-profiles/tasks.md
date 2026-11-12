---
description: "MyClash 002 配置与订阅管理的任务清单"
---

# Tasks: 配置与订阅管理（配置页 + 编辑 + 覆写 + 更新）

**Input**: Design documents from `specs/002-config-profiles/`

**Prerequisites**: [plan.md](./plan.md)、[spec.md](./spec.md)、[research.md](./research.md)、[data-model.md](./data-model.md)、[quickstart.md](./quickstart.md)

**Tests**: 规格未要求 TDD，但项目宪章 §VI 与开发规则要求可测量门禁、每页面 ≥3 条视图测试、核心包覆盖率 ≥80%，故每个故事**先写失败用例**，再实现。

**Organization**: 按用户故事分阶段；Foundational 完成前任何故事都不可验收。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可并行（不同文件、无未完成依赖）
- **[Story]**: 所属用户故事（US1～US6）；Setup/Foundational/Polish 不带
- 每条任务给出精确文件路径与可验证结果

## Path Conventions

单模块单二进制，仓库根即模块根；新增文件遵循 `docs/04` §2.5：

```text
internal/{app,config/profiles,profile,enhance,ui,ui/dialog,ui/widget,errs}
locales/  docs/  specs/002-config-profiles/
```

---

## Phase 1: Setup（共享基础）

**Purpose**: 依赖登记、架构决策与错误分类，后续所有阶段复用

- [x] T001 [P] 创建 `THIRD_PARTY_NOTICES.md` 并登记 mygo（MIT）、mihomo（GPL-3.0）、yaml.v3、goja（MIT，`v0.0.0-20261110204830-f493a2b600d6`）及传递依赖（`github.com/dlclark/regexp2/v2`、`github.com/go-sourcemap/sourcemap`）
- [x] T002 [P] 新增 `docs/adr/0002-config-pipeline-and-script-sandbox.md`：记录 `internal/enhance` 归属、12 阶段顺序、脚本子进程沙箱（goja 运行在独立进程）、128MiB RSS 看门狗，以及被否决的「进程内直接执行」方案
- [x] T003 在 `internal/errs/errs.go` 增加 `KindScript`、`KindConflict` 常量并在 `internal/errs/errs_test.go` 覆盖 `Wrap`/`KindOf` 穿透

**Checkpoint**: 依赖与决策可追溯，错误分类就位。

---

## Phase 2: Foundational（阻塞所有用户故事）

**Purpose**: 数据模型、索引保真、配置管道、脚本沙箱、订阅获取、应用快照骨架

**⚠️ CRITICAL**: 本阶段未完成前，US1～US6 均不可验收。

### 2.1 数据模型与索引

- [x] T004 [P] 在 `internal/config/profiles/option_test.go` 写失败用例：`update_interval` 必须 1440～43200 分钟、`timeout` 必须 5～120 秒、UA ≤256 字符、URL 必须 http(s)
- [x] T005 [P] 在 `internal/config/profiles/model_test.go` 与 `index_node_test.go` 写失败用例：未知字段保留、注释保留、`Move`/`RemoveMany` 后 `current` 不变量、001 旧字段迁移
- [x] T006 [P] 在 `internal/config/profiles/option.go` 定义 `Option`（`update_interval` 默认 1440、`timeout` 默认 30、`user_agent`、`with_proxy`、`self_proxy`、`ignore_cert`、`allow_auto_update`、`enable_merge`、`enable_script`）与 `Validate`
- [x] T007 [P] 扩展 `internal/config/profiles/model.go`：`Item` 增加 `desc`/`home`/`icon`/`editable`/`last_failed_at`/`option`/`extra`；`Index` 增加 `Move`、`RemoveMany`、`FindByURL`
- [x] T008 [P] 在 `internal/config/profiles/files.go` 增加 `BodyPath`、`MergePath`、`ScriptPath`、`GlobalMergePath`、`GlobalScriptPath`、`IconPath`（全部用 `filepath.Join` 且限定数据目录）
- [x] T009 在 `internal/config/profiles/index_node.go` 实现 `yaml.Node` 级索引补丁：按 uid 更新已知键、追加/删除 `items` 节点、保留未知键与注释；写操作仍经 `internal/config/store.WriteFileAtomic`
- [x] T010 在 `internal/config/profiles/migrate.go` 实现 `Normalize`：补默认 `Option`、`current` 指向不存在 uid 时清空、正文缺失标记 `failed`
- [x] T011 运行 `go test ./internal/config/profiles/...`，修正至全绿（含往返、注释、迁移、约束）

### 2.2 配置管道

- [x] T012 [P] 在 `internal/enhance/pipeline_test.go` 写失败用例：阶段顺序、空覆写、错误带阶段/行号、丢弃键去重排序
- [x] T013 在 `internal/enhance/pipeline.go` 定义 `Input`/`Output`/`Stage` 与固定顺序编排（parse→defaults→tun→dns→capture→global-merge→global-script→profile-merge→profile-script→enforce→normalize→cleanup/sort）
- [x] T014 [P] 在 `internal/enhance/stage_defaults.go` 迁移 001 的 `PrepareRuntimeConfig` 默认值：删除 `port`/`socks-port`/`redir-port`/`tproxy-port`/`external-controller*`/`external-ui*`/`secret`、写 `mixed-port`、默认 `mode=rule`/`log-level=info`/`allow-lan=false`、TUN 强制关闭、geox 镜像
- [x] T015 [P] 在 `internal/enhance/stage_merge.go` 实现 Merge：映射递归合并、序列整体替换、标量覆盖；只修改目标键节点
- [x] T016 [P] 在 `internal/enhance/stage_override.go` 与 `discard.go` 实现 authoritative 捕获/回填（`mixed-port`、`socks-port`、`external-controller*`、`secret`、`allow-lan`、`mode`、`log-level`、`tun.enable`、`geox-url`）与丢弃键去重
- [x] T017 [P] 在 `internal/enhance/sandbox.go` 实现隐藏子命令入口：读 stdin JSON、goja 执行 `main(config, profileName)`、只暴露纯 JSON、`debug.SetMemoryLimit(112<<20)`、`GOMAXPROCS(1)`；在 `sandbox_mem_linux.go`/`_darwin.go`/`_windows.go`/`_other.go` 实现 RSS 读取，父进程 50ms 轮询超 128MiB `Kill`
- [x] T018 [P] 在 `internal/enhance/script.go` 实现父进程脚本调用：3s `context` 超时、退出码/stderr 映射 `KindScript`、空脚本跳过、错误带阶段
- [x] T019 [P] 在 `internal/enhance/stage_normalize.go` 实现 `bind-address` 规范化、空策略组清理、`use` 排序；在 `pipeline.go` 注册 cleanup/sort
- [x] T020 在 `internal/enhance/validate.go` 用 `executor.ParseWithBytes` 做预校验：3s 超时、失败映射 `KindInvalidConfig` 与行号
- [x] T021 在 `internal/enhance/testdata/` 增加 golden 与用例：无覆写、全局 merge/script、配置级 merge/script、顺序、权威回填、丢弃键、脚本超时、脚本 OOM、YAML 语法错误、内核拒绝
- [x] T022 在 `internal/app/engine.go` 用 `enhance.Run` 替换 `PrepareRuntimeConfig`；成功后把同一 `[]byte` 原子写 `<data>/clash-verge.yaml` 并传给 `kernel.Start`；失败保留上一版
- [x] T023 删除 `internal/app/engine.go` 的旧 `PrepareRuntimeConfig` 与 `internal/app/engine_test.go` 对应断言，改为 `internal/enhance` 测试；确认无调用残留

### 2.3 订阅获取与元数据

- [x] T024 [P] 在 `internal/profile/fetch_test.go` 写失败用例：UA/超时/忽略证书/304/401/403/404/超限/代理出口
- [x] T025 在 `internal/profile/fetch.go` 增加 `Options` 与 `FetchWith`：`If-None-Match`/`If-Modified-Since`、`tls.Config{InsecureSkipVerify}`、`http.Transport.Proxy`（系统代理或 `127.0.0.1:<mixedPort>`）、返回 `ETag`/`LastModified`/`Meta`
- [x] T026 在 `internal/profile/meta.go` 解析 `subscription-userinfo`（upload/download/total/expire，Unix 秒）与 `profile-web-page-url`；缺失返回空且不报错；在 `meta_test.go` 覆盖异常值

### 2.4 应用快照与测试脚手架

- [x] T027 [P] 在 `internal/app/snapshot_profiles.go` 定义 `ProfilesVM`、`ProfileRow`、`EditorVM`、`OverridesVM`、`RuntimeVM`、`Notice`，字段严格按 `data-model.md` §1.7
- [x] T028 在 `internal/app/usecase_profiles.go` 增加 profile 状态加载：从 `profiles.yaml` + 正文构造 `ProfilesVM`，填充 `NextUpdate = Updated + interval`、`AutoUpdatePaused = Editable`
- [x] T029 在 `internal/app/usecase_runtime.go` 增加运行时配置访问器：保存 `text`/`hash`/`generated_at`/`discarded`，供 `Snapshot.Runtime` 与查看对话框读取
- [x] T030 [P] 在 `internal/app/testutil_test.go` 增加测试脚手架：可注入 `now`、`tick`、fake `kernelEngine`（记录 bytes）、fake `kernelClient`、临时数据目录
- [x] T031 在 `internal/app/app.go` 增加 `writeMu sync.Mutex`，约定全部索引/正文/覆写/runtime 写序列经此串行；补 `internal/app/publish_test.go` 并发用例

**Checkpoint**: 数据、管道、脚本、获取、快照全部就位；`go test ./internal/config/... ./internal/enhance/... ./internal/profile/... ./internal/app/...` 全绿。

---

## Phase 3: User Story 1 - 管理多份配置并随时切换（Priority: P1）🎯 MVP

**Goal**: 配置页列出全部配置，支持 URL/剪贴板/本地文件导入、切换生效、单条删除、空态与失败态；切换失败保留原配置。

**Independent Test**: 干净数据目录下导入两份配置，切换并重启，确认当前项、首页与代理页同步；删除当前项后自动切相邻项；列表清空时停止转发。

### Tests for User Story 1

- [x] T032 [P] [US1] 在 `internal/app/usecase_profiles_test.go` 写失败用例：导入两份、切换、切换失败保留、删除当前项回退、重复 URL、列表清空
- [x] T033 [P] [US1] 在 `internal/ui/page_profiles_test.go` 写视图失败用例：空态两个入口、列表当前标记、点击切换、删除确认、导入对话框「仅添加」

### Implementation for User Story 1

- [x] T034 [US1] 重构 `internal/app/importer.go`：支持多配置、同 URL 检测、`AddOnly` 选项、名称默认规则（订阅名/主机/文件名）、导入成功后按规则设 `current`
- [x] T035 [US1] 在 `internal/app/usecase_profiles.go` 实现 `ActivateProfile`、`DeleteProfile`、`DeleteProfiles`、`CreateLocalProfile`：切换失败不写 `current`；删除当前项优先下一条、否则上一条、空列表停内核并复位状态
- [x] T036 [US1] 在 `internal/app/usecase_profiles.go` 实现列表投影 `LoadProfiles`：状态徽标、来源、更新时间、失败原因、当前项；空态分类 `EmptyNone`/`EmptyFailed`/`EmptyCore`
- [x] T037 [US1] 新建 `internal/ui/page_profiles.go`：顶部动作条（导入/新建/全部更新/刷新）、`ui.List` 渲染 `ProfileRow`、当前项高亮、空态与失败横幅
- [x] T038 [US1] 新建 `internal/ui/widget/profile_card.go`：图标位、名称/来源/状态徽标、更新时间、下次更新、用量/到期、错误行；提供 `ProfileCard(c, p, row)` 供页面复用
- [x] T039 [US1] 扩展 `internal/ui/dialog/import.go`：从剪贴板读取（`mygo.Clipboard.ReadFormat(transfer.Text)`）、「仅添加」开关、重复 URL 二选一提示
- [x] T040 [US1] 新建 `internal/ui/dialog/confirm.go`：通用 `Confirm` 对话框（标题/说明/确认文案/危险色），供删除当前项与批量删除复用
- [x] T041 [US1] 在 `internal/ui/router.go` 去掉 `/profiles` 的 `Planned`；在 `internal/ui/shell.go` 的 `page()` 挂载 `profilesPage`、`overlay()` 挂载导入/确认对话框
- [x] T042 [US1] 在 `locales/en.json`、`locales/zh-Hans.json` 增加 US1 文案并运行 `go tool mygo generate`，确保 `locales/catalog_gen.go` 同步
- [x] T043 [US1] 在 `internal/app/usecase_profiles_test.go` 补集成用例：导入→切换→重启（重新 `New` + `Restore`）后当前项/首页一致；`go test ./internal/app/... ./internal/ui/...` 全绿

**Checkpoint**: 仅完成 Setup + Foundational + US1 即构成 MVP：可导入、切换、删除、重启保持。

---

## Phase 4: User Story 2 - 让订阅保持更新（Priority: P1）

**Goal**: 订阅字段可编辑并持久化；单条/全部更新；自动更新调度、失败保留旧正文、解锁编辑时暂停、下次更新时间展示。

**Independent Test**: 用 `httptest` 提供一份成功订阅与一份失败地址，验证手动/全部更新、失败保留、字段持久化、暂停期间不发请求、手动成功后计划重置。

### Tests for User Story 2

- [x] T044 [P] [US2] 在 `internal/app/usecase_profile_update_test.go` 与 `scheduler_test.go` 写失败用例：到期触发、失败重试一次、手动重置、全部更新汇总、暂停跳过、启动补更新、并发去重

### Implementation for User Story 2

- [x] T045 [US2] 在 `internal/app/usecase_profile_edit.go` 实现 `SaveProfileOption`：校验 interval 1440～43200 分钟、timeout 5～120 秒、URL http(s)，持久化并更新快照
- [x] T046 [US2] 在 `internal/profile/update.go` 实现单条更新：拉取（尊重 UA/超时/代理/证书）→ `enhance` 校验 → 原子写正文 → 更新 `updated`/`ETag`/`Extra`；失败只写 `last_error`/`last_failed_at`
- [x] T047 [US2] 在 `internal/app/usecase_profile_update.go` 实现 `UpdateProfile`/`UpdateAllProfiles`：single-flight、逐条串行、汇总成功/失败、失败不覆盖旧正文
- [x] T048 [US2] 新建 `internal/app/scheduler.go`：30s ticker + `wake` channel、`now >= updated + interval`、`allow_auto_update`/`remote`/`!editable` 过滤、失败 10 分钟后重试一次、启动 5s 补更新、退出取消并等待在途任务
- [x] T049 [US2] 在 `internal/app/usecase_profile_update.go` 打通「走系统代理/走内核代理」：读取 `sysproxy.Current` 或 `127.0.0.1:<mixedPort>`；内核未就绪返回可读失败
- [x] T050 [US2] 在 `internal/app/snapshot_profiles.go` 填充 `UpdatedAt`/`NextUpdate`/`LastError`/`AutoUpdatePaused`/`Updating`，供列表展示
- [x] T051 [US2] 新建 `internal/ui/dialog/profile_form.go`：名称/描述/URL/UA/超时/间隔/两个代理开关/忽略证书/自动更新/图标字段，保存失败显示原因
- [x] T052 [US2] 在 `internal/ui/page_profiles.go` 增加右键菜单与动作：更新、全部更新、重试、编辑字段；暂停项显示「更新已暂停」并禁用更新入口
- [x] T053 [US2] 在 `locales/en.json`、`locales/zh-Hans.json` 增加 US2 文案并生成；`internal/ui/page_profiles_test.go` 补字段校验与暂停徽标用例
- [x] T054 [US2] 在 `internal/app/usecase_profile_update_test.go` 补集成用例：失败后旧正文仍可切换、`clash-verge.yaml` 不变；`go test ./internal/app/... ./internal/profile/...` 全绿

**Checkpoint**: 配置可从远程持续更新，失败不破坏可用配置。

---

## Phase 5: User Story 3 - 直接编辑配置内容（Priority: P1）

**Goal**: 应用内 YAML 编辑器：高亮、行号、诊断定位、格式化、保存生效、只读/解锁、未保存拦截；3000 行可操作。

**Independent Test**: 修改 `mixed-port` 保存后运行时一致；制造语法错误定位到行；四类离开路径触发保存/放弃/取消；3000 行打开 ≤1s。

### Tests for User Story 3

- [x] T055 [P] [US3] 在 `internal/ui/dialog/profile_editor_test.go` 与 `internal/app/usecase_profile_edit_test.go` 写失败用例：保存成功/失败、诊断行号、格式化保留注释、未保存拦截、只读/解锁

### Implementation for User Story 3

- [x] T056 [US3] 在 `internal/ui/shell.go` 增加编辑器会话字段（uid、`editor.State`、dirty、只读、诊断）与打开/关闭方法；缓冲只在 UI 层，保存/校验经 app 用例
- [x] T057 [US3] 在 `internal/app/usecase_profile_edit.go` 实现 `SaveProfileBody`：语法检查 → `enhance.Run` → 内核 apply → 写正文 → 当前项写 runtime；失败不落盘
- [x] T058 [US3] 在 `internal/app/usecase_profile_edit.go` 实现 `ValidateProfileBody`/`FormatProfileBody`：返回 `Diagnostic{Line, Column, Message}`；格式化用 `yaml.Node` 往返保留注释与键序
- [x] T059 [US3] 新建 `internal/ui/dialog/profile_editor.go`：`ui/editor.State` + YAML 语言、行号、`SetDiagnostics`、保存/格式化/解锁/关闭/诊断列表
- [x] T060 [US3] 在 `internal/app/usecase_profile_edit.go` 实现 `SetProfileEditable`：解锁置 `editable=true` 并暂停调度；保存/重新锁定恢复；列表展示原因
- [x] T061 [US3] 在 `internal/ui/shell.go` 与 `main.go` 实现未保存拦截：切换配置、离开 `/profiles`、窗口关闭（隐藏到托盘）、退出应用均弹保存/放弃/取消；取消保持编辑状态
- [x] T062 [US3] 在 `locales/en.json`、`locales/zh-Hans.json` 增加 US3 文案并生成；补视图用例覆盖编辑器打开/保存/拦截
- [x] T063 [US3] 在 `internal/ui/dialog/profile_editor_test.go` 增加 3000 行基准（`testing.B`），记录打开/输入/格式化耗时；目标打开 ≤1s、输入 ≥55fps
- [x] T064 [US3] 在 `internal/app/usecase_profile_edit_test.go` 补集成用例：保存后 `clash-verge.yaml` 与内核收到 bytes 哈希一致；语法错误时二者均不变

**Checkpoint**: 用户可在应用内维护 YAML，且不会因误操作丢失或破坏当前配置。

---

## Phase 6: User Story 4 - 整理配置列表（Priority: P2）

**Goal**: 拖拽排序持久化；多选批量删除；删除当前项与批量含当前项的确认文案准确。

**Independent Test**: 拖拽后重启顺序保持；批量删除多条非当前项后文件与索引一致；批量含当前项需二次确认并正确回退。

### Tests for User Story 4

- [x] T065 [P] [US4] 在 `internal/app/usecase_profiles_test.go` 写失败用例：`Reorder` 持久化、批量删除回滚、含当前项确认、删除后无孤立文件

### Implementation for User Story 4

- [x] T066 [US4] 在 `internal/app/usecase_profiles.go` 实现 `ReorderProfiles`：校验下标、重排 `Index.Items`、节点级写回
- [x] T067 [US4] 在 `internal/app/usecase_profiles.go` 实现 `DeleteProfiles` 的事务语义：操作前快照索引、逐项删正文/merge/script/icon、失败整体回滚
- [x] T068 [US4] 在 `internal/ui/page_profiles.go` 配置 `ListState.Reorder` 与 `ListState.Selection`，接 `ReorderProfiles`/批量删除；确认框文案说明「将停止当前配置转发」
- [x] T069 [US4] 在 `locales/en.json`、`locales/zh-Hans.json` 增加排序/批量删除文案并生成；补视图用例覆盖多选与拖拽回调

**Checkpoint**: 列表可长期维护，排序与删除不会留下孤立数据。

---

## Phase 7: User Story 5 - 覆写配置并核对最终结果（Priority: P2）

**Goal**: 全局/配置级各一份 Merge 与 Script，启用/停用；运行时配置只读查看；权威字段冲突提示可追溯。

**Independent Test**: 全局 Merge 改 DNS、配置级 Script 改 log-level，运行时可见且互不影响；死循环脚本与非法 YAML 均保留上一版；冲突提示列出 `mixed-port`。

### Tests for User Story 5

- [x] T070 [P] [US5] 在 `internal/app/usecase_overrides_test.go` 与 `internal/ui/dialog/overrides_test.go` 写失败用例：读写/启用停用、固定顺序、脚本错误、冲突提示去重

### Implementation for User Story 5

- [x] T071 [US5] 在 `internal/app/usecase_overrides.go` 实现全局/配置级 Merge/Script 的读取、保存（原子写）、启用/停用（`verge.yaml` 与 item option）；空内容删除文件
- [x] T072 [US5] 在 `internal/app/usecase_overrides.go` 把启用状态接入 `enhance.Input`；保存后触发当前项重新生效
- [x] T073 [US5] 新建 `internal/ui/dialog/overrides.go`：`ui.Tabs`（全局/当前配置）× Merge/Script 两个 `ui/editor` + 启用开关 + 保存；错误显示阶段与行
- [x] T074 [US5] 新建 `internal/ui/dialog/runtime_config.go`：只读 `ui/editor` 显示 `Snapshot.Runtime.Text`、复制按钮、生成时间与 hash 摘要
- [x] T075 [US5] 在 `internal/app/usecase_runtime.go` 与 `snapshot_profiles.go` 实现丢弃键通知：同一配置同一路径 24 小时内只提示一次，通知含 `action=open-runtime`
- [x] T076 [US5] 在 `locales/en.json`、`locales/zh-Hans.json` 增加覆写/运行时文案并生成；`go test ./internal/app/... ./internal/ui/...` 全绿

**Checkpoint**: 用户能解释「YAML 写了什么」与「内核收到什么」，冲突不再静默。

---

## Phase 8: User Story 6 - 图标与订阅信息展示（Priority: P3）

**Goal**: 本地/远程图标缓存与替换清理、路径穿越拒绝；用量/到期展示降级；打开订阅主页。

**Independent Test**: 设置本地/远程图标后显示并重启保持；替换后旧文件清理；`../` 名称被拒；缺用量字段显示「—」；有主页时系统浏览器打开。

### Tests for User Story 6

- [x] T077 [P] [US6] 在 `internal/profile/icon_test.go` 写失败用例：本地复制、远程下载、1MiB 上限、路径穿越、非图片拒绝、替换清理

### Implementation for User Story 6

- [x] T078 [US6] 在 `internal/profile/icon.go` 实现图标获取：http(s) 10s 超时、1MiB 上限、`image.DecodeConfig` 仅 png/jpeg/webp、`icons/<uid>.<ext>`、拒绝 `..`/绝对路径/空名、替换后删旧文件
- [x] T079 [US6] 在 `internal/ui/widget/profile_card.go` 与 `page_profiles.go` 接入图标：`ui.DecodeImage` 解码并按 `uid+hash` 缓存，失败回退内置图标
- [x] T080 [US6] 在 `internal/app/snapshot_profiles.go` 格式化用量/到期（`used=upload+download`、缺失显示占位），到期前 3 天显示一次提示
- [x] T081 [US6] 在 `internal/app/usecase_profiles.go` 实现 `OpenProfileHome`，使用 `mygo.Shell.OpenExternal`；无 `home` 时隐藏入口
- [x] T082 [US6] 在 `locales/en.json`、`locales/zh-Hans.json` 增加图标/用量/主页文案并生成；补视图与图标用例

**Checkpoint**: 配置列表具备完整辨识信息与轻量元数据展示。

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: 文档、门禁、性能与验收收尾

- [x] T083 同步 `docs/02-technical-architecture.md` §4/§5.4/§6 与 `README.md` 的「下一步」，记录脚本沙箱与 `clash-verge.yaml` 落盘
- [x] T084 复查 `THIRD_PARTY_NOTICES.md` 与 `docs/adr/0002-config-pipeline-and-script-sandbox.md` 内容与实际依赖/实现一致
- [x] T085 新建 `specs/002-config-profiles/acceptance-config.md`，按 `quickstart.md` 场景 1～8 执行并记录结果
- [x] T086 运行全量门禁：`gofmt -l .`、`go vet ./...`、`go run ./tools/checkdoc -root .`、`golangci-lint run ./...`、`go test ./...`、`go test -race ./internal/...`、`CGO_ENABLED=0 GOOS=linux|windows go build ./...`、`go tool mygo generate && git diff --exit-code locales/`
- [x] T087 运行性能基准并记录到 `plan.md` 验收表：无脚本管道 ≤150ms、3000 行编辑器打开 ≤1s、50 份列表 ≥55fps、发布体积 ≤60MB（实测 63.1MiB 超预算，基线同为 63.0MiB，已记录偏差）
- [x] T088 检查并删除死代码/重复实现（旧 `PrepareRuntimeConfig`、未使用导出），确保 `docs/04` 文件归属与注释检查通过
- [x] T089 按 `docs/03` 提交规范拆分提交（`feat(config)`/`feat(enhance)`/`feat(profile)`/`feat(ui/profiles)`/`docs(specs)`），每条含 `Refs`

**Checkpoint**: 文档、门禁、性能、验收全部闭合。

---

## Dependencies

```text
Phase 1 (T001-T003)
        │
Phase 2 Foundational
  T004-T011 数据/索引 ──┐
  T012-T023 管道/运行时 ├─► T027-T031 快照/串行化
  T024-T026 获取/元数据 ┘
        │
        ├─► US1 (T032-T043) ──► MVP
        │        │
        │        ├─► US4 (T065-T069) 排序/批量依赖列表
        │        └─► US2 (T044-T054) 更新依赖列表与字段
        │                 │
        │                 └─► US3 (T055-T064) 解锁编辑依赖更新暂停
        │                          │
        │                          └─► US5 (T070-T076) 覆写依赖编辑器与管道
        │                                   │
        └───────────────────────────────────┴─► US6 (T077-T082) 图标/用量
                                                     │
                                              Phase 9 Polish
```

**关键依赖**：
- US1 依赖 T022（运行时写盘）与 T028/T031（列表/串行化）。
- US2 依赖 US1 的列表与字段 UI；T048 调度器依赖 T046 更新用例。
- US3 依赖 US2 的 `editable` 暂停语义；T057 依赖 T022 管道。
- US4 仅依赖 US1 列表；可与 US2/US3 并行。
- US5 依赖 T013-T021 管道；T073 编辑器依赖 T059 的 editor 集成。
- US6 与其余故事弱依赖，可最后并行。

## Parallel Execution Examples

### Foundational

```text
T004 + T005（测试先行）、T006 + T007 + T008（三个不同文件）
T014 + T015 + T016 + T017 + T018 + T019（不同 stage 文件）
T024 + T026 + T027 + T030（不同包/文件）
```

### US1

```text
T032 + T033（app/ui 测试）
T034 + T035 + T036（import 与用例不同文件）
T037 + T038 + T039 + T040（页面/控件/对话框）
```

### US2 / US3

```text
US2: T045 + T046 + T048（字段/更新/调度）
US3: T056 + T057 + T058（编辑器状态/保存/格式化）
```

### US4 / US5 / US6

```text
US4: T066 + T067（排序/删除）
US5: T071 + T073 + T074（读写/覆写 UI/运行时 UI）
US6: T078 + T080 + T081（图标/用量/主页）
```

## Implementation Strategy

1. **MVP**：Phase 1 + Phase 2 + US1（T001～T043）。交付「可导入、切换、删除、重启保持」的配置页，不依赖更新/编辑/覆写。
2. **P1 完整**：US2 + US3（T044～T064）。订阅可自动更新，配置可在应用内编辑。
3. **P2**：US4 + US5（T065～T076）。列表整理与覆写/运行时核对。
4. **P3**：US6（T077～T082）。图标与元数据。
5. **收尾**：Phase 9（T083～T089）。先跑门禁再写验收记录。

## Format Validation

- 全部任务以 `- [ ] Txxx` 开头，ID 连续且唯一。
- Setup/Foundational/Polish 无 `[USx]`；US1～US6 每条均带 `[USx]`。
- 每条任务至少含一个仓库内文件路径。
- `[P]` 仅用于不同文件、无未完成依赖的任务。
- 共 **89** 条任务：Setup 3、Foundational 28、US1 12、US2 11、US3 10、US4 5、US5 7、US6 6、Polish 7。
