# Quickstart：M5 设置全量（006-settings-full）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-21

本指南用于本地开发、自动化门禁与端到端验收。所有命令在仓库根目录执行。

---

## 1. 自动化门禁

```bash
export GOCACHE=/tmp/myclash-go-cache
export GOLANGCI_LINT_CACHE=/tmp/golangci-cache

# 格式、静态检查、文档注释与 Lint
gofmt -l .
go vet ./...
go vet -tags mygo_noinspector ./...
go run ./tools/checkdoc -root .
golangci-lint run ./...

# 全量测试、竞态检测与覆盖率
go test -count=1 -timeout 120s -p 1 ./...
go test -race -count=1 -timeout 180s -p 1 ./internal/...
go test -count=1 -p 1 -coverprofile=/tmp/myclash-coverage.out ./internal/...
go tool cover -func=/tmp/myclash-coverage.out | tail -n 1

# 跨平台纯 Go 构建（无 cgo）
CGO_ENABLED=0 GOOS=linux go build ./...
CGO_ENABLED=0 GOOS=windows go build ./...

# 译文代码生成一致性
go tool mygo generate && git diff --exit-code locales/

# 单文件行数红线（F-3：非测试/非生成文件 ≤ 500 行）
find internal tools cmd main.go tray.go -name '*.go' ! -name '*_gen.go' ! -name '*_test.go' | xargs wc -l | sort -nr | head -n 15
```

---

## 2. 本切片重点测试与基准

```bash
go test -v ./internal/config/verge/... ./internal/config/dns/...
go test -v ./internal/net/pac/... ./internal/net/sysproxy/...
go test -v ./internal/core/logger/...
go test -v ./internal/enhance/...
go test -v ./internal/app -run 'Settings|AutoStart|PAC|Clash|Hotkey|Lightweight|Diagnostic'
go test -v ./internal/ui/... -run 'Settings|ThemeCustom|SysproxyDetail|Ports|Controller|WebUI|Tunnels|Interfaces|DNS|Hotkeys|Misc|Lightweight'
go test -bench='BenchmarkSettingsPage' ./internal/ui/... -run='^$'
```

---

## 3. 端到端验收场景（S1–S10）

| 编号 | 场景 | 验收要点 | 状态 |
|---|---|---|---|
| S1 | 7 分组导航与 `Cmd/Ctrl+K` 搜索 | 搜索中英文关键词即时过滤、跳转对应分组并高亮 2 秒；空结果可一键清除 | 自动化通过（`TestSettingsPage_*`、`TestPreviewSettingsAllGroups`） |
| S2 | 开机自启与静默启动 | 开启自启写入登录项；静默启动标记下登录项拉起不显示主窗口，托盘可恢复 | 自动化通过（`TestShouldStartSilently_*`），真机待复核 |
| S3 | 系统代理只读状态与 PAC | 只读展示当前生效代理；开启 PAC 后访问本地 PAC URL 返回 200 并替换当前混合端口，关闭返回 503 | 自动化通过（`internal/net/pac`、`usecase_pac_test.go`） |
| S4 | 端口配置与冲突检测 | 填写占用端口时阻断保存并推荐可用端口；改端口保存后内核与系统代理同步更新 | 自动化通过（`usecase_clash_settings_test.go`、`clash_dialogs_test.go`） |
| S5 | 外部控制器、CORS 与 Web UI | 默认关闭；首次启用自动生成随机 secret（日志不泄漏）；点击 Web UI 模板在浏览器正确替换占位符打开 | 自动化通过（`usecase_clash_settings_test.go`） |
| S6 | DNS 覆写与隧道/网卡/Geo | 开启 DNS 覆写生成 `dns_config.yaml` 生效，关闭回退订阅 DNS；网卡列表真实；Geo 更新有结果反馈 | 自动化通过（`internal/config/dns`、`internal/enhance`、`configs_test.go`） |
| S7 | 语言、主题定制与布局 | 切语言/主题即时刷新含弹窗；自定义色板/圆角/密度重启保持；失焦暂停流量渲染生效 | 自动化通过（`custom_test.go`、`appearance_dialogs_test.go`、`page_settings_appearance_test.go`） |
| S8 | 全局热键与杂项（含 `ST-29a`） | 热键冲突阻断并提示；日志清理保留当日文件；关闭内置增强后运行时配置不改写 hysteria `alpn` | 自动化通过（`usecase_hotkeys_test.go`、`general_dialogs_test.go`、`page_settings_general_test.go`） |
| S9 | 轻量模式与目录/重启 | 轻量模式销毁窗口保留内核与托盘、点击托盘重建；重启内核与重启应用语义清晰区分 | 自动化通过（`usecase_lightweight_test.go`、`lightweight_test.go`、`page_settings_advanced_test.go`），真机待复核 |
| S10 | 代理环境变量与诊断信息复制 | 5 种 shell 语法均使用当前生效混合端口；诊断信息经脱敏校验零敏感信息泄漏 | 自动化通过（`usecase_diagnostics_test.go`） |

## 4. 实测性能基线（2026-11-24，Apple M4 Pro）

- `TestSettingsPage_AllGroupsAndSearchRenderBudget`（7 分组轮播 + 搜索过滤，1180×760）：平均 **`1.48ms`/帧**（预算 `≤ 4ms`）
- `BenchmarkSettingsPage_AllGroupsAndSearch_1180`：**`935,574 ns/op`（0.94ms/帧）**，`42,040 B/op`，`309 allocs/op`
- 非测试/非生成 `.go` 文件最大行数：**`496` 行**（`internal/app/app.go`，严格 `≤ 500` 行）
