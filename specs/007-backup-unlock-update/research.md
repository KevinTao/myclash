# Research & Technical Decisions: M6 备份同步、解锁检测与应用更新（007-backup-unlock-update）

**Date**: 2026-11-25 | **Spec**: [spec.md](./spec.md)

---

## R1. ZIP 备份格式、清单校验与原子回滚

- **Decision**: 新建 `internal/backup` 纯 Go 包（仅用标准库 `archive/zip`、`crypto/sha256`、`encoding/json`），备份包内固定包含 `backup-manifest.json` 与最多 7 类相对路径文件：
  1. `clash-verge.yaml`（若存在）
  2. `verge.yaml`
  3. `dns_config.yaml`（若存在）
  4. `profiles.yaml`（若存在）
  5. `profiles/*.yaml`（订阅正文及对应 YAML 覆写文件）
  6. `rules_config.yaml`（全局自定义规则，若存在）
  7. `chains_config.yaml`（全局链式代理，若存在）
- **Security & Rollback**:
  - 解压前严格校验每个 zip 条目路径为相对白名单路径，拒绝 `..`、绝对路径或符号链接（彻底防 zip-slip）。
  - 校验 `manifest.SchemaVersion == CurrentSchemaVersion`（当前为 `2`）以及每文件 SHA-256。若清单缺少某份全局规则或链式代理覆写，恢复时一并移除该本地覆写。
  - 恢复前先将当前数据目录同名目标文件备份到临时回滚目录；若任一文件写入失败，立即按回滚目录原样还原，保证半途失败不破坏现有配置。
  - 文件命名：`myclash-backup-YYYYMMDD-HHMMSS-<goos>[-auto].zip`，解析列表时兼容只读外部导入的合法 ZIP。

## R2. 纯 Go WebDAV 客户端与凭据本地加密

- **Decision**: 在 `internal/backup/webdav.go` 使用标准库 `net/http` + `encoding/xml` 实现最小 WebDAV 客户端（仅需 `MKCOL`、`PROPFIND` Depth=1、`PUT`、`GET`、`DELETE` + HTTP Basic Auth），不引入重量级第三方依赖，保持 `CGO_ENABLED=0` 与二进制体积可控。
- **Credential Encryption**:
  - 在 `internal/backup/secret.go` 提供基于 AES-256-GCM 的本地凭据加解密（密文前缀 `enc:v1:`），密钥通过数据目录持久化随机 32 字节密钥文件（权限 `0600`）加载，避免明文密码落入 `verge.yaml`（且向后兼容若用户手动写入旧明文时保存即自动升级为密文）。
  - 密码同时经过 `logger.Sanitize` 保护，绝不进入日志与诊断输出。

## R3. 自动备份调度（定时 + 变更防抖）

- **Decision**: 在 `internal/app/usecase_backup.go` 实现 `backupScheduler`：
  - 定时备份：按 `AutoBackupIntervalHours`（默认 24，合法 1–720）周期检查最近自动备份时间戳，到期即触发一次 `createBackup(auto=true)`。
  - 变更即备份：当 `EnableAutoBackupOnChange` 开启时，在设置/配置/DNS 保存后触发防抖计时器（默认 30s，测试可注入毫秒级间隔），合并短时间多次编辑为单次自动备份。
  - 滚动保留：自动备份文件带 `-auto.zip` 后缀，默认保留最近 10 份自动备份，避免磁盘无限增长；用户手动备份永不自动删除。

## R4. 12 项流媒体与 AI 解锁检测引擎

- **Decision**: 新建 `internal/unlock` 纯 Go 包，定义统一 `Checker` 接口与 12 个独立服务探测函数（拆分为 `providers_media.go`、`providers_ai.go` 保持每文件 `≤ 300` 行）：
  - **流媒体（8 项）**：Netflix、Disney+、YouTube、Prime Video、Bahamut、Bilibili、Spotify、TikTok
  - **AI / 其他（4 项）**：ChatGPT、Claude、Gemini、Muse
- **Proxy & Concurrency**:
  - 构造 `http.Transport{Proxy: http.ProxyURL(proxyURL)}` 强制全部探测流量经当前生效的本机混合端口（`http://<host>:<port>`）发出，不直连绕过代理；测试时可注入自定义 `http.Client` 与目标 BaseURL 指向 `httptest.NewServer`。
  - 使用带缓冲信号量（并发度 4）并发执行，单项超时 12s，整体 context 超时 60s；每完成一项立即回调 `onResult(ItemResult)` 推送到 `Snapshot.Unlock`，实现流式回填。
  - 返回状态枚举：`unlocked`（解锁）、`originals`（仅自制剧）、`restricted`（未解锁）、`failed`（检测失败）、`checking`（检测中）、`idle`（未检测），附带地区码（如 `US`/`JP`/`TW`）与简短说明。

## R5. 应用自动更新（复用 `mygo.Updater`）

- **Decision**: 新建 `internal/updater` 包定义薄接口 `Backend` 与默认适配器 `MygoBackend`（包装 `mygo.Updater`）：
  - `Enabled() bool`、`SetPrereleases(bool)`、`Check(ctx) (Release, error)`、`Install(ctx, progress) error`
  - 当 `Enabled() == false`（如开发运行或包管理器只读安装），返回 `ErrDisabled`，UI 展示友好说明并提供系统浏览器打开 GitHub Releases 链接。
  - 下载过程持有独立 `cancel context.CancelFunc`，用户点击「取消」立即中止下载并重置状态；安装验签完成后进入 `PhaseReadyToRelaunch`，用户点击「立即重启」调用既有 `a.RelaunchApp()`（`mygo.App.Relaunch`）。
  - Markdown 版本说明做轻量级行解析（识别 `> [!WARNING]` / `WARNING` / `BREAKING` 为警告级、`> [!NOTE]` / `TIP` 为提示级、其余为常规条目），直接用原生 `mygoui` 控件渲染，不引入重型 Markdown 引擎或 WebView。

## R6. 内核版本与渠道说明（`ST-11` 边界）

- **Decision**: MyClash 以 `CGO_ENABLED=0` 将 mihomo 内核编译进单一应用二进制；因此「内核升级」在架构上与应用版本绑定。本切片在「关于」与更新弹窗中清晰展示当前内核版本与「内嵌随应用更新」状态，并保留已有的「重启内核」能力与错误恢复横幅，避免引入破坏单文件架构的外部二进制热替换风险。
