# Implementation Plan: M6 备份同步、解锁检测与应用更新（007-backup-unlock-update）

**Branch**: `007-backup-unlock-update` | **Date**: 2026-11-25 | **Spec**: [spec.md](./spec.md)

---

## 1. Technical Context

- **Language / Runtime**: Go（`CGO_ENABLED=0`，无 cgo，无 WebView，无外部 runtime 依赖）
- **UI Framework**: `github.com/egoist/mygo@v0.10.0`（`mygo/ui`、`mygo.Updater`、`mygo.Dialog`、`mygo.App.Relaunch`）
- **Testing**: `go test -race`、`httptest.NewServer`（模拟 WebDAV 与 12 项解锁服务端点）、`mygoui.NewTester`、性能预算断言
- **Quality Gates**: `gofmt`、`go vet`、`go vet -tags mygo_noinspector`、`tools/checkdoc -root ./internal`、`golangci-lint`（`0 issues`）、非测试 `.go` 文件 `≤ 500` 行、函数 `≤ 50` 行、`gocyclo ≤ 12`、`lll ≤ 100`

---

## 2. Architecture & Package Layout

新增 3 个职责单一的领域包 + 对应 `internal/app` 用例与 `internal/ui` 视图/弹窗：

```text
internal/
├── backup/                        # 新建：本地 ZIP 备份/恢复、清单验签、WebDAV 客户端与本地密码加密
│   ├── archive.go                 # Create / List / Restore / Export / Import（zip-slip 防护 + 回滚）
│   ├── archive_test.go
│   ├── secret.go                  # AES-256-GCM 本地凭据加密（enc:v1:...）
│   ├── secret_test.go
│   ├── webdav.go                  # 纯 Go WebDAV（MKCOL/PROPFIND/PUT/GET/DELETE）
│   └── webdav_test.go
├── unlock/                        # 新建：12 项流媒体/AI 解锁检测与报告格式化
│   ├── checker.go                 # 并发调度、混合端口代理 Transport、流式回调、报告导出
│   ├── providers_media.go         # Netflix/Disney+/YouTube/Prime/Bahamut/Bilibili/Spotify/TikTok
│   ├── providers_ai.go            # ChatGPT/Claude/Gemini/Muse
│   └── checker_test.go            # httptest + 本地代理替身覆盖 12 项并发与超时隔离
├── updater/                       # 新建：mygo.Updater 薄封装与版本说明分级解析
│   ├── updater.go                 # Backend seam、MygoBackend、State、ParseNotes
│   └── updater_test.go
├── app/
│   ├── snapshot_m6.go             # BackupView / UnlockView / Snapshot 挂载
│   ├── usecase_backup.go          # 本地/WebDAV 备份恢复、自动备份定时+变更防抖调度
│   ├── usecase_backup_test.go
│   ├── usecase_unlock.go          # 全部/单项解锁检测、取消、复制报告
│   ├── usecase_unlock_test.go
│   ├── usecase_updater.go         # 检查/下载/取消/重启、启动静默检查
│   └── usecase_updater_test.go
└── ui/
    ├── dialog/webdav.go           # WebDAV 配置与连接测试弹窗
    ├── dialog/updater.go          # 应用更新与进度/取消/重启弹窗
    ├── dialog/m6_dialogs_test.go
    ├── page_settings_backup.go    # 替换「备份与同步」占位分组
    ├── page_settings_backup_test.go
    ├── page_unlock.go             # 替换 `/unlock` 占位页
    ├── page_unlock_test.go
    └── page_unlock_perf_test.go   # 12 项渲染与流式刷新帧预算（≤ 4ms）
```

---

## 3. Constitution & Constraint Check

- **零新第三方重量级依赖**：`archive/zip`、`crypto/aes`、`crypto/cipher`、`encoding/xml`、`net/http` 全部来自 Go 标准库；更新器直接复用已有 `mygo@v0.10.0`。
- **隐私与脱敏**：WebDAV 密码永不明文存盘或写日志；解锁检测与备份日志均经 `logger.Sanitize` 过滤；恢复失败自动回滚不损数据。
- **单文件行数控制**：将解锁 12 个探测器拆分为 `providers_media.go`（8 项）与 `providers_ai.go`（4 项），避免单文件逼近 500 行；`internal/app/app.go` 当前 496 行，新增 M6 字段聚合到单一 `m6 m6Runtime` 嵌入结构体，防止 `app.go` 突破 500 行！

---

## 4. Risks & Mitigations

| 风险 | 缓解措施 |
|---|---|
| `internal/app/app.go` 已 496 行，再加字段容易超 500 行 | 将 M6 运行时状态聚合到 `internal/app/snapshot_m6.go` 中的 `m6State` 结构体，`app.go` 仅增加 1 行 `m6 m6State` |
| WebDAV 服务端 XML 命名空间差异（`D:` / `d:` / 默认命名空间） | `encoding/xml` 按本地标签名匹配（`href`/`getcontentlength`/`getlastmodified`），在单测覆盖多命名空间响应 |
| 流媒体站点外网探测在离线/CI 环境不可用 | 探测器支持注入 `baseURL` 映射与自定义 `http.Client`，单元测试 100% 走本地 `httptest.NewServer` 零外网依赖 |
| `mygo.Updater` 在 `go test` 下 `Enabled()` 为 `false` | 全部业务逻辑通过 `updater.Backend` 接口注入假实现测试，`MygoBackend` 仅做极薄适配 |
