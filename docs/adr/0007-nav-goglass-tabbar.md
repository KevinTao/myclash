# ADR-0007: 模块导航改用 goglass Lens Tabbar

- 状态：已接受
- 日期：2026-11-23
- 决策者：项目维护者
- 关联需求：需求 §2.5（原生 UI）、NFR-03（体积预算）
- 关联文档：`docs/02-technical-architecture.md` §5.1、ADR-0005（顶栏接入 goglass）

## 背景

模块切换一直是自绘的 `ButtonBase` 标签：图标 + 文字 + 选中胶囊，设置项单独靠右。
顶栏的代理方式已换成 goglass 的 Liquid Tabbar（ADR-0005），两处导航的玻璃形状、
按压反馈和键盘行为不一致。goglass `tabs` 提供现成的横向托盘、滑动滑块、
`ui.TabsBase` 的方向键 / Home / End / 无障碍 tablist，以及 Solid / Liquid / Lens 三种面色。

## 决策

模块标签栏改用 goglass `tabs`：

- `ggtabs.New(c, &s.navTab, items, ggtabs.LG, ggtabs.Lens(true), ggtabs.Name(locales.NavSections()))`
- `items` 由 `Routes` 派生，标签取 `Route.Label()`，图标取 `Route.Icon`，设置保留为最后一档。
- `s.navTab` 每帧从当前路由校正；`OnChange` 只调 `Shell.Navigate(Route.Path)`，
  未保存编辑器的拦截、离开配置页的提示等既有行为全部保留。
- 面色用 Lens（工具栏），与顶栏代理方式的 Liquid 拉开层级；若浅色下托盘边界偏弱，
  改成 `ggtabs.Liquid(true)` 即可，布局与行为不变。

## 备选方案

| 方案 | 优点 | 缺点 | 为何不选 |
|---|---|---|---|
| 保留自绘标签 | 保留强调色图标、设置靠右、完全可控 | 与顶栏 goglass 控件不一致，无滑动滑块与拖拽 | 组件重复维护，视觉不统一 |
| 卡片横向堆叠 | 更有展示感，可做 Lens 大卡 | 8 张卡占宽，900 DIP 窗口下页面内容区被压到约 400 DIP，代理页/连接表不可用；实现与回归面大 | 与「横向 tabbar」的目标不符，窄窗不可用 |
| 用 goglass Liquid 面色 | 与顶栏代理方式完全同面 | 滑块不如 Lens 清晰，导航层级不突出 | Lens 是 goglass tabbar 的标志面色，先按 Lens 落地 |
| 拆成「主标签 + 设置单标签」两条托盘 | 设置仍在最右 | 单档托盘像按钮，两条玻璃托盘更碎 | 顶栏齿轮已提供最右的快速入口，保持一条完整 tabbar |

## 后果

- **导航位置**：设置从最右变为第八档；顶栏齿轮仍在最右，快速入口不丢。最右的空白
  与顶栏的品牌/控件布局一致，不再用 `Spacer` 把设置推到角落。
- **图标颜色**：goglass tabs 只做整档文字层的强弱过渡，图标跟随文字色，不再单独用
  强调色；这是组件的设计，换回需要自定义 tab 内容，暂不做。
- **宽度**：英文 8 档在 900 DIP 下约 764 DIP，左右各留 16 DIP，不横向溢出；更宽的窗口
  保持左对齐、右侧留白，不把托盘拉满。
- **本地化**：新增 `navSections`（"Main navigation" / "主导航"），作为 tablist 的无障碍名。
- **依赖**：不变，继续用本地 `replace ../goglass`；最低 Go 版本不变。
- **键盘**：方向键、Home/End、Enter/Space 由 `ui.TabsBase` 提供，行为与顶栏标签栏一致。

## 验证方式

- `go build ./...`、`go test ./...`。
- 新增 `internal/ui/nav_tabs_test.go`：
  - 8 个 `RoleTab` 与 `RoleTabList`（名称为 `navSections`）；
  - 当前路由恰好一档 `Selected`，外部 `router.Push` 后跟随；
  - 点击与 → 键都经 `Shell.Navigate` 落到目标路由；
  - 900×600 下标签栏与 8 档都在窗口内。
- 预览走查：`go run ./tools/preview -page home`（浅色/深色）与
  `-page proxies -width 900 -height 600`，确认 Lens 托盘、滑块与图标在两种主题下的可读性。
