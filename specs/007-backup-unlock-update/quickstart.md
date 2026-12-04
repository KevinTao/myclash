# Quickstart：M6 备份同步、解锁检测与应用更新（007-backup-unlock-update）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-25

---

## 1. 自动化门禁

```bash
export GOCACHE=/tmp/myclash-go-cache
export GOLANGCI_LINT_CACHE=/tmp/golangci-cache

gofmt -l internal/ tools/ main.go tray.go
go vet ./...
go vet -tags mygo_noinspector ./...
go run ./tools/checkdoc -root ./internal
golangci-lint run ./...
go tool mygo generate && git diff --exit-code locales/

go test -count=1 -p 1 ./...
go test -race -count=1 -p 1 ./internal/...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
```

---

## 2. 本切片重点测试

```bash
go test -race -cover ./internal/backup/... ./internal/unlock/... ./internal/updater/...
go test -race -count=1 ./internal/app -run 'Backup|WebDAV|Unlock|Updater'
go test -count=1 ./internal/ui/... -run 'Backup|WebDAV|Unlock|Updater'
```

---

## 3. 端到端验收场景（S1–S8）

| 编号 | 场景 | 验收要点 | 状态 |
|---|---|---|---|
| S1 | 本地备份与清单完整性 | 产出 ZIP 包含已存在的配置文件（含自定义规则与链式代理）及 v2 清单 `backup-manifest.json`（含版本号/平台/SHA-256），历史列表倒序展示 | 自动化通过（`internal/backup/archive_test.go`） |
| S2 | 二次确认恢复与失败回滚 | 恢复前二次确认、防 zip-slip、自动拍回滚快照；成功重载内核刷新界面，失败无损回滚 | 自动化通过（`archive_test.go`、`page_settings_backup_test.go`） |
| S3 | 自动备份调度 | 定时与配置变更防抖均生成同格式 `-auto.zip`，超上限滚动清理旧自动备份 | 自动化通过（`usecase_backup_test.go`） |
| S4 | WebDAV 配置与加密存储 | 测试连接明确反馈；密码经 AES-256-GCM 密文落盘无明文；上传/列表/恢复/删除全通 | 自动化通过（`secret_test.go`、`webdav_test.go`、`usecase_backup_test.go`） |
| S5 | `/unlock` 12 项并发流式检测 | 全部请求经当前生效混合端口发出，逐项流式回填状态与地区，总耗时 `≤ 60s` | 自动化通过（`checker_test.go`、`usecase_unlock_test.go`、`page_unlock_test.go`） |
| S6 | 单项重测、超时隔离与报告复制 | 单项超时不影响其余 11 项；支持单项重测、取消与纯文本报告一键复制 | 自动化通过（`checker_test.go`、`usecase_unlock_test.go`） |
| S7 | 应用检查更新与进度/取消/重启 | 复用 `mygo.Updater` 展示分级版本说明、下载进度条与取消、验签完成后一键重启 | 自动化通过（`updater_test.go`、`usecase_updater_test.go`、`m6_dialogs_test.go`） |
| S8 | 非自动更新构建兜底 | `Updater.Enabled()==false` 时友好提示原因并提供系统浏览器打开 Releases 入口 | 自动化通过（`usecase_updater_test.go`） |

## 4. 实测性能基线（2026-11-26）

- `TestUnlockPage_RenderBudget`（12 服务卡片网格，1180×760）：平均 **`0.14ms`/帧**（`138µs`，预算 `≤ 4ms`）
- `TestSettingsPage_AllGroupsAndSearchRenderBudget`（含真实备份组，1180×760）：平均 **`1.33ms`/帧**（预算 `≤ 4ms`）
- 非测试/非生成 `.go` 文件最大行数：**`498` 行**（`internal/app/app.go`，严格 `≤ 500` 行）
