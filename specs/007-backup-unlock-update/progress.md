# 实施进度与交接（007 M6 备份同步、解锁检测与应用更新）

**更新**：2026-11-26  
**分支**：`main`（Spec 目录 `specs/007-backup-unlock-update`）  
**最近代码提交**：`2fb663e`（verge + backup/unlock/updater）→ `aa923a3`（app 用例）→ `18f2899`（UI/弹窗/双语/主进程接线）  
**任务状态**：`tasks.md` **28/28**（M6 备份/解锁/更新 Phase 1–7 全部完成并按模块分批提交）

---

## 1. 已完成

- **Phase 1–2（`T001`–`T008`）**：`verge.Config` 7 个新字段、`Snapshot.{Backup,Unlock,Updater}` 与 `m6State` 聚合；三大核心纯 Go 包 `internal/backup`（AES-256-GCM 密文、5 类 ZIP 清单 + zip-slip 防护与回滚、纯 Go WebDAV）、`internal/unlock`（12 服务并发流式检测 + 混合端口代理）、`internal/updater`（`mygo.Updater` 适配 + Markdown 分级解析）
- **Phase 3–4（`T009`–`T016`）**：`internal/app/usecase_backup.go`、`internal/ui/dialog/webdav.go`、`internal/ui/page_settings_backup.go`（替换设置页「备份与同步」占位）
- **Phase 5（`T017`–`T020`）**：`internal/app/usecase_unlock.go`、`internal/ui/page_unlock.go`（移除 `/unlock` 占位，导航栏零占位页），实测 12 项渲染 `0.14ms`/帧
- **Phase 6（`T021`–`T024`）**：`internal/app/usecase_updater.go`、`internal/ui/dialog/updater.go`、关于页接线检查更新/预发布开关/内核内嵌说明、`main.go` 注入 `updater.NewMygoBackend()` 与启动静默检查
- **Phase 7（`T025`–`T028`）**：生成 `docs/design-preview/unlock{,-dark}.png`、拆分 `internal/backup/restore.go` 确保全仓非测试 `.go` 文件 `≤ 498` 行、全量门禁通过、同步文档

## 2. 已验证的命令与结果

- `gofmt`、`go run ./tools/checkdoc -root ./internal`、`go tool mygo generate`：全部通过
- `go vet ./...`、`go vet -tags mygo_noinspector ./...`、`golangci-lint run ./...`：**`0 issues`**
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...` & `GOOS=windows GOARCH=amd64 go build ./...`：均通过
- `go test -race -count=1 ./internal/backup/... ./internal/unlock/... ./internal/updater/... ./internal/config/verge/... ./internal/ui/dialog/...`：全部 PASS
- `go test -race -count=1 ./internal/app -run 'BackupUsecase|UnlockUsecase|UpdaterUsecase'`：全部 PASS
- `go test -count=1 -p 1 ./...`：全仓 35 包全部 PASS
