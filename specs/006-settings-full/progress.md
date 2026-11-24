# 实施进度与交接（006 M5 设置全量）

**更新**：2026-11-24  
**分支**：`main`（Spec 目录 `specs/006-settings-full`）  
**最近代码提交**：`26ea1a0`（core/app 用例）→ `5239a54`（主题/弹窗/双语）→ `f603a6c`（设置页 UI 与主进程接线）  
**任务状态**：`tasks.md` **61/61**（M5 设置全量 Phase 1–8 全部完成并已按模块分批提交）

---

## 1. 已完成

- **规划产物**：`spec.md`、`research.md`、`data-model.md`、`contracts/settings-ui.md`、`plan.md`、`tasks.md`、`quickstart.md`
- **Phase 1–3（T001–T023）**：已合入 `main`（`fd1c3e2`～`18f5b53`）
- **Phase 4 US2（T024–T034）**：
  - `internal/mihomo/client/configs.go`：新增 `UpdateGeo`（`POST /configs/geo`）与 `configs_test.go`
  - `internal/app/runtime_config.go` & `usecase_clash_settings.go`：打通 `CoreSettings`/`DNSSettings` 管道输入、端口冲突推荐、外部控制器自动随机 secret、Web UI 占位符渲染、Geo 更新、隧道校验、网络接口枚举、DNS 覆写保存与 `usecase_clash_settings_test.go`
  - `internal/ui/dialog/{ports,controller,webui,tunnels,interfaces,dns}.go` + `clash_dialogs_test.go`：6 个 Clash 设置对话框与通用模态壳 `renderSettingsModal`
  - `internal/ui/page_settings_clash.go` + `page_settings_clash_test.go` & `locales/*.json`：Clash 内核设置分组、双语词条与 `catalog_gen.go`
- **Phase 5 US3（T035–T041）**：
  - `internal/ui/theme/custom.go` + `custom_test.go`：内置预设（`default`/`aurora`/`amber`/`graphite`）、`ParseHex` 校验与 `ApplyCustom` 令牌覆盖
  - `internal/app/usecase_settings.go` & `traffic.go`：语言/主题模式/主题定制/布局设置持久化、`SetWindowFocused`/`IsTrafficRenderPaused` 失焦暂停流量渲染
  - `internal/ui/dialog/{theme_custom,layout}.go` + `appearance_dialogs_test.go`：主题定制弹窗与布局细节弹窗
  - `internal/ui/page_settings_appearance.go` + `page_settings_appearance_test.go`、`shell.go`、`main.go`、`locales/*.json`：外观与布局分组、窗口焦/失焦回调与双语词条
- **Phase 6 US4（T042–T048）**：
  - `internal/app/usecase_hotkeys.go` + `usecase_general.go` + `usecase_hotkeys_test.go` & `usecase_cleanup.go`：6 类全局热键注册/冲突拦截/退出反注册、托盘点击、启动页记忆与解析、启动脚本异步执行、杂项设置（联动 `logger.SetMaxBytes`/`CleanOldLogs` 与 `ST-29a`）
  - `internal/ui/dialog/{hotkeys,misc}.go` + `general_dialogs_test.go`：全局热键与杂项设置弹窗
  - `internal/ui/page_settings_general.go` + `page_settings_general_test.go`、`page_settings.go`（提取通用 `settingsChoiceRow`）、`editor_session.go`、`shell.go`、`tray.go`、`main.go`、`locales/*.json`
- **Phase 7 US5（T049–T056）**：
  - `internal/app/usecase_diagnostics.go` + `usecase_diagnostics_test.go`：5 种 shell 代理环境变量格式化与剪贴板复制、全链路脱敏诊断摘要、配置/内核/日志目录入口、安全外链与 `RelaunchApp`
  - `internal/app/usecase_lightweight.go` + `usecase_lightweight_test.go`：自动进入轻量模式计时调度/取消、立即销毁窗口与托盘重建工厂
  - `internal/ui/dialog/lightweight.go` + `lightweight_test.go`：轻量模式弹窗（自动开关、1–1440 分钟校验、立即进入）
  - `internal/ui/page_settings_advanced.go` + `page_settings_advanced_test.go`、`page_settings.go`、`shell.go`、`main.go`（`createMainWindow` 工厂、`wireLightweightWindow`、`mygo.App.Relaunch`）、`locales/*.json`

- **Phase 8（T057–T061）**：
  - `tools/preview/sample_settings.go` & `main_test.go`：补全 M5 设置样例与全 7 分组（含 900px 窄窗）预览断言，重新生成 `docs/design-preview/settings.png` 与 `docs/design-preview/settings-dark.png`
  - `internal/ui/page_settings_perf_test.go`：实测 7 分组轮播 + 搜索过滤平均单帧耗时 `1.48ms`（`BenchmarkSettingsPage_AllGroupsAndSearch_1180` 为 `935,574 ns/op` / `0.94ms`，严格 `≤ 4ms`）
  - 全仓非测试/非生成 `.go` 文件行数审计：最大值 `496` 行（`internal/app/app.go`），全部严格 `≤ 500` 行
  - 同步 `docs/02-technical-architecture.md` §12、`specs/006-settings-full/{quickstart.md,progress.md,tasks.md}`

## 2. 已验证的命令与结果

- `gofmt -l internal/ tools/ main.go tray.go`：无差异
- `go run ./tools/checkdoc -root ./internal`：0 项缺失
- `go tool mygo generate`：译文访问器已最新
- `go vet ./...`、`go vet -tags mygo_noinspector ./...`、`golangci-lint run ./...`：**`0 issues`**
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...` & `GOOS=windows GOARCH=amd64 go build ./...`：均 PASS
- `go test -count=1 -p 1 ./...`：全仓 32 个包全部 PASS
- `go test -race -count=1 -p 1 ./internal/...` + `go test -race -count=1 ./internal/ui -run Settings`：零数据竞争，全部 PASS
- 核心 M5 包覆盖率：`verge` `95.9%`、`dns` `93.6%`、`theme` `92.4%`、`logger` `86.6%`、`dialog` `84.1%`

## 3. 未完成

- **全部 61 项任务已完成**；仅待与工作区既有 `goglass` 改动协调分批提交，以及 S2/S9 项真机实测复核。

## 4. 关键决策

- 设置页由单一声明式 `settings_schema.go` 驱动渲染与 `Cmd/Ctrl+K` 搜索（ADR-013，R1）
- 开机自启/静默启动/应用重启/全局热键全部复用 `mygo@v0.8.3` 原生 API 并抽象 app seam（R2、R6）
- 本地 PAC 服务仅监听 `127.0.0.1`，开启返回 200 并动态替换 `%mixed-port%`，关闭返回 503（R3）
- 外部控制器默认关闭，首次启用随机生成 secret 且全链路脱敏（R5、R9）
- 备份与同步（`ST-32`～`ST-35`）、内核/应用自动更新（`ST-11`/`ST-37`）留归 M6，设置页提供占位分组

## 5. 环境 / 工作区注意

- 沙箱内 `GOCACHE` 默认路径不可写，统一传 `GOCACHE=/tmp/myclash-go-cache` 与 `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`
- 含 `httptest`/Unix socket 的测试与 `-race` 在沙箱外执行，建议带 `-p 1` 规避 `internal/net/ports` 偶发端口竞用
- `.specify/feature.json` 已指向 `specs/006-settings-full`（本地忽略文件，不提交）

## 6. 恢复方式

1. 新会话先读本文件、`tasks.md` 与 `data-model.md`
2. 确认工作区是否已先提交 004/005 既有改动；随后从 `T001` 开始按 Phase 1 → Phase 2 → US1（MVP）推进
3. 每完成一个 User Story，勾选 `tasks.md`、更新本文件并运行对应包测试与 `golangci-lint`
