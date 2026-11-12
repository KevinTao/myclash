# 实施进度与交接（002 配置与订阅管理）

**更新**：2026-11-12
**分支**：`main`
**最近提交**：`1b234fa feat(ui/profiles): 增加覆写编辑与运行时配置查看`

## 已完成

### Foundational + US1 + US2 + US3 + US4 + US5 + US6（78/89 任务已勾选）

- `internal/config/verge`
  - `Config` 增加 `enable_global_merge`/`enable_global_script`（指针三态，缺省「文件存在即启用」）与 `Path`
- `internal/config/profiles`
  - `Option` 字段、默认值与校验（interval 1440～43200 分钟、timeout 5～120 秒、UA ≤256）
  - `Item`/`Index` 扩展：desc/home/icon/editable/last_failed_at/option/extra
  - `FindByURL`、`Move`、`RemoveMany`、`Normalize`、`Item.Validate`
  - `yaml.Node` 级索引写回：保留未知字段与注释；**已知字段被清空时从节点删除**，避免旧的 `last_error`/`extra`/布尔开关残留
  - 文件路径 API：正文/merge/script/全局覆写/图标
- `internal/enhance`
  - 12 阶段管道：parse → defaults → tun → dns → capture → global merge/script → profile merge/script → enforce → normalize → cleanup → validate
  - 权威字段回填与丢弃键去重
  - goja 子进程沙箱：3s 超时、128MiB RSS 看门狗、`main(config, profileName)`
  - `executor.ParseWithBytes` 预校验；校验前把 mihomo 工作目录指向应用数据目录，GEOIP 规则复用 `geoip.metadb`
- `internal/profile`
  - `FetchWith`：UA/超时/代理/忽略证书/304 条件请求/ETag
  - `subscription-userinfo` 与主页解析
  - **US6**：`icon.go` 图标缓存：本地复制/远程下载（10s、1MiB、png/jpeg/webp）、`icons/<uid>.<ext>`、路径穿越拒绝、替换后清理旧扩展名
  - **US6**：`LoadIcon`/`RemoveIcon`；uid 只能是普通文件名，来源拒绝 `..` 与空值
  - `Update`：拉取 → 调用方校验 → 原子写正文 → 更新 `updated`/ETag/Extra；失败只写 `last_error`/`last_failed_at`，旧正文不动
  - `Update` 的 304 分支保留旧缓存头与用量元数据；200 缺字段时清理，避免过期条件
  - 401/403 文案区分；403 提示检查地址、限流与 User-Agent；重复导入会清理旧 ETag 与重试计划
- `internal/app`
  - Profiles/Editor/Overrides/Runtime/Notice 快照结构
  - 运行时配置 `clash-verge.yaml` 落盘与快照发布
  - 创建/切换/删除/重排/刷新用例；`writeMu` 串行写
  - 导入：URL/文件、重复 URL 更新原项、强制新建、addOnly
  - **US2**：`SaveProfileOption` 字段校验与持久化；影响获取的字段保存后立即拉取
  - **US2**：`UpdateProfile`/`UpdateAllProfiles`，same-UID single-flight、逐条串行、成功/失败汇总
  - **US2**：调度器 30s tick + `wake`、启动 5s 补更新、失败 10 分钟重试一次、`editable`/`allow_auto_update`/本地项过滤、退出取消并等待
  - **US2**：更新出口支持系统代理与内核代理（内核未就绪返回 `coreNotReady`）
  - **US2**：列表投影填充 `Updating`，更新时间/下次更新/失败原因/暂停原因
  - **US3**：`SaveProfileBody` 按「管道校验 → 内核应用 → 写正文 → 写索引」执行，失败不落盘
  - **US3**：`ValidateProfileBody` 返回 `Diagnostic{Line,Column,Message}`；`FormatProfileBody` 用 `yaml.Node` 往返保留注释与键序
  - **US3**：`SetProfileEditable` 解锁即暂停自动更新，保存或重新锁定恢复；本地配置拒绝该字段
  - **US4**：`ReorderProfiles`/`ReorderProfilesMany` 校验下标后重排并节点级写回；`Index.MoveMany` 支持多选整体移动（`to` 为移动前下标，`len` 表示末尾）
  - **US4**：`DeleteProfiles` 事务化：先备份正文/merge/script/icon，再逐个删除，最后写索引；文件删除或索引写入任一失败则整体回滚
  - **US4**：删除当前项优先取原下标处的下一项，当前项是末尾时取上一项；`ProfileDeleteSummary` 返回选中数量与是否含当前项，供确认文案使用
  - **US6**：`SaveProfileOption` 图标先缓存再写索引；下载/校验失败时索引与旧缓存都不变
  - **US6**：`ProfileRow` 增加 `Home`/`Icon`/`IconHash`；列表从 `icons/` 读取图标
  - **US6**：`usageOf` 计算 `upload+download`、缺失显示 `—`、到期前 3 天标记；通知按 `uid|expire` 24 小时去重
  - **US6**：`OpenProfileHome` 只接受 http(s)，经 `mygo.Shell.OpenExternal` 打开，失败写入通知
- `internal/ui`
  - 配置页列表、空态、切换、删除确认、新建本地配置
  - 导入对话框：剪贴板、仅添加、重复 URL 选择（更新/另建）
  - **US2**：订阅字段表单（名称/描述/URL/UA/超时/间隔/两个代理开关/忽略证书/自动更新/图标）
  - **US2**：配置卡右键菜单（更新/重试/编辑字段/删除）、顶部「全部更新」「刷新」；暂停项禁用更新入口
  - **US2**：更新中与已暂停徽标；中英文案与生成物
  - **US3**：YAML 编辑器对话框（行号、YAML 高亮、诊断定位、格式化、只读/解锁）
  - **US3**：Shell 编辑器会话与未保存拦截：切换配置、离开配置页、关闭窗口、退出应用
  - **US3**：3000 行基准：打开约 8.8ms、输入约 2.4ms/帧、格式化约 0.34ms
  - **US4**：配置页多选与拖拽：`ListState.Selection`（Cmd/Shift 点选）、`ListState.Reorder`；工具栏显示已选数量、批量删除与取消选择，选中卡显示对勾与强调边框
  - **US4**：批量删除确认按是否含当前项切换文案（「转发会停止」只在含当前项时出现）；右键菜单不改变多选；删除成功后清空对应选中键
  - **US5**：`dialog/overrides`：全局/当前配置页签 × Merge/Script 两个编辑器 + 启用开关 + 保存；错误直接显示管道阶段与行号
  - **US5**：`dialog/runtime_config`：只读编辑器、复制、生成时间、hash 摘要与被覆盖字段清单
  - **US5**：配置页工具栏增加「覆写」「运行时配置」入口；存在丢弃键时顶部横幅列出字段并可直达运行时配置
  - **US6**：配置卡显示订阅图标；`ui.DecodeImage` 按 `uid+sha256` 缓存，失败回退内置图标
  - **US6**：用量/到期始终展示，缺失为 `—`；到期前 3 天追加提示文案
  - **US6**：右键菜单仅在 `home` 非空时显示「打开主页」

### 测试与门禁

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -short -p 1
GOCACHE=/tmp/myclash-go-cache go vet ./...
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root ./internal
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app -run 'TestScheduler_|TestUpdate_|TestSaveProfile|TestUpdateAll|TestUpdateProxy'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app -run 'TestSaveProfileBody|TestFormatProfileBody|TestSetProfileEditable|TestLoadProfileEditor'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/ui ./internal/ui/dialog -run 'TestShell_CanCloseWindow|TestShell_Navigate|TestShell_CanQuit|TestShell_ActivateProfile|TestProfilesPage_ContextMenu_EditYAML|TestProfileEditor|TestUnsaved'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app -run 'TestDeleteProfiles|TestReorder|TestProfileDeleteSummary|TestImportSwitchRestart'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/ui -run 'TestProfilesPage|TestShell_CanCloseWindow|TestShell_Navigate'
GOCACHE=/tmp/myclash-go-cache go test ./internal/config/profiles -run 'TestMoveMany|TestMove|TestRemoveMany'
GOCACHE=/tmp/myclash-go-cache go test ./internal/ui/dialog -run '^$' -bench 'BenchmarkProfileEditor_3000Lines' -benchmem
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app -run 'TestLoadOverrides|TestSaveOverrides'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/ui ./internal/ui/dialog -run 'TestOverrides_|TestRuntimeConfig_|TestProfilesPage_RuntimeEntry|TestProfilesPage_ConflictBanner'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/profile -run 'TestCacheIcon|TestRemoveIcon|TestLoadIcon'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/app -run 'TestSaveProfileOption_CachesIcon|TestSaveProfileOption_IconFailure|TestUsageOf|TestRefreshProfiles_Expiring|TestOpenProfileHome'
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/ui -run 'TestProfileIconCache|TestProfilesPage_ContextMenu_OpenHome|TestProfilesPage_Usage|TestProfilesPage_BadIcon'
```

以上均通过（US4/US5/US6 新增用例在 `-race` 下无告警）。真实内核集成用例单独跑过
`TestStartKernel_PortOccupied_StartsOnFallback`。

`internal/app` 的 `TestStartKernel_PublishesGroupsAndRows` 在整包并行跑时偶发读到
`starting`，单独或 `-count=5` 重复运行通过；属既有用例的时序抖动，与本切片无关。

**环境说明**：
- 本机 `GOCACHE` 默认目录在沙箱外，直接 `go test` 会报 `operation not permitted`；统一加 `GOCACHE=/tmp/myclash-go-cache`。`git commit` 的 pre-commit 也需带这个环境变量。
- `internal/ui` 的 `TestProxiesPage_300Nodes_FrameBudget`（8ms 预算）在机器负载高时会偶发 8～8.5ms；单独重跑通过，与本次改动无关。

## 未完成

### Polish
- `docs/02` 与 README 同步、验收记录、全量门禁、性能基准

## 关键决策

- 覆写每层固定一份 Merge + 一份 Script，层级顺序固定（澄清 Q1）
- 远程解锁编辑期间暂停自动更新（Q2）
- 影响获取的字段保存后立即拉取（Q3）
- 手动更新成功后重置下次时间（Q4）
- 未保存修改关闭窗口时拦截（Q5）
- 保存正文先校验与内核 apply，成功后才写正文/索引；语法错误时正文、`clash-verge.yaml`、内核均不变
- 远程解锁编辑后保存成功即自动恢复只读与自动更新；下次更新覆盖时通知
- 编辑器缓冲只在 Shell；保存/校验/格式化全部经 App 用例
- 脚本在隐藏子命令中跑 goja，不在主进程（ADR-0002）
- 自动更新失败重试计划写入索引 `extra`（`update_retry`/`next_attempt`），成功即清除；`updated` 不因失败改变
- 两项代理都开启时更新优先走内核代理；代理不可用直接返回可读失败
- 校验必须与内核使用同一 `HomeDir`，否则 GEOIP 规则会去默认目录找 MMDB 并报 `open : no such file or directory`
- 删除事务：文件内容先读入内存备份 → 删除 → 最后写索引；任一步失败用 `store.WriteFileAtomic` 写回备份，索引保持操作前的版本
- 删除当前项的相邻规则：原下标处的下一项，没有下一项则上一项；批量删除时按「当前项之前的被删数量」折算新下标
- 多选状态只存在 Shell（`Selection[string]`，键为 uid），不进快照；每帧按最新行清理失效键，避免计数失真
- 拖拽排序把 List 的 `rows`/`to` 原样交给 `Index.MoveMany`（`to` 是移动前下标），因此多选可整体拖动
- 删除确认区分「含当前项」与「不含当前项」，只有前者提示转发会停止；确认按钮统一为「确认删除」
- 覆写保存顺序与正文一致：先管道校验、再内核应用，成功后才写文件与开关；失败不落盘、不改变运行时
- 全局覆写开关存 `verge.yaml`（指针三态，缺省启用）；配置级开关存 item option；停用只影响执行，不删内容
- 丢弃键提醒按「uid|字段」去重 24 小时，通知带 `open-runtime`；`Snapshot.Runtime.Discarded` 始终保留最近一次结果
- 图标缓存文件名固定 `<uid>.<ext>`，uid 拒绝绝对路径/分隔符/点目录；本地来源允许绝对路径但拒绝 `..`，远程仅 http(s)
- 图标先写缓存再写索引；写入成功后才清理同一 uid 的旧扩展名与 `.bak`，失败保留旧图标
- 用量缺失统一显示 `—`；到期提醒按 `uid|到期时间` 去重 24 小时，避免每次刷新重复打扰
- 打开主页仅接受 http(s)，没有 `home` 时界面不显示入口
- 列表图标按 `uid+sha256` 在 Shell 内缓存解码结果；内容变化自动重解码，失败回退内置图标

## 恢复方式

1. 读 `specs/002-config-profiles/tasks.md` 与 `data-model.md`；
2. 从 Polish 的 `T083` 开始；
3. 先写失败用例，再实现；
4. 每完成一个故事提交一次，提交信息带 `Refs`。

## 工作区注意

- `tray.go` 与 `resources/mygo-proxy-tray.svg`、`resources/tray-template.png` 是 002 之前遗留的改动，**不要一起提交**。
- `goja` 目前在 `go.mod` 中是 `// indirect`；代码已经 import，等 `go mod tidy` 后转直接依赖。
