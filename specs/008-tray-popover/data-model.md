# Phase 1 Data Model: 托盘快捷代理面板（008-tray-popover）

**Feature**: `specs/008-tray-popover/spec.md`  
**Date**: 2026-11-29

## 1. 配置模型变更（`internal/config/verge`）

### `verge.Config.TrayClick`（YAML 键：`tray_event`）

| 取值常量 | 序列化值 | 含义 | 默认值 |
|----------|----------|------|--------|
| `TrayPopover` *(新增)* | `"popover"` | 左键托盘图标弹出/收起深空主题快捷面板 | **是** |
| `TrayShowWindow` | `"showWindow"` | 左键托盘图标显示并聚焦主窗口 | 否 |
| `TrayMenu` | `"menu"` | 左键托盘图标弹出原生托盘菜单 | 否 |
| `TrayNone` | `"none"` | 左键托盘图标不执行操作 | 否 |

**校验与归一化规则（`Config.Normalize()`）**：
- 若 `TrayClick` 为空或不属于 `{TrayPopover, TrayShowWindow, TrayMenu, TrayNone}`，归一化为 `TrayPopover`。
- `Default().TrayClick` 设为 `TrayPopover`。
- 写入 `verge.yaml` 仍走 `store.MergeYAMLKeepingUnknown` 原子写路径，保留所有未知字段与注释。

## 2. 只读快照数据源（`internal/app.Snapshot` — 零结构破坏）

托盘快捷面板严格遵守「UI 只读 `Snapshot`」原则，复用现有字段，无需新增后台轮询或重复状态：

| 快照路径 | 字段 | 面板用途 |
|----------|------|----------|
| `snap.Run` | `Phase`, `Mode`, `ModeError`, `ModeRejectSeq`, `Nodes`, `Failure`, `FailureDetail` | 运行状态徽章、分流模式分段条、内核异常态与错误提示 |
| `snap.Traffic` | `Ready`, `DownValue`, `DownUnit`, `UpValue`, `UpUnit`, `Active`, `DownHistory`, `UpHistory`, `Count` | 实时上传/下载速率、活跃连接数、近期迷你流量折线图及等待占位态 |
| `snap.Sysproxy` | `Enabled`, `Busy`, `Error` | 系统代理独立开关、忙碌禁用态、内联错误回退 |
| `snap.System.Tun` | `Enabled`, `Active`, `Busy`, `ServiceInstalled`, `Error` | TUN 独立开关、权限/服务可用性校验、内联错误回退 |
| `snap.Proxies` | `ActiveGroup`, `ActiveNode`, `ActiveDelay`, `Groups[]`（含 `Name`, `Type`, `Now`, `Nodes[]`） | 顶部当前出口摘要、策略组切换器、节点列表（名称/地区/延迟/可用性/选中态） |
| `snap.Profile` | `HasProfile`, `Name`, `Usable`, `Reason` | 无订阅/不可用配置空态判断 |
| `snap.Settings.Config` | `TrayClick`, `GlassStyle` | `tray.go` 左键分发路由；面板内玻璃皮肤风格（深空主题固定，材质跟随用户偏好） |

## 3. 面板纯视图状态（`internal/ui.popoverViewState`）

持有在 `Shell` 结构体中，仅在主线程读写，不持久化、不进入 `ui.Local`：

```text
popoverViewState
├── selectedGroup  string  // 当前选中的策略组名；空时回退至 quickActiveGroup(snap)
├── lastMode       string  // 上一帧观察到的 snap.Run.Mode，用于检测切换至 global 时触发一次自动定位
├── pendingGroup   string  // 已发出 SelectProxy 但尚未被快照确认的组名
├── pendingNode    string  // 已发出 SelectProxy 但尚未被快照确认的节点名
├── inlineError    string  // 面板内局部拒绝反馈（如 TUN 未安装提权服务时点击开启）
├── onDismiss      func()  // 由 tray.go 注入的关闭 Flyout 回调（点击「打开主窗口」前先收起面板）
```

### 状态转移规则

1. **模式切换至 `global`**：
   - 当 `snap.Run.Mode == "global"` 且 `lastMode != "global"` 时：
     - 在 `snap.Proxies.Groups` 中按不区分大小写查找名为 `"GLOBAL"` 的策略组；
     - 若找到，设置 `selectedGroup = g.Name`；
     - 若未找到，保持 `selectedGroup` 原值不变。
   - 更新 `lastMode = snap.Run.Mode`。
2. **策略组失效回退**：
   - 若 `selectedGroup` 不在当前 `snap.Proxies.Groups` 中（例如切换了订阅配置），回退至 `quickActiveGroup(snap)`（优先 `snap.Proxies.ActiveGroup`，其次首个 `Now != ""` 的组，再次 `Groups[0]`）。
3. **节点切换待确认态**：
   - 用户点击手动策略组内非当前节点时：设置 `pendingGroup`/`pendingNode` 并调用 `app.SelectProxy(group, node)`；**面板保持打开**。
   - 后续帧中一旦 `group.Now == pendingNode`，清空 `pendingGroup`/`pendingNode`。
4. **打开主窗口动作**：
   - 点击「打开主窗口」时，先调用 `onDismiss()`（若非空）收起 Flyout，再调用 `shell.Show()` 前置主窗口。

## 4. 窗体生命周期状态（`tray.go`）

```text
Hidden (panel == nil)
  ──[左键 && TrayClick == popover]──▶ Visible (panel = mygo.NewFlyout(...))
Visible (panel != nil)
  ──[再次左键 / 失焦 / Esc / 点击打开主窗口 / 右键弹出菜单 / 应用退出]──▶ panel.Close() ──▶ OnClosed: panel = nil (Hidden)
  ──[SnapshotHook 触发]──▶ panel.Invalidate()（实时刷新速率、图表、开关与节点）
```
