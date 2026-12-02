# Phase 0 Technical Research: 托盘快捷代理面板（008-tray-popover）

**Feature**: `specs/008-tray-popover/spec.md`  
**Date**: 2026-11-29

## 1. 托盘悬浮窗体机制与跨平台定位

- **Decision**: 采用 `mygo.NewFlyout(mygo.FlyoutOptions{Tray: tr, Placement: mygo.PlacementBottom, Gap: 6, Width: 360, Height: 520, Focusable: true, Popover: true, Shadow: true, Content: mygoui.View(shell.QuickPanel)})` 实现托盘快捷面板，并复用 `exp-tray-popover` 分支中已验证的生命周期模式（`panel.OnClosed(func() { panel = nil })`、重复左键 `panel.Close()`、`mygo.App.OnWillQuit` 关闭清理、右键先 `Close` 面板再临时 `SetMenu` + `PopUpMenu`）。
- **Rationale**:
  - `mygo@v0.10.0` 的 `NewFlyout` 在 macOS 使用 `NSPopover`/悬浮窗口、在 Windows 使用无边框工具窗口，原生支持贴合托盘图标定位、屏幕边缘自动夹紧、底部任务栏自动向上翻转、失焦自动关闭、按 `Esc` 关闭以及不占用 Dock/任务栏/窗口切换器（直接满足 `FR-001`～`FR-004`、`SC-005`、`SC-006`）。
  - 仓库内 `.agents/worktrees/exp-tray-popover/tray.go` 已实测验证该机制可行；无需引入任何第三方原生窗口绑定或 CGO。
  - Linux 桌面环境的 AppIndicator 协议不支持左键弹出自定义 Flyout 窗体，按既有做法保留 `opts.Menu = tray.Build(...)` 与左键降级行为，满足 `spec.md` 中对不支持左键弹窗桌面环境的降级假设。
- **Alternatives considered**:
  - 自建普通 `mygo.NewWindow` 手动算坐标与监听全局鼠标失焦：跨平台维护成本高、易出现任务栏占位与多屏 DPI 偏移问题，拒绝。
  - 仅用系统原生下拉菜单扩展：无法渲染深空主题玻璃卡片、迷你流量折线图与自由滚动节点列表，拒绝。

## 2. 深空主题锁定与无旋转星球背景

- **Decision**: `Shell.QuickPanel(c)` 固定调用 `theme.Apply(c, theme.ModeDark)`，构造固定深空色板 `p := theme.DarkPalette()`（强制 `p.Preset = theme.PresetDefault`，复用 `snap.Verge.GlassStyle` 玻璃皮肤，但**不**跟随 `snap.Verge.ThemeMode` 的浅色模式），并在根容器 `Draw` 回调中仅绘制深空线性渐变（`BgFrom #151428 → BgMid #14192b → BgTo #101d26`，135°）与柔和环境光晕（`GlowPurple`/`GlowBlue`/`GlowTeal`），**显式跳过** `s.earth.draw(...)` 与静态地球底图。
- **Rationale**:
  - 主窗口 `Shell.paintWindowBackdrop` 的默认深空底色与光晕逻辑已现成存在于 `internal/ui/shell.go`，复用同一套深空梯度与 `goglass` 玻璃皮肤（`cardSkin`/`buttonSkin`/`segmentedSkin`/`toggleSkin`/`badgeSkin`）即可实现与主窗口完全一致的视觉语言（`FR-005`），同时完全排除旋转 3D 地球 GPU 着色器（`FR-006`），大幅降低弹出耗时与显存/帧耗时开销（满足 `SC-001` < 150ms 与 `SC-003` 100% 深空主题）。
  - 在 macOS 开启 `Vibrancy` 时，需确保深空底色与半透明玻璃层仍有稳定对比度（在圆角背景上绘制深空渐变底图并配合边框，不依赖系统浅色材质透出导致发白）。
- **Alternatives considered**:
  - 在 macOS 完全透明依赖 `NSPopover` 系统材质（旧 demo 做法）：当 macOS 处于浅色外观时，系统材质会呈浅灰色，直接违反「深空主题、不支持浅色主题」约束，拒绝。

## 3. 实时速率与迷你流量折线图复用

- **Decision**: 直接复用当前主分支首页使用的 `github.com/kevintao/goglass/linechart`（`gglinechart.New`）与 `app.Snapshot.Traffic`（`DownValue`/`DownUnit`/`UpValue`/`UpUnit`/`Active`/`DownHistory`/`UpHistory`/`Count`/`Ready`），以紧凑高度（如 `Height(72)`、`Frameless(true)`、`Smooth(true)`、`AreaFill(true)`、`AreaGradient(true)`、`Animated(false)`、`YTicks(2)`）嵌入快捷面板的状态概览卡。
- **Rationale**:
  - 旧 demo 引用的 `widget.TrafficChart` 已在当前主分支移除并被 `goglass/linechart` 取代；直接复用 `page_home_charts.go` 中的 `formatTrafficRateAxis` 与 `trafficChartLabels` 保证视觉风格、纵轴格式化与数据语义完全一致，且零新增依赖。
  - 当 `!tv.Ready || tv.Count == 0` 时，`gglinechart.EmptyText(locales.TrafficWaiting())` 自动保持固定高度并渲染友好等待占位态，杜绝布局塌陷与抖动（满足 `FR-008`、`SC-004`）。
- **Alternatives considered**:
  - 重新手写 Canvas 折线绘制：重复造轮子且与主窗口图表视觉割裂，拒绝。

## 4. 代理开关（系统代理 + TUN）、分流模式与错误处理

- **Decision**:
  - 复用 `app.App` 现有无副作用/异步用例通道：`s.app.ApplySysproxy(bool)`、`s.app.EnableTun()` / `s.app.DisableTun()`、`s.app.SetMode(mode)`。
  - TUN 开启前检查 `snap.System.Tun` 的权限/服务可用状态（复用 `Shell.toggleTun` 或提炼可复用的权限状态判断），若不可用或应用失败，在面板内联展示 `ggalert`/错误提示条（来自 `snap.Sysproxy.Error` / `snap.System.Tun.Error` / `snap.Run.ModeError` 或局部拒绝提示），开关与分段控件严格以 `Snapshot` 真实状态渲染并带过渡态禁用防连点。
  - 分流模式使用 `goglass/segmented`（规则 / 全局 / 直连），与首页逻辑一致，支持待确认态与失败回弹。
- **Rationale**: 严格遵守宪章 II（UI 只读 `Snapshot`，所有状态变更走 `App` 单一通道）与宪章 III（错误分类、可恢复、可解释，不破坏现有连接）。
- **Alternatives considered**:
  - 在弹窗内仅做三态互斥「关闭/系统代理/TUN」：规格要求系统代理与 TUN 均可独立快速开关（`FR-009`）且同时提供分流模式切换（`FR-010`），使用两个清晰独立开关 + 分流模式分段条更贴合需求。

## 5. 策略组切换、模式联动与可滚动节点列表

- **Decision**:
  - 在 `Shell` 新增纯视图字段 `popover popoverViewState`（包含 `selectedGroup string`、`lastMode string`、`pendingGroup string`、`pendingNode string`、`inlineError string`、`nodeList mygoui.ListState`），严格遵循 `Shell` 注释约定：不放进 `ui.Local`，仅作为进程内纯视图交互状态。
  - 策略组选择：提供紧凑的策略组选择器（横向可滚动胶囊条或 `goglass/dropdown` 下拉选择器 + 组类型徽标，支持全部策略组切换）。当检测到 `snap.Run.Mode` 切换为 `global` 时，若 `snap.Proxies.Groups` 中存在 `GLOBAL`（大小写不敏感匹配 `"GLOBAL"`）则自动将 `selectedGroup` 定位至该组，否则保持原 `selectedGroup` 不变；当处于 `direct` 模式时，节点区域保留固定高度卡片并清晰提示「当前为直连模式，所有流量不经过代理节点」（满足 `FR-012`）。
  - 节点列表：使用固定/弹性剩余高度的可滚动容器（`mygoui.Scroll` 或虚拟列表）渲染当前组全部节点，每行展示选中标记、节点名（单行截断）、地区标签（如有）与延迟（已测/超时/未测）。点击手动组节点调用 `s.app.SelectProxy(group.Name, node.Name)`，记录 `pendingGroup`/`pendingNode` 以即时高亮反馈，且**不关闭**面板（满足 `FR-013`）；自动组/只读组显示类型徽标并禁用手动点击（满足 `FR-015`）。
- **Rationale**: 兼顾 30+ 节点的流畅滚动与头部状态/流量/控制区的固定可见（`FR-014`），点击切换后无需重新打开面板即可核对效果。

## 6. 「设置 → 托盘左键点击行为」配置与实时联动

- **Decision**:
  - 在 `internal/config/verge/model.go` 新增常量 `TrayPopover = "popover"`，并将 `Default()` 与 `Normalize()` 的默认回退值从 `TrayShowWindow` 更新为 `TrayPopover`（按澄清结论：无历史老用户包袱）。
  - 在 `internal/ui/page_settings_general.go` 的 `generalTrayClickRow` 中新增 `verge.TrayPopover`（「快捷面板」）作为首选项，并同步更新 `locales/zh-Hans.json`、`locales/en.json` 与 `locales/catalog_gen.go`。
  - 在 `tray.go` 的 `tr.OnClick` 回调中每次实时读取 `a.Snapshot().Settings.Config.TrayClick`：
    - `verge.TrayPopover`（默认）：切换 Flyout 快捷面板（Linux 降级为 `shell.Show()` 或原生菜单）；
    - `verge.TrayShowWindow`：关闭已打开的面板并调用 `shell.Show()`；
    - `verge.TrayMenu`：关闭已打开的面板并调用 `tr.SetMenu(...)` + `tr.PopUpMenu()`；
    - `verge.TrayNone`：不执行操作。
  - 右键点击 `tr.OnRightClick` 始终关闭已打开的面板并弹出原有原生右键菜单（`FR-018`）。
  - 面板内点击「打开主窗口」时通过注入回调先关闭 Flyout 再调用 `shell.Show()`（`FR-016`）。
- **Rationale**: 修改设置后无需重启立即生效（`FR-020`），且完全符合 `verge.yaml` 原子写与未知字段保留规范（宪章 IV）。
