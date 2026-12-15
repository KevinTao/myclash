<div align="center">

<img src="resources/icon.png" alt="MyClash Logo" width="88" height="88" />

# MyClash

**纯 Go 原生跨平台代理客户端 · 无 WebView · Liquid Glass 界面 · 内嵌 Mihomo 内核**

[![License: GPL-3.0](https://img.shields.io/badge/License-GPL--3.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](go.mod)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#快速开始与构建)
[![CGO](https://img.shields.io/badge/CGO-0%20(Pure%20Go)-brightgreen)](#技术架构)

</div>

---

## 项目说明

**MyClash** 是一款使用纯 Go（`CGO_ENABLED=0`）与原生 GPU 渲染框架 [mygo](https://github.com/egoist/mygo) 从零构建的跨平台代理客户端，在设计理念与配置格式上兼容 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev)，彻底移除 WebView、Electron 与前端打包栈，以单二进制交付原生桌面体验。

### 核心特性

- **原生高性能单进程**：基于 `mygo` GPU 原生绘制与 `goglass` Liquid Glass 组件库，无 WebView 内存开销，冷启动迅速，支持轻量模式（关闭窗口仅驻留托盘）。
- **太阳系三维动态背景与地球地平线**：八大页面对应太阳系八个天体固定机位，支持 28 条双向空间运镜（56 个方向）与真实三维深度遮挡；开启代理接管后，首页 3D 地球平滑展开为大弧度地平线并实时绘制当前代理航线与节点聚焦；静置后自动复用定格画布，后台零无效着色。
- **完整代理工作台**：
  - **首页仪表盘**：接管方式（关闭 / 系统代理 / TUN）、分流模式、实时速率仪表盘、60 分钟流量柱图、代理链路快速切节点、订阅配额与网络诊断卡片。
  - **代理页**：双栏主从工作台，支持多策略组、紧凑/详细视图、延迟排序、地区筛选、收藏与链式代理可视化编辑。
  - **配置与覆写**：多订阅管理、远程/本地导入、自动更新、内置 YAML 编辑器（行号/语法诊断/格式化），以及固定 13 阶段配置管道与 `goja` JS 脚本沙箱（3s / 128 MiB 隔离）。
  - **实时观测**：虚拟化连接表（搜索/过滤/自定义列/自动断连）、万级规则与规则集更新、双端脱敏日志流。
  - **站点连通检测**：内置 12 项常见流媒体与 AI 服务检测，支持自定义站点、单项/全量测试、首页固定与报告复制。
  - **服务模式与 TUN**：随应用分发的轻量提权服务（`myclash-helper`），支持 macOS LaunchDaemon / Linux systemd / Windows Service，失败自动回滚与降级，内置代理守卫与网络变化监视。
  - **更多能力**：系统托盘快捷面板、WebDAV 备份恢复、中英双语（`locales/`）、全局热键与无障碍「减少动态效果」支持。

---

## 界面示例

> 以下预览图均由 [`tools/preview`](tools/preview/main.go) 使用脱敏示例数据离线渲染生成，不含任何真实订阅、域名或凭据。

### 首页仪表盘（已接管 · 3D 地球地平线）
![首页仪表盘](docs/design-preview/home-dark.png)

### 代理页（双栏策略组与节点网格）
![代理页](docs/design-preview/proxies-dark.png)

### 站点连通检测与设置页
| 站点连通检测（流媒体 / AI / 自定义站点） | 系统设置与提权服务 |
| :---: | :---: |
| ![站点连通检测](docs/design-preview/unlock-dark.png) | ![设置页](docs/design-preview/settings-dark.png) |

<details>
<summary>查看更多页面预览（配置、连接、规则、日志、首页待机态）</summary>

| 配置管理 | 实时连接 |
| :---: | :---: |
| ![配置页](docs/design-preview/profiles-dark.png) | ![连接页](docs/design-preview/connections-dark.png) |

| 分流规则 | 运行日志 |
| :---: | :---: |
| ![规则页](docs/design-preview/rules-dark.png) | ![日志页](docs/design-preview/logs-dark.png) |

**首页待机态（完整地球）**
![首页待机态](docs/design-preview/home-standby-dark.png)

</details>

---

## 项目结构

```text
myclash/
├── main.go                     # 应用入口、主窗口生命周期、单实例与 --core 模式
├── tray.go                     # 系统托盘菜单与快捷面板入口
├── mygo.json                   # mygo 应用打包与元数据配置
├── cmd/
│   └── myclash-helper/         # 跨平台提权辅助服务（用于服务模式与 TUN 网卡托管）
├── internal/
│   ├── app/                    # 应用状态机、用例编排、快照发布与采样调度
│   ├── backup/                 # 本地与 WebDAV 配置备份/恢复
│   ├── config/                 # Clash / Verge 配置模型与保真 YAML 读写
│   ├── core/                   # 进程内与服务模式内核生命周期管理
│   ├── enhance/                # 13 阶段配置增强管道与 goja JS 脚本沙箱
│   ├── errs/                   # 统一错误分类与本地化诊断
│   ├── mihomo/                 # mihomo 内核适配与控制接口封装
│   ├── net/                    # 系统代理、PAC、网络状态监视与测速
│   ├── privilege/              # 提权服务安装/修复/卸载与进程通信鉴权
│   ├── profile/                # 订阅抓取、校验、配额解析与定时更新
│   ├── ui/                     # mygo 原生 UI：外壳、八大页面、太阳系 3D 着色器、弹窗、主题与组件
│   ├── unlock/                 # 流媒体 / AI / 自定义站点连通检测引擎
│   └── updater/                # 应用版本检查与更新
├── locales/                    # 中英双语国际化文案（zh-Hans / en）
├── resources/                  # 应用图标、托盘图标与各平台打包资源目录
├── tools/
│   ├── buildhelper/            # 交叉编译多平台 myclash-helper 工具
│   ├── checkdoc/               # Go 代码注释完整性静态检查工具
│   └── preview/                # 无窗口离线 UI 截图生成器
├── docs/                       # 需求规格、技术架构、开发规则、代码规范、ADR 与界面预览图
├── specs/                      # 按功能迭代归档的设计规格、任务清单与验收记录
├── LICENSE                     # GNU General Public License v3.0
└── THIRD_PARTY_NOTICES.md      # 第三方开源组件与贴图素材许可声明
```

---

## 技术架构

| 层次 | 选型与说明 |
|---|---|
| 语言与运行时 | Go `1.27.4`、`CGO_ENABLED=0` 纯 Go 单二进制 |
| 桌面 UI | [`mygo`](https://github.com/egoist/mygo) v0.10.0（原生窗口/GPU 绘制/托盘/i18n）+ [`goglass`](https://github.com/kevintao/goglass) v0.1.5（Liquid Glass 组件） |
| 代理内核 | [`mihomo`](https://github.com/metacubex/mihomo) v1.19.33（进程内 Go 库直连嵌入；服务模式下通过 `--core` 复用主程序托管） |
| 脚本与配置 | [`goja`](https://github.com/dop251/goja) 子进程隔离沙箱 + `gopkg.in/yaml.v3` 注释保真写回 |
| 系统集成 | [`purego`](https://github.com/ebitengine/purego) 无 cgo 系统调用 + `myclash-helper` 跨平台提权服务 |

详细分层与设计决策见：
- [01 功能需求](docs/01-product-requirements.md) · [02 技术架构](docs/02-technical-architecture.md) · [03 开发规则](docs/03-development-rules.md) · [04 代码规范](docs/04-coding-standards.md)
- [ADR 架构决策记录](docs/adr/) · [项目宪章](.specify/memory/constitution.md)

---

## 快速开始与构建

### 环境要求

- **Go ≥ 1.27.4**（`go.mod` 与 `.mise.toml` 已锁定版本）。
- 如已安装 [mise](https://mise.jdx.dev/)，进入仓库目录执行 `mise install` 即可自动配置环境；否则 Go 会通过 `GOTOOLCHAIN=auto` 自动拉取对应工具链。

### 常用开发命令

```bash
# 启用仓库提交钩子与提交模板（推荐贡献者执行）
git config core.hooksPath .githooks
git config commit.template .gitmessage

# 热重载启动桌面应用
go tool mygo dev

# 运行单元与无窗口视图测试
go test ./...
go test -race ./internal/...

# 代码规范与静态检查
go vet ./...
go run ./tools/checkdoc -root .
golangci-lint run ./...

# 编译提权服务并打包当前平台安装包（必须先 buildhelper 再 mygo build）
go run ./tools/buildhelper          # 当前平台；追加 -all 编译五平台发布目标
go tool mygo build

# 重新生成脱敏界面预览图（无需启动窗口与内核）
go run ./tools/preview -out docs/design-preview -page home
go run ./tools/preview -out docs/design-preview -page proxies
```

### 服务模式与 TUN 说明

- 开启 TUN 需要创建虚拟网卡，可在「设置 → 系统与权限」中一键安装随应用分发的提权服务（macOS LaunchDaemon / Linux systemd / Windows Service），随时可无残留卸载。
- 仅修改白名单内的 TUN 配置字段，失败自动回滚；服务不可用时应用自动降级回进程内模式。
- 代理守卫默认每 30 秒核验系统代理状态并在切换网络或系统唤醒后自动复检。

---

## 开源声明与免责声明

1. **开源协议**：本项目基于 **GNU General Public License v3.0（GPL-3.0）** 开源，完整条款见 [LICENSE](LICENSE)。任何分发、修改或基于本项目衍生发布的作品均须遵守 GPL-3.0 协议要求。
2. **第三方组件与素材许可**：本项目包含的直接/传递开源依赖及行星/地球贴图素材来源与许可清单详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)：
   - 地球地表、云层与夜景灯光贴图源自 **NASA Earth Observatory**（Blue Marble: Next Generation / Black Marble）。
   - 太阳、月球及六大行星 2K 贴图源自 **Solar System Scope / INOVE**，采用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 许可。
3. **合规与免责声明**：本项目仅为开源网络代理客户端软件，**不提供、不内置、不推荐任何代理节点或订阅服务**。请严格遵守所在国家与地区的法律法规，仅将本软件用于合法合规的网络开发、测试与科研用途；因不当使用产生的一切后果由使用者自行承担。

---

## 致谢

MyClash 的实现离不开以下优秀开源项目与公开科学数据团队的贡献，谨致以诚挚感谢：

- **[mihomo (Clash Meta)](https://github.com/MetaCubeX/mihomo)** — 强大且活跃的开源代理内核。
- **[Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev)** — 提供了成熟的产品体验参考与配置生态约定。
- **[mygo](https://github.com/egoist/mygo)** — 纯 Go 跨平台原生 GPU UI 桌面框架。
- **[goglass](https://github.com/kevintao/goglass)** — 精致的 Liquid Glass 原生界面组件库。
- **[goja](https://github.com/dop251/goja)** & **[purego](https://github.com/ebitengine/purego)** — 纯 Go JavaScript 引擎与无 cgo 动态库调用能力。
- **[NASA Earth Observatory](https://earthobservatory.nasa.gov/)** & **[Solar System Scope / INOVE](https://www.solarsystemscope.com/textures/)** — 高精度地球与太阳系天体贴图素材。
