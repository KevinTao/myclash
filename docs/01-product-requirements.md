# MyClash 功能需求文档（以 Clash Verge Rev 为功能基线）

| 项 | 内容 |
|---|---|
| 文档编号 | MYCLASH-PRD-001 |
| 版本 | v0.3（需求基线；完成完备性审计，见 §12） |
| 状态 | Draft |
| 基线来源 | `clash-verge-rev` v2.6.0，commit `389dddf51204984e91a9769c3dee08db2eeefbb2`（2026-11-10） |
| 重写技术底座 | [mygo](https://github.com/egoist/mygo) v0.8.3，commit `fececd37d75f0d1d704c7be4321235b15ac99beb`（MIT） |
| 许可约束 | Clash Verge Rev 为 GPL-3.0；其内置内核 mihomo 亦为 GPL-3.0。本项目若复用其代码、配置格式或内核，须整体按 GPL-3.0 分发（详见 8.3 与架构文档 §7） |
| 相关工作 | 第 2 步《技术架构》见 `docs/02-technical-architecture.md` |

> **v0.2 变更**：产品 UI 采用 **mygo 原生 UI（Go 绘制）**，不使用 WebView/HTML/CSS/JS 前端。因此与 Web 定制相关的需求（如 CSS 注入）被移除或改写，见 §2.5 与 OUT-08。
>
> **v0.3 变更**：对 91 个上游命令、全部设置键与后端模块做了完备性审计，修正 4 处事实错误、细化 8 处歧义、新增 13 条编号需求，见 §12。
>
> 说明：本文档只描述「要做什么」，不描述「怎么实现」。所有需求条目均可追溯到上游源码位置（`路径:行号`）或运行时可验证行为。凡属推断而非源码直证的内容，标注「（推断）」。

---

## 1. 文档说明

### 1.1 目的

用一份可评审、可追踪、可验收的功能需求文档，锁定 MyClash（Clash Verge Rev 的 Go + MyGo 重写版）第一版的**功能边界**，作为后续 `speckit` 的 spec / plan / tasks 的上游输入。

### 1.2 范围

- **包含**：桌面客户端的全部用户可见功能、随应用运行的后台任务、系统集成点、数据与配置格式、非功能指标、平台矩阵。
- **不包含**：代理内核（mihomo）自身的协议实现与规则引擎——本项目只做内核的**托管、配置生成与观测**，不重写内核。

### 1.3 优先级定义

| 级别 | 含义 | 处置 |
|---|---|---|
| **P0** | 首版（M1）必须可用，缺失则产品不可用 | 必须实现 |
| **P1** | 首版应有，缺失会明显降级体验 | 计划实现，可延后一个小里程碑 |
| **P2** | 增强项，可在稳定后补齐 | 排入 backlog |

### 1.4 需求编号约定

`模块前缀-序号`。模块前缀：

| 前缀 | 模块 | 前缀 | 模块 |
|---|---|---|---|
| `HM` | 首页 Dashboard | `ST` | 设置 Settings |
| `PX` | 代理 Proxies | `TR` | 托盘与全局快捷 |
| `PF` | 订阅/配置 Profiles | `PL` | 平台集成 |
| `CN` | 连接 Connections | `BG` | 后台任务 |
| `RL` | 规则 Rules | `DM` | 数据模型 |
| `LG` | 日志 Logs | `NFR` | 非功能需求 |
| `UL` | 解锁检测 Unlock | `OUT` | 范围外 |
| `SB` | 太阳系背景与地平线 | | |

---

## 2. 产品定位

### 2.1 一句话定位

一款**单文件、低内存、跨平台**的规则代理客户端：以 mihomo 为内核，提供订阅管理、可视化规则/代理编辑、系统代理与 TUN 接管、连接与流量观测、备份同步与自动更新。

### 2.2 目标用户

| 用户 | 诉求 | 关键功能 |
|---|---|---|
| 普通用户 | 导入订阅即可用，不碰 YAML | 订阅导入 / 一键更新 / 系统代理开关 / 托盘快捷切换 |
| 进阶用户 | 自定义规则、策略组、链式代理 | 可视化规则/代理/策略组编辑、Merge & Script 覆写、链式代理 |
| 运维/自建机场用户 | 多订阅、定时更新、备份迁移 | 多配置管理、自动更新、WebDAV 备份、诊断导出 |
| 排障用户 | 看清流量与连接 | 连接列表、实时日志、流量图、解锁检测 |

### 2.3 平台与运行环境

| 平台 | 最低版本 | 运行依赖 | 提权需求 |
|---|---|---|---|
| macOS | 12+（Intel / Apple Silicon） | 无（原生 UI 由 Metal 绘制） | TUN 需 root 服务；系统代理在部分网络服务上需管理员 |
| Windows | 10 1809+ / 11（x64、arm64） | 无（原生 UI 由 Direct3D 11 绘制）；仅在启用「内置 Web 面板」时才需 WebView2 | TUN 需管理员；系统代理可由普通用户写注册表 |
| Linux | x64 / arm64 | 仅 GTK3；托盘需 libayatana-appindicator3；仅在启用「内置 Web 面板」时才需 WebKitGTK 4.1 | TUN 需 root；系统代理写 gsettings/环境 |

> Clash Verge 声明的平台为 Windows x64/x86、Linux x64/arm64、macOS 11+（`README.md:34`）。MyGo 的下限是 macOS 12 / Win10 1809 / GTK3+WebKitGTK（`docs/README.md:190-196`），故 MyClash 的 macOS 下限上移到 12。

### 2.4 兼容目标（重要）

第一版必须做到「用户从 Clash Verge 迁移无感」：

| 兼容项 | 要求 |
|---|---|
| 深链 | 必须响应 `clash://` 与 `clash-verge://`（`src-tauri/tauri.conf.json:51-56`） |
| 订阅链接导入 | 支持 `clash://install-config?url=<encodeURIComponent(subscriptionUrl)>` |
| 数据目录 | 默认沿用 `~/.config/clash-verge`（macOS 为 `~/Library/Application Support/io.github.clash-verge-rev.clash-verge-rev`）下的布局，或提供一键导入 |
| 配置文件 | 能读取并继续使用 `verge.yaml`、`profiles.yaml`、`profiles/` 目录、`merge.yaml`/`script.js` |
| 内核配置产物 | 生成与原版同构的 `clash-verge.yaml`（运行配置） |
| 外部控制器 | 默认 `127.0.0.1:9097`（`src-tauri/src/constants.rs:4`），供 yacd/metacubexd 等 Web UI 使用 |

### 2.5 实现形态约束（原生 UI）

产品界面由 **mygo 原生 UI（Go + GPU 绘制）** 实现，**不是网页**。由此产生以下约束，需求评审与验收都以此为前提：

| 约束 | 影响 |
|---|---|
| 无 HTML / CSS / JS 运行时 | 不存在「用 CSS 注入改皮肤」的能力；主题由应用内的主题对象（色板、字体、间距、圆角、滚动条样式）决定 |
| 无浏览器存储 | 不依赖 localStorage/IndexedDB；所有界面状态由 Go 保存 |
| 系统原生控件语义 | 输入框、开关、下拉、表格、菜单、对话框、Toast 都是应用自绘/系统风格，键盘与输入法行为按平台一致 |
| 可访问性由框架提供 | 需为图标按钮、图表等补充可读名称与角色（NFR-12） |
| 大列表由框架虚拟化 | 表格/列表/树只构建可见行（NFR-04 由框架保证，业务侧只需保证数据不重复拷贝） |
| 支持 RTL | 阿拉伯语/波斯语按逻辑边布局（NFR-11） |
| 可选内嵌 Web 面板 | 可在原生窗口内嵌一个系统 WebView 用于显示 yacd/metacubexd 等外部面板；这是唯一涉及 Web 技术的区域，需按不可信内容隔离 |

---

## 3. 关键用户场景

| # | 场景 | 期望结果 |
|---|---|---|
| S1 | 首次安装 → 粘贴订阅链接 → 开启系统代理 | 3 步内进入可用状态，首页显示当前节点与延时 |
| S2 | 节点变慢 → 打开代理页 → 全组测速 → 选低延时节点 | 测速进度可见、结果按颜色分级、选择被记忆 |
| S3 | 某网站走错线路 → 规则页搜索域名 → 定位到策略组 | 一键跳到代理页对应组 |
| S4 | 订阅到期换机场 → 导入第二个订阅 → 切换 | 旧订阅保留，切换后内核热重载，流量统计重置 |
| S5 | 排障：某应用无法联网 | 打开连接列表看进程/规则命中，打开日志看内核报错 |
| S6 | 装机迁移 | WebDAV 备份 → 新机恢复 → 一切设置与订阅回来 |
| S7 | 只想挂后台 | 关闭窗口进托盘 / 轻量模式释放 webview 内存，内核继续工作 |

---

## 4. 信息架构

### 4.1 主导航（左侧边栏，8 项，顺序可拖拽调整）

| 顺序 | 页面 | 路由 | 职责 | 证据 |
|---|---|---|---|---|
| 1 | 首页 Home | `/` | 仪表盘、快捷开关、当前状态总览 | `src/pages/_navigation.tsx:37-42` |
| 2 | 代理 Proxies | `/proxies` | 策略组与节点选择、测速、链式代理 | `src/pages/_navigation.tsx:43-47` |
| 3 | 配置 Profiles | `/profiles` | 订阅与配置文件的增删改查、覆写与可视化编辑 | `src/pages/_navigation.tsx:48-52` |
| 4 | 连接 Connections | `/connections` | 活动/已关闭连接实时列表 | `src/pages/_navigation.tsx:53-57` |
| 5 | 规则 Rules | `/rules` | 生效规则与规则提供者 | `src/pages/_navigation.tsx:58-62` |
| 6 | 日志 Logs | `/logs` | 内核日志实时流 | `src/pages/_navigation.tsx:63-67` |
| 7 | 解锁 Unlock | `/unlock` | 流媒体/AI 服务解锁检测 | `src/pages/_navigation.tsx:68-72` |
| 8 | 设置 Settings | `/settings` | 全部配置项 | `src/pages/_navigation.tsx:73-77` |

导航支持：折叠/展开（`collapse_nav_bar`）、悬停跳转导航（`enable_hover_jump_navigator` + 延时）、图标风格切换、顺序自定义（`menu_order`）。

顺序编辑采用「解锁—拖拽—锁定」模式：默认锁定，点击「解锁」后才可拖拽重排，另有「恢复默认顺序」；顺序持久化，新增页面出现在末尾。

### 4.2 全局元素

| 元素 | 要求 | 证据 |
|---|---|---|
| 标题栏 | 原生窗口标题栏（可自绘/隐藏系统标题栏，保留窗口按钮区）；可选「优先系统标题栏」 | `src/pages/proxies.tsx:152`、`verge.rs:102`（`prefer_system_titlebar`） |
| 通知 | 右下/左下/右上/左上可选的应用内 toast；系统通知用于关键事件 | `verge.rs:72`（`notice_position`） |
| 设置搜索 | 设置项全文检索（含别名、跨平台过滤、跳转到对应弹窗） | `src/components/setting/settings-catalog.ts:3-21` |
| 错误边界 | 页面级错误捕获 + 刷新按钮 + 详情 | `src/locales/en/shared.json` `.feedback.errors.*` |
| 启动遮罩 | 冷启动到内核就绪期间的加载遮罩 | `src/pages/_layout/hooks/use-loading-overlay.ts` |

### 4.3 托盘（常驻）

菜单项（`src-tauri/src/core/tray/menu_def.rs`、i18n `tray.*`）：

```
显示主面板
规则模式 / 全局模式 / 直连模式      （单选，带勾选态）
代理组 ▸ （各策略组及其节点，可展开直接切换）
系统代理（勾选态）
TUN 模式（勾选态）
轻量模式
---
关闭所有连接
复制环境变量
重启内核
重启应用
---
打开配置目录 / 内核目录 / 日志目录
应用日志 / 内核日志
版本信息
更多 ▸
---
退出
```

### 4.4 对话框清单

| 对话框 | 用途 | 证据（locale 键） |
|---|---|---|
| 端口设置 | mixed/socks/http/redir/tproxy 端口、随机、冲突校验 | `settings.modals.clashPort.*` |
| TUN 设置 | stack/device/auto-route/排除路由/strict-route/DNS 劫持/MTU/auto-redirect | `settings.modals.tun.*` |
| 系统代理设置 | 主机、PAC 模式与内容、绕过列表、代理守卫 | `settings.modals.sysproxy.*` |
| DNS 覆写 | 按配置覆盖 DNS 全字段 | `settings.modals.dns.*` |
| 热键设置 | 8 个功能键 + 全局开关 | `settings.modals.hotkey.*` |
| 杂项设置 | 日志、测速、连接、布局 | `settings.modals.misc.*` |
| 轻量模式 | 自动进入与延时 | `settings.modals.liteMode.*` |
| 备份 | 本地/WebDAV/自动备份/历史 | `settings.modals.backup.*` |
| 更新 | 版本说明、下载进度、安装 | `settings.modals.update.*` |
| 外部控制器 | 地址/密钥/复制 | `settings.sections.externalController.*` |
| External CORS | 允许来源、允许私有网络 | `settings.sections.externalCors.*` |
| Web UI 列表 | 打开外部面板（yacd/metacubexd） | `settings.modals.webUI.*` |
| 网络接口 | 接口/IP/MAC 查看 | `settings.modals.networkInterface.*` |
| 隧道 Tunnels | 端口转发规则 CRUD | `settings.sections.clash.form.fields.tunnels.*` |
| 服务迁移/提权引导 | 安装服务、切到服务模式、继续用 sidecar | `layout.components.serviceMigration.*`、`src/locales/en/layout.json` |

---

## 5. 功能需求

> 表格列：编号 / 优先级 / 需求描述 / 验收标准。证据行给出上游实现位置。

### 5.1 首页 Dashboard（HM）

首页由**可配置显隐的卡片**组成，默认显示 profile/proxy/network/mode/traffic/clashinfo/systeminfo/test/ip 九张（`src/pages/home.tsx:89-100`）。

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| HM-01 | P0 | 卡片式仪表盘，支持逐卡显隐并持久化 | 关闭某卡后立即隐藏；重启后保持；有「首页设置」入口 |
| HM-02 | P0 | 实时流量卡：上传/下载速率、累计流量、活跃连接数、内核内存占用、折线/面积图 | 1s 刷新；断流时速率归零；图形平滑/折线样式可切；窗口失焦可暂停渲染 |
| HM-03 | P0 | 当前代理卡：当前策略组、当前节点、延时（颜色分级：极佳/良好/一般/较高/超时/未测） | 「切换节点」浮层以紧凑单行显示完整节点，支持切组、单节点与整组测速；直连/全局模式显示对应标签；内核未就绪显示「未初始化」 |
| HM-04 | P0 | 代理模式卡：规则/全局/直连三态切换 | 切换立即生效并写回内核；失败有错误提示；与代理页模式按钮联动 |
| HM-05 | P1 | 系统代理 / TUN 快捷开关卡，带状态徽标（已启用/已禁用/TUN 需服务） | 无服务时点 TUN 弹出提权引导而不是静默失败 |
| HM-06 | P0 | 当前配置卡：配置名、流量用量、到期时间、切换入口、更新时间 | 与配置页状态一致；用量/到期缺失时优雅降级 |
| HM-07 | P1 | Clash 信息卡：内核版本、混合端口、系统代理地址、运行时长、规则条数 | 数值与设置/规则页一致 |
| HM-08 | P1 | 系统信息卡：OS、开机自启、运行模式（Service / Sidecar / 管理员）、Verge 版本、最后检查更新时间 | 运行模式徽标准确反映实际内核托管方式 |
| HM-09 | P2 | IP 信息卡：本机出口 IP、ASN、ISP、组织、位置、时区；支持自动刷新与多数据源失败降级 | 断网显示错误并可重试；不向非必要第三方泄露订阅信息 |
| HM-10 | P2 | 网络检测卡：用户自定义检测项列表（每项含名称、图标、URL），逐项显示延迟；可增删改、可全部重测 | 检测项持久化（`test_list`）；单项失败不影响其他项；重测有进行中态 |
| HM-11 | P1 | 轻量模式入口 | 点击后主窗口销毁、内核继续运行、托盘可恢复 |

### 5.2 代理 Proxies（PX）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| PX-01 | P0 | 渲染全部策略组，支持 select / url-test / fallback / load-balance / relay 类型的差异化展示 | 组类型图标与行为正确；relay 组按顺序展示链 |
| PX-02 | P0 | 点击节点即切换（写回内核并记忆「上次选择」） | 重启应用后当前节点保持 |
| PX-03 | P0 | 组内排序：默认顺序 / 按延时 / 按名称 | 排序不改变内核实际顺序，仅影响展示 |
| PX-04 | P0 | 批量测速：单节点、整组、全部；可配置测速 URL 与超时；结果缓存 30 分钟 | 测速中显示进度态；超时/失败有区分色；可重置测速结果 |
| PX-05 | P0 | 搜索过滤（组名/节点名），可与排序叠加 | 过滤不丢选中项 |
| PX-06 | P1 | 显示密度切换（紧凑/详细）、策略组图标显示 | 紧凑模式以细分隔线展示多列单行节点，窗口变窄时减少列数。详细模式展示节点类型和延时详情，两种模式均可切组和测速 |
| PX-07 | P1 | 代理提供者（proxy-provider）列表，支持单个/批量更新 | 更新中有 loading；失败提示可重试 |
| PX-08 | P0 | 模式切换按钮组（规则/全局/直连）；内核不可用时给空态与「重启内核」入口 | 模式切换失败必须报错而非静默 |
| PX-09 | P1 | 链式代理：选择入口/出口节点构建代理链，带风险确认、最小节点数校验、退出时清理 | 退出链式模式后运行时配置清除；重复节点拒绝 |
| PX-10 | P1 | 跨页「定位」：从连接/规则跳转到对应策略组并高亮 | 目标组自动展开、滚动到位 |
| PX-11 | P0 | 空态/异常态：无订阅、订阅未激活、内核不可用、无代理信息，各带可执行动作 | 每种空态文案与动作明确（打开配置页/重启内核/查看日志） |
| PX-12 | P2 | 节点数为 0 时提示检查订阅或内核日志 | 提示可达 |

### 5.3 配置与订阅 Profiles（PF）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| PF-01 | P0 | 导入订阅：URL 粘贴、剪贴板、本地文件、二维码；非法 URL/非 YAML 拒绝并提示 | 导入成功即出现在列表并可切换；失败原因清晰 |
| PF-02 | P0 | 远程订阅项字段：名称、描述、URL、UA、HTTP 超时、更新间隔、是否走系统代理、是否走内核代理、忽略证书错误、是否允许自动更新 | 每个字段可编辑并持久化 |
| PF-03 | P0 | 本地配置文件：新建空配置 / 导入本地 YAML | 本地项可编辑、可切换 |
| PF-04 | P0 | 配置切换（reactivate）、拖拽排序、单条删除、批量选择删除 | 切换后内核热重载；排序持久化；删除当前项有确认 |
| PF-05 | P0 | 更新订阅：单条 / 全部 / 通过代理更新；展示上次/下次更新时间与失败状态 | 间隔下限 24h（`constants.rs:60`）；失败不清空旧数据 |
| PF-06 | P0 | YAML 编辑器：语法高亮、Schema 提示、格式化、只读态、未保存拦截 | 语法错误定位到行；保存后触发生效 |
| PF-07 | P1 | Merge 覆写与 Script 脚本：全局级 + 配置级；可指定执行顺序与优先级 | 覆写结果可在「查看运行时配置」中验证；被 GUI 覆盖的字段有提示 |
| PF-08 | P1 | 可视化规则编辑器：20+ 规则类型（DOMAIN/DOMAIN-SUFFIX/DOMAIN-KEYWORD/DOMAIN-REGEX/GEOSITE/GEOIP/IP-CIDR/IP-ASN/SRC-*/DST-PORT/IN-PORT/PROCESS-*/NETWORK/UID/SUB-RULE/RULE-SET/AND/OR/NOT/MATCH），支持前置/后置插入、no-resolve | 生成的规则能通过内核校验；非法条件有行内错误 |
| PF-09 | P1 | 可视化代理编辑器：多 URI 粘贴导入、前置/后置、删除 | 支持 ss/vmess/trojan/hysteria2 等常见 URI |
| PF-10 | P1 | 可视化策略组编辑器：类型、名称（唯一性校验）、图标、包含全部/全部代理/全部 provider、过滤与排除正则、排除类型、健康检查 URL/期望状态/间隔/最大失败次数、懒加载、隐藏、禁用 UDP、接口名、routing-mark、指定 provider | 字段与内核 schema 对齐；保存即生效 |
| PF-11 | P2 | 二维码分享当前配置 | 扫码可导入 |
| PF-12 | P2 | 打开订阅主页（profile `home` URL） | 使用系统浏览器打开 |
| PF-13 | P1 | 查看运行时配置（最终生成的 YAML，只读） | 与实际下发内核内容完全一致 |
| PF-14 | P1 | 导入/切换的结果通知：成功、需刷新、丢弃键（GUI 与 YAML 冲突）、强制刷新 | 丢弃键提示可追溯具体字段 |
| PF-15 | P1 | 订阅图标：可指定本地图片或远程 URL；下载后缓存到 `icons/`，替换时清理旧版本；文件名做路径穿越校验 | 图标在列表与托盘代理组中正确显示；非法文件名被拒 |
| PF-16 | P2 | 用量与到期提示：订阅信息缺失时不报错；接近流量上限或即将到期时给出提示 | 缺失字段优雅降级；告警只提示一次/每周期一次 |

自定义规则与链式代理在订阅间共享。保存时分别用编辑中的订阅和当前订阅校验，更改生效后内核继续使用当前订阅及其策略组选择。

### 5.4 连接 Connections（CN）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| CN-01 | P0 | 活动连接 / 已关闭 两个视图；活动视图实时刷新 | 关闭的连接进入已关闭列表 |
| CN-02 | P0 | 列：主机、类型、规则、代理链、进程、源地址、目的地址、目的端口、上传/下载速率、时间 | 数据与内核 `/connections` 一致 |
| CN-03 | P1 | 列管理器：列显隐与拖拽排序，配置持久化 | 刷新后顺序保持 |
| CN-04 | P1 | 排序：默认 / 上传速率 / 下载速率 | 排序稳定不抖动 |
| CN-05 | P0 | 关闭单条连接 / 全部连接 | 立即从列表消失；内核侧同步 |
| CN-06 | P1 | 自动关闭连接：在**切换节点、切换模式、开关系统代理**等「链路变化」时结束全部现存连接，避免旧连接继续走旧链路（默认开启） | 任一切换动作后连接列表清空；关闭该开关时连接保留；失败不阻断切换 |
| CN-07 | P2 | 搜索与复制（主机、进程、规则） | 复制的文本可直接用于规则编写 |

### 5.5 规则 Rules（RL）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| RL-01 | P0 | 规则列表：序号、类型、内容、策略；支持搜索过滤 | 与内核 `/rules` 一致；匹配顺序即生效顺序 |
| RL-02 | P1 | 规则提供者（rule-provider）列表与更新（单个/全部） | 更新后规则列表随之刷新 |
| RL-03 | P1 | 规则行可跳转到对应策略组（联动 PX-10） | 目标组定位准确 |
| RL-04 | P2 | 规则计数展示（首页 Clash 信息卡复用） | 数值一致 |

### 5.6 日志 Logs（LG）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| LG-01 | P0 | 内核日志实时流：时间、级别、消息；级别过滤 debug/info/warn/error/all | 高频日志下 UI 不卡顿（见 NFR-05） |
| LG-02 | P1 | 暂停/继续、清空、正序/倒序切换 | 暂停期间缓存策略明确（不丢关键错误） |
| LG-03 | P1 | 应用日志：查看运行时日志、打开日志目录 | 与应用日志文件内容一致 |

### 5.7 解锁检测 Unlock（UL）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| UL-01 | P1 | 对 12 个服务做解锁检测：Netflix、Disney+、YouTube、Prime Video、Bahamut、Bilibili、Spotify、TikTok、ChatGPT、Claude、Gemini、Muse | 每项返回「解锁/仅自制剧/未解锁/失败」等状态并说明地区 |
| UL-02 | P1 | 单项检测与全部检测；检测请求经本机混合端口走当前代理；逐项流式回填结果；整体有超时 | 检测过程可见进度；单项超时不影响其他项；全部完成 ≤ 60s |
| UL-03 | P2 | 检测结果可复制/导出，用于反馈 | 文本可读 |

> 证据：`crates/clash-verge-media-unlock/src/*.rs`（12 个服务模块）、`cmd::get_unlock_items` / `check_media_unlock` / `check_media_unlock_item`（`src-tauri/src/ipc.rs:95-97`）。

### 5.8 设置 Settings（ST）

#### 5.8.1 系统与权限

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-01 | P0 | 系统代理开关：启用/禁用，状态实时回显 | 启用后系统设置里可见；无权限时给提权引导 |
| ST-02 | P0 | TUN 模式开关：需服务就绪；不可用时禁用并解释原因 | 服务缺失时开机自动关闭 TUN 并通知（`feat/tun.rs:20-40`） |
| ST-03 | P0 | 开机自启开关 | 与系统登录项一致；macOS 13+ 用 login item |
| ST-04 | P1 | 静默启动：开机后不显示主窗口，直接进轻量模式 | 自启 + 静默时托盘存在、主窗口不出现 |
| ST-05 | P0 | 服务管理：安装 / 卸载 / 重装 / 修复；服务迁移向导（切到服务模式 / 继续 sidecar） | 服务状态可见（已安装/运行中/版本不匹配） |

#### 5.8.2 Clash 内核

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-06 | P0 | 允许局域网连接（allow-lan）与绑定地址 | 开启后局域网可访问混合端口 |
| ST-07 | P0 | IPv6 开关 | 影响内核与 DNS 行为 |
| ST-08 | P1 | 统一延时（unified-delay）开关，默认开 | 影响测速结果一致性 |
| ST-09 | P1 | 内核日志级别：debug/info/warning/error/silent | 与日志页过滤联动 |
| ST-10 | P0 | 端口配置：mixed/socks/http/redir/tproxy；随机端口；端口占用检测与冲突提示；可疑端口自动回退 | 端口冲突时明确报错并给出可用端口；改端口后自动重启内核 |
| ST-11 | P1 | 内核切换（Release / Alpha）与内核升级、重启内核 | 切换后版本号变化；升级失败可回滚 |
| ST-12 | P1 | 外部控制器：启用开关（默认关闭）、监听地址、密钥（首次启用时自动生成随机值，可复制、可改） | 默认 `127.0.0.1:9097` + 随机 secret；未启用时仅内部通道监听，不监听 TCP |
| ST-13 | P2 | External CORS：允许来源列表、允许私有网络 | 第三方 Web UI 可访问，非法来源被拒 |
| ST-14 | P1 | Web UI 列表：内置若干面板地址模板，可用 `%host`/`%port`/`%secret` 占位符；可选在系统浏览器或内置 Web 面板窗口中打开 | 两种打开方式都可用；内置面板按不可信内容隔离 |
| ST-15 | P1 | Geo 数据更新（GeoIP/GeoSite/ASN） | 更新后规则匹配恢复 |
| ST-16 | P2 | UWP 回环豁免工具（Windows） | 勾选后 UWP 应用可走本机代理 |
| ST-17 | P1 | 隧道（tunnels）：本地地址/端口 → 目标地址/端口，可指定策略组、节点、协议白名单 | 规则写入内核 `tunnels` 并生效 |
| ST-18 | P2 | 网络接口查看：接口名、IPv4/IPv6、MAC | 与系统一致 |
| ST-19 | P1 | DNS 覆写：按配置（profile）独立设置，字段覆盖 nameserver/fallback/proxy-server-nameserver/direct-nameserver/nameserver-policy/fake-ip 段/hosts/enhanced-mode/respect-rules/prefer-h3/use-hosts/use-system-hosts/ipv6/geoip 过滤等 | 保存后生成 `dns_config.yaml` 并生效；关闭时回到订阅自带 DNS |

#### 5.8.3 外观、主题、布局

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-20 | P0 | 界面语言，14 种：ar, de, en, es, fa, id, ja, ko, pt, ru, tr, tt, zh-Hans, zh-Hant；首次启动跟随系统语言，无匹配时用英文 | 切换即时生效（含已打开的对话框）；缺失键回退英文；系统通知同步使用当前语言 |
| ST-21 | P0 | 应用统一使用深色外观 | 主窗口和托盘面板在任一系统外观下都使用深色；旧配置中的 `theme_mode` 值归一为 `dark` |
| ST-22 | P1 | 主题定制：主色、辅色、主/次文本色、info/warning/error/success 色、字体、圆角、间距密度、滚动条样式 | 改动即时生效并持久化；提供若干内置主题预设 |
| ST-23 | P1 | 布局选项：优先系统标题栏、流量图开关、内存占用显示、策略组图标、通知位置、悬停跳转导航与延时、导航图标风格、折叠导航、托盘图标风格（单色/彩色/关闭）、各状态专用托盘图标（系统代理/TUN/通用）、策略组显示模式（默认/内联/关闭）、模式行内展示、托盘速度显示、失焦暂停流量渲染 | 每一项改动即时可见 |

#### 5.8.4 基础与杂项

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-24 | P0 | 托盘左键点击：快捷面板（默认）/ 显示主窗口 / 弹出托盘菜单 / 不响应 | macOS 和 Windows 即时应用设置，Linux 保留原生托盘菜单 |
| ST-25 | P1 | 启动页：记住上次页面 / 指定页面 | 重启后落到配置的页面 |
| ST-26 | P2 | 启动脚本：应用启动后执行的脚本 | 失败不阻塞启动，有日志 |
| ST-27 | P2 | 复制代理环境变量到剪贴板，格式可选 bash / cmd / powershell / nushell / fish；使用内核实际生效的混合端口与代理主机 | 五种格式粘贴后均可用；默认格式按平台（非 Windows 为 bash，Windows 为 powershell） |
| ST-28 | P1 | 热键：打开/关闭面板、切换系统代理、切换 TUN、切规则/全局/直连、进入轻量模式、重新激活全部订阅；全局热键总开关 | 冲突检测；注册失败提示 |
| ST-29 | P1 | 杂项：应用日志级别/单文件大小/保留数量、自动关闭连接、自动检查更新、策略组列数（自动/1–4）、日志自动清理（永不/1/7/30/90 天）、自动延时检测与间隔、默认测速 URL 与超时 | 全部持久化并生效；日志清理不删除当日文件 |
| ST-29a | P1 | 内置增强（默认开启）：修正 hysteria 类型代理的 `alpn`（字符串→数组）、统一配置键为小写，可在设置中关闭 | 开启后 hysteria 节点握手正常；关闭后配置原样下发；改动可在运行时配置中看到 |

#### 5.8.5 系统代理细节

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-30 | P0 | 代理主机、PAC 模式与 PAC 内容编辑（`%mixed-port%` 占位符）、绕过列表（默认列表/自定义/有效性校验）、代理守卫（周期重设，含间隔 30s 与失败停止）、当前生效状态展示 | macOS 默认绕过列表含内网段与 `<local>`（`constants.rs:20-21`）；守卫停止有通知；无权限时给提权引导 |
| ST-30a | P1 | 系统代理「当前状态」需同时呈现：是否启用、代理主机与端口、PAC 地址（若启用自动配置）、绕过列表摘要 | 与系统设置面板一致；只读展示，不在打开页面时修改系统 |
| ST-31 | P1 | PAC 由内置 HTTP 服务提供（供系统代理引用） | 端口变化后 PAC 内容随之变化；PAC 关闭时端点返回 503（`utils/server.rs:197-218`） |

#### 5.8.6 备份与同步

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-32 | P1 | 本地备份：创建、列表、恢复、删除、导出、导入。备份包内容固定为：当前运行配置、设置（`verge.yaml`）、DNS 覆写（若存在）、订阅索引（`profiles.yaml`）、各订阅 YAML，以及已保存的全局自定义规则和链式代理 | 恢复前二次确认；恢复后自动重启内核并刷新界面；备份文件带版本与时间戳，恢复仅接受清单格式 v2 |
| ST-33 | P1 | WebDAV：地址/用户名/密码配置，创建、列表、恢复、删除 | 密码本地加密存储；失败提示明确 |
| ST-34 | P1 | 自动备份：定时（小时/天）与「配置变更即备份」，显示历史 | 与手动备份格式一致 |
| ST-35 | P2 | 备份历史列表：文件名、时间、平台标记 | 可一键恢复 |

#### 5.8.7 高级

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| ST-36 | P1 | 打开配置目录 / 内核目录 / 日志目录；查看运行时配置 | 使用系统文件管理器 |
| ST-37 | P0 | 检查更新 / 下载 / 取消 / 安装；展示版本说明（Markdown，含警告/提示分级） | 下载有进度与可取消；安装后自动重启 |
| ST-38 | P1 | 轻量模式设置：自动进入开关与延时 | 关闭窗口后按延时进入 |
| ST-39 | P2 | 打开 DevTools（开发构建） | 仅开发版可用 |
| ST-40 | P2 | 复制诊断信息到剪贴板：系统名称、系统版本、内核版本、架构、应用版本、运行模式、是否管理员 | 一键复制且内容可直接粘贴进 issue；不包含订阅 URL、密钥等敏感信息 |
| ST-41 | P0 | 退出应用：停止内核、清除本应用设置的系统代理、注销托盘/热键、落盘未保存状态 | 退出后系统代理不残留；再次启动无「已在运行」误判 |
| ST-42 | P1 | 帮助与关于：内置文档/使用手册入口、项目主页、社区入口；显示版本号、内核版本、许可信息 | 外链用系统浏览器打开；关于页可复制版本号 |
| ST-43 | P1 | 重启应用与重启内核的区分：重启内核（保持窗口）、重启应用（重建进程）；内核启动失败时以持久错误横幅呈现原因与「重试/查看日志」 | 两种重启语义不混淆；错误横幅在恢复后自动消失 |

### 5.9 托盘与全局交互（TR）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| TR-01 | P0 | 托盘菜单：见 §4.3，模式单选、代理组子菜单、系统代理/TUN 勾选 | 菜单状态与实际状态一致（打开菜单时刷新） |
| TR-02 | P1 | 托盘速度显示：标题显示 `↓/↑` 速率，定宽不抖动 | 数字用等宽处理；关闭后只显示图标 |
| TR-03 | P1 | 托盘图标风格：单色/彩色/关闭；系统代理与 TUN 启用时切换专用图标 | 图标随状态变化（`core/tray/mod.rs:80-82`） |
| TR-04 | P0 | 关闭窗口默认隐藏到托盘（macOS 切 accessory 激活策略），托盘可恢复 | 关闭不退出；Cmd+Q/退出菜单才退出 |
| TR-05 | P1 | 全局热键按 ST-28 生效，窗口聚焦时注册/失焦时释放系统快捷键（macOS Cmd+Q/Cmd+W 拦截） | 不与系统快捷键冲突 |
| TR-06 | P0 | 快捷面板显示内核状态和实时流量趋势，支持系统代理、TUN、分流模式、节点切换和延时测试 | 分组下拉与整组测速同排，节点以紧凑单行显示。策略组与节点列表独立于主窗口筛选，空组仍可切换。节点选中态随内核确认更新，失败时在面板内给出反馈，测速结果就地更新 |

### 5.10 平台集成（PL）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| PL-01 | P0 | 深链 `clash://`、`clash-verge://`：至少支持 `install-config?url=`，且能唤醒已运行实例 | 浏览器点击链接即可导入订阅 |
| PL-02 | P0 | 单实例：第二个实例把 argv（深链）转交首实例后退出 | 无双托盘图标、双内核 |
| PL-03 | P0 | 单实例通道鉴权：本地 HTTP 通道带随机 token，防本机其他进程伪造 | 无 token 请求被拒（`utils/server.rs:150-158`） |
| PL-04 | P1 | 系统通知：订阅更新失败、服务异常、内核崩溃、更新可用；仅对「需要用户知晓」的事件发系统通知，普通成功只做应用内 Toast；通知文案跟随应用语言 | 不产生通知轰炸；点击通知可聚焦到相关页面 |
| PL-05 | P2 | UWP 回环豁免（Windows） | 见 ST-16 |
| PL-06 | P1 | 网络变化监视：网络切换后重新校验/重设系统代理与 TUN 状态 | 换 Wi-Fi 后系统代理仍生效 |
| PL-07 | P0 | 提权：需要管理员的操作给出明确引导（macOS 授权对话框、Windows UAC、Linux pkexec/sudo） | 拒绝授权后回退到无提权可用功能，不崩溃 |
| PL-08 | P0 | 应用自动更新：检查→下载（可取消、有进度）→安装→重启；支持经内核代理重试；可配置检查频率与更新渠道（稳定版/预发布） | 更新包签名校验；失败可重试并保留当前版本；渠道切换后立即按新渠道检查 |
| PL-09 | P1 | 内核自动更新与 Release/Alpha 通道切换 | 校验摘要（`scripts/prebuild.mjs:669`） |
| PL-10 | P0 | 会话结束与信号处理：Linux 收到 SIGTERM/SIGINT/SIGHUP 时走完整退出流程（停内核、清系统代理、关 TUN）；Windows 注销/关机、macOS 退出同样触发清理 | 三个平台在「非正常退出路径」下都不残留系统代理与 TUN |
| PL-11 | P1 | 首次运行引导：无订阅、无配置时给出导入订阅的引导卡片与三步提示 | 新用户无需查文档即可完成「导入→启用→验证」 |
| PL-12 | P1 | 从 Clash Verge 迁移：检测旧版数据目录，提供导入向导（复制配置/订阅/设置），导入前预览将覆盖的内容 | 迁移后设置与订阅完整；可回退（导入前自动备份） |
| PL-13 | P1 | 卸载与残留清理：卸载时移除提权服务、系统代理、TUN 网卡/路由、开机自启项、深链注册；应用内提供「卸载服务」入口 | 卸载后系统无残留代理；重新安装无冲突 |
| PL-14 | P2 | 环境与权限诊断：一键检查运行依赖（GTK/托盘库/内核权限/服务状态/端口占用）并给出修复建议 | 每一项检查有明确结论与操作指引 |

### 5.11 后台任务（BG）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| BG-01 | P0 | 订阅自动更新：按每项间隔（≥24h）定时；显示下次更新时间；失败保留旧配置并通知 | 应用关闭再启动后计划不丢 |
| BG-02 | P0 | 代理守卫：周期性确认系统代理仍指向本应用；连续失败停止并通知 | 被杀软/系统重置后能自愈 |
| BG-03 | P1 | 自动延时检测：按间隔对默认组测速 | 不干扰用户手动测速 |
| BG-04 | P1 | 自动轻量模式：窗口关闭/失焦计时后销毁主窗口 | 托盘恢复后状态正常 |
| BG-05 | P2 | 日志自动清理：按保留天数清理应用与内核日志 | 不误删当日日志 |
| BG-06 | P1 | 自动备份：定时或变更触发 | 见 ST-34 |
| BG-07 | P1 | 配置变更防抖：连续变更合并为一次内核重载（300ms） | 快速切换端口不产生多次重启（`constants.rs:27`） |
| BG-08 | P1 | 运行状态健康检查：服务模式内核存活探测、失败上报、自动降级 sidecar | 状态徽标与实际一致；降级有通知 |
| BG-09 | P1 | 端口冲突探测与自动回退：保存端口前探测占用，冲突时提示并可自动回退到上次可用端口 | 冲突时选到可用端口并提示 |
| BG-10 | P1 | 失败项队列：内核启动失败、服务安装失败、订阅更新失败等进入「待处理」列表，可查看原因并重试；恢复后自动移除 | 失败项不丢失（重启后仍可见）；重试成功即出队 |

### 5.12 数据与配置（DM）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| DM-01 | P0 | 设置存储 `verge.yaml`，75 个顶层字段 + 主题子结构 10 项（见 §6.1），未知字段保留 | 手工编辑后可被读回；未知字段不被丢弃 |
| DM-02 | P0 | 订阅存储 `profiles.yaml`：`current` 指针 + `items[]`（`PrfItem`：uid/type/name/file/desc/url/selected/extra/updated/option/home） | 与上游格式兼容（`config/prfitem.rs:34-73`） |
| DM-03 | P0 | 订阅与覆写文件按 uid 落盘：`profiles/<uid>.yaml`、`profiles/<uid>.js`、`profiles/<uid>-merge.yaml` 等 | 目录结构兼容，可直接迁移 |
| DM-04 | P0 | 运行配置 `clash-verge.yaml`、校验配置 `clash-verge-check.yaml`、DNS `dns_config.yaml`、窗口状态 `window_state.json`；另需 `ui_state.json` 存界面状态（原生 UI 无 localStorage） | 文件名与上游一致（`constants.rs:64-67`）；界面状态重启后可恢复 |
| DM-05 | P1 | 写入原子性：临时文件 + fsync + rename；写入前保留上一版快照 | 断电/崩溃后配置不损坏 |
| DM-06 | P1 | 订阅信息解析：`subscription-userinfo` 头（upload/download/total/expire）写入 `extra` | 首页用量与到期正确 |
| DM-07 | P1 | 配置校验：生效前用内核解析校验，失败回滚到上一个可用配置 | 非法订阅不会把内核打挂 |
| DM-08 | P2 | 导入/导出全量数据包（zip） | 跨机迁移可用 |

### 5.13 计算与配置管道需求（对内核的输入契约）

用户可见语义上，必须保证如下**生效顺序**（与上游一致，`enhance/mod.rs:801-899`）：

1. 读取当前 profile 的原始 YAML；
2. 应用该 profile 的「可视化编辑」产物（rules / proxies / groups 三个文件的插入顺序：前置/后置）；
3. 合并默认配置（端口、allow-lan、ipv6、unified-delay、log-level、外部控制器、socks/http/redir/tproxy 开关）；
4. 应用内置增强脚本（可关）；
5. 应用 TUN 配置（来自 GUI 的 TUN 弹窗字段）；
6. 应用 DNS 覆写（若开启）；
7. 记录「权威字段」（GUI 拥有的键）；
8. 依次执行：全局 merge → 全局 script → 本配置 merge → 本配置 script；
9. 恢复权威字段（GUI 优先），并列出被丢弃的键告知用户；
10. 规范化（bind-address、清理空策略组、排序）；
11. 写出运行配置并热重载内核。

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| DM-09 | P0 | 上述顺序必须可复现，且脚本可访问 `$PROFILE_NAME`、`$MIXED_PORT` 等变量 | 任一阶段失败有明确错误与回滚；最终 YAML 与「查看运行时配置」一致 |
| DM-10 | P1 | GUI 权威字段与用户 YAML 冲突时，GUI 胜出并告知 | 丢弃键提示可定位 |
| DM-11 | P1 | 配置校验错误需分类并给出可操作文案：文件缺失、文件读取失败、YAML 语法错误、YAML 结构错误、脚本语法错误、脚本缺少 `main`、内核拒绝、超时、校验进程被终止 | 每类错误有独立文案；语法错误给出行号；校验失败时保留上一份可用配置 |

### 5.14 太阳系背景与地平线（SB）

| 编号 | 优先级 | 需求 | 验收标准 |
|---|---|---|---|
| SB-01 | P1 | 首页以完整地球待机，系统代理或 TUN 确认接管后沿用地平线动效，保留航线及节点标记 | 启动中及失败保持待机；接管全部结束后退回完整地球；返回首页以最新确认状态和节点落位 |
| SB-02 | P1 | 七个主导航页和设置页共享星空，每页有独立天体与固定机位 | 常规构图目标在窗口右侧，太阳露出自身直径约 1/5；首页地月构图与地平线按规格验收 |
| SB-03 | P1 | 任意两页沿图册的空间路线直接运镜，移动路径与光轴分别控制 | 28 条几何路线覆盖 56 个切页方向；快速切页从当前机位改线，最终抵达最新目标 |
| SB-04 | P1 | 完全离开视口的天体跳过绘制，动效结束后复用静态背景帧 | 前景持续刷新期间，背景主动帧请求和天体着色计数不增长 |
| SB-05 | P1 | 天体贴图按需准备与按预算淘汰 | 冷启动仅加载可见场景所需资源；慢加载、乱序完成和反复遍历时画面可用、缓存有界 |

完整规格、图册和验收口径见 [太阳系背景与地平线动效](../specs/009-solar-system-backdrop/spec.md)。

---

## 6. 数据规格

### 6.1 `verge.yaml` 字段清单（`config/verge.rs`：`IVerge` 75 个顶层字段 + `IVergeTheme` 10 项）

| 分组 | 字段 |
|---|---|
| 日志/语言 | `app_log_level`、`app_log_max_size`、`app_log_max_count`、`language` |
| 启动/外观 | `theme_mode`、`theme_setting`、`start_page`、`startup_script`、`enable_silent_start`、`enable_auto_launch` |
| 托盘 | `tray_event`、`tray_icon`、`common_tray_icon`、`sysproxy_tray_icon`、`tun_tray_icon`、`enable_tray_speed`、`menu_icon`、`menu_order`、`enable_tray_icon` |
| 布局 | `collapse_navbar`、`enable_hover_jump_navigator`、`hover_jump_navigator_delay`、`traffic_graph`、`enable_memory_usage`、`enable_group_icon`、`pause_render_traffic_stats_on_blur`、`proxy_layout_column`、`proxy_group_tools_position`、`tray_proxy_groups_display_mode`、`tray_inline_outbound_modes`、`notice_position`、`home_cards`、`web_ui_list` |
| 代理接管 | `enable_system_proxy`、`enable_tun_mode`、`enable_proxy_guard`、`proxy_guard_duration`、`enable_bypass_check`、`use_default_bypass`、`system_proxy_bypass`、`proxy_host`、`proxy_auto_config`、`pac_file_content` |
| 端口 | `verge_mixed_port`、`verge_socks_port`、`verge_socks_enabled`、`verge_port`、`verge_http_enabled`、`verge_redir_port`、`verge_redir_enabled`、`verge_tproxy_port`、`verge_tproxy_enabled` |
| 内核 | `clash_core`、`enable_external_controller`、`enable_builtin_enhanced`、`env_type` |
| 订阅 | `auto_check_update`、`default_latency_test`、`default_latency_timeout`、`enable_auto_delay_detection`、`auto_delay_detection_interval_minutes`、`auto_close_connection`、`test_list` |
| DNS | `enable_dns_settings`、`profile_dns_settings` |
| 热键 | `hotkeys`、`enable_global_hotkey` |
| 备份 | `enable_auto_backup_schedule`、`auto_backup_interval_hours`、`auto_backup_on_change`、`webdav_url`、`webdav_username`、`webdav_password` |
| 轻量 | `enable_auto_light_weight_mode`、`auto_light_weight_minutes` |
| 日志清理 | `auto_log_clean` |

> 主题子结构 `IVergeTheme`：`primary_color`、`secondary_color`、`primary_text`、`secondary_text`、`info_color`、`error_color`、`warning_color`、`success_color`、`font_family`、`css_injection`（`config/verge.rs:246-264`）。

### 6.2 目录布局（默认）

```
<AppData>/                         # macOS: ~/Library/Application Support/io.github.clash-verge-rev.clash-verge-rev
├── verge.yaml                     # 应用设置
├── profiles.yaml                  # 订阅索引（current + items[]）
├── profiles/                      # 每个订阅的 YAML/JS/覆写
│   ├── <uid>.yaml
│   ├── <uid>.js
│   └── <uid>-merge.yaml
├── clash-verge.yaml               # 运行配置（下发给内核）
├── clash-verge-check.yaml         # 校验用配置
├── dns_config.yaml                # DNS 覆写
├── window_state.json              # 窗口位置尺寸
├── ui_state.json                  # 界面状态（导航顺序、列宽/列显隐、折叠、上次页面）
├── logs/                          # 应用日志 + 内核日志
├── icons/                         # 订阅图标缓存
└── backups/                       # 本地备份
```

### 6.3 关键默认值

| 项 | 值 | 证据 |
|---|---|---|
| 外部控制器 | `127.0.0.1:9097` | `constants.rs:4` |
| 混合端口 | 7897 | `constants.rs:11` |
| SOCKS / HTTP | 7898 / 7899 | `constants.rs:12-13` |
| redir / tproxy | 7895 / 7896（tproxy 仅 Linux） | `constants.rs:8` / `constants.rs:10` |
| 订阅最小更新间隔 | 1440 分钟 | `constants.rs:60` |
| 配置变更防抖 | 300ms | `constants.rs:27` |
| TUN 默认栈 | `mips`（GUI 可选 gVisor/System） | `constants.rs:71` |
| TUN DNS 劫持 | `any:53` | `constants.rs:73` |
| unified-delay | 默认 `true` | `config/clash.rs:112` |
| macOS 默认绕过 | `127.0.0.1,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12,localhost,*.local,*.crashlytics.com,<local>` | `constants.rs:20-21` |

---

## 7. 非功能需求

| 编号 | 类别 | 需求 | 验收标准 |
|---|---|---|---|
| NFR-01 | 启动 | 冷启动到主界面可交互 ≤ 3s（不含内核首启）；内核就绪 ≤ 2s（本地配置） | M 系列 Mac / 主流 Windows 上测量 |
| NFR-02 | 内存 | 主窗口空闲 ≤ 60MB（原生 UI，无 WebView 进程）；轻量模式 ≤ 45MB | 明显优于 Clash Verge（其含 WebView 进程） |
| NFR-03 | 体积 | 单可执行文件（含内核）≤ 60MB；安装包 ≤ 45MB | 实测嵌入 mihomo 后 49MB（见架构文档 §5.5） |
| NFR-04 | 大列表 | 连接 2000 条、规则 10000 条时滚动 ≥ 55fps；节点 500 个的组操作不卡顿 | 虚拟化列表 |
| NFR-05 | 高频事件 | 流量 1Hz + 日志 1000 行/秒 + 连接 500 条/秒刷新时 UI 可用 | 事件合并/节流，不丢错误日志 |
| NFR-06 | 可靠性 | 内核崩溃自动重启（指数退避），最多连续 3 次后停下并提示 | 崩溃不导致应用退出 |
| NFR-07 | 配置安全 | 所有配置写入原子；保留最近一份可用快照；非法配置不生效 | 断电测试后配置可读 |
| NFR-08 | 退出清理 | 退出时必停内核、清除系统代理、注销托盘与热键 | 强杀（SIGKILL）后下次启动能自愈 |
| NFR-09 | 安全 | 外部控制器默认仅本机、带 secret；单实例通道需 token；不监听 0.0.0.0（除非用户显式开启 allow-lan） | 端口扫描无未授权访问 |
| NFR-10 | 隐私 | 不采集遥测；订阅与日志仅本地；诊断导出需脱敏 | 抓包无第三方上报 |
| NFR-11 | 国际化 | 14 种语言；缺失键回退 en；布局支持 RTL（ar/fa）；界面文案、应用内提示与**系统通知**都必须走同一套语言目录 | 切换语言无文字溢出/截断；系统通知语言与界面一致 |
| NFR-12 | 可访问性 | 键盘可达、焦点可见、对比度符合 WCAG AA；屏幕阅读器可读主要控件 | 键盘完成「导入订阅→开代理」全流程 |
| NFR-13 | 兼容性 | 现有 `verge.yaml` / `profiles.yaml` / 订阅文件可直接读取 | 从 Clash Verge 迁移后功能完整 |
| NFR-14 | 可观测性 | 结构化日志（级别、模块、时间）、支持导出诊断包 | 排障无需额外工具 |
| NFR-15 | 更新 | 自动更新包签名校验；支持增量（可选） | 篡改包被拒 |
| NFR-16 | 构建 | 三平台可交叉编译（纯 Go，无 cgo）；CI 产出 macOS dmg / Windows 安装器 / Linux deb/rpm/AppImage | 一条命令出全部产物 |

---

## 8. 约束与依赖

### 8.1 技术约束

- 应用主体为 **Go**，GUI 外壳用 mygo；**无 cgo**（mygo 的硬性规则，`AGENTS.md:14-17`）。
- 语言运行时要求 Go ≥ 1.27.3（mygo 的 `go.mod`）；本机当前 1.26.1，需先升级。
- 内核 mihomo 以 Go 库形式嵌入（已验证可行，见架构文档）或作为 sidecar 二进制托管。

### 8.2 外部依赖风险

| 风险 | 说明 | 缓解 |
|---|---|---|
| 内核仓库可用性 | 上游引用的 `github.com/MetaCubeX/mihomo` 仓库当前解析到一个无关的 Python 项目；但 Go 模块代理仍可拉取 `github.com/metacubex/mihomo`（实测 v1.19.33 可编译运行） | 锁定模块版本 + 校验和；镜像/私有 fork；不依赖 GitHub releases 的运行时下载（或提供镜像） |
| 内核自报版本 | 模块 tag 为 v1.19.33，但内核 `/version` 返回 `{"meta":true,"version":"1.10.0"}` | 以模块版本为准，UI 展示需兼容 |
| Geo 数据 | GeoIP/GeoSite/ASN 需额外下载（约数十 MB） | 首启按需下载 + 可配置镜像；失败时规则降级提示 |

### 8.3 许可

- Clash Verge Rev：GPL-3.0-only（`package.json:4`、`src-tauri/Cargo.toml:6`）。
- mihomo：GPL-3.0。
- mygo：MIT。
- **结论**：只要链接/分发 mihomo，整个应用即为 GPL-3.0 衍生作品，必须开源并提供构建源码。功能规格（本文档）与「按规格重写」不改变这一事实，因为内核是 GPL。若需闭源，只能不捆绑内核、由用户自备内核二进制（但仍受「分发同一作品」边界约束，需法务确认）。

---

## 9. 范围外（第一版不做）

| 编号 | 内容 | 理由 |
|---|---|---|
| OUT-01 | 自研代理协议实现、规则引擎 | 复用 mihomo |
| OUT-02 | 移动端（iOS/Android） | 平台与权限模型不同 |
| OUT-03 | 账号体系/云端订阅商店 | 产品定位不含 |
| OUT-04 | 遥测与用户行为分析 | 隐私原则（NFR-10） |
| OUT-05 | 自研 Web 面板（重造 yacd/metacubexd） | 外部面板用系统浏览器或内嵌 Web 视图打开（ST-14），不自研 |
| OUT-06 | 多语言语音/朗读 | 无需求 |
| OUT-07 | TUN 之外的高级网络接管（如 eBPF 全流量） | 依赖平台特性，非首版目标 |
| OUT-08 | CSS 注入、用户 HTML/JS 插件、Web 端自定义皮肤 | 原生 UI 无 CSS/JS 运行时，等价能力改为内置主题预设（ST-22） |

---

## 10. 里程碑与优先级统计

| 里程碑 | 内容 | 覆盖需求 |
|---|---|---|
| **M1 可用内核** | 应用外壳、内核托管、订阅导入与切换、代理页、系统代理、托盘、设置读写 | 全部 P0 的 80% |
| **M2 接管与观测** | TUN + 提权服务、连接/规则/日志页、流量图、代理守卫 | 剩余 P0 + 关键 P1 |
| **M3 编辑与备份** | 可视化规则/代理/组编辑、Merge/Script、WebDAV 备份、解锁检测 | P1 |
| **M4 体验打磨** | 主题/布局、多语言、自动更新、诊断、可访问性 | P1/P2 |
| **M5 迁移与发布** | 配置迁移工具、签名/公证、包管理器分发 | NFR |

需求统计（v0.3 实测计数）：功能需求 **141 条**（P0 51、P1 69、P2 21）+ 非功能需求 **16 条**（NFR-01～16），合计 **157 条编号需求**；其中 13 条为 v0.3 审计新增。

---

## 11. 追踪矩阵（需求 → 上游证据）

| 需求组 | 上游证据（示例） |
|---|---|
| HM-* | `src/pages/home.tsx:89-100`、`src/components/home/*`、`home.json` |
| PX-* | `src/pages/proxies.tsx`、`src/components/proxy/*`、`proxies.json` |
| PF-* | `src/pages/profiles.tsx`、`src/components/profile/*`、`profiles.json`、`config/prfitem.rs:34` |
| CN-* | `src/pages/connections.tsx`、`connections.json` |
| RL-* | `src/pages/rules.tsx`、`rules.json` |
| LG-* | `src/pages/logs.tsx`、`logs.json` |
| UL-* | `src/pages/unlock.tsx`、`crates/clash-verge-media-unlock/src/*` |
| ST-* | `src/components/setting/*`、`settings.json`（429 键）、`config/verge.rs` |
| TR-* | `src-tauri/src/core/tray/*`、`tray.*` i18n |
| PL-* | `src-tauri/src/utils/server.rs`、`lib.rs:80-96`、`core/updater.rs` |
| BG-* | `src-tauri/src/core/timer.rs`、`proxy_control.rs`、`lightweight.rs` |
| DM-* | `src-tauri/src/config/*`、`src-tauri/src/enhance/*` |
| SB-* | [MyClash 太阳系背景规格与运镜图](../specs/009-solar-system-backdrop/spec.md) |
| 命令面 | `src-tauri/src/ipc.rs:6-98`（91 个命令） |

---

*第 1 步产出（v0.3，已审计）；第 2 步《技术架构》见 `docs/02-technical-architecture.md`，其中给出每条需求对应的 Go 包、模块与 mygo 原生 UI 控件映射。*

---

## 12. 完备性审计（v0.3）

### 12.1 审计方法

1. 从 `src-tauri/src/ipc.rs:6-98` 取出全部 **91 个命令**，逐条寻找对应需求编号；
2. 从 `src/locales/en/*.json`（settings 429 键、profiles 125、proxies 70、rules 52、home 90、layout 41、shared 97、connections 20、logs 3）取全部用户可见文案键，对照是否有未覆盖的功能；
3. 逐个检查后端模块（`core/*`、`feat/*`、`utils/*`、`crates/*`）是否有未被需求捕获的行为；
4. 对已写需求回读源码，验证「验收标准」描述与实现一致（发现 4 处事实错误）。

### 12.2 本次修正的事实错误

| 编号 | 原文（错误） | 实际实现（证据） | 修正 |
|---|---|---|---|
| CN-06 | 「新建连接时结束旧的同类连接」 | 在切换节点/模式/开关系统代理时关闭**全部**连接（`feat/proxy.rs:22-30`、`feat/clash.rs:87-91`、`feat/profile.rs:27`），默认开启（`verge.rs:405`） | 改为「链路变化时结束全部连接」 |
| ST-40 | 「导出诊断信息（配置摘要/日志片段），生成诊断包」 | 只是把 7 行平台文本写入**剪贴板**（`sysinfo/src/commands.rs:39-46`、`lib.rs:88-104`） | 改为「复制诊断信息到剪贴板」并列出字段 |
| ST-29 | 「内置增强脚本」含义不明 | 内置逻辑 = hysteria 的 `alpn` 字符串转数组 + 配置键小写化（`enhance/mod.rs:605-628`），默认开启（`verge.rs:410`） | 拆出 ST-29a 并写明行为 |
| ST-32 | 「备份包含配置/订阅/设置」 | 备份包固定 5 类：运行配置、`verge.yaml`、`dns_config.yaml`、`profiles.yaml`、各订阅 YAML（`core/backup.rs:291-316`） | MyClash 在此基础上增加自定义规则与链式代理 |

### 12.3 本次细化的歧义项

| 编号 | 不明之处 | 已明确 |
|---|---|---|
| HM-10 | 「网络检测卡」是内置还是自定义 | 用户自定义检测项（`test_list: {uid,name,icon,url}`，`verge.rs:231-240`） |
| ST-12 | 密钥来源 | 首次启用自动生成随机 secret（`enable_external_controller` 默认 **false**，`verge.rs:425`） |
| ST-20 | 首次启动语言 | 跟随系统，无匹配回退英文（`crates/clash-verge-i18n/src/lib.rs:5-6`） |
| ST-27 | 复制环境变量的格式 | bash / cmd / powershell / nushell / fish 五种，默认按平台（`feat/proxy.rs:99-145`） |
| ST-30 | 「当前状态」指什么 | 启用态 + 主机端口 + PAC URL + 绕过列表（`Autoproxy::get_auto_proxy`，`cmd/network.rs:34-43`） |
| UL-02 | 检测怎么走代理 | 经本机混合端口连接，忽略证书校验，Chrome UA，逐项流式返回（`cmd/media_unlock_checker/mod.rs:12-37`） |
| §4.1 | 导航排序如何操作 | 需先「解锁」才能拖拽，另有「恢复默认顺序」（`layout-sidebar.tsx:32-102`） |
| PL-04 | 通知边界 | 仅「需要用户知晓」的事件发系统通知；文案随应用语言（`crates/clash-verge-i18n`） |

### 12.4 本次新增与补充的需求（13 条新编号 + 2 处既有条目补充）

| 新增 | 内容 | 为何先前遗漏 |
|---|---|---|
| PF-15 | 订阅图标（本地/远程、缓存、旧版本清理、文件名安全） | 只看了页面，漏了 `copy_icon_file` / `download_icon_cache` 两个命令 |
| PF-16 | 用量/到期告警 | 只做了展示，没做告警语义 |
| ST-29a | 内置增强的具体行为 | 原条目把它当黑盒 |
| ST-30a | 系统代理状态只读展示 | 原条目把「状态」与「设置」混在一起 |
| ST-42 | 帮助与关于（手册/主页/社区/版本/许可） | 漏了设置页顶部三个外链按钮（`settings.tsx:24-81`） |
| ST-43 | 「重启应用」vs「重启内核」+ 启动失败横幅 | 漏了 `restart_app` 与 `get_core_startup_error` 的交互 |
| PL-10 | 会话结束/信号处理（Linux SIGTERM 等） | 漏了 `crates/clash-verge-signal` 整个 crate |
| PL-11 | 首次运行引导 | 只写了空态，没写首启流程 |
| PL-12 | 从 Clash Verge 迁移向导 | 架构里提过，需求里没有 |
| PL-13 | 卸载与残留清理 | 完全是盲区（服务/代理/TUN/自启/深链） |
| PL-14 | 运行依赖与权限自检 | 按 mygo 体系新增（原 Tauri 有 `mygo doctor` 的等价物缺失） |
| BG-10 | 失败项队列（可重试） | 原只写了「通知」，没写可恢复队列（`pending_failures`） |
| DM-11 | 配置校验错误分类（9 类） | 原只写「校验失败回滚」 |
| NFR-11 | 系统通知必须本地化 | 原只约束界面文案 |
| §4.1 | 导航顺序编辑的锁定机制 | 原只写「可自定义顺序」 |

### 12.5 91 个命令 → 需求覆盖矩阵

> 覆盖列给出需求编号；标 **内部** 的是不直接面向用户、由其他用例触发的命令。

| 命令组（数量，合计 91） | 命令 | 覆盖 |
|---|---|---|
| 应用/系统（16） | `get_system_info`、`get_app_uptime`、`get_system_hostname`、`get_network_interfaces(_info)`、`export_diagnostic_info`、`get_app_dir`、`open_app_dir/core_dir/logs_dir`、`restart_app`、`exit_app`、`open_devtools`、`copy_clash_env`、`copy_icon_file`、`download_icon_cache` | HM-08、ST-18、ST-36、ST-40、ST-42、ST-43、ST-41、ST-39、ST-27、PF-15 |
| 内核（21） | `get_clash_info`、`get_runtime_config/yaml/logs`、`patch_clash_config`、`patch_clash_mode`、`get_clash_mode`、`change_clash_core`、`upgrade_clash_core`、`restart_core`、`get_core_startup_error`、`get_proxy_view`、`get_runtime_proxy_chain_config`、`update_proxy_chain_config_in_runtime`、`record_selected_node`、`switch_proxy_node`、`test_delay`、`get_clash_logs`、`get_pending_failures`、`get_sidecar_failure` | PX-01～04、PX-08～09、PF-13、ST-09、ST-11、ST-43、BG-10、LG-01 |
| 设置（8） | `get_verge_config`、`patch_verge_config`、`set_dns_override`、`take_dns_override_notice`、`take_discarded_keys_notice`、`take_service_fallback_notice`、`take_service_repair_notice`、`take_service_owner_notice` | ST-* 全部、PF-14、DM-10、BG-08、BG-10 |
| 订阅（13） | `get_profiles`、`enhance_profiles`**（内部）**、`patch_profiles_config`、`view_profile`、`patch_profile`、`create_profile`、`import_profile`、`reorder_profile`、`update_profile`、`delete_profile`、`read_profile_file`、`save_profile_file`、`get_next_update_time` | PF-01～06、PF-11、PF-14、BG-01 |
| DNS（4） | `get_dns_config_content`、`save_dns_config`、`apply_dns_config`、`validate_dns_config` | ST-19、DM-11 |
| 网络/端口（4） | `get_sys_proxy`、`get_auto_proxy`、`probe_listener`、`save_proxy_ports` | ST-30、ST-30a、BG-09、ST-10 |
| 服务（5） | `install_service`、`uninstall_service`、`reinstall_service`、`repair_service`、`continue_with_sidecar` | ST-05、PL-13、BG-08 |
| 备份（11） | 本地 6 个 + WebDAV 5 个 | ST-31～35、PF-16 |
| 解锁（3） | `get_unlock_items`、`check_media_unlock`、`check_media_unlock_item` | UL-01～03 |
| 更新（2） | `install_update`、`cancel_update_download` | PL-08 |
| UWP（1） | `invoke_uwp_tool` | ST-16、PL-05 |
| 轻量（1） | `entry_lightweight_mode` | HM-11、ST-38、BG-04 |
| 内部（2） | `get_embedded_server_port`、`sync_runtime_providers` | **内部**（PAC 端口与 provider 同步） |

核对：16+21+8+13+4+4+5+11+3+2+1+1+2 = **91**，全部命令均有需求归属，无孤儿功能。

### 12.6 仍未明确、需要产品决策的问题

| # | 问题 | 影响 | 建议 |
|---|---|---|---|
| Q1 | 「自动关闭连接」默认开启是否符合预期？升级用户会感知到切节点即断线 | 体验 | 迁移时继承旧值；新用户默认开 |
| Q2 | 订阅到期/流量告警是否需要（PF-16 定为 P2） | 范围 | 若要，需要确定阈值（80%？）与提示频率 |
| Q3 | 「内置 Web 面板」（`ui.WebView`）是否首版就做？做了 Linux 依赖 WebKitGTK | 依赖/工期 | 首版只做「用系统浏览器打开」，面板排 M7 |
| Q4 | 卸载清理到什么程度是安全的（删不删 `~/.config/...` 用户数据） | 数据安全 | 卸载保留数据，提供「彻底清除」二次确认 |
| Q5 | 迁移向导是「复制」还是「移动」旧数据 | 可回退性 | 复制，旧目录保留（PL-12 已按复制约束） |
| Q6 | 设置项 75 个字段是全部首版可见，还是按 P0/P1 分批 | 工期 | 按 P0/P1 全量，P2 折叠进「高级」 |
| Q7 | 是否需要「重置全部设置」入口（上游无此入口） | 范围 | 首版不做，提供「恢复默认」到各分组 |

### 12.7 未纳入需求的上游实现细节（有意为之）

| 细节 | 原因 |
|---|---|
| `clash-verge-draft`（配置草稿事务） | 属实现手段，需求层面只要求「写入原子、可回滚」（DM-05） |
| `clash-verge-limiter`（限流器） | 内部工具，不产生用户可见行为 |
| `announce(Refresh)` 刷新批次 | 内部事件合并，原生 UI 下由 Publisher 承担（架构 §5.1.3） |
| macOS WebView 白屏恢复 | 原生 UI 无 WebView，天然不存在 |
| `sync_runtime_providers` | 服务模式内部细节，归架构 |

