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

## 选择与键盘

`ListState.Selected` 让列表自己处理点击、上下键、Home/End 与首字母定位，
`ListOptions.Choose` 在**选择变化之后**回调行号，调用方据此把选择写回应用
状态（例如切到某个策略组）。回调在构帧之后运行，所以不会在绘制期间改状态：

```go
widget.List(c, p, &s.proxies.rail, widget.ListOptions{
    Rows:   len(groups),
    Choose: func(row int) { s.pickProxyGroup(groups[row].Name) },
})
```

`List` 返回的是内层 `ui.List` 本身（不是外面的材质或主题包装），需要挂
`OnChange` 时直接用它。启用 `Selected` 后列表会变成可获得焦点的一行，
Tab 能进入、上下键能移动选择；调用方仍可保留行自己的 `OnClick`，两边的
动作应当幂等（点击后选择回调拿到的通常是同一个行）。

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
- **代理页**：从「一列可展开的组卡片」改成双栏工作台。左栏是一块
  `List` 玻璃面板的组总览（类型图标、组名、当前成员、健康条与成员数，
  自动组带只读锁）；右栏是当前组的节点网格。旧的扁平行模型
  （`ProxyRow` / `Rows` / 展开收起）已删除，视图只读 `Snapshot.Proxies`
  的 `Groups` / `Regions` / `Prefs` / `Chain` / `Testing`。

## 性能

列表只构建视口内的行；50 份配置与 300 个节点的帧预算测试保留。玻璃是
列表上的一个 effect，不随行数增长。测试渲染器没有 GPU，整块面板的背景
模糊会比纯色卡片多约 4–5ms；应用实际走 Metal/HLSL/GLSL 着色器。两个帧
预算测试的上限因此从 8/10ms 调整到 16ms（60fps 的一帧是 16.7ms），仍然
能抓住忘记虚拟化导致的数十毫秒回退。

## 代理页工作台

右栏的工作台头部显示组名、类型徽标与成员/当前成员摘要，下面是偏好工具条
与节点网格：

- **密度**：详细（两行：名称 + 协议/地区 chip）与紧凑（单行，只留名称与
  延时）；卡片高度 60 / 36。
- **排序**：默认、按延时、按名称（自然序）、按地区；测速进行中按延时排序
  会冻结顺序，避免卡片随结果返回跳动。
- **地区**：活动组成员按地区计数，`全部` + 前 6 个地区 + 「其他 N」下拉；
  再点已选中的地区取消筛选。
- **只读组**：自动测速、负载均衡等组不显示选中勾、不响应选择请求，但仍可
  测速；组栏与下拉里都带锁标识。
- **窄窗**：页面内容宽（窗口宽 − 44）小于 760 时隐藏组栏，工作台占满宽度，
  头部改成组选择下拉（类型图标、组名、健康摘要、类型徽标与只读锁）。主窗口
  最小宽度是 900，因此 900 宽仍是双栏 3 列；760 宽只出现在预览与视图测试里。
- **空态**：启动中、失败（重启 + 查看日志）、无订阅（两个导入入口）、搜索
  无结果、内核未运行 / 配置里没有节点（查看日志）、组为空（内嵌组选择）。

键盘：

| 位置 | 按键 | 行为 |
|---|---|---|
| 任意位置 | `Cmd/Ctrl+F` | 聚焦搜索框 |
| 搜索框 | `Esc` | 清空搜索；已为空时把焦点交回组栏（窄窗交给头部组下拉） |
| 组栏 | `↑` / `↓` | 切换活动组（与单击同一语义：清空嵌套导航、取消定位高亮） |
| 网格卡片 | `←` `→` `↑` `↓` | 按当前列数在卡片间移动焦点，越界停在原地 |
| 网格卡片 | `Enter` | 选择该成员（只读组无动作） |
| 网格卡片 | `Space` | 只测速，不改变选择；嵌套组卡片仍是选择 |
| 窄窗组下拉 | `Enter` / `Space` / `Esc` | 展开 / 收起 |

卡片自己画 2 DIP 的焦点环：方向键移动焦点不是框架认定的「键盘来源」焦点，
默认焦点环不会亮，因此卡片关掉默认环、在获得焦点时用强调色描一圈。

## 预览

```bash
go run ./tools/preview -out docs/design-preview -page profiles
go run ./tools/preview -out docs/design-preview -page proxies
go run ./tools/preview -out docs/design-preview -page proxies -dark
go run ./tools/preview -out docs/design-preview -page proxies -width 900 -name proxies-900
go run ./tools/preview -out docs/design-preview -page proxies -width 760 -name proxies-760
```

`-name` 覆盖输出文件名（不含 `.png`）；留空时按页面与主题生成
`proxies.png` / `proxies-dark.png`。代理页预览数据是 11 个组、74 个节点、
29 个地区、3 种协议、3 层嵌套，由 `tools/preview/main_test.go` 守卫。
