# Tasks: M6 备份同步、解锁检测与应用更新（007-backup-unlock-update）

**Input**: `specs/007-backup-unlock-update/{spec.md,plan.md,research.md,data-model.md,contracts/m6-ui.md}`  
**Prerequisites**: M5（`006-settings-full`）已全部合入 `main`

---

## Phase 1: Setup & Persistence Model（配置模型与骨架）

- [x] T001 扩展 `internal/config/verge/model.go` 与 `settings_defaults.go`：新增自动备份（`enable_auto_backup_schedule`、`auto_backup_interval_hours`、`enable_auto_backup_on_change`）、WebDAV（`webdav_url`、`webdav_username`、`webdav_password`）与预发布更新（`updater_prerelease`）字段及归一化校验
- [x] T002 [P] 扩展 `internal/config/verge/settings_test.go`：覆盖 M6 新增字段默认值、钳制（1–720 小时）、YAML 往返与未知键保留
- [x] T003 新增 `internal/app/snapshot_m6.go`（定义 `BackupView`、`UnlockView`、`m6State`），并在 `internal/app/snapshot.go` 与 `internal/app/app.go`（仅增 1 行 `m6 m6State` 保持 `≤ 500` 行）挂载只读视图

---

## Phase 2: Foundational Packages（核心领域包与测试）

- [x] T004 [P] 编写 `internal/backup/secret_test.go` 与实现 `internal/backup/secret.go`（AES-256-GCM 本地加密 `enc:v1:...`、0600 密钥文件持久化、空串与旧明文兼容）
- [x] T005 [P] 编写 `internal/backup/archive_test.go` 与实现 `internal/backup/archive.go`（固定 5 类文件 + `backup-manifest.json` 打包、zip-slip 防护、SHA-256 与 schema 版本校验、恢复前快照与失败回滚、导出/导入、自动备份滚动清理）
- [x] T006 [P] 编写 `internal/backup/webdav_test.go` 与实现 `internal/backup/webdav.go`（纯 Go `MKCOL`/`PROPFIND`/`PUT`/`GET`/`DELETE`、多 XML 命名空间解析、Basic Auth 与错误分类）
- [x] T007 [P] 编写 `internal/unlock/checker_test.go` 与实现 `internal/unlock/{checker,providers_media,providers_ai}.go`（12 项服务探测、混合端口代理 Transport、并发池与 12s/60s 超时隔离、流式回调、纯文本报告格式化）
- [x] T008 [P] 编写 `internal/updater/updater_test.go` 与实现 `internal/updater/updater.go`（`Backend` 接口、`MygoBackend` 适配 `mygo.Updater`、Markdown 版本说明分级解析）

**Checkpoint**: 3 个核心纯 Go 包（`internal/backup`、`internal/unlock`、`internal/updater`）全部独立通过 `-race` 且覆盖率 `≥ 80%`

---

## Phase 3: User Story 1 - 本地备份、恢复与自动备份调度（Priority: P1）🎯 MVP

**Goal**: 交付本地备份全流程（创建、列表、二次确认恢复并重载内核、删除、导出、导入）与自动备份调度（定时 + 变更防抖），替换设置页「备份与同步」占位分组

- [x] T009 [P] [US1] 编写 `internal/app/usecase_backup_test.go`（覆盖创建/列表/恢复回滚/删除/导出/导入、定时调度与变更防抖触发、恢复后重载内核与刷新快照）
- [x] T010 [US1] 实现 `internal/app/usecase_backup.go`（本地备份用例、`StartBackupScheduler`/`StopBackupScheduler`、变更防抖触发器及 `usecase_cleanup.go` 退出停止）
- [x] T011 [P] [US1] 编写 `internal/ui/page_settings_backup_test.go`（覆盖本地备份创建、历史展示、二次确认恢复、自动备份开关持久化）
- [x] T012 [US1] 实现 `internal/ui/page_settings_backup.go`（本地备份与自动备份卡片 + 恢复二次确认），替换 `internal/ui/page_settings.go` 中 `settingsGroupBackup` 占位态并同步 `locales/*.json` + `go tool mygo generate`

**Checkpoint**: US1 本地备份与自动备份端到端打通并可独立测试

---

## Phase 4: User Story 2 - WebDAV 云端备份与加密凭据同步（Priority: P1）

**Goal**: 交付 WebDAV 配置弹窗、连接测试、密码加密持久化、远端备份上传/列表/恢复/删除

- [x] T013 [P] [US2] 扩展 `internal/app/usecase_backup_test.go`：增加 WebDAV 配置保存（断言磁盘密文无明文）、测试连接、上传、列表、下载恢复、删除与 401/超时错误测试
- [x] T014 [US2] 在 `internal/app/usecase_backup.go`（必要时拆分 `usecase_backup_webdav.go` 严控 `≤ 500` 行）实现 WebDAV 配置读写、测试连接与远端 CRUD
- [x] T015 [P] [US2] 实现 `internal/ui/dialog/webdav.go` 与 `internal/ui/dialog/m6_dialogs_test.go`（WebDAV 弹窗测试）
- [x] T016 [US2] 在 `internal/ui/page_settings_backup.go` 与 `internal/ui/shell.go` 接入 WebDAV 卡片、远端备份列表与 `dialog.WebDAV` 弹窗；同步 `locales/*.json`

**Checkpoint**: US2 WebDAV 同步闭环完成，密码全程加密脱敏

---

## Phase 5: User Story 3 - 流媒体与 AI 服务解锁检测页 `/unlock`（Priority: P1）

**Goal**: 移除 `/unlock` 占位页，交付 12 项并发流式解锁检测、单项重测、取消与报告复制

- [x] T017 [P] [US3] 编写 `internal/app/usecase_unlock_test.go`（覆盖全部检测流式更新、单项重测、取消中止、经当前生效混合端口探测与报告复制）
- [x] T018 [US3] 实现 `internal/app/usecase_unlock.go`（`StartUnlockAll`、`StartUnlockItem`、`CancelUnlock`、`CopyUnlockReport`）并在 `usecase_cleanup.go` 退出取消在途检测
- [x] T019 [P] [US3] 编写 `internal/ui/page_unlock_test.go` 与 `internal/ui/page_unlock_perf_test.go`（12 项流式刷新与渲染帧预算 `≤ 4ms`）
- [x] T020 [US3] 实现 `internal/ui/page_unlock.go`，移除 `internal/ui/router.go` 的 `Planned: "v0.4"` 占位并在 `internal/ui/shell.go` 接线 `/unlock` 路由；同步 `locales/*.json`

**Checkpoint**: US3 `/unlock` 页面全部落地，导航栏零占位页

---

## Phase 6: User Story 4 - 应用自动更新与版本说明（Priority: P0）

**Goal**: 复用 `mygo.Updater` 交付检查更新、Markdown 分级说明、带进度下载/取消、验签安装与重启应用，并在关于页接线

- [x] T021 [P] [US4] 编写 `internal/app/usecase_updater_test.go`（覆盖发现新版本、已是最新、进度更新与安装就绪、取消下载、错误提示、`Enabled()==false` 与启动自动检查）
- [x] T022 [US4] 实现 `internal/app/usecase_updater.go`（`SetUpdater`、`CheckUpdate`、`DownloadAndInstallUpdate`、`CancelUpdateDownload`、`SetUpdaterPrerelease`、`CheckUpdateOnStartup`）并在 `main.go` 注入 `updater.NewMygoBackend()` 与启动静默检查
- [x] T023 [P] [US4] 实现 `internal/ui/dialog/updater.go` 并在 `internal/ui/dialog/m6_dialogs_test.go` 补充全阶段弹窗交互测试
- [x] T024 [US4] 在 `internal/ui/page_settings_advanced.go`（关于组）与 `internal/ui/shell.go` 接入检查更新按钮、预发布开关、内核内嵌说明与 `dialog.Updater` 弹窗；同步 `locales/*.json` 并执行 `go tool mygo generate`

**Checkpoint**: US4 自动更新闭环完成，P0 需求 `ST-37` 交付

---

## Phase 7: Polish & Cross-Cutting Concerns（预览、全量门禁与文档）

- [x] T025 [P] 更新 `tools/preview/` 增加 `/unlock` 与设置页「备份与同步」预览样例及断言，生成 `docs/design-preview/unlock{,-dark}.png`
- [x] T026 检查全仓非测试/非生成 `.go` 文件行数（严格 `≤ 500` 行）与函数长度（`≤ 50` 行）
- [x] T027 执行全量质量门禁：`gofmt`、`go vet ./...`、`go vet -tags mygo_noinspector ./...`、`tools/checkdoc -root ./internal`、`golangci-lint run ./...`、`go tool mygo generate`、跨平台 `CGO_ENABLED=0` 构建、`go test -count=1 -p 1 ./...`、`go test -race -count=1 -p 1 ./internal/...` 与核心包覆盖率验证
- [x] T028 [P] 更新 `docs/02-technical-architecture.md` §12 与 `specs/007-backup-unlock-update/{quickstart.md,progress.md}`，记录实测性能与验收结论并分批原子提交
