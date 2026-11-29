# ADR-0005: 顶栏接入 goglass 控件（Solid 按钮 + Liquid 标签栏）

- 状态：已接受（实验性接入，见「风险与前提」）
- 日期：2026-11-22
- 决策者：项目维护者
- 关联需求：FR-016（TUN 引导）、需求 §2.5（原生 UI）、NFR-03（体积预算）
- 关联文档：`docs/03-development-rules.md` §1（C-1/C-2/C-3）、§10（依赖管理）

## 背景

顶栏右侧有两件常用控件：

- **系统代理开关**：胶囊按钮，圆点 + 文案（已开启/已关闭/正在应用…），失败与缺权限时换色。
- **代理方式**：系统代理 / TUN 互斥的分段控件，选中态以 TUN 实际接管为准。

设计稿的参考实现（Solid Glass / Liquid Glass）用玻璃控件表达这两件事。同级仓库
`github.com/kevintao/goglass` 是同一套设计的 mygo 实现：`button`（七种变体、八种尺寸、
Liquid 面色与自定义 `LiquidFace`）、`tabs`（托盘 + 滑动滑块，Solid / Liquid / Lens 三种
面色）、`liquid`（自绘液态玻璃光学，作为 `ui.Material`）。它尚未发布模块（`module` 路径
仍是占位符，README 如此说明），只存在于本机同级目录。

## 决策

### 1. 以 `replace` 引入本地 goglass，并随之上移工具链

```go
require github.com/kevintao/goglass v0.0.0

// goglass 尚未发布模块；本地开发期间指向同级仓库。
replace github.com/kevintao/goglass => ../goglass
```

- goglass 的 `go.mod` 要求 `go 1.27.4`，其依赖 `github.com/egoist/mygo v0.10.0`。
  因此本项目 `go 1.27.3 → 1.27.4`、mygo `v0.8.3 → v0.10.0`，`.mise.toml`、
  CI 的 `GO_VERSION`、README 与 `docs/03` C-2 同步上移。
- 迁移验证：mygo v0.10.0 下 `go build ./...` 与 `go test ./...` 全绿，现有 UI 代码
  无需改动（`ui.TabsBase`/`ui.ButtonBase`/`ui.Material` 接口未变）。

**替代方案与不选的理由**：

| 替代 | 不选的理由 |
|---|---|
| 把 goglass 源码复制进 `internal/` | 等于维护一份副本：goglass 每次改光学参数都要手工同步，且两处实现会漂移 |
| 等 goglass 发布模块再接入 | 当前实验要立刻看到效果；`replace` 可在发布后一行删除 |
| 保持 mygo v0.8.3 | goglass 的 `go.mod` 要求 v0.10.0，模块图会强制升级；强行压版本需要 `replace` 到旧版 mygo，属于更脆弱的做法 |
| 用现有 mygo 组件手绘等效样式 | 拿不到液态玻璃的边缘折射、高光与按下生长，达不到「换成 goglass 控件」的目的 |

### 2. 系统代理开关用 goglass 的 Solid 按钮，按状态换变体

- `button.New(c, text, variant, button.MD, …)`，`variant` 跟状态走：
  开启 `button.Primary`（设计系统的实心墨色主按钮，深色方案下反白）、
  关闭 `button.Outline`（细描边清玻璃）、失败 `button.Destructive`（红玻璃）、
  切换中 `button.Secondary`。
- 文字色取 goglass 主题（`gt.PrimaryText` / `gt.MutedText` / `gt.Destructive`），
  警示类（缺权限、平台不支持）沿用本项目的 `p.OrangeText`，与其它提示同色。
- 状态圆点与文案仍由本项目绘制：开启绿点、关闭淡点、失败跟随文字色；
  `Busy` 时禁用并显示转圈。
- 行为不变：点击翻转 `s.proxyOn` 并调用 `app.ApplySysproxy`。
- 曾先试过 Lens 面色（`button.Glass` + `button.LiquidWith` + `liquid.Material`）：
  浅色方案下关闭态的清玻璃几乎没有边界，识别度弱于实心变体，故这一版改用 Solid。
  换回 Lens 只需把变体换成 `Glass` 并加 `LiquidWith(face)`，代码注释里留了指引。

### 3. 系统 / TUN 切换用 goglass 的 Liquid Tabbar

- `tabs.New(c, &s.proxyModeTab, items, tabs.MD, tabs.Liquid(true), tabs.Name(...))`，
  `tabs.Liquid` 的托盘与滑块来自 mygo 的 glass 插件（与 goglass 画廊的 Liquid 皮肤一致）。
- 选中档跟随 `snap.System.Tun.Enabled`（用户偏好），而不是 `Active`（实际接管）：
  偏好写入发生在前，滑块不会因为核实期间的抖动来回跳。
- 切换在途（`Tun.Starting`）时两档禁用、并保留点击的那一档，等快照确认偏好后校正；
  核实失败回滚时自动退回原档。
- 保持 FR-016：服务不可用时 TUN 档仍可点击，点击只展开内联引导，不改变任何设置
  —— 引导出现的同一帧内把选中档校正回「系统代理」，滑块弹回原处，避免留下假选中。
- 语义变化（有意为之）：标签栏是「选择」控件，重复点击已选中的档不再切换；
  关闭 TUN 的方式是选「系统代理」（设置页的 TUN 开关仍可独立开关）。

## 后果

- 依赖：新增 goglass（MIT）与 mygo v0.10.0（MIT）；Go 最低版本 1.27.4。
  已在 `THIRD_PARTY_NOTICES.md` 登记。
- **风险与前提**：`replace` 指向同级目录——clone 到别处时必须把 goglass 放在
  `myclash/../goglass`，否则 `go mod tidy`/构建直接失败；CI 若要跑该分支，
  需要把 goglass 一并 checkout 到同级目录，或等 goglass 发布后删掉 `replace`
  改成正式 `require` 版本。这一点在实验阶段可以接受，合入主线前必须解决。
- 视觉：顶栏两个控件的面色由本项目令牌驱动，但玻璃的形状（圆角、内边距、按下生长）
  来自 goglass，与设计稿顶栏原先的 15 DIP 胶囊不完全一致；后续如需严格对齐，
  用 `button.LiquidWith` 传自定义材质或调整 `button.Size` 即可。
- 二进制体积：mygo v0.10.0 与 goglass 带来 ~1 MiB 量级增长，仍低于 60 MiB 预算
  （NFR-03）。

## 验证方式

- `go build ./...`、`go test ./...`（含 `internal/ui` 顶栏用例）。
- 新增/更新用例：`TestTopbar_TunEnable_SucceedsAndSelectsTab`（成功后选中 TUN 档）、
  `TestTopbar_ProxyModeTabFollowsTunPreference`（选中档跟随偏好）、
  `TestTopbar_TunGuideKeepsTabOnSystem`（引导后不留下假选中）。
- 截图走查：`go run ./tools/preview -page home`（浅色）与 `-dark`（深色）。
