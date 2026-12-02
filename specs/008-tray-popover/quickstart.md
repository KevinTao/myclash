# Quickstart & Validation Guide: 托盘快捷代理面板（008-tray-popover）

**Feature**: `specs/008-tray-popover/spec.md`  
**Contract**: [popover-ui-contract.md](./contracts/popover-ui-contract.md)  
**Data Model**: [data-model.md](./data-model.md)

## 前置条件

- Go `1.27.4`（与 `go.mod` 一致）
- 仓库内已配置 `locales` 代码生成工具与 `golangci-lint`

## 1. 自动化验证命令

在仓库根目录执行以下验证，确认配置归一化、设置页联动、托盘弹层视图与三平台构建全部通过：

```bash
# 1. 多语言目录重新生成与一致性检查（修改 locales/*.json 后）
go generate ./locales/...

# 2. 单元测试与视图测试（含竞态检测）
go test -race ./internal/config/verge/... ./internal/app/... ./internal/ui/...

# 3. 静态检查与 Lint
go vet ./...
golangci-lint run ./...

# 4. 三平台纯 Go 交叉构建（CGO_ENABLED=0）
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build .
```

## 2. 关键自动化测试场景对照

- **配置默认与归一化**（`internal/config/verge/model_test.go`）：验证 `Default().TrayClick == TrayPopover`，非法值归一化回退到 `TrayPopover`，4 个合法值均原样保留。
- **设置页联动**（`internal/ui/page_settings_general_test.go`）：验证「托盘左键点击」包含「快捷面板」选项，点击切换后 `verge.Config.TrayClick` 立即更新。
- **弹层视图测试**（`internal/ui/popover_test.go`，基于 `ui.Tester` 无窗口测试）：
  - 主窗口设置为浅色主题时，验证 `QuickPanel` 仍强制应用深空主题且不触发地球绘制；
  - 验证运行状态、实时速率/折线图（含未就绪占位态）、系统代理开关、TUN 开关（含失败内联错误）、分流模式切换（规则/全局/直连）；
  - 验证策略组切换、大量节点可滚动展示、点击手动组节点保持面板打开并触发 `SelectProxy`、只读组不可手动切换；
  - 验证切换到 `global` 模式时存在 `GLOBAL` 组自动定位、不存在时保持原组不变；`direct` 模式显示直连提示；
  - 验证点击「打开主窗口」触发收起回调并唤起主窗口。

## 3. 手工桌面端验证步骤（macOS / Windows）

1. 启动应用，将主窗口切换为**浅色主题**后关闭/隐藏主窗口。
2. **左键点击托盘图标**：确认面板在图标正下方弹出（< 150ms），呈现深空主题玻璃风格且无旋转星球，显示运行状态、实时速率与迷你折线图。
3. **测试开关与模式**：在面板内开启/关闭系统代理与 TUN（无提权服务时验证内联错误提示且开关回退）、切换规则/全局/直连模式，打开主窗口确认状态一致。
4. **测试切组与切节点**：切换不同策略组，滚动节点列表并点击新节点，确认面板保持打开、新节点立即高亮、实际代理出口切换。
5. **测试收起与右键**：分别用「再点托盘左键」「点击桌面空白处」「按 Esc」「点击打开主窗口」验证面板收起；右键点击托盘图标确认原有菜单完整可用。
6. **测试设置切换**：在主窗口「设置 → 基础 → 托盘左键点击」依次切换为「显示主窗口」「弹出托盘菜单」「不执行操作」「快捷面板」，每次左键点击托盘图标确认立即生效。
