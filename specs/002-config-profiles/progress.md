# 实施进度与交接（002 配置与订阅管理）

**更新**：2026-11-12
**分支**：`main`
**最近提交**：`ff7307c refactor(ui/profiles): 抽出配置卡并补 US1 重启用例`

## 已完成

### Foundational + US1（39/89 任务已勾选）

- `internal/config/profiles`
  - `Option` 字段、默认值与校验（interval 1440～43200 分钟、timeout 5～120 秒、UA ≤256）
  - `Item`/`Index` 扩展：desc/home/icon/editable/last_failed_at/option/extra
  - `FindByURL`、`Move`、`RemoveMany`、`Normalize`、`Item.Validate`
  - `yaml.Node` 级索引写回：保留未知字段与注释
  - 文件路径 API：正文/merge/script/全局覆写/图标
- `internal/enhance`
  - 12 阶段管道：parse → defaults → tun → dns → capture → global merge/script → profile merge/script → enforce → normalize → cleanup → validate
  - 权威字段回填与丢弃键去重
  - goja 子进程沙箱：3s 超时、128MiB RSS 看门狗、`main(config, profileName)`
  - `executor.ParseWithBytes` 预校验
- `internal/profile`
  - `FetchWith`：UA/超时/代理/忽略证书/304 条件请求/ETag
  - `subscription-userinfo` 与主页解析
- `internal/app`
  - Profiles/Editor/Overrides/Runtime/Notice 快照结构
  - 运行时配置 `clash-verge.yaml` 落盘与快照发布
  - 创建/切换/删除/重排/刷新用例；`writeMu` 串行写
  - 导入：URL/文件、重复 URL 更新原项、强制新建、addOnly
- `internal/ui`
  - 配置页列表、空态、切换、删除确认、新建本地配置
  - 导入对话框：剪贴板、仅添加、重复 URL 选择（更新/另建）
  - 中英文案与生成物

### 测试与门禁

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -short
GOCACHE=/tmp/myclash-go-cache go vet ./...
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root ./internal
```

以上均通过。真实内核集成用例单独跑过 `TestStartKernel_PortOccupied_StartsOnFallback`。

**环境说明**：本机 `GOCACHE` 默认目录在沙箱外，直接 `go test` 会报 `operation not permitted`；统一加 `GOCACHE=/tmp/myclash-go-cache`。`git commit` 的 pre-commit 也需带这个环境变量。

## 未完成

### US1（已完成）
- 导入 URL/文件/剪贴板、仅添加、重复 URL 更新或另建
- 列表、切换前管道校验、删除确认、新建本地配置
- `widget.ProfileCard` 独立控件与重启用例

### US2（下一批，T044～T054）
- 字段编辑表单（`dialog/profile_form.go`）
- 单条/全部更新（`profile/update.go` + `usecase_profile_update.go`）
- 自动更新调度（`app/scheduler.go`）：30s tick、single-flight、启动补更新、手动成功重置
- 暂停/恢复与下次更新时间展示

### US3
- YAML 编辑器、诊断、格式化、未保存拦截、3000 行基准

### US4
- `ListState.Reorder`/`Selection` 接线、批量删除 UI

### US5
- Merge/Script 对话框、运行时配置查看、丢弃键通知

### US6
- 图标缓存、用量/到期、打开主页

### Polish
- `docs/02` 与 README 同步、验收记录、全量门禁、性能基准

## 关键决策

- 覆写每层固定一份 Merge + 一份 Script，层级顺序固定（澄清 Q1）
- 远程解锁编辑期间暂停自动更新（Q2）
- 影响获取的字段保存后立即拉取（Q3）
- 手动更新成功后重置下次时间（Q4）
- 未保存修改关闭窗口时拦截（Q5）
- 脚本在隐藏子命令中跑 goja，不在主进程（ADR-0002）

## 恢复方式

1. 读 `specs/002-config-profiles/tasks.md` 与 `data-model.md`；
2. 从 US2 的 `T044` 开始；
3. 先写失败用例，再实现；
4. 每完成一个故事提交一次，提交信息带 `Refs`。

## 工作区注意

- `tray.go` 与 `resources/mygo-proxy-tray.svg`、`resources/tray-template.png` 是 002 之前遗留的改动，**不要一起提交**。
- `goja` 目前在 `go.mod` 中是 `// indirect`；代码已经 import，等 `go mod tidy` 后转直接依赖。
