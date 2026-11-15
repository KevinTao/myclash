# 列表（List）

`internal/ui/widget/list.go` 是 Liquid Glass 列表的通用形式：一块玻璃
面板，里面是虚拟化的数据行。`Table` 是它的表格特化——同样的面板，加上
表头与列；`List` 把整行交给调用方，适合订阅、节点这种带图标、按钮、
徽标与分组的行。

## 设计

- **一块面板**：整个列表共用一张 13 DIP 圆角的玻璃，而不是每行一张卡。
  行的分隔线、悬停底色、选中浅底都画在玻璃上。
- **行保持原样**：组件不包裹行容器，调用方现有的行高、按钮、右键菜单、
  拖动排序与多选逻辑不变；减少透明度时面板退回不透明卡片。
- **按内容取高**：列表高度跟随内容，超过父容器剩余高度才滚动；短列表
  不会留出一整块空白玻璃。
- **选中浅底**：启用 `Selected` / `Selection` 时内部套一层
  `theme.ListTheme`，选中行铺强调色浅底、圆角为 0，由外层玻璃裁切，
  避免框架默认的实心蓝块。

## 用法

```go
widget.List(c, p, &s.profiles, widget.ListOptions{
    Rows:        len(rows),
    AccessLabel: locales.NavProfiles(),
    Key:         func(row int) any { return rows[row].UID },
    Label:       func(row int) string { return rows[row].Name },
    Row: func(row int) {
        // 自己画整行：图标、名称、说明、按钮、右键菜单……
        s.profileRow(c, rows[row], p, row)
    },
})
```

`ListState` 归调用方所有，跨帧保存滚动位置；`Selection`、`Reorder`、
`MenuKeepsSelection` 等字段在调用前设置好，`List` 只补 `Key` 与 `Label`。
`Rows <= 0` 时 `List` 不绘制，空态由页面自己给出。

## 尺寸

- 父容器必须有确定高度（页面主体通常已经 `Fill`）。
- 内部给 `ui.List` 设 `MaxHeightPercent(100)`，短列表按内容取高，
  长列表封顶到可用高度并虚拟化。
- 启用选择时，组件内部会套一层 `Themed(...).Grow(1)`：主题层需要确定
  高度，`MaxHeightPercent(100)` 才能解析；否则列表会按内容把所有行都
  建出来。这层背景是透明的，只负责主题，不增加可见底色。

## 迁移

- **配置页**：原来是逐行自绘卡片；现在整个订阅列表是一块玻璃面板，
  `DocRow` 只画行底分隔线，`AddRow` 只画悬停底色。多选、拖拽排序、
  右键菜单与批量删除保持不变。
- **代理页**：原来是每个策略组一张卡片；现在是同一块玻璃面板里的分组，
  组头是一条浅色分区带，节点之间用细分隔线断开。展开/收起、组测速、
  节点测速与当前节点高亮保持不变。

## 性能

列表只构建视口内的行；50 份配置与 300 个节点的帧预算测试保留。玻璃是
列表上的一个 effect，不随行数增长。测试渲染器没有 GPU，整块面板的背景
模糊会比纯色卡片多约 4–5ms；应用实际走 Metal/HLSL/GLSL 着色器。两个帧
预算测试的上限因此从 8/10ms 调整到 16ms（60fps 的一帧是 16.7ms），仍然
能抓住忘记虚拟化导致的数十毫秒回退。

## 预览

```bash
go run ./tools/preview -out docs/design-preview -page profiles
go run ./tools/preview -out docs/design-preview -page proxies
```
