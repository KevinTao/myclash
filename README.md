# MyClash

用 [mygo](https://github.com/egoist/mygo)（Go 原生 UI 桌面框架）重写 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev) 的跨平台代理客户端。

- **界面**：mygo 原生 UI（Go + GPU 绘制），无 WebView、无 HTML/CSS/JS
- **后端**：纯 Go、无 cgo，单二进制
- **内核**：mihomo（进程内嵌入，TUN 场景走提权服务 + sidecar）
- **许可**：GPL-3.0（因链接 mihomo）

## 文档

| 文档 | 内容 |
|---|---|
| [docs/01 功能需求](docs/01-product-requirements.md) | 141 条功能需求 + 16 条非功能需求，91 命令覆盖矩阵 |
| [docs/02 技术架构](docs/02-technical-architecture.md) | 分层、包结构、状态与刷新模型、页面控件映射、内核与提权 |
| [docs/03 开发规则](docs/03-development-rules.md) | 分支/提交/评审、质量门禁、性能预算、安全与发布 |
| [docs/04 代码规范](docs/04-coding-standards.md) | 目录归属、类型与接口、注释强制、原生 UI 规范、静态检查 |
| [项目宪章](.specify/memory/constitution.md) | 六条核心原则（最高约束） |

## 环境要求

**Go ≥ 1.27.3**（mygo 的硬性要求）。仓库用 `.mise.toml` 固定版本：

```bash
mise install          # 装了 mise 的话，进目录即为 1.27.3
go version            # 应显示 go1.27.3
```

未使用 mise 时，`go.mod` 的 `go 1.27.3` 会让 Go 自动切换到该工具链（`GOTOOLCHAIN=auto`），
首次构建需联网下载。详见 [quickstart](specs/001-core-shell-proxy/quickstart.md#安装-go-1273三选一)。

## 参与开发前

```bash
git config core.hooksPath .githooks
git config commit.template .gitmessage
```

提交信息需包含正文（问题 / 方案 / 影响面 / 验证）与 `Refs: <需求编号>`，钩子与 CI 会校验。

## 界面

界面由 mygo 原生 UI 绘制，风格参考 [设计稿](docs/desgin/index.html)
（Apple 风格、毛玻璃卡片）。下面是渲染出来的实际界面，浅色与深色各一张：

| 代理页 | 深色 |
|---|---|
| ![代理页](docs/design-preview/proxies.png) | ![代理页深色](docs/design-preview/proxies-dark.png) |

重新生成预览图（不需要窗口、不需要内核）：

```bash
go run ./tools/preview -out docs/design-preview -page proxies
go run ./tools/preview -out docs/design-preview -page home -dark
```

## 常用命令

```bash
go tool mygo dev         # 启动应用（热重载）
go test ./...            # 单元 + 视图测试
go test -race ./internal/...
go run ./tools/checkdoc -root .   # 注释完整性
golangci-lint run ./...           # 静态检查
go tool mygo build                # 打包当前平台
```

## 状态

功能闭环已打通：导入订阅 → 内嵌内核启动 → 列出节点 → 测速与切换 →
系统代理（端口冲突自动回退）→ 托盘常驻与退出清理。

剩余工作见 [tasks.md](specs/001-core-shell-proxy/tasks.md) 中未勾选的条目：
真机验收（托盘与系统代理），以及后续切片（TUN、提权服务、连接/规则/日志页）。
