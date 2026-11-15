# 表格（Table）

`internal/ui/widget/table.go` 把设计稿
[`docs/desgin/index.html`](../desgin/index.html) 里的连接表与规则表抽象成
一个原生控件：Liquid Glass 容器、固定表头、虚拟化数据行。

![表格组件浅色](../design-preview/tables.png)

## 设计对照

| 设计稿 | 原生实现 |
|---|---|
| `.boxed` 的 13 DIP 圆角与半透明底色 | `glass.Glass` 材质 + `Clip` |
| 减少透明度时退回 `.boxed` | `widget.Boxed`（不透明卡片） |
| `.conn-head` / `.rule-head` 的 30 DIP 表头 | `theme.TableHeaderHeight` |
| 11 DIP、600、0.03em、大写字 | `theme.TextMicro` + `theme.TableHeaderTracking` |
| `.conn-row` / `.rule-row` 的 32 DIP 行高 | `theme.TableRowHeight` |
| 行顶 0.5px 分隔线 | 行 `Draw` 里画 1 DIP 的 `Palette.Separator` |
| 15px 左右内边距、10–12px 列距（统一为 12） | `theme.TablePaddingX`、`theme.TableColumnGap` |
| 悬停 `--fill` | 可点击行的 `Hovered()` 底色 |
| 选中节点的渐变底 + 3px 竖条 | `Active(row)` 当前行 |
| `.rule-type` 等宽标签 | `widget.TableBadge` |
| `--mono` 的匹配内容 | `theme.FontMono` + `widget.TableMono` |

表头颜色不用设计稿的 `--label-3`，也不用固定的 `Palette.TextMuted`：
玻璃会压暗一部分背景，11 DIP 的 `TextMuted` 在玻璃上约 4.2:1，低于正文
要求。表头与次要列改为从 `Palette.Text` 按比例减淡（86% / 80%），保留
层级，同时让最暗的玻璃区域也有 ≥4.5:1。实测浅色表头约 8.8:1、次要列
约 6.9:1；深色表头约 5.8:1、次要列约 4.7:1。

## Liquid Glass

容器用 `github.com/egoist/mygo/plugins/glass` 的 `glass.Glass`：

```go
mygoui.Column(c).
    Radius(theme.RadiusBox).
    Material(glass.Glass{
        Style:   glass.Regular,
        Clarity: theme.ListGlassClarity,
    })
```

- **材质**：`glass.Regular`，模糊并折射表格背后的内容，边缘有镜面高光
  与透镜弯曲；不额外画阴影，边界由玻璃自身的高光与折射建立。
- **澄清度**：`theme.ListGlassClarity` 为 0.30。表格是文字密集的大面板，
  比侧栏保守一档，既能看见背景，又不牺牲小字对比度。
- **交互**：表格整体不做 `Interactive` 玻璃。交互式材质会让玻璃容器参与
  命中测试，行的点击目标会被容器抢走；行的反馈仍由悬停底色与 `Active`
  当前行承担。
- **着色器**：不启用 `Native`。系统原生玻璃采样的是窗口下的桌面，而表格
  要折射的是应用自己的内容（页面底色、光晕、壁纸），所以用 mygo 的
  Metal/HLSL/GLSL 着色器，跨平台表现一致。
- **降级**：`Preferences().ReduceTransparency` 为真时，`listPane` 直接
  返回 `Boxed`，恢复设计稿的卡片底色、边框与阴影；`HighContrast` 由
  glass 插件加边与加强镜面高光。

## 用法

```go
widget.Table(c, p, &s.connections, widget.TableOptions{
    Columns: []widget.TableColumn{
        {Title: "目标"},
        {Title: "进程", Width: 115},
        {Title: "规则", Width: 115},
        {Title: "速率", Width: 92, Align: mygoui.End},
    },
    Rows:        len(rows),
    AccessLabel: "活动连接",
    Key:         func(row int) any { return rows[row].ID },
    Label:       func(row int) string { return rows[row].Host },
    Cell: func(row, col int) {
        r := rows[row]
        switch col {
        case 0:
            widget.TableText(c, p, r.Host)
        case 1:
            widget.TableMuted(c, p, r.Process)
        case 2:
            widget.TableMuted(c, p, r.Rule)
        case 3:
            widget.TableNumber(c, p, r.Rate)
        }
    },
    OnActivate: func(row int) { s.locateGroup(rows[row].Group) },
    EmptyTitle: "没有匹配的连接",
    EmptyBody:  "换一个关键词，或清空搜索。",
})
```

## 约定

- **高度**：`Table` 按内容取高，最多到父容器剩余高度；超过时在表头下方
  滚动。父容器需要有确定高度，页面主体通常已经 `Fill`。
- **列宽**：`Width > 0` 为定宽，`0` 为弹性列并平分剩余空间；`MinWidth`
  只作用于弹性列。
- **行标识**：大列表必须给 `Key`（连接 ID、规则序号），否则数据刷新后
  滚动位置与行状态会错位。
- **表体文字**：用 `TableText` / `TableMuted` / `TableMono` /
  `TableNumber` / `TableBadge`，不要在 `Cell` 里另选字号，避免同一张表
  出现两种行高节奏。
- **状态**：`OnActivate == nil` 的表格是只读的，不显示悬停底色；`Active`
  只表达「当前行」，不参与点击选择。
- **空态**：`EmptyTitle` 与 `EmptyBody` 由调用方从 `locales` 取；组件不
  内置用户可见文案。

## 性能

数据行由 `ui.List` 承载，只构建视口内的行（加两行预取）。`widget` 包的
测试用 10,000 行断言最后一行不会进入文本树，防止未来退回普通循环。

玻璃是容器上的一个 effect，不随行数增长；10,000 行的测试在 CPU 渲染器上
每帧约 0.08ms。GPU 路径由 mygo 的 Metal/HLSL/GLSL 着色器绘制，CPU 路径
是同一套效果的逐像素实现，测试与预览在两者上一致。

订阅与代理这类整行自定义的列表用 `widget.List`，它与 `Table` 共用同一种
玻璃面板与尺寸策略，见 [list.md](list.md)。

## 预览

预览开启窗口材质并绘制一张设计稿的彩色壁纸，模拟真实窗口透出桌面的
效果，玻璃才有可模糊、折射的内容：

```bash
go run ./tools/preview -out docs/design-preview -page tables
go run ./tools/preview -out docs/design-preview -page tables -dark
```
