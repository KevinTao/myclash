# Data Model: M6 备份同步、解锁检测与应用更新（007-backup-unlock-update）

**Date**: 2026-11-25 | **Spec**: [spec.md](./spec.md)

---

## 1. `verge.Config` 持久化扩展（`internal/config/verge`）

向 `verge.Config` 新增以下字段（沿用 Clash Verge 键名，通过 `MergeYAMLKeepingUnknown` 兼容旧配置）：

| Go 字段 | YAML 键 | 类型 | 默认值 | 说明 |
|---|---|---|---|---|
| `EnableAutoBackupSchedule` | `enable_auto_backup_schedule` | `bool` | `false` | 是否启用定时自动备份（ST-34） |
| `AutoBackupIntervalHours` | `auto_backup_interval_hours` | `int` | `24` | 定时备份周期（小时，合法 1–720） |
| `EnableAutoBackupOnChange` | `enable_auto_backup_on_change` | `bool` | `false` | 配置/订阅变更时防抖自动备份（ST-34） |
| `WebDAVURL` | `webdav_url` | `string` | `""` | WebDAV 目录 URL（ST-33） |
| `WebDAVUsername` | `webdav_username` | `string` | `""` | WebDAV 用户名（ST-33） |
| `WebDAVPassword` | `webdav_password` | `string` | `""` | 本地加密存储的密文（`enc:v1:...`，ST-33） |
| `UpdaterPrerelease` | `updater_prerelease` | `bool` | `false` | 是否接收预发布版本更新（ST-37） |

---

## 2. 备份清单与条目模型（`internal/backup`）

```go
// Manifest 随 ZIP 一起写入 backup-manifest.json，用于版本兼容与完整性校验。
type Manifest struct {
    SchemaVersion int               `json:"schema_version"`
    AppVersion    string            `json:"app_version"`
    Platform      string            `json:"platform"`
    CreatedAt     time.Time         `json:"created_at"`
    Auto          bool              `json:"auto,omitempty"`
    Files         map[string]string `json:"files"` // 相对路径 -> hex(sha256)
}

// Entry 表示本地或 WebDAV 列表中的一条备份记录。
type Entry struct {
    Name      string    // 文件名（如 myclash-backup-20261125-120000-darwin.zip）
    Source    string    // "local" 或 "webdav"
    Platform  string    // 从文件名或清单解析的平台标记
    Auto      bool      // 是否为自动备份
    Size      int64     // 字节数
    CreatedAt time.Time // 创建时间
}
```

---

## 3. 解锁检测模型（`internal/unlock`）

```go
// Status 表示单项流媒体/AI 服务的解锁检测结果分类。
type Status string

const (
    StatusIdle       Status = "idle"
    StatusChecking   Status = "checking"
    StatusUnlocked   Status = "unlocked"
    StatusOriginals  Status = "originals"
    StatusRestricted Status = "restricted"
    StatusFailed     Status = "failed"
)

// ItemResult 表示单个服务的检测状态、地区、延迟与附加说明。
type ItemResult struct {
    ID       string        // 稳定 ID：netflix / disney / youtube / ...
    Name     string        // 展示名：Netflix / Disney+ / ...
    Category string        // "media" 或 "ai"
    Status   Status        // 检测结果状态
    Region   string        // 地区标识（如 US、JP、TW）
    Detail   string        // 补充说明或失败原因
    Elapsed  time.Duration // 本次探测耗时
    Checked  time.Time     // 最近完成时间
}
```

---

## 4. 应用更新模型（`internal/updater`）

```go
// Phase 表示更新器的生命周期阶段。
type Phase string

const (
    PhaseIdle          Phase = "idle"
    PhaseChecking      Phase = "checking"
    PhaseUpToDate      Phase = "up_to_date"
    PhaseAvailable     Phase = "available"
    PhaseDownloading   Phase = "downloading"
    PhaseReadyRelaunch Phase = "ready_relaunch"
    PhaseDisabled      Phase = "disabled"
    PhaseError         Phase = "error"
)

// NoteLine 表示分级解析后的版本说明单行。
type NoteLine struct {
    Severity string // "warning" | "info" | "normal"
    Text     string
}

// State 是推送给 UI 的只读更新视图。
type State struct {
    Phase      Phase
    Enabled    bool
    Prerelease bool
    Version    string
    Date       string
    Notes      []NoteLine
    Downloaded int64
    Total      int64
    Error      string
}
```

---

## 5. `app.Snapshot` 扩展

- `Snapshot.Backup BackupView`：本地备份列表 `Local []backup.Entry`、WebDAV 列表 `Remote []backup.Entry`、在途动作状态 `Busy string`、上次错误 `Error string`。
- `Snapshot.Unlock UnlockView`：12 项结果 `Items []unlock.ItemResult`、整体运行中 `Running bool`、已完成计数 `Done int`、总计 `Total int`、上次全部检测时间 `LastCheckedAt int64`。
- `Snapshot.Updater updater.State`：更新器当前阶段、进度、版本说明与错误。
