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

## 状态

需求与架构已完成，代码尚未开始。下一步：按 [docs/02 §12](docs/02-technical-architecture.md) 的 M0/M1 里程碑建立骨架并实现垂直切片。
