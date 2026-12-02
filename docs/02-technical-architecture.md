# MyClash 技术架构（mygo 原生 UI + Go 内核）

| 项 | 内容 |
|---|---|
| 文档编号 | MYCLASH-ARCH-001 |
| 版本 | **v0.2**（v0.1 的「保留 React 前端」方案作废，见 §0.1） |
| 状态 | Draft，待评审 |
| 输入 | `docs/01-product-requirements.md` v0.2 |
| 现状基线 | clash-verge-rev v2.6.0 @ `389dddf5`（Tauri 2.12 + Rust + React 19） |
| 目标基线 | mygo v0.10.0（Go 1.27.4，纯 Go 无 cgo，MIT） |
| 内核 | mihomo `github.com/metacubex/mihomo` v1.19.33（GPL-3.0），已验证可进程内嵌入 |

---

## 0. 结论摘要

### 0.1 v0.1 → v0.2 的更正

| 项 | v0.1（错误） | v0.2（确定） |
|---|---|---|
| UI 形态 | 保留 React 19 + MUI + Vite 网页前端 | **用 mygo 原生 UI（package `ui`）整体重写** |
| UI 与后端通信 | `mygo.Bind` + 生成 TS 客户端（跨进程桥） | **无桥、无 IPC**：视图与业务同进程，直接读 Go 状态 |
| 前端构建链 | Vite + pnpm + TypeScript + vitest | **无前端构建链**：纯 `go build`，可选 `mygo.json` |
| 主题定制 | 复用 MUI 主题 + CSS 注入 | mygo `ui.Theme`（色板/字体/间距/圆角/滚动条），CSS 注入不再可能 |
| 运行时依赖 | WebKitGTK / WebView2 | 不再需要（仅「内置 Web 面板」功能需要） |

### 0.2 方案要点

1. **UI 全部用 Go 写**：8 个页面、约 40 个对话框/面板，用 `ui` 的行列/网格布局 + 原生控件实现；`ui.Router` 管路由与历史，goglass Lens 模块标签栏做页面导航。
2. **状态即视图**：`ui.View(fn)` 每帧由 Go 状态重建，画布只在 `Invalidate`/`Update`/输入/动画时重绘（`docs/ui/performance.md:24-30`）；后台 goroutine 通过 `Window.Update` / `RunOnMain` + `Invalidate` 推状态，**没有事件总线、没有序列化、没有跨桥开销**。
3. **壳层用 mygo**：窗口、托盘（含速度标题与动态菜单）、全局热键、单实例、深链、自启、通知、轻量模式、自动更新。
4. **内核默认进程内嵌入**：实测 `CGO_ENABLED=0` 可编译，49MB 产物，`executor.ParseWithBytes` + `route.ReCreateServer` 可跑通 REST；TUN 需 root，故保留「服务 + sidecar」路径。
5. **三项自研系统能力**：系统代理写入、提权守护进程、代理守卫（mygo 不提供，Clash Verge 靠 Rust 生态）。
6. **可测性大幅提升**：`ui.NewTester` 可在无窗口环境下渲染帧、点击、输入、断言（`docs/ui/testing.md:1-30`），替代原 vitest + Testing Library。
7. **代价**：UI 工作量显著上升（原可复用 React 资产变为全量重写），工期从 12–16 周调整为 **18–22 周（单人）/ 11–13 周（双人并行）**，见 §12。

---

## 1. 现状架构剖析（Clash Verge Rev）

> 本节的目的是提取「必须保留的业务语义」，而不是「必须保留的技术栈」。UI 层整体替换，但进程模型、配置管道、内核集成、系统集成的**行为契约**要一致。

### 1.1 进程与线程模型

```
┌──────────────────────────────────────────────────────────────┐
│ Clash Verge 主进程 (Tauri, Rust)                              │
│                                                              │
│  ┌────────────────┐   IPC (tauri::invoke)   ┌──────────────┐ │
│  │ WebView (React)│ ──────────────────────> │ #[tauri::command] │
│  │  MUI + SWR     │ <────────────────────── │  91 个命令     │ │
│  └────────────────┘   events (verge://*)    └──────┬───────┘ │
│                                                    │         │
│                     tokio 多线程 runtime           │         │
│                                                    ▼         │
│                                        Config/Handle 全局单例 │
└───────────────┬──────────────────────────────┬───────────────┘
                │ 本机 HTTP 通道(warp)          │ 子进程
                ▼                              ▼
      ┌───────────────────┐          ┌────────────────────┐
      │ /commands/visible  │          │ verge-mihomo (sidecar)│
      │ /commands/scheme   │          │ 或 由 Service 托管    │
      │ /commands/pac      │          │ external-controller   │
      └───────────────────┘          │ = unix socket / pipe  │
                                     └────────────────────┘
                                                ▲
                              ┌─────────────────┴──────────────┐
                              │ clash-verge-service (root 守护) │
                              └────────────────────────────────┘
```

关键事实（保留为本项目的语义基准）：

- 入口流程：单实例检查 → 平台 workaround → 插件注册 → `setup()`（工作目录/日志 → 自启 → 深链 → 窗口状态 → 异步/同步启动）→ 事件循环（`src-tauri/src/lib.rs:155-240`）。
- 退出三级：`ExitRequested`（拦截、清理、真退出）/ `Exit`（会话结束兜底）/ `CloseRequested`（隐藏到托盘）（`lib.rs:386-434`）。
- 8 个前端事件：`refresh-clash-config`、`refresh-verge-config`、`refresh-profiles`、`refresh-proxy-config`、`notice-message`、`timer-updated`、`run-state-changed`、`pending-failures-changed`（`core/notify/notification.rs:383-411`）。
- 91 个命令（`src-tauri/src/ipc.rs:6-98`），由 `tauri-specta` 生成 `bindings.ts`。

> **对 v0.2 的意义**：命令与事件是「业务能力清单」，在原生 UI 里它们变成**普通 Go 方法 + 状态字段**，但功能集合必须一一覆盖（附录 A）。

### 1.2 内核集成

- 独立进程 sidecar（`tauri.conf.json:17`），前端通过 `local socket` 访问（`lib.rs:64-69`）。
- 运行模式 `RunningMode { Service, Sidecar, NotRunning }`（`core/manager/mod.rs:61-65`）；服务不可用自动降级并通知。
- 内核 CORS 放行 Tauri 来源与 yacd/metacubexd（`config/clash.rs:96-109`）；`unified-delay` 默认开（`config/clash.rs:112`）。
- 生命周期/就绪等待/健康探测在 `core/manager/lifecycle.rs`、`core/runstate/*`。

### 1.3 配置管道（业务核心，必须原样保留）

`enhance/mod.rs:801-899` 的固定顺序：

```
原始 YAML → 可视化编辑产物(seq) → 默认配置合并 → 内置脚本 → TUN → DNS 覆写
→ 记录权威字段 → 全局 merge → 全局 script → 本配置 merge → 本配置 script
→ 恢复权威字段(告知丢弃键) → bind-address 规范化 → 清理空组 → 排序 → 写运行配置 → 热重载
```

配套：YAML 深合并、goja/boa JS 脚本、生效前校验 + 回滚、300ms 防抖（`constants.rs:27`）、写锁串行化。

### 1.4 系统集成（能力清单）

| 能力 | 上游实现 | 语义要求 |
|---|---|---|
| 系统代理 | `sysproxy` crate + `core/proxy_control.rs` | 写/清/读 + 守卫循环 + 失败分类 |
| PAC | warp `/commands/pac`，替换 `%mixed-port%`（`utils/server.rs:197-218`） | 仅本机可读，端口变化即更新 |
| TUN | 写内核配置，需 root（`feat/tun.rs:20-40`） | 服务缺失时自动关闭并通知 |
| 提权服务 | `clash-verge-service-ipc` v2.7.7 | 安装/卸载/重装/修复/降级 sidecar |
| 单实例 | warp + 随机 token + instance record（`utils/server.rs:49-160`） | 第二实例转交深链后退出 |
| 深链 | `tauri-plugin-deep-link` + `resolve_scheme` | `clash://install-config?url=` |
| 托盘 | tauri tray + 自研菜单（`core/tray/menu_def.rs`） | 模式单选、组子菜单、状态勾选、速度标题 |
| 轻量模式 | 销毁主窗口、保留内核（`core/lightweight.rs:150-190`） | 托盘恢复 |
| 更新 | tauri updater（minisign + GitHub + 镜像） | 可取消、经代理重试 |

---

## 2. 目标架构总览

### 2.1 分层

```
┌──────────────────────────────────────────────────────────────────────┐
│ 表现层 package ui（Go，GPU 绘制）                                     │
│  Router(8 页) · goglass tabs · 对话框 · Toast · Toolbar · 主题 · i18n │
│  每个页面 = 一个 Go 函数：func (a *App) viewProxies(c *ui.Context)     │
└───────────────────────────────┬──────────────────────────────────────┘
                                │ 同进程直接调用（无 IPC / 无序列化）
┌───────────────────────────────▼──────────────────────────────────────┐
│ 应用层 internal/app（状态与用例）                                     │
│  App{ snap Snapshot; win *mygo.Window; ... }                          │
│  Usecase: 切节点 / 切模式 / 导入订阅 / 开关代理 / 装服务 / 测速 …      │
│  Publisher: 主线程合并推送（Window.Update + Invalidate）               │
└───────────────────────────────┬──────────────────────────────────────┘
┌───────────────────────────────▼──────────────────────────────────────┐
│ 领域层 internal/*                                                     │
│  config(verge/profiles/runtime/dns) · enhance(管道) · core(manager/   │
│  runstate/timer/tray/hotkey/logger) · mihomo(client/embed/sidecar) ·  │
│  net(sysproxy/pac/ports/guard) · privilege(service) · backup ·         │
│  profile · unlock · updater                                           │
└───────────────────────────────┬──────────────────────────────────────┘
┌───────────────────────────────▼──────────────────────────────────────┐
│ 内核层 mihomo（进程内 或 sidecar，统一 Engine 接口）                   │
└──────────────────────────────────────────────────────────────────────┘
┌──────────────────────────────────────────────────────────────────────┐
│ 系统层 mygo（窗口/托盘/热键/深链/单实例/通知/更新）+ 自研系统代理/       │
│ 提权服务/TUN                                                          │
└──────────────────────────────────────────────────────────────────────┘
```

**与 v0.1 的本质差别**：中间那条 IPC 线消失了。UI 与业务在同一地址空间，`App` 结构体既是状态持有者也是用例入口，视图函数直接读它。

### 2.2 运行时拓扑

```
主线程（mygo 事件循环）
 ├── 视图函数（每帧重建，只读 Snapshot，禁止 I/O）
 ├── 输入处理（点击/键盘/滚动/拖拽）
 ├── 托盘菜单回调
 └── 定时器（c.After / AfterFunc）

后台 goroutine
 ├── mihomo WS：logs / traffic / memory / connections 轮询
 ├── 订阅更新定时器、自动测速、自动备份、日志清理
 ├── 代理守卫循环
 ├── 提权服务客户端（状态订阅）
 └── 内核进程监管（sidecar 模式）
        │
        └── 结果 → mygo.RunOnMain(比较) → win.Invalidate()  （合并到下一帧）
           或 → win.Update(func(){ 改状态 })（需要主线程改状态时）
```

规则（来自 mygo 的线程模型，`AGENTS.md:32-34`、`docs/ui/views.md:183-215`）：

- 视图只在主线程跑，读状态无需加锁；**跨 goroutine 改 UI 状态必须经 `Window.Update` 或 `RunOnMain`**。
- 视图里禁止：网络、文件 I/O、大数组排序、复杂字符串格式化、加锁。这些都在 publisher 里预计算成 ViewModel。
- 帧只在需要时绘制：改状态后调 `Invalidate`；不要每帧无条件刷新。

---

## 3. 技术选型与替代映射

### 3.1 整体替代表

| 领域 | Clash Verge | MyClash（v0.2） | 说明 |
|---|---|---|---|
| 应用外壳 | Tauri 2.12（Rust） | **mygo v0.8.3（Go）** | MIT、纯 Go、无 cgo |
| UI 技术 | React 19 + MUI 9 + emotion | **`ui` 原生控件 + 布局** | 无 HTML/CSS/JS |
| 路由 | react-router 8 | `ui.Router`（页面 + 历史 + `{param}` 匹配） | `docs/ui/navigation.md:1-40` |
| 顶部导航 | MUI Tabs | goglass `tabs`（Lens 托盘 + 滑动滑块，图标 + 文字） | 选中档由路由派生，与页面标题联动 |
| 状态管理 | Zustand/Context + SWR | **App 结构体 + Snapshot** | 单进程，无需缓存层 |
| 数据获取 | SWR（重验证/去重） | 用例方法 + 主动 push | 无网络往返 |
| 图表 | 自研 canvas/echarts 类 | `ui.Chart`（线/面积/柱/堆叠/环 + 实时数据） | `docs/ui/chart.md:185-222` |
| 大表格 | MUI DataGrid + tanstack-virtual | `ui.Table`（只建可见行、列排序/调宽/拖动） | `docs/ui/table.md:1-30` |
| 大列表 | 虚拟滚动 | `ui.List`（任意行数，只建可见） | `docs/ui/list.md:1-20` |
| 树/大纲 | 自研 | `ui.Tree` / `ui.Outline` | 规则提供者、DNS 分组 |
| 代码编辑器 | Monaco + monaco-yaml | `ui/editor`（Go 写；支持 YAML 高亮、折叠、补全、诊断、大文件） | `ui/editor`、`docs/ui/code-editor.md:241-285` |
| Diff | 自研 | `ui/editor` 的 Diff viewer | 备份对比、配置对比 |
| Markdown | react-markdown + rehype | `ui/markdown` | 更新日志、帮助 |
| 图标 | MUI icons + SVG sprite | `ui.Icon`（SVG，随文字着色）+ 内置图标集 | 需从 MUI 图标迁移为 SVG 资源 |
| 拖拽排序 | dnd-kit | `ui.List` 行重排、`ui.Drag` | `docs/ui/list.md:282-300` |
| 弹窗 | MUI Dialog/Modal | `ui.Dialog`、`ui.AlertDialog`、`ui.Popover` | |
| 通知 | 自研 toast | `ui.Toast` + 容器定位（四角） | `docs/ui/toast.md:79-83` |
| 表单 | react-hook-form + MUI | `ui.Form` + 输入控件 + 自研校验 | |
| 主题 | MUI theme + CSS 变量 | **`ui.Theme`**（色板/字体/间距/圆角/滚动条/焦点环） | `ui/theme.go:10-80` |
| i18n | i18next（嵌套 JSON，14 语言） | **mygo i18n**（ARB/ICU，扁平键，类型化 Go 函数） | `docs/i18n.md:25-90` |
| 本地存储 | localStorage | Go 侧 `ui_state.json` | 无浏览器存储 |
| 前端测试 | vitest + RTL | **`ui.NewTester`**（无窗口渲染 + 点击/输入/断言） | `docs/ui/testing.md:1-30` |
| 视觉调试 | 浏览器 DevTools | `ui.Inspector`（F12 打开：元素树、盒模型、样式、帧耗时） | `docs/ui/inspector.md` |
| 异步 | tokio | goroutine + channel + context | |
| HTTP | reqwest | `net/http` + `netproxy.Transport()` | 自动遵循系统代理 |
| YAML | serde_yaml_ng | `gopkg.in/yaml.v3`（Node 保真） | 保注释与键序 |
| JS 脚本 | boa_engine | `github.com/dop251/goja` | 纯 Go |
| 系统代理 | sysproxy-rs | **自研** `internal/net/sysproxy` | 三平台 |
| 提权服务 | clash-verge-service（Rust） | **自研 Go helper + 自定义 IPC** | §5.6 |
| 内核 | sidecar 进程 | 进程内嵌入（默认）/ sidecar（TUN、崩溃隔离） | §5.5 |
| 单实例/深链/自启/托盘/热键/更新 | 各 Tauri 插件 | mygo 原生 API | 直接可用 |

### 3.2 UI 组件的具体映射（MUI → ui）

| 界面元素 | MUI/React | mygo `ui` |
|---|---|---|
| 主容器 | `Box` | `ui.Row/Column/Grid` |
| 窗口材质 | Tauri 透明窗口 + CSS 模糊 | `mygo.VibrancyUnderWindow` + 低透明度叠色 | macOS / Windows 11 磨砂玻璃；其他平台回退不透明 |
| 顶部标签栏 | `Tabs` | goglass `tabs`（Lens 面色，行为来自 `ui.TabsBase`） |
| 顶部工具栏 | `AppBar` + `Toolbar` | `ui.Toolbar` / `ui.Row` |
| 标签页 | `Tabs` | `ui.Tabs` |
| 按钮 | `Button` / `IconButton` | `ui.Button` / `ui.PrimaryButton` / 图标按钮 |
| 分段选择 | `ToggleButtonGroup` | `ui.Segmented` / `ui.Toggle` |
| 开关 | `Switch` | `ui.Switch` |
| 复选 | `Checkbox` | `ui.Checkbox` |
| 单选 | `RadioGroup` | `ui.Radio` |
| 下拉 | `Select` / `Autocomplete` | `ui.Select` / `ui.Combobox` / `ui.Autocomplete` |
| 输入框 | `TextField` | `ui.Input` / `ui.TextArea` / `ui.NumberInput` |
| 搜索 | `TextField + SearchIcon` | `ui.SearchField`（Esc 清空） |
| 标签输入（绕过列表/DNS） | `Chip` 数组 | `ui.TokenField` |
| 滑杆 | `Slider` | `ui.Slider` / `ui.RangeSlider` |
| 进度 | `LinearProgress` / `CircularProgress` | `ui.Progress` / `ui.Spinner` |
| 徽标 | `Chip` / `Badge` | `ui.Badge` |
| 状态条 | 自研 | `ui.Meter`（按等级着色） |
| 卡片 | `Card` + `Paper` | `ui.Column` + 主题 Surface + `ui.Styling` 圆角/阴影 |
| 手风琴（设置分组） | `Accordion` | `ui.Accordion` |
| 折叠面板 | `Collapse` | `ui.Collapsible` |
| 分割面板（设置左树右内容） | `Grid` | `ui.Split` |
| 悬浮提示 | `Tooltip` | `ui.Tooltip` |
| 右键菜单 | `Menu` | `ui.ContextMenu`（系统菜单或自绘） |
| 下拉菜单按钮 | `Menu` + `Button` | `ui.MenuButton` / `ui.SplitButton` |
| 面包屑 | `Breadcrumbs` | `ui.Breadcrumbs` |
| 日期/时间（订阅到期） | `DatePicker` | `ui.DateInput` / `ui.TimeInput` |
| 颜色选择（主题色） | `ColorPicker` | `ui.ColorPicker` |
| 图标 | `@mui/icons-material` | `ui.Icon(svg)` + 资源目录 |
| 图片/头像（订阅图标） | `Avatar` / `img` | `ui.Avatar` / `ui.Image` |
| 骨架屏 | `Skeleton` | `ui.Progress`/占位块（自绘） |
| 虚拟列表 | `react-virtual` | `ui.List` / `ui.Table` / `ui.Outline` |
| 树 | 自研 | `ui.Tree` |
| 复制粘贴 | `navigator.clipboard` | `mygo.Clipboard` |
| 文件选择 | Tauri dialog | `mygo.Dialog.Open/Save` |
| 打开链接 | opener | `mygo` shell open |
| 内嵌 Web 面板 | iframe（不可用） | `ui.WebView`（原生窗口内嵌系统 WebView） |

> 结论：MUI 侧用到的控件，`ui` 基本都有对应实现，**不需要自研控件库**；主要缺口是「CSS 注入」与「Monaco 的 YAML Schema 提示」，见 §10。

---

## 4. Go 包结构

```
myclash/
├── main.go                      # 组装：App 构造 → 窗口 → 托盘 → 热键 → Run
├── mygo.json                    # 应用元信息（urlSchemes/updates/resources/bundle）
├── go.mod                       # go 1.27.3 + tool mygo
├── resources/                   # 图标、helper 二进制、Geo 数据、内置脚本、图标 SVG
├── locales/                     # ARB/ICU 目录（14 语言）+ 生成的 Go 包
├── internal/
│   ├── app/                     # ★ 应用层：状态、用例、发布器
│   │   ├── app.go               # App 结构体、构造、writeMu 串行写、外部 Seam 注入
│   │   ├── snapshot.go          # 视图状态（Snapshot/ViewModel）
│   │   ├── snapshot_profiles.go # 配置页/编辑器/覆写/运行时/通知视图
│   │   ├── snapshot_observability.go # 连接/规则/日志观测 ViewModel
│   │   ├── publish.go           # 合并推送：RunOnMain + Invalidate
│   │   ├── usecase_runtime.go   # 内核重启 RestartKernel 与就绪联动
│   │   ├── usecase_connections.go # 500ms 激活单飞采样、归档、列偏好、复制、自动断连
│   │   ├── usecase_rules.go     # 规则/规则集刷新、跨页定位解析
│   │   ├── usecase_logs.go      # 内核流重连、双端脱敏、5000 错保缓冲、200ms 批推送
│   │   ├── usecase_profile*.go  # 配置列表、订阅字段、正文编辑、更新
│   │   ├── scheduler.go         # 自动更新 ticker、single-flight、启动补更新
│   │   └── lifecycle.go         # 启动顺序、退出清理、单实例、深链分发
│   ├── ui/                      # ★ 表现层
│   │   ├── shell.go             # 窗口骨架：顶栏 + goglass 模块标签栏 + 内容区 + 覆盖层
│   │   ├── shell_observability.go # 观测三页路由分发、跨页定位与列弹窗挂载
│   │   ├── router.go            # 路由表、页面标题、返回栈
│   │   ├── theme/               # 设计令牌：浅/深色板、玻璃半透明变体、尺寸
│   │   ├── page_home.go         # 首页（出口概览 + 快捷控制 + 流量双图 + 规则计数胶囊）
│   │   ├── page_proxies.go      # 代理页（支持跨页定位展开滚动与 2s 高亮）
│   │   ├── page_profiles.go     # 配置页
│   │   ├── page_connections.go  # 连接页（虚拟表 + 4 统计卡 + 视图切换 + 清空）
│   │   ├── page_connections_actions.go # 连接行动作菜单：复制/标准规则片段/定位策略组
│   │   ├── page_rules.go        # 规则页（万级规则表 + 规则集更新 + 定位）
│   │   ├── page_logs.go         # 日志页（内核流/应用日志 + 暂停/正倒序/打开目录）
│   │   ├── page_unlock.go       # 解锁检测页
│   │   ├── page_settings.go     # 设置页（左树 + 分组表单）
│   │   ├── widget/              # 复用控件：卡片、胶囊、环形进度、流量图、表格、空态
│   │   ├── dialog/              # 全部对话框（导入、列管理以及后续设置弹窗）
│   │   └── icons/               # 线性图标（SVG 路径）
│   ├── config/                  # verge / profiles / uistate / runtime / dns / store(原子写)
│   │   ├── profiles/            # 索引 yaml.Node 补丁、订阅字段、迁移、文件路径
│   │   └── uistate/             # ui_state.json 原子读写、连接 13 列显隐排序偏好（保留未知键）
│   ├── profile/                 # 订阅获取、元数据、更新、图标缓存
│   ├── enhance/                 # 配置管道：13 阶段、yaml.Node 保真、脚本子进程沙箱
│   │   ├── pipeline.go          # 阶段编排与错误定位（阶段 + 行号）
│   │   ├── stage_defaults.go    # 默认值/TUN/DNS/权威回填/归一化/清理
│   │   ├── script.go            # 父进程：3s 超时、RSS 看门狗、错误分类
│   │   └── sandbox*.go          # 隐藏子命令、goja、三平台 RSS 读取
│   ├── core/                    # manager / runstate / timer / tray / hotkey / logger
│   │   └── logger/              # 全链路 4 类隐私脱敏、5MiB 轮转、尾载与 5000 错保 AppRing
│   ├── mihomo/                  # client(REST+流式日志) / embed / corehost / sidecar / Engine 接口
│   │   ├── corehost/            # --core 模式：以 root 跑内核 + stdin reload/shutdown + core.log
│   │   └── sidecar/             # 服务模式内核引擎（实现 app.kernelEngine，经 privilege/client 调用）
│   ├── net/                     # sysproxy / pac / ports / guard
│   │   └── guard/               # 系统代理守卫周期与网络/唤醒事件防抖
│   ├── privilege/               # proto / client / server / install
│   │   ├── proto/               # 20 字节帧 + 8 个白名单 op 的请求/响应
│   │   ├── client/              # 拨号、握手、按 id 复用、分级超时、断线重连
│   │   ├── server/              # 对端 UID/SID 鉴权、路径白名单、内核监督与孤儿回收
│   │   └── install/             # 提权安装/卸载/修复与注册项探测（平台实现成对出现）
│   ├── singleinstance/          # 唤醒通道（如需自建 PAC 之外的 HTTP）
│   ├── profile/ backup/ unlock/ updater/ i18n/
├── cmd/myclash-helper/          # 提权服务二进制（由 mygo build 打包并签名）
└── testdata/                    # 配置样例、快照测试基线
```

依赖方向（严格单向）：

```
ui → app → (config, enhance, core, mihomo, net, privilege, backup, profile, unlock)
app → ui 仅通过「状态结构体」交互，ui 不反向调用 app 的内部字段
```

**托管相关子包的边界（M4 新增，F-5 已登记）**：

| 子包 | 职责 | 允许的依赖 | 禁止 |
|---|---|---|---|
| `internal/mihomo/corehost` | `--core` 进程：解析参数、启动内核、stdin `reload`/`shutdown`、EOF 退出、日志脱敏落 `core.log` | `mihomo/embed`、`core/logger` | 任何 `app`/`ui`/`privilege` 依赖 |
| `internal/mihomo/sidecar` | 服务模式内核引擎，实现 `app.kernelEngine`（Start/Stop/SetMode/Mode） | `privilege/client`、`mihomo/client` | 直接执行系统命令、直接读写 `install.json` |
| `internal/net/guard` | 守卫周期比对与重写、网络/唤醒事件合并防抖 | `net/sysproxy`、`app` 通过注入回调 | 在视图里探测、直接弹通知 |
| `internal/net/pac` | 本地 `127.0.0.1` PAC HTTP 服务（动态替换 `%mixed-port%`，关闭返回 503） | 仅标准库 | 监听非回环地址、依赖 `app`/`ui` |
| `internal/config/dns` | 独立 DNS 覆写（`dns_config.yaml`）模型校验与原子读写 | `config/store`、yaml | 依赖 `app`/`ui`/`enhance` |
| `internal/privilege/*` | 协议、客户端、服务端、安装器与状态探测 | 标准库、`x/sys`、`config/store` | `app`、`ui`、`enhance` |

**为什么把 `app` 与 `ui` 分开**：`ui` 要能在 `ui.Tester` 里独立渲染（测试不需要真实内核），输入是纯 Snapshot；`app` 负责把内核/文件/系统事件变成 Snapshot。这条边界让 80% 的 UI 逻辑可用无窗口测试覆盖。

---

## 5. 关键子系统设计

### 5.1 原生 UI 架构

#### 5.1.1 视图与状态

```go
// App 是应用状态与用例的唯一入口。
type App struct {
    win    *mygo.Window
    router *ui.Router

    mu   sync.RWMutex   // 仅保护被后台 goroutine 写入的字段
    snap Snapshot       // 视图读取的快照（publisher 在主线程替换）

    core   *core.Manager
    cfg    *config.Store
    mihomo mihomo.Engine
    proxy  sysproxy.Manager
    // ...
}

// Snapshot 是视图需要的一切，只在主线程写。
type Snapshot struct {
    Run      core.State
    Traffic  TrafficVM        // 环形缓冲 + 当前速率 + 累计
    Home     HomeVM           // 各卡片数据
    Proxies  ProxiesVM        // 组、节点、延时、测速进度
    Profiles ProfileVM        // 列表、当前项、更新状态
    Conns    ConnVM           // 可见行 + 统计 + 排序列
    Rules    RulesVM
    Logs     LogsVM           // 环形缓冲（5000 行）
    Unlock   UnlockVM
    Verge    verge.Config     // 设置页直接读
    Dialogs  DialogState
    Notices  []Notice
}

func main() {
    a := app.New()
    mygo.App.WhenReady(func() {
        a.win = mygo.NewWindow(mygo.WindowOptions{
            Title: "MyClash", Width: 1180, Height: 760,
            MinWidth: 900, MinHeight: 600,
            StateKey: "main",
            Content:  ui.View(a.View),   // ★ 原生 UI
        })
        a.setupTray()
        a.setupHotkeys()
        a.startBackground()
    })
    mygo.App.Run()
}
```

#### 5.1.2 页面骨架

```go
func (a *App) View(c *ui.Context) {
    a.applyTheme(c)                        // 跟随系统亮暗 + 用户主题
    ui.Column(c).Fill().Children(func() {
        a.topbar(c)                        // 应用标识 + 系统代理开关
        a.navTabs(c)                       // goglass Lens 模块标签栏
        ui.Column(c).Grow(1).Children(func() {
            a.toolbar(c)                   // 页面标题 + 右侧动作
            a.router.View(c, func(r *ui.Route) {
                switch {
                case r.Match("/"):           r.Title("首页");      a.home(c)
                case r.Match("/proxies"):    r.Title("代理");      a.proxies(c)
                case r.Match("/profiles"):   r.Title("配置");      a.profiles(c)
                case r.Match("/connections"):r.Title("连接");      a.connections(c)
                case r.Match("/rules"):      r.Title("规则");      a.rules(c)
                case r.Match("/logs"):       r.Title("日志");      a.logs(c)
                case r.Match("/unlock"):     r.Title("解锁");      a.unlock(c)
                case r.Match("/settings/{section}"): a.settings(c, r.Param("section"))
                }
            })
        })
    })
    a.overlay(c)                           // Toast、模态、Popover 层
}
```

- 路由：`ui.NewRouter("/")`，`r.Match` 支持 `{name}` 与 `{name...}`（`docs/ui/navigation.md:1-40`）。
- 导航顺序可定制（`menu_order`）：因为导航是 Go 数据驱动的，直接重排切片即可。
- 模块标签栏：`ggtabs.New(..., ggtabs.Lens(true))`，导航项来自 `Routes`，选中档每帧从路由校正；点击只走 `Shell.Navigate`，保留未保存编辑器的拦截。

#### 5.1.3 刷新模型

| 触发源 | 方式 | 说明 |
|---|---|---|
| 用户输入 | 框架自动 | 点击/键盘/滚动后自动重绘 |
| 定时动画 | `c.After(d)` / `ui.Motion` | 测速进度、Toast 淡出 |
| 后台数据 | `mygo.RunOnMain(比较) → win.Invalidate()` | 只在值变化时重绘（`docs/ui/views.md:200-215`） |
| 结构性变化 | `win.Update(func(){...})` | 在正确线程修改状态后重绘 |

合并策略（避免 1Hz 流量 + 500 条连接把 UI 拖垮）：

```go
// 所有后台推送都走 publish，内部合并到最多 10Hz 一帧。
func (a *App) publish(kind EventKind, apply func(*Snapshot)) {
    a.pendingMu.Lock()
    a.pending = append(a.pending, apply)
    if !a.scheduled {
        a.scheduled = true
        a.win.Update(func() { /* 25ms 后统一 apply + 重绘 */ })
    }
    a.pendingMu.Unlock()
}
```

- **日志**：环形缓冲 + 200ms 批量，视图只画可见窗口（`ui.List` 虚拟化）。
- **连接**：500ms 拉取 + 差异合并；表格只画可见行。
- **流量**：1Hz 采样进环形缓冲（容量 = 图表时间窗），`ui.Chart` 用实时数据接口。

#### 5.1.4a 设计系统

界面风格来自 `docs/desgin/index.html`（Apple 风格、毛玻璃）。实现分三层：

| 层 | 位置 | 职责 |
|---|---|---|
| 设计令牌 | `internal/ui/theme` | 浅/深两套色板（窗口、工具栏、卡片、分隔线、三级文字、主色与语义色、图表与光晕）、尺寸常量、材质半透明变体 |
| 复用控件 | `internal/ui/widget` | 卡片、胶囊、环形进度、流量图、空态；页面不再自己拼背景与圆角 |
| 页面 | `internal/ui/page_*.go` | 只用令牌与控件组合布局，不出现颜色字面量 |

窗口开启系统材质（`WindowOptions.Vibrancy`）时 `PaletteFor` 返回半透明色板，
叠在材质之上；不开启时保持不透明，保证 Linux/Windows 上的文字对比度。

`tools/preview` 把任意页面渲染成 PNG（`ui.Tester` + `Image()`），产物在
`docs/design-preview/`，用于设计走查与回归对比。

#### 5.1.4 主题

```go
func (a *App) applyTheme(c *ui.Context) {
    t := *c.Theme()                       // 跟随系统亮暗
    switch a.snap.Verge.ThemeMode {
    case "light": t = *ui.LightTheme()
    case "dark":  t = *ui.DarkTheme()
    }
    t = *t.WithAccent(ui.Hex(a.snap.Verge.Theme.PrimaryColor))
    t.Radius, t.Spacing = a.snap.Verge.Theme.Radius, a.snap.Verge.Theme.Spacing
    t.Font = a.snap.Verge.Theme.FontFamily
    c.SetTheme(&t)
}
```

- 对应需求 ST-21/ST-22：固定深色外观，保留地球光照预设与主色、圆角、密度等外观设置（`internal/ui/theme`）。
- **CSS 注入不再支持**（OUT-08），改为内置主题预设 + 上述参数。

#### 5.1.5 i18n

- 目录：`locales/<tag>.json`（ARB/ICU），14 种语言，与 Clash Verge 一一对应。
- 生成：`mygo generate` 产出类型化 Go 函数（`locales.ProxiesPageTitle()`），参数带类型、复数走 `plural`（`docs/i18n.md:25-90`）。
- 迁移脚本：把上游嵌套 i18next JSON 拍平为扁平键，`{{var}}` → `{var}`，`_one/_other` 后缀 → ICU `plural`，`settings.*` 等命名空间改驼峰前缀（`settingsSystemTitle`）。
- 切换语言：`mygo.App.SetLanguages(...)`，视图下一帧即生效（`ui.Context.Locale()`）。
- RTL：`ui` 提供逻辑边与镜像（`docs/ui/right-to-left.md`），布局用 `Start/End` 而不是 `Left/Right`。

#### 5.1.6 键盘与可访问性

- 全局：`ui` 的快捷键机制（`Mod+K` 打开设置搜索、`Mod+F` 日志查找、`Esc` 关弹窗）。
- 焦点：对话框/弹层自动聚焦与 Esc 关闭（`docs/ui/overlays.md`）。
- 无障碍：图标按钮必须给 `Label`；表格/图表提供摘要（`docs/ui/table.md:234`、`chart.md:295`、`accessibility.md`）。这直接决定 NFR-12 能否验收。

### 5.2 页面级设计

逐页的控件选择与交互（对应需求 §5）：

| 页面 | 布局 | 关键控件 | 难点与对策 |
|---|---|---|---|
| 首页 | `Grid` 卡片网格（按 `home_cards` 显隐） | `Chart`（流量）、`Meter`（用量）、`Badge`（运行模式）、`Switch`（系统代理/TUN） | 卡片高度自适应：`Grid` + `AlignItems(Stretch)`；图表 1Hz 更新用实时数据 |
| 代理 | 竖向 `List` 分组卡片 | 组头（`Toggle` 折叠、`MenuButton` 排序/测速）、节点行（延时 `Badge` + `Meter`）、`TokenField` 过滤 | 500 节点组：`List` 虚拟化 + 节点行固定高；测速结果批量合并，避免每节点一次重绘 |
| 配置 | `List`（可拖动排序）+ 顶部动作条 | 卡片（名称/用量/到期/状态徽标）、`ContextMenu`（编辑/更新/删除）、`CodeEditor`（YAML）、`DiffViewer` | 编辑器用 `ui/editor`（YAML 高亮、折叠、诊断）；`CodeEditor` 打开大配置不阻塞（其 tokenizer 按帧预算处理，`code-editor.md:262-270`） |
| 连接 | `Table` + `Toolbar` | 列：host/类型/规则/链/进程/源/目的/速率/时长；列管理用 `MenuButton` + 列开关；`Tabs`（活动/已关闭） | 列顺序/显隐映射 `connections.columns` 到 `[]ui.TableColumn`；实时刷新只替换 Snapshot 里已排序的切片 |
| 规则 | `List` 或 `Outline` | 序号/类型/内容/策略；`SearchField` 过滤；提供者 `Accordion` | 万级规则：`Outline`（"a tree of any size, as a list or a table"） |
| 日志 | `Column` | `Tabs`（级别）、`FindBar`、`List` 虚拟化 | 高频日志 200ms 批量 + 环形缓冲；`FindBar` 高亮命中（`find-bar.md`） |
| 解锁 | `Grid` 卡片 | 每服务卡片（图标 + 状态 `Badge` + 地区） | 检测并发（errgroup，上限 4），结果回填 |
| 设置 | `Split`（左树右内容） | `Accordion` 分组 + `Form` 字段 + `SearchField`（设置搜索） | 40+ 字段与 12 个对话框；用「字段描述表」数据驱动渲染，减少样板代码（见 5.2.1） |

#### 5.2.1 设置页的数据驱动

设置项有 75 个字段 + 12 个弹窗，手写 40 个表单函数会失控。用声明式字段表：

```go
type Field struct {
    Key      string            // verge.yaml 字段名
    Kind     FieldKind         // switch | select | text | number | path | token...
    Section  SectionID
    Label    func() string     // i18n 函数
    Help     func() string
    Options  []Option
    Validate func(any) error
    Visible  func(*verge.Config) bool   // 平台/前置条件
}

var settingsSchema = []Field{ /* … 75 条 … */ }
```

渲染器遍历 schema 生成 `ui.Form`，复用同一张表生成设置搜索索引（对应 `settings-catalog.ts`），也便于写快照测试。

### 5.3 编辑器与文档能力

| 用途 | 控件 | 说明 |
|---|---|---|
| 订阅 YAML 编辑 | `ui/editor` | YAML 高亮（`docs/ui/code-editor.md:241-260`）、折叠、多光标、诊断列表；可挂自定义 `Language` 做 Clash 键补全 |
| Merge/Script 编辑 | `ui/editor` | Script 用 JS 高亮；诊断走 goja 语法检查结果 |
| 运行时配置查看 | `ui/editor`（只读） | 与 `clash-verge.yaml` 内容一致 |
| 备份差异 | `ui/editor` Diff viewer | 恢复前预览 |
| 更新日志 | `ui/markdown` | 支持流式（`markdown.md`），可显示版本说明中的告警块 |
| 帮助/关于 | `ui/markdown` | 内置文档渲染 |

### 5.4 配置管道（Go 实现）

与上游同序（需求 DM-09），阶段化 + 不可变节点：

`internal/enhance` 是全链路唯一的配置加工入口，固定 13 个阶段：

```go
type Stage struct {
    Name string
    Run  func(ctx context.Context, in *Input) error
}

var stages = []Stage{
    {"parse", stageParse}, {"defaults", stageDefaults},
    {"tun", stageTun}, {"dns", stageDNS},
    {"capture-authoritative", stageCaptureAuthoritative},
    {"global-merge", stageGlobalMerge}, {"global-script", stageGlobalScript},
    {"profile-merge", stageProfileMerge}, {"profile-script", stageProfileScript},
    {"enforce-authoritative", stageEnforceAuthoritative},
    {"normalize", stageNormalize}, {"cleanup", stageCleanup},
    {"validate", stageValidate},
}
```

- **YAML 保真**：`yaml.Node` 全链路，Merge 只改目标键；Script 之外的阶段不丢注释、键序与未知字段。
- **脚本沙箱**：goja 运行在 `myclash --script-sandbox` 子进程中，父进程 3s 超时、50ms 轮询
  RSS（Linux `/proc`、macOS `ps`、Windows `GetProcessMemoryInfo`），超过 128MiB 直接 Kill；
  子进程只收纯 JSON，没有文件/网络/进程 API。
- **校验回滚**：`executor.ParseWithBytes` 预校验，失败带行号并保留上一版；成功后的同一份
  `[]byte` 原子写 `clash-verge.yaml` 并交给内核。
- **串行**：所有写路径经 `App.writeMu`，避免更新/保存/切换交叉写。

### 5.5 内核托管

**实测**（macOS arm64，Go 1.27.3，`CGO_ENABLED=0`）：

```
go build -trimpath -ldflags "-s -w" → 49 MB，178 个模块
executor.ParseWithBytes(...)        → ok
route.ReCreateServer(...)           → RESTful API listening
GET /version                        → {"meta":true,"version":"1.10.0"}
GET /configs                        → 完整配置 JSON
```

统一接口：

```go
type Engine interface {
    Start(ctx context.Context, cfg []byte) error
    Stop(ctx context.Context) error
    Mode() core.RunningMode
    Client() *client.Client
}
```

| 实现 | 适用 | 关键点 |
|---|---|---|
| `embed`（默认） | 无 TUN 的日常使用 | `route.SetEmbedMode(true)`，REST 只挂 unix socket/named pipe（不占端口）；需要外部面板时再开 `127.0.0.1:9097` |
| `sidecar` | TUN、服务模式、崩溃隔离 | 由提权 helper 以 root 启动；`external-controller-unix`/`-pipe` |

**切换策略**：开启 TUN → 必须有服务 → Engine 切 sidecar；用户手动选择「独立内核进程」也可切。

**实现口径（M4，`specs/005-service-tun-takeover`）**：

- 两种托管形态都实现同一个 `kernelEngine`（`Start`/`Stop`/`SetMode`/`Mode`）：进程内是 `embed.Engine`，服务模式是 `mihomo/sidecar.Engine`（经 `privilege/client` 调 `startCore`/`stopCore`/`replaceCore`）。
- 应用只保留「一个激活引擎」：切换模式时先停止当前内核、交换激活的引擎与 REST 客户端、再用最近一份运行配置重启内核；观测链路（连接/规则/日志）不需要感知模式。
- 模式状态：偏好（`ui_state.json` 的 `system.mode`）与实际模式分离；`Actual=starting` 期间单飞，后到请求合并。服务不可用时 10 秒内降级到进程内、关 TUN、发一次通知，服务恢复后按偏好自动切回。
- `SetMode` 不依赖 REST `PATCH /configs`（embed 模式禁用）：服务模式下把 `mode` 写回运行配置再 `replaceCore`，语义等价且不需要新增协议操作。

### 5.6 系统代理（自研）

mygo 的 `netproxy` 只让**本应用**的请求走系统代理（`netproxy/netproxy.go:1-35`），不提供写入。

| 平台 | 写入方式 | 读取 |
|---|---|---|
| macOS | `networksetup -setwebproxy/-setsecurewebproxy/-setproxybypassdomains`；PAC 用 `-setautoproxyurl` | `SCDynamicStoreCopyProxies`（可复用 `netproxy/system_darwin.go` 的 CFNetwork 读取） |
| Linux | GNOME `gsettings`；KDE `kwriteconfig6`（`kioslaverc`）；回退环境变量 | `gsettings get` / 解析 kioslaverc |
| Windows | 注册表 `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`（`ProxyEnable`/`ProxyServer`/`ProxyOverride`/`AutoConfigURL`）+ `InternetSetOption` 通知 | 同键读取 |

守卫：按 `proxy_guard_duration` 周期比对，不一致即重写；连续失败 N 次停止 + Toast + 托盘图标变化。退出与异常残留清理见 §5.11。

### 5.7 提权服务（自研 Go 守护）

职责：安装为系统服务、以 root 启动/停止内核、写系统代理、上报状态与版本、限制调用方。

```
应用 ──(unix socket / named pipe，帧协议)──> myclash-helper (root)
                                              ├── 启动 sidecar 内核（可建 TUN）
                                              ├── 写系统代理（特权路径）
                                              └── 上报 service/status
```

协议（替代 `clash-verge-service-ipc`）：

```go
const Version = 1

type Frame struct {
    Version uint16
    Kind    uint8    // 1=request 2=response 3=event
    ID      uint64   // 多路复用
    Op      string   // startCore|stopCore|setProxy|clearProxy|status|version|replaceCore
    Body    []byte   // JSON
}
```

| 平台 | 安装 | 鉴权 |
|---|---|---|
| macOS | `/Library/LaunchDaemons/<id>.plist` + `launchctl bootstrap` | unix socket `0660`，`LOCAL_PEERCRED` 校 UID |
| Linux | `/etc/systemd/system/<id>.service` | unix socket `0660`，`SO_PEERCRED` |
| Windows | `sc create`（`SERVICE_WIN32_OWN_PROCESS`） | 命名管道 ACL：SYSTEM + 当前用户 |

打包：helper 作为 `resources/<platform>/bin/myclash-helper` 由 `mygo build` 一并签名（`docs/distribution.md:216-268`），macOS 可用 `macos.helperEntitlements` 单独授权。安装时用 `osascript`/`pkexec`/UAC 提权运行 `myclash-helper install`。

**实现口径（M4，`specs/005-service-tun-takeover`）**：

- **帧**：20 字节头 `MCS1` + `version`(u16) + `kind`(u8) + `flags`(u8) + `id`(u64) + `length`(u32)，body 为 UTF-8 JSON，`length ≤ 1 MiB`；magic/version/flags 非法、body 非法 JSON 一律关闭连接并记 `proto_invalid`。客户端按 `id` 复用请求，响应回填同 `id`；未知 `id` 丢弃。
- **操作白名单**：`ping`、`version`、`status`、`startCore`、`stopCore`、`replaceCore`、`setProxy`、`clearProxy`；不提供任意命令、任意路径读写或任意 URL 请求。结果码与 `errs.Kind` 一一映射（`permission`/`notInstalled`/`versionMismatch`/`invalidRequest`/`busy`/`coreStartFailed`/`coreNotRunning`/`timeout`/`unsupported`/`internal`）。
- **超时**：`ping`/`version`/`status` 2s；`startCore` 服务端 95s、客户端 90s；`stopCore`/`replaceCore` 服务端 15s、客户端 10s；`setProxy`/`clearProxy` 10s。服务端同一连接上 `startCore`/`stopCore`/`replaceCore` 串行，`status`/`ping` 可在途并行。
- **鉴权**：只接受安装用户与 root/SYSTEM。macOS `LOCAL_PEERCRED`（`unix.GetsockoptXucred`）、Linux `SO_PEERCRED`（`unix.GetsockoptUcred`）比较 UID；Windows 用 `GetNamedPipeClientProcessId` 取进程令牌 `TokenUser` 比较 SID。UID/SID 来自安装时写下的 `install.json`，不信任请求体自述。
- **路径白名单**：只从 `install.json` 记录的 `data_dir` 读配置与写日志/socket。`startCore` 校验 `appPath == install.json.app_path`、`configPath`/`socketPath`/`logPath` 位于 `data_dir` 之下、`configPath` basename 匹配 `clash-verge*.yaml`、`secret` 长度 16–128 且仅 `[A-Za-z0-9_-]`；所有路径 `EvalSymlinks` 后再做前缀校验，逃出即 `invalidRequest`。
- **内核监督**：以新进程组启动 `appPath --core --config <path> --socket <path> --log <path>`，stdin 第一行下发 `secret <s>`（不经 argv，避免被 `ps` 看到），随后是 `reload`/`shutdown`；stdout/stderr 经脱敏写入 `logs/core.log`。停止先发 `shutdown`，5s 未退再强杀进程组。应用崩溃后 stdin EOF，内核自行退出；helper 另有 10s 孤儿回收计时兜底。`state.json` 记录 PID + 进程启动时间 + 可执行路径三元组，回收前逐项校验，避免 PID 复用误杀。
- **幂等**：`startCore` 发现已有内核且 `configPath`/`socketPath` 相同，则发 `reload` 并返回现有 PID；`stopCore` 无内核时返回成功。
- **安装记录与状态**：`install.json`（版本/协议/app_path/data_dir/uid/gid/sid/installed_at）与 `state.json`（内核 PID/启动时间/路径）均为原子写；前者 0644、后者 0600，属主 root。探测顺序：socket 握手（2s）→ 平台注册项 → helper 二进制，四态（未安装/已安装未运行/运行中/版本不匹配）由此推导。

**实现状态（M4）**：`internal/privilege/{proto,client,server,install}` 与
`cmd/myclash-helper` 已按本口径落地；协议/客户端测试覆盖率 ≥ 80%，服务端 ≥ 70%，
安装器 ≥ 70%。Windows 命名管道与 SID 鉴权仅交叉编译通过，真机验收待做。

### 5.8 TUN

- 只暴露白名单字段（`stack`/`device`/`auto-route`/`route-exclude-address`/`strict-route`/`auto-detect-interface`/`dns-hijack`/`dns-mode`/`mtu`，Linux 另有 `auto-redirect`），默认 `stack=mips`、`dns-hijack=[any:53]`（`constants.rs:71-76`）。
- 开关流程：校验服务 → 写设置 → 重生成配置 → 请求服务重启内核 → 等就绪 → 刷新状态；失败自动关 TUN 并通知（对齐上游 `TunModeAutoDisabled`）。

**实现口径（M4，`specs/005-service-tun-takeover`）**：

- **偏好归属**：开关写 `verge.yaml` 的 `enable_tun_mode`，细节写追加键 `tun`（`stack`/`device`/`auto-route`/`route-exclude-address`/`strict-route`/`auto-detect-interface`/`dns-hijack`/`dns-mode`/`mtu`/`auto-redirect`）。读取时归一化：非法 `stack` 回落 `mips`、`mtu` 只接受 `0` 或 `576–9000`、`dns-hijack` 与 `route-exclude-address` 丢弃非法项、`device` 只允许 `[A-Za-z0-9._-]{0,32}`。Clash Verge 读取本文件时忽略 `tun` 追加键。
- **管道写入**：`internal/enhance/stage_tun.go` 只覆盖上述白名单键，`tun.enable` 以 GUI 偏好为准，配置里其余 TUN 高级键原样保留；管道阶段顺序仍是 `defaults → tun → dns → …`，`stage_defaults` 不再强制关闭 TUN。
- **开启顺序**：校验服务就绪 → 写偏好 → 重建运行配置 → 以服务模式重启内核（`replaceCore`）→ 等待内核就绪 → 核实接管 → 回显；全程单飞，界面只读进行中态。
- **接管核实**：`GET /configs` 的 `tun.enable` 为真，且 `net.Interfaces()` 中存在与偏好 `device` 同名（或平台默认前缀 `utun`/`Meta`/`mihomo`）的网卡，二者一致才算 `Active=true`。只信实际接管，不信偏好或运行配置（FR-022）。
- **失败回滚**：任一步失败 → 恢复开启前的配置字节、模式偏好与内核状态（以非 TUN 模式重启），写失败项并展示分类原因；不得留下「显示已开启、实际未接管」。降级到进程内模式时强制关闭 TUN。
- **与系统代理独立**：TUN 开关不改变系统代理的用户设置，反之亦然；两者同时开启若被内核拒绝，按失败路径整体回滚。

### 5.9 单实例、深链、PAC

- 单实例：`mygo.App.RequestSingleInstanceLock()` + `OnSecondInstance`（`docs/app.md:119-138`）；第二实例把 argv 交给首实例后退出。
- 深链：`mygo.json` 的 `urlSchemes: ["clash","clash-verge"]` + `OnOpenURL`（`docs/app.md:140-172`）。
- PAC：`net/http` 起仅本机可访问的 `GET /pac`，替换 `%mixed-port%`；端口/配置变化时重建；关闭 PAC 模式时返回 404/停止服务。

### 5.10 托盘、热键、窗口、轻量模式

```go
tray, _ := mygo.NewTray(mygo.TrayOptions{
    Icon: iconFor(state), IconIsTemplate: mono, ToolTip: "MyClash",
    Menu: a.trayMenu(),          // 打开前重建，保证勾选态最新
})
tray.SetTitle(fmt.Sprintf("%s ↓ %s ↑", pad(down), pad(up)))  // 定宽数字
tray.OnClick(func() { a.showWindow() })
```

- macOS 关闭窗口时 `SetActivationPolicy(Accessory)` 隐藏 Dock 图标；托盘可恢复（`docs/menus.md:479-490`）。
- 热键：`mygo.GlobalShortcut.Register("CmdOrCtrl+Shift+M", ...)`；冲突检测 → Toast 提示。
- 轻量模式：`win.Hide()` 不够（仍占内存），用 **销毁窗口 + 保留 App/内核**；恢复时重建窗口与路由状态（对齐上游 `destroy_main_window`，`core/lightweight.rs:150-190`）。注意重建后 `Window.Update` 的目标要换成新窗口。
- 关闭到托盘：`win.OnClose` 里 `PreventDefault + Hide`，`App.OnBeforeQuit` 置位放行（`docs/menus.md:452-470`）。

### 5.11 退出与残留清理

```
OnBeforeQuit:
  quitting = true
  → 停止后台 goroutine（context cancel）
  → 停代理守卫
  → 清系统代理（若由本应用设置）
  → 停内核（sidecar 时通知服务停止；embed 时 Shutdown + 关 socket）
  → flush 日志
  → 允许退出
```

启动时检测上次异常退出：若 `verge.enable_system_proxy` 为真但当前系统代理不是本应用，说明系统代理已被外部改写 → 提示或按用户配置重设；若残留 socket/PID 文件 → 清理。

### 5.12 更新

- 应用更新：mygo 内置 updater（`docs/updates.md`），Ed25519 签名 + 可选增量；发布流程需从上游的 `update.json` + 镜像改为 mygo 生成的清单。
- 内核更新：Release/Alpha 通道，下载 → sha256 校验 → 原子替换 → 重启内核；校验清单内置，避免依赖不可靠远端（§10 R1）。

### 5.13 测试策略

| 层次 | 手段 | 覆盖 |
|---|---|---|
| 纯逻辑 | `go test` | 配置管道、verge/profiles 读写、sysproxy 命令构造、协议编解码 |
| 视图 | **`ui.NewTester`** | 每页至少一条「渲染 + 交互 + 断言」用例（如：点节点 → 状态变化；切模式 → 标题更新） |
| 快照 | 渲染帧 → PNG 基线对比 | 主题、RTL、空态/错误态 |
| 集成 | `MYGO_E2E=1 go test ./internal/e2e` | 真窗口、真托盘（macOS 桌面会话） |
| 内核 | 起 embed 引擎 → 断言 REST | 配置生效、代理选择、连接查询 |

`ui.Tester` 让 UI 测试从「必须开浏览器」变成「和单元测试一样快」（`docs/ui/testing.md`）。

---

## 6. 数据与文件布局

与需求文档 §6.2 及 Clash Verge 布局一致；002 起真正落盘运行时配置：

| 文件 | 用途 |
|---|---|
| `profiles.yaml` | 配置索引：`current` + `items[]`（顺序、订阅字段、用量元数据） |
| `profiles/<uid>.yaml` | 配置正文 |
| `profiles/<uid>-merge.yaml` | 配置级 Merge（可选） |
| `profiles/<uid>.js` | 配置级 Script（可选） |
| `merge.yaml` / `script.js` | 全局 Merge / Script（可选） |
| `clash-verge.yaml` | 管道生成的最终运行配置，与传给内核的 bytes 相同 |
| `icons/<uid>.<ext>` | 订阅图标缓存（≤1MiB） |
| `ui_state.json` | 界面状态（导航顺序、列宽/列显隐、折叠状态、上次页面、图表时间窗） |

未知字段与注释按 `yaml.Node` 保留；索引写入是节点级补丁，不整体重排。
写入一律「临时文件 + fsync + rename + .bak」；先写正文/覆写，最后写索引。

---

## 7. 安全设计

| 面 | 措施 | 相较 v0.1 的变化 |
|---|---|---|
| 攻击面 | **无 WebView、无内嵌页面；JS 脚本只在隔离子进程执行** | 显著缩小（原 CLI 需要防护 XSS/任意页面调用） |
| 外部控制器 | 默认 unix socket；开 TCP 时强制 `127.0.0.1` + 随机 secret | 不变 |
| 单实例 | mygo 框架实现 | 不再自建 HTTP 通道（除非 PAC 需要） |
| 提权服务 | 对端 UID + 白名单操作，不提供任意命令执行 | 新设计 |
| 脚本 | goja 子进程：无文件/网络/require；3s 超时、128MiB RSS 看门狗 | 沙箱化（不再与 UI/内核同进程） |
| 内嵌 Web 面板 | 仅显示外部面板时创建；禁用绑定调用（`ui.WebView` 不 Bind，或 `PageOptions` 不信任） | 新增（原方案不存在） |
| 凭证 | OS 密钥串（Keychain/DPAPI/libsecret） | 不变 |
| 更新 | 签名校验 + 内核 sha256 | 不变 |
| 隐私 | 无遥测；诊断导出脱敏 | 不变 |

---

## 8. 性能预算

原生 UI 的帧成本已有公开基线（`docs/ui/performance.md:5-20`，Apple M5、CPU 渲染、`GOMAXPROCS=1`）：

| 场景 | 上游（React/WebView） | MyClash（原生） | 目标 |
|---|---|---|---|
| 冷启动到可交互 | 1.5–3s | 首帧 < 300ms（无 WebView 初始化） | NFR-01 |
| 常驻内存 | 150–300MB（含 WebView 进程） | 40–60MB | NFR-02 |
| 百万行列表一帧 | 依赖虚拟化 + JS | **14.5µs / 帧**（官方基线） | NFR-04 |
| 1000 静态标签 | — | 397µs / 帧 | — |
| 50KB Markdown | — | 1.3ms（整篇）/ 0.8ms（流式） | 更新日志可接受 |
| 二进制 | 应用 ~15MB + 内核 sidecar ~35MB | 49MB 单文件（含内核） | NFR-03 |

设计要求：

- 视图函数保持 O(可见元素)；不可见数据不进视图。
- 文本格式化（速率、时间、地区）在 publisher 里算好，存进 ViewModel。
- 图表数据用环形缓冲，避免每帧分配。

---

## 9. 构建、CI 与交付

```bash
# 开发（无前端构建链）
go tool mygo dev                 # 热重载 + Inspector

# 生成 i18n 代码（语言变更后）
go tool mygo generate

# 样式/布局调试：开发构建里按 F12（macOS Alt+Cmd+I）打开 Inspector
# （元素树、盒模型、样式、帧耗时；见 docs/ui/inspector.md）

# 构建三平台（纯 Go 交叉编译，无 cgo）
go tool mygo build --platform darwin    # .app + .dmg（签名/公证）
go tool mygo build --platform windows   # NSIS 安装器
go tool mygo build --platform linux     # deb + rpm + 安装脚本

# 测试
go test ./...
go test -race ./internal/...
go test ./internal/ui/...               # ui.Tester 视图测试
MYGO_E2E=1 go test ./internal/e2e       # 真实窗口
```

CI 流水线：

1. `go vet` + `go test` + `go test -race`（三平台矩阵）；
2. i18n 生成物一致性：`mygo generate && git diff --exit-code locales/`；
3. 视图快照比对（主题 × 语言 × 平台）；
4. 三平台构建 + 签名/公证 + 更新清单；
5. 冒烟：启动 embed 内核、跑一条代理请求、断言 REST 状态。

> 相比 v0.1：**没有** pnpm/Vite/TS/vitest，也没有「契约文件 diff 检查」——类型契约由编译器保证。

---

## 10. 风险与未决问题

| ID | 风险 | 影响 | 缓解 |
|---|---|---|---|
| R1 | 上游 `MetaCubeX/mihomo` 仓库地址当前指向无关项目（Go 模块代理仍可拉取 v1.19.33） | 构建可复现性依赖模块代理 | 锁 `go.sum`、vendor 到私有镜像、Geo 数据可配镜像 |
| R2 | 内核自报版本 `1.10.0` ≠ 模块 tag `v1.19.33` | 版本展示/兼容判断 | 以模块版本为准，UI 同时显示构建信息 |
| R3 | **UI 工作量被低估**（原方案复用 React，现全量重写） | 工期延长 | 里程碑拆细（§12）、先做垂直切片（首页+代理+系统代理）、优先复用 `ui` 现成控件而不是自绘 |
| R4 | YAML Schema 提示弱于 monaco-yaml | 配置编辑体验下降 | 用 `editor` 的补全/诊断 API + 自建 Clash 键表（首版覆盖 top-100 键） |
| R5 | CSS 注入能力丢失 | 小众定制需求无法满足 | 主题预设 + 色板/字体/圆角/密度参数；在发布说明中明确 |
| R6 | 图标资产需从 MUI 迁移 | 视觉不一致 | 统一用 SVG + `ui.Icon`；优先系统符号（sfsymbols 插件，仅 macOS） |
| R7 | 系统代理三平台差异（尤其 Linux 桌面环境） | 部分用户开关无效 | 回退链 + 明确错误文案 + 「复制环境变量」兜底 |
| R8 | 提权服务签名/ACL/安装成功率 | 功能受限 | 先 macOS/Windows，Linux 用 polkit 简化；保留「继续用 sidecar」 |
| R9 | 嵌入内核崩溃拖垮 UI | 稳定性 | 提供 sidecar 开关；崩溃计数上报日志；必要时默认 sidecar |
| R10 | GPL-3.0 义务 | 不能闭源 | 全量开源、附第三方许可清单 |
| R11 | 原生 UI 的滚动性能在超大表格上未知 | 连接/规则页卡顿 | 用 `ui.Table` 官方虚拟化；实测 2000 连接 × 9 列；必要时分页 |
| R12 | Go 1.27.3 工具链要求 | 开发环境 | CI 固定版本，本地升级 |

### 待决问题

1. 首版是否同时实现 embed 与 sidecar？（TUN 强制需要 sidecar，建议两份都做，但 embed 优先）
2. 轻量模式「销毁窗口」后重建，路由与滚动位置是否要恢复？（建议恢复路由、丢弃滚动）
3. 设置项 75 个字段是否全部首版可见？建议按 P0/P1 分批显示，P2 折叠到「高级」。
4. 是否需要「内置 Web 面板」（`ui.WebView`）？若需要，Linux 依赖 WebKitGTK 会重新出现。
5. 图标体系：统一自绘 SVG，还是 macOS 用 SF Symbols、其他平台用 SVG？（建议后者，视觉更原生）

---

## 11. 架构决策记录（ADR）

| ADR | 决策 | 理由 | 否决方案 |
|---|---|---|---|
| ADR-001 | **UI 用 mygo 原生 UI 全量重写** | 单进程、无 WebView、内存与启动优势；符合「用 mygo 重写」的目标 | 保留 React（v0.1 方案）：违背项目前提，且需维护 Tauri→mygo 桥 |
| ADR-002 | 用 mygo 做外壳 | 托盘速度/深链/单实例/更新/打包齐备，纯 Go 无 cgo | Wails/Electron/继续 Tauri |
| ADR-003 | UI 与业务同进程、无 IPC | 无序列化开销、类型由编译器保证、调试简单 | `mygo.Bind` + 生成客户端（仅适合 Web 页面） |
| ADR-004 | 视图 = 状态的纯函数，每帧重建 | 框架模型；配合 `Invalidate` 只在需要时绘制 | 手写增量 DOM 式更新（易错、无收益） |
| ADR-005 | App 与 ui 分层，输入是 Snapshot | 让 `ui.Tester` 可无内核测试 | UI 直接调业务（测试需起内核） |
| ADR-006 | 内核默认进程内嵌入 | 单文件、启动快、省一份 runtime；实测可行 | 仅 sidecar（两文件、冷启动慢） |
| ADR-007 | TUN 强制 service + sidecar | 提权只能由守护进程完成 | 以 root 运行整个 GUI（不可接受） |
| ADR-008 | 自研提权服务（Go） | 上游是 Rust 独立仓库，无法复用 | 复用旧服务（引入 Rust 链与协议不兼容） |
| ADR-009 | 配置用 `yaml.Node` 保真 | 用户手工编辑，注释与键序重要 | map 序列化（丢注释） |
| ADR-010 | 脚本用 goja | 纯 Go、无 cgo | otto（停更）/嵌入 Node（破坏单文件） |
| ADR-011 | 主题用 `ui.Theme`，放弃 CSS 注入 | 原生 UI 无 CSS | 自建样式 DSL（成本高、收益低） |
| ADR-012 | i18n 用 ARB/ICU 扁平键 | mygo 生成类型化函数、支持复数与 RTL | 禁用 i18n 内置、自研字典（丢复数/格式） |
| ADR-013 | 设置页数据驱动（schema 表） | 75 字段 + 12 弹窗，手写不可维护 | 每字段一个函数（重复且易错） |
| ADR-014 | 沿用上游目录与文件名 | 迁移零成本、外部工具兼容 | 自定义布局（需转换器） |

---

## 12. 实施里程碑（v0.2 重估）

| 阶段 | 交付 | 主要工作 | 工期（单人） |
|---|---|---|---|
| **M0 骨架** | 窗口 + 标签栏 + 路由 + 主题 + i18n 框架 + Snapshot/Publisher | `ui` 布局、Router、主题、ARB 迁移脚本、测试脚手架 | 1.5 周 |
| **M1 垂直切片** | 首页 + 代理页 + 系统代理开关 + 托盘 + 设置「系统」组 | embed 内核、节点选择、测速、sysproxy（三平台） | 3 周 |
| **M2 配置与内核** | 配置页 + 编辑/可视化编辑 + 管道 + 订阅更新 | 13 阶段管道、goja、yaml.Node、`ui/editor` 接入 | 3.5 周 |
| **M3 观测** | 连接表 + 规则 + 日志 + 流量图 | `ui.Table` 列管理、环形缓冲、批量推送 | 2.5 周 |
| **M4 接管与提权** | 服务安装/迁移 + TUN + 守卫 + 网络监视 | helper 协议/安装器/三平台 | 3 周 |
| **M5 设置全量** | 其余 6 组设置 + 12 个对话框 + 设置搜索 | schema 驱动渲染 | 2.5 周 |
| **M6 备份/解锁/更新** | WebDAV + 本地备份 + 解锁检测 + 应用/内核更新 | zip、WebDAV、并发检测、updater | 2 周 |
| **M7 打磨发布** | 无障碍、RTL、快照测试、迁移向导、签名公证、包管理器 | 验收与回归 | 2 周 |

合计 **20 周（单人）**；两人并行（UI 与内核/系统分线）约 **11–13 周**。

**交付状态（2026-11-26）**：M0–M6 已实现，自动化门禁（`go test`、`-race`、`vet`、
`vet -tags mygo_noinspector`、`checkdoc`、`gofmt`、`golangci-lint`、三平台 `CGO_ENABLED=0` 构建）全绿；
M5 设置页 7 分组 + 12 对话框与 M6 备份/WebDAV 加密同步、`/unlock` 12 服务并发流式检测（实测 `0.14ms`/帧）及基于 `mygo.Updater` 的应用自动更新全量交付，
预览截图已生成至 `docs/design-preview/{settings,unlock}{,-dark}.png`。M7（无障碍、RTL、迁移向导与签名公证）待规划。

> 与 v0.1（12–16 周）的差额主要来自 UI 全量重写（约 +5 周），抵消部分来自「无前端构建链、无 IPC 契约维护、UI 测试更快」的节省。

---

## 附录 A：91 个 Tauri 命令 → Go 用例（不再是 IPC）

> v0.2 中这些不再是「命令」，而是 `internal/app` 的用例方法或 `Snapshot` 字段；列出映射以保证功能不遗漏。

| 领域 | Go 归属 | 覆盖的上游命令 |
|---|---|---|
| 应用 | `app/usecase_app.go` | `get_app_dir`、`open_app_dir/core_dir/logs_dir`、`restart_app`、`exit_app`、`open_devtools`、`copy_clash_env`、`get_app_uptime`、`get_system_info`、`get_system_hostname`、`get_network_interfaces(_info)`、`export_diagnostic_info`、`copy_icon_file`、`download_icon_cache` |
| 内核 | `app/usecase_core.go` + `core/manager` | `get_clash_info`、`get_runtime_config/yaml/logs`、`patch_clash_config`、`patch/get_clash_mode`、`change_clash_core`、`upgrade_clash_core`、`restart_core`、`get_core_startup_error`、`get_proxy_view`、`get/update_runtime_proxy_chain_config`、`record_selected_node`、`switch_proxy_node`、`test_delay`、`sync_runtime_providers`、`get_clash_logs`、`get_runtime_state`、`get_pending_failures`、`get_sidecar_failure` |
| 设置 | `app/usecase_config.go` | `get/patch_verge_config`、`set_dns_override`、`take_*_notice`（改为 Toast 队列） |
| 订阅 | `app/usecase_profile.go` + `profile/` | `get_profiles`、`enhance_profiles`、`patch_profiles_config`、`view/patch/create/import/reorder/update/delete_profile(_file)`、`get_next_update_time` |
| DNS | `app/usecase_dns.go` | `get/save/apply/validate_dns_config`、`get_dns_config_content` |
| 内核数据 | `mihomo/client`（视图直接读快照） | 原由 `tauri-plugin-mihomo` 提供的 proxies/connections/rules/logs/traffic/memory/providers |
| 系统代理 | `net/sysproxy` + `app` | `get_sys_proxy`、`get_auto_proxy`、`get_embedded_server_port`（PAC 端口） |
| 网络 | `net/ports` | `probe_listener`、`save_proxy_ports` |
| 服务 | `privilege/client` | `install/uninstall/reinstall/repair_service`、`continue_with_sidecar` |
| 备份 | `backup/` | 本地 6 个 + WebDAV 5 个命令 |
| 解锁 | `unlock/` | `get_unlock_items`、`check_media_unlock(_item)` |
| 更新 | `updater/` | `install_update`、`cancel_update_download` |
| UWP | `app/usecase_uwp.go` | `invoke_uwp_tool` |
| 轻量 | `app/usecase_window.go` | `entry_lightweight_mode` |

## 附录 B：与 v0.1 / 上游的能力差异清单

| 能力 | Clash Verge | MyClash v0.2 | 处置 |
|---|---|---|---|
| CSS 注入 | ✅ | ❌ | OUT-08，改主题预设（ST-22） |
| 自定义字体 | ✅ | ✅ `Theme.Font` | 保留 |
| Toast 位置四角 | ✅ | ✅ 容器对齐 | 保留 |
| 节点图标/订阅图标 | ✅ 远程下载 | ✅ `ui.Image` + 本地缓存 | 保留 |
| 大列表虚拟化 | ✅ | ✅ `ui.List/Table/Outline` | 保留 |
| 表格列拖动/排序 | ✅ | ✅ `ui.Table` | 保留 |
| YAML 编辑 | ✅ Monaco | ✅ `ui/editor`（YAML） | 保留，Schema 提示降级（R4） |
| 更新日志 Markdown | ✅ | ✅ `ui/markdown` | 保留 |
| 内置 Web 面板 | ❌（只开浏览器） | ✅ 可选（`ui.WebView`） | 增强 |
| 浏览器 DevTools | ✅ | ✅ `ui.Inspector` | 等价 |
| 网页版（浏览器运行） | ❌ | 可选（`mygo build -platform web`） | 可选增强，非目标 |
| 界面插件生态 | CSS/HTML | ❌ | OUT-08 |

---

*第 2 步（v0.2）产出完毕。下一步建议：用 `speckit-specify` 以「M1 垂直切片」为第一个 feature（首页 + 代理页 + 系统代理 + 托盘），把本文档 §5.1–5.2 与 §12 转成可执行任务。*
