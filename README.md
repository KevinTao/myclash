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

表格组件（连接表与规则表）的走查图：

| 浅色 | 深色 |
|---|---|
| ![表格组件](docs/design-preview/tables.png) | ![表格组件深色](docs/design-preview/tables-dark.png) |

重新生成预览图（不需要窗口、不需要内核）：

```bash
go run ./tools/preview -out docs/design-preview -page proxies
go run ./tools/preview -out docs/design-preview -page home -dark
go run ./tools/preview -out docs/design-preview -page tables
```

列表与表格共用一套 Liquid Glass 面板：

- [`internal/ui/widget/list.go`](internal/ui/widget/list.go)：通用列表，
  配置页与代理页已经迁移过来，保留多选、拖拽排序、右键菜单、分组与测速；
- [`internal/ui/widget/table.go`](internal/ui/widget/table.go)：表格，
  固定表头 + 列 + 虚拟化数据行，表体文本、等宽内容与规则类型徽标分别由
  `TableText` / `TableMono` / `TableBadge` 统一。

两者都按内容取高，超过父容器剩余高度才滚动；系统开启「减少透明度」时
退回不透明卡片。设计对照与约定见 [`docs/ui/list.md`](docs/ui/list.md)、
[`docs/ui/table.md`](docs/ui/table.md)。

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

001 基础闭环与 002 配置管理均已打通：

- **配置页**：多配置列表、URL/文件导入、切换、拖拽排序、单选/多选删除与空态；
- **订阅**：字段持久化、单条/全部更新、自动更新调度、失败保留旧正文、解锁编辑暂停更新；
- **编辑**：内置 YAML 编辑器（行号/高亮/诊断/格式化）、只读解锁、四类未保存拦截；
- **覆写**：全局/配置级 Merge 与 Script，固定 13 阶段管道，运行时配置只读核对与丢弃键提示；
- **订阅信息**：本地/远程图标缓存、用量与到期展示、打开订阅主页；
- **运行时**：`clash-verge.yaml` 落盘，与传给内核的字节完全一致。

脚本在隐藏子进程沙箱中执行（goja，3s/128MiB 上限），详见
[ADR-0002](docs/adr/0002-config-pipeline-and-script-sandbox.md)。

剩余工作：真机验收托盘与系统代理，以及后续切片（TUN、提权服务、连接/规则/日志页）。
