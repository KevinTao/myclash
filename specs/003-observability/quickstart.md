# Quickstart：运行态观测（003-observability）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-14

本指南用于本地开发、自动化门禁与人工端到端验收。所有命令在仓库根目录执行。

---

## 0. 前置环境

```bash
go version          # go1.27.3
golangci-lint --version
```

应用数据目录（与 001/002 一致）：

| 平台 | 路径 |
|---|---|
| macOS | `~/Library/Application Support/io.github.myclash.myclash/` |
| Windows | `%APPDATA%\io.github.myclash.myclash\` |
| Linux | `~/.config/io.github.myclash.myclash/` |

---

## 1. 自动化门禁与重点测试

```bash
# 代码格式、静态检查、文档注释与 Lint
gofmt -l .                                   # 应无输出
go vet ./...
go vet -tags mygo_noinspector ./...
go run ./tools/checkdoc -root ./internal
golangci-lint run ./...

# 全量与竞态测试
go test -count=1 -timeout 60s ./...
go test -race -count=1 ./internal/...

# 覆盖率门禁（核心包 ≥ 80%、UI 包 ≥ 50%，且整体覆盖率不下降）
go test -count=1 -coverprofile=coverage.out ./internal/...
go tool cover -func=coverage.out

# 跨平台纯 Go 构建（无 cgo）
CGO_ENABLED=0 GOOS=linux go build ./...
CGO_ENABLED=0 GOOS=windows go build ./...

# 译文代码生成一致性
go tool mygo generate && git diff --exit-code locales/
```

本切片重点单元测试与基准：

```bash
go test -v ./internal/config/uistate/... ./internal/config/verge/...
go test -v ./internal/core/logger/...
go test -v ./internal/mihomo/client/...
go test -v ./internal/app/... -run 'Test.*(Connection|Rule|Log|AutoClose|Locate|RestartKernel)'
go test -v ./internal/ui/... -run 'Test.*(Connections|Rules|Logs|Locate|Columns|Home)'
go test -bench='Benchmark(ConnectionsPage_2000Rows|RulesPage_10000Rows|LogsPage_5000Rows)' ./internal/ui/... -run='^$'
```

单文件体积红线（F-3，所有非生成 `.go` 文件严格 `≤ 500` 行）：

```bash
find internal tools main.go -name '*.go' ! -name '*_gen.go' ! -name '*_test.go' | xargs wc -l | sort -nr | head -n 20
```

设计走查预览生成：

```bash
go run ./tools/preview -out docs/design-preview -page connections
go run ./tools/preview -out docs/design-preview -page connections -dark
go run ./tools/preview -out docs/design-preview -page rules
go run ./tools/preview -out docs/design-preview -page rules -dark
go run ./tools/preview -out docs/design-preview -page logs
go run ./tools/preview -out docs/design-preview -page logs -dark
```

---

## 2. 人工端到端验收场景

### 场景 1：连接观测、排序、搜索与关闭（US1）
1. 启动应用：`go tool mygo dev`（确保已有至少一份可用配置且内核状态为「就绪」）。
2. 开启系统代理或使用本机代理端口发起网络访问：`curl -x http://127.0.0.1:7897 https://www.example.com`。
3. 切换到「连接」页（`/connections`）：
   - 确认顶部 4 张统计卡（上传速率、下载速率、活动连接、内核内存占用）正常刷新且始终统计全局总数；
   - 确认活动连接表默认展示 7 列且按建立时间稳定排列，不随 500ms 刷新抖动；
   - 输入关键词过滤主机/进程，确认在 100ms 内完成筛选；
   - 切换排序为「下载速率」「上传速率」「默认」，确认排序稳定不跳动；
   - 点击单条连接关闭，或点击「关闭全部」，确认条目 ≤ 200ms 从「活动连接」消失并出现在「已关闭」视图；切换到「已关闭」视图并点击「清空已关闭」确认清空生效。

### 场景 2：规则检索、规则集更新与跨页定位（US2）
1. 切换到「规则」页（`/rules`）：
   - 确认规则总条数与首页首屏状态胶囊展示一致，且规则按 1-based 内核顺序展示；
   - 在搜索框输入域名或规则类型，确认原 1-based 序号保持不变；
   - 若配置包含 `rule-provider`，点击单个更新或「全部更新」（确认 `Inline` 项自动跳过），确认全部更新结束后规则集、规则列表与首页计数统一刷新；
   - 点击一条目标为策略组（如 `PROXY` / `节点选择`）的规则行，确认自动跳转到「代理」页、清除阻挡搜索、自动展开目标策略组并滚动高亮 2 秒；
   - 点击一条目标为 `DIRECT` 或 `REJECT` 的规则行，确认留在原页并弹出轻提示。

### 场景 3：内核日志流与应用日志（US3）
1. 切换到「日志」页（`/logs`）：
   - 确认内核日志实时流输出（且不含订阅 token/密钥/密码），调试/信息/警告/错误颜色区分清晰；
   - 切换级别过滤与输入关键词搜索，确认过滤生效；
   - 点击「暂停」后发起新的代理请求，确认列表冻结不滚动；暂停状态下点击「清空」确认清空但保持暂停；点击「继续」后恢复实时展示；
   - 切换「应用日志」，确认可看到之前运行记录尾载内容与本次启动、导入、订阅更新、配置保存、系统代理或自动断连等事件且不含敏感凭据；
   - 点击「打开日志目录」，确认系统文件管理器打开 `<AppData>/logs/` 目录且存在 `myclash.log`。

### 场景 4：链路变更自动清理旧连接（US4）
1. 保持默认 `auto_close_connection` 开启，通过代理发起长连接；
2. 分别切换策略组节点、切换代理模式、启用/停用系统代理、切换配置；
3. 确认应用日志记录自动断连动作，且旧连接被清理进入「已关闭」视图；
4. 在 `verge.yaml` 中写入 `auto_close_connection: false` 并重启：
   - 切节点/切模式/开关系统代理时，观察应用日志无 `CloseAllConnections` 调用且既有连接持续保持。

### 场景 5：连接列管理持久化与快捷复制（US5）
1. 在「连接」页打开「列管理」，取消勾选部分列并上移/下移调整顺序，尝试取消最后 1 列验证界面禁用保护，随后保存并重启应用，验证新列顺序与可见性保持不变；
2. 右键或点击连接行操作菜单执行「复制主机」「复制进程」「复制命中规则」「复制为规则片段」，粘贴验证剪贴板格式及脱敏正确。
