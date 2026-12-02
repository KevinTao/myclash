# UI & Tray Interaction Contract: 托盘快捷代理面板（008-tray-popover）

**Feature**: `specs/008-tray-popover/spec.md`  
**Date**: 2026-11-29

## 1. 托盘交互契约（`tray.go`）

### 平台行为矩阵

| 平台 | 左键点击（按 `TrayClick` 设置） | 右键点击 |
|------|----------------------------------|----------|
| macOS / Windows | `popover`: 切换 Flyout 面板（已开则关，已关则开）<br>`showWindow`: 关闭面板并 `shell.Show()`<br>`menu`: 关闭面板并临时 `SetMenu` + `PopUpMenu()`<br>`none`: 无操作 | 关闭已打开的面板，临时 `SetMenu` + `PopUpMenu()` 弹出原生托盘菜单（含打开主窗口、模式、策略组、系统代理、重启内核、退出） |
| Linux | 保持原生托盘菜单（AppIndicator 协议不支持左键 Flyout 定位）；若点击回调触发则按 `TrayShowWindow`/`TrayPopover` 降级调用 `shell.Show()` | 始终挂载原生托盘菜单并在快照签名变化时更新 |

### Flyout 窗体参数契约

- `Tray`: 当前主托盘实例 `tr`
- `Placement`: `mygo.PlacementBottom`（位于屏幕底部任务栏时由框架自动向上翻转并在可视工作区内水平夹紧）
- `Gap`: `6` DIP
- `Width`: `360` DIP，`Height`: `520` DIP（紧凑固定尺寸，内部节点区弹性滚动）
- `Focusable`: `true`（支持 Esc 键收起与键盘导航）
- `Popover`: `true`（无系统标题栏、不出现在任务栏/Dock/窗口切换器、失焦自动关闭）
- `Shadow`: `true`

## 2. 深空主题视觉契约（`internal/ui/popover.go`）

- **主题强制**：每帧固定执行 `theme.Apply(c, theme.ModeDark)`，色板取 `theme.DarkPalette()`（忽略主窗口 `snap.Verge.ThemeMode == light/system`），`p.GlassStyle = snap.Verge.GlassStyle`。
- **背景绘制**：在根容器 `Draw` 中绘制深空线性渐变（`p.BgFrom → p.BgMid → p.BgTo`，135°）+ 三处柔和深空光晕（`p.GlowPurple`、`p.GlowBlue`、`p.GlowTeal`），并描边圆角轮廓；**严禁调用** `s.earth.draw` 或加载地球底图。
- **分区布局（自上而下）**：
  1. **固定头部区（状态摘要 + 打开主窗口入口）**：运行状态胶囊（运行中/启动中/未运行/异常）、当前出口节点名与延迟、打开主窗口图标/按钮。
  2. **固定流量概览卡**：实时下载/上传速率 + 活跃连接数 + 紧凑 `goglass/linechart` 迷你折线图（高度约 68–76 DIP，无数据/初始化时保持固定高度显示等待提示）。
  3. **固定快捷控制卡**：
     - 代理开关行：系统代理独立开关 + TUN 模式独立开关（带忙碌态禁用；若 `Sysproxy.Error` / `Tun.Error` / 局部权限拒绝原因非空，在控制卡下方就地展示可关闭/自动清空的内联错误提示）。
     - 分流模式行：`goglass/segmented`（规则 / 全局 / 直连），内核未就绪时禁用，失败时回弹并显示 `Run.ModeError`。
  4. **弹性节点切换区（占剩余高度，内部纵向滚动）**：
     - 直连模式（`Mode == "direct"`）：显示直连提示卡（说明所有流量不经过代理节点）。
     - 无配置/无节点/内核异常：显示友好空态与「打开主窗口」引导按钮。
     - 正常模式：顶部策略组选择器（支持切换全部策略组 + 组类型徽标，切到 `global` 且存在 `GLOBAL` 组时自动定位），下方为内部纵向滚动的完整节点列表（选中对勾/高亮、单行截断节点名、地区标签、延迟文本）；点击手动组节点立即触发 `app.SelectProxy` 且**保持面板打开**，只读/自动组禁用点击。

## 3. 设置页契约（`internal/ui/page_settings_general.go`）

- 「基础 → 托盘左键点击（`generalTrayClick`）」选项顺序：
  1. `verge.TrayPopover` — 「快捷面板」/ "Quick panel"（默认）
  2. `verge.TrayShowWindow` — 「显示主窗口」/ "Show main window"
  3. `verge.TrayMenu` — 「弹出托盘菜单」/ "Open tray menu"
  4. `verge.TrayNone` — 「不执行操作」/ "Do nothing"
- 点击切换调用 `s.app.SetTrayClick(action)`，立即持久化至 `verge.yaml` 并更新 `Snapshot`，无需重启应用。
