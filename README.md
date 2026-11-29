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

**Go ≥ 1.27.4**（mygo v0.10.0 与 goglass 的硬性要求）。仓库用 `.mise.toml` 固定版本：

```bash
mise install          # 装了 mise 的话，进目录即为 1.27.4
go version            # 应显示 go1.27.4
```

未使用 mise 时，`go.mod` 的 `go 1.27.4` 会让 Go 自动切换到该工具链（`GOTOOLCHAIN=auto`），
首次构建需联网下载。详见 [quickstart](specs/001-core-shell-proxy/quickstart.md#安装-go-1273三选一)。

> **受限环境注意**：若 `go run` / `go build` 报 `open .../go-build/...: operation not permitted`，
> 说明默认构建缓存不可写。`mise` 会按本仓库 `.mise.toml` 的 `[env]` 自动使用 `.tmp/`；
> 未使用 mise 时手动设置：
>
> ```bash
> export GOCACHE="$PWD/.tmp/go-cache"
> export GOLANGCI_LINT_CACHE="$PWD/.tmp/golangci-cache"
> ```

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

代理页是双栏工作台：左栏是组总览，右栏是当前组的节点网格（可切密度、排序
与地区筛选）。窗口窄到放不下两栏时组栏折叠成头部的组选择下拉：

| 900 宽（双栏 3 列） | 760 宽（组栏折叠） |
|---|---|
| ![代理页 900 宽](docs/design-preview/proxies-900.png) | ![代理页 760 宽](docs/design-preview/proxies-760.png) |

表格组件（连接表与规则表）的走查图：

| 浅色 | 深色 |
|---|---|
| ![表格组件](docs/design-preview/tables.png) | ![表格组件深色](docs/design-preview/tables-dark.png) |

设置页（系统与权限：运行模式、提权服务、TUN、代理守卫、网络监视、待处理）：

| 浅色 | 深色 |
|---|---|
| ![设置页](docs/design-preview/settings.png) | ![设置页深色](docs/design-preview/settings-dark.png) |

重新生成预览图（不需要窗口、不需要内核）：

```bash
go run ./tools/preview -out docs/design-preview -page proxies
go run ./tools/preview -out docs/design-preview -page proxies -dark
go run ./tools/preview -out docs/design-preview -page proxies -width 900 -name proxies-900
go run ./tools/preview -out docs/design-preview -page proxies -width 760 -name proxies-760
go run ./tools/preview -out docs/design-preview -page home -dark
go run ./tools/preview -out docs/design-preview -page tables
go run ./tools/preview -out docs/design-preview -page settings
go run ./tools/preview -out docs/design-preview -page settings -dark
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
go run ./tools/buildhelper        # 交叉编译 helper 到 resources/<goos>-<goarch>/bin/
go run ./tools/buildhelper -all   # 五个发布目标
go tool mygo build                # 打包当前平台（必须在 buildhelper 之后，资源才在包里）
```

## 状态

M1（外壳 + 代理 + 系统代理）、M2（配置与内核）、M3（连接/规则/日志观测）与
M4（接管与提权）均已实现，自动化门禁全绿：

- **配置页**：多配置列表、URL/文件导入、切换、拖拽排序、单选/多选删除与空态；
- **订阅**：字段持久化、单条/全部更新、自动更新调度、失败保留旧正文、解锁编辑暂停更新；
- **编辑**：内置 YAML 编辑器（行号/高亮/诊断/格式化）、只读解锁、四类未保存拦截；
- **覆写**：全局/配置级 Merge 与 Script，固定 13 阶段管道，运行时配置只读核对与丢弃键提示；
- **观测**：连接表（虚拟化、列管理与自动断连）、规则页（万级规则、规则集更新）、日志页（双端脱敏、暂停与正倒序）；
- **接管（M4）**：提权服务安装/修复/重装/卸载、服务模式内核托管与自动降级、TUN 开关与回滚、系统代理守卫与网络监视、迁移向导与零残留清理。

脚本在隐藏子进程沙箱中执行（goja，3s/128MiB 上限），详见
[ADR-0002](docs/adr/0002-config-pipeline-and-script-sandbox.md)；服务模式与 TUN
的托管边界、协议与鉴权见 [ADR-0004](docs/adr/0004-service-mode-and-tun.md)。

### 服务模式与 TUN

- **需要什么**：TUN 需要创建虚拟网卡，因此要在设置页安装随应用分发的提权服务
  （macOS LaunchDaemon / Linux systemd / Windows 服务）。安装会请求一次管理员授权，
  可随时卸载；拒绝授权不会留下任何系统改动。
- **运行模式**：可在「进程内」与「服务模式」之间切换。服务模式由 helper 以 root
  托管内核，应用退出/崩溃后内核会被回收；服务不可用时应用自动退回进程内并关闭 TUN。
- **TUN**：只写入白名单字段（`stack`/`device`/`auto-route`/`route-exclude-address`/
  `strict-route`/`auto-detect-interface`/`dns-hijack`/`dns-mode`/`mtu`，Linux 另有
  `auto-redirect`），失败自动回滚；接管状态以 `GET /configs` 与网卡核实为准。
- **守卫与网络监视**：默认每 30 秒比对并重写系统代理（可调 5–300 秒）；切换网络或
  唤醒后 5 秒内重校验。连续失败会停止并提示，不无限重试。
- **包体积**：应用仍为单二进制（复用 `--core` 模式托管内核，不打包第二份 mihomo）；
  helper 约 5.9 MB（`CGO_ENABLED=0`，`-trimpath`），由 `tools/buildhelper` 生成并随应用签名。

开发时如需验证服务/TUN，先运行 `go run ./tools/buildhelper`，再用 `go tool mygo dev`
启动，然后在设置页点击「安装服务」。未安装时探测器会报
`ping: dial unix .../helper.sock: no such file or directory`，属正常状态（界面只展示
「未安装」，不回显这条原始错误）。真机验收清单见
[quickstart](specs/005-service-tun-takeover/quickstart.md) §5。

剩余工作：真机验收（S1–S12）、M5 设置全量、M6 备份/解锁/更新、M7 打磨发布。
