package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesControls 绘制工作台工具条：排序、密度、筛选三个控件，以及下方的
// 地区筛选条。控件变更直接发给 app，由快照带回重排后的成员。
func (s *Shell) proxiesControls(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	prefs := snap.Proxies.Prefs
	mygoui.Column(c).Children(func() {
		mygoui.Row(c).
			Padding(0, proxiesGridInset, theme.SpaceXS, proxiesGridInset).
			Gap(theme.SpaceS).
			AlignItems(mygoui.Center).
			Children(func() {
				s.proxiesSortField(c, prefs, p)
				s.proxiesDensitySegment(c, snap, p)
				s.proxiesFilterField(c, prefs, p)
				if hasActiveProxyFilters(prefs) {
					mygoui.Spacer(c)
					if widget.SmallButton(c, p, icons.Close,
						locales.ProxiesClearFilter(), false).Clicked() {
						s.clearProxyFilters()
					}
				}
			})
		s.proxiesRegionBar(c, snap, p)
	})
}

// hasActiveProxyFilters 报告是否有会让成员少于组总数的筛选条件。
func hasActiveProxyFilters(prefs app.ProxiesPrefs) bool {
	return prefs.Query != "" || prefs.Region != "" ||
		prefs.Filter != uistate.ProxyFilterAll
}

// clearProxyFilters 清空搜索词、地区与状态筛选，保留排序与密度。
func (s *Shell) clearProxyFilters() {
	s.filter = ""
	s.cancelLocate()
	prefs := s.app.Snapshot().Proxies.Prefs
	if prefs.Query != "" {
		s.app.SetProxyQuery("")
	}
	if prefs.Region != "" {
		s.app.SetProxyRegion("")
	}
	if prefs.Filter != uistate.ProxyFilterAll {
		s.app.SetProxyFilter(uistate.ProxyFilterAll)
	}
}

// proxySelect 描述工作台里一枚下拉控件：触发器的宽度与可读标签、候选值、
// 展示名映射，以及选中后的回调。
type proxySelect struct {
	// key 是控件本地状态的键，保证多个下拉互不串值。
	key string
	// width 与 panel 分别是触发器和浮层的宽度。
	width, panel float32
	// label 是触发器的读屏名，如「排序」「筛选」。
	label string
	// current 是当前值，用于打勾与触发器文案。
	current string
	// options 是候选值，顺序即下拉顺序。
	options []string
	// text 把取值映射为展示名。
	text func(string) string
	// pick 在用户选中某个值时把变更交给 app。
	pick func(string)
}

// proxySelectField 绘制一枚工作台下拉控件：触发器显示当前值，浮层列出候选
// 并给当前值打勾。
func (s *Shell) proxySelectField(c *mygoui.Context, p theme.Palette, o proxySelect) {
	current := mygoui.Local(c.Root(), o.key, func() string { return o.current })
	*current = o.current
	mygoui.Box(c).Width(o.width).Children(func() {
		sel := widget.FieldSelect(c, p, current)
		sel.Trigger.Label(o.label)
		sel.Trigger.Children(func() {
			mygoui.Text(c, o.text(o.current)).
				FontSize(theme.TextBody).TextColor(p.Text).SingleLine().Grow(1)
			mygoui.Icon(c, icons.Chevron).FontSize(10).TextColor(p.TextFaint)
		})
		sel.Popup(func(panel mygoui.Element) {
			widget.SelectPanel(panel, p, o.panel)
			for _, opt := range o.options {
				s.proxySelectItem(c, p, sel, o, opt)
			}
		})
	})
}

// proxySelectItem 绘制下拉里的一个候选项，并在点击后回调 pick。
func (s *Shell) proxySelectItem(
	c *mygoui.Context, p theme.Palette, sel mygoui.SelectParts[string], o proxySelect, opt string,
) {
	item := sel.Item(opt).
		Padding(7, 8).Radius(theme.RadiusButton).
		Gap(theme.SpaceS).AlignItems(mygoui.Center)
	if item.Highlighted() {
		item.Background(p.Fill)
	}
	item.Children(func() {
		mygoui.Text(c, o.text(opt)).
			FontSize(theme.TextBody).TextColor(p.Text).Grow(1).SingleLine()
		if opt == o.current {
			mygoui.Icon(c, icons.Check).FontSize(12).TextColor(p.Accent)
		}
	})
	if item.Clicked() {
		s.cancelLocate()
		o.pick(opt)
	}
}

// proxiesSortField 绘制排序下拉：默认顺序、按延时、按名称、按地区。
func (s *Shell) proxiesSortField(c *mygoui.Context, prefs app.ProxiesPrefs, p theme.Palette) {
	s.proxySelectField(c, p, proxySelect{
		key: "proxies.sort", width: 128, panel: 168,
		label: locales.ProxiesSortLabel(), current: prefs.Sort,
		options: proxiesSortOptions, text: proxySortLabel,
		pick: func(opt string) { s.app.SetProxySort(opt) },
	})
}

// proxiesFilterField 绘制状态筛选下拉：全部、仅可用、仅未测、需关注。
func (s *Shell) proxiesFilterField(c *mygoui.Context, prefs app.ProxiesPrefs, p theme.Palette) {
	s.proxySelectField(c, p, proxySelect{
		key: "proxies.filter", width: 112, panel: 152,
		label: locales.ProxiesFilterLabel(), current: prefs.Filter,
		options: proxiesFilterOptions, text: proxyFilterLabel,
		pick: func(opt string) { s.app.SetProxyFilter(opt) },
	})
}

// proxiesDensitySegment 绘制详细/紧凑密度切换。
func (s *Shell) proxiesDensitySegment(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	current := snap.Proxies.Prefs.Density
	track := widget.SegmentTrack(c, p)
	track.Label(locales.ProxiesDensityLabel())
	track.Children(func() {
		for _, opt := range []string{uistate.ProxyDensityDetailed, uistate.ProxyDensityCompact} {
			seg := widget.Segment(c, p, proxiesDensityLabel(opt), opt == current)
			if seg.Clicked() && opt != current {
				s.cancelLocate()
				s.app.SetProxyDensity(opt)
			}
		}
	})
}

// proxiesRegionChips 是地区条平铺的组数上限，其余进入「其他 N」下拉。
const proxiesRegionChips = 6

// proxiesRegionBar 绘制地区筛选：全部 + 前 6 个地区 + 「其他 N」下拉。
// 单选；再次点击已选中的地区即取消筛选。
func (s *Shell) proxiesRegionBar(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	prefs := snap.Proxies.Prefs
	facets := snap.Proxies.Regions
	shown, rest := facets, []app.RegionFacet(nil)
	if len(facets) > proxiesRegionChips {
		shown, rest = facets[:proxiesRegionChips], facets[proxiesRegionChips:]
	}
	row := mygoui.Row(c).
		Padding(0, proxiesGridInset, theme.SpaceS, proxiesGridInset).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center)
	row.Label(locales.ProxiesRegionLabel())
	row.Children(func() {
		// 平铺的 chips 单独放进可裁剪的行，保证超长地区名不会把工作台撑出
		// 横向滚动；「其他 N」是它的兄弟节点，避免下拉浮层被祖先裁剪。
		chips := mygoui.Row(c).
			Gap(theme.SpaceXS).
			AlignItems(mygoui.Center).
			MinWidth(0).
			Shrink(1).
			Clip()
		chips.Children(func() {
			s.proxyRegionChip(c, p, locales.ProxiesRegionAll(), "", prefs.Region == "", func() {
				s.pickRegion("")
			})
			for _, f := range shown {
				facet := f
				s.proxyRegionChip(c, p, facet.Label, facet.Flag, prefs.Region == facet.Label,
					func() { s.pickRegion(facet.Label) })
			}
		})
		if len(rest) > 0 {
			s.proxyRegionMore(c, snap, p, rest)
		}
	})
}

// pickRegion 切换地区筛选；点击已选中的地区取消筛选。
func (s *Shell) pickRegion(label string) {
	s.cancelLocate()
	if s.app.Snapshot().Proxies.Prefs.Region == label {
		label = ""
	}
	s.app.SetProxyRegion(label)
}

// proxyRegionChip 绘制一枚地区筛选 chip。选中态用品红浅底与描边，
// 颜色之外还有边框与文字权重，颜色不是唯一信息载体。
func (s *Shell) proxyRegionChip(
	c *mygoui.Context, p theme.Palette, label, flag string, active bool, onClick func(),
) {
	text := label
	if flag != "" {
		text = flag + " " + label
	}
	chip := mygoui.ButtonBase(c).
		Height(22).
		Padding(0, 8).
		Radius(6).
		AlignItems(mygoui.Center).
		Label(text).
		OnClick(onClick)
	fg := p.TextMuted
	switch {
	case active:
		chip.Background(p.AccentSoft).Border(1, p.AccentBorder)
		fg = p.AccentInk
	case chip.Hovered():
		chip.Background(p.FillStrong)
	default:
		chip.Background(p.Fill)
	}
	chip.Children(func() {
		mygoui.Text(c, text).
			FontSize(theme.TextMicro).
			FontWeight(b2i(active, 600, 500)).
			TextColor(fg).
			SingleLine()
	})
}

// proxyRegionMore 绘制「其他 N」下拉：列出前 6 个之外的地区，每项带计数。
func (s *Shell) proxyRegionMore(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, rest []app.RegionFacet,
) {
	prefs := snap.Proxies.Prefs
	current := mygoui.Local(c.Root(), "proxies.regionMore", func() string { return prefs.Region })
	*current = prefs.Region
	selected, selectedInRest := regionInRest(rest, prefs.Region)
	sel := mygoui.SelectBase(c, current)
	regionMoreTrigger(c, p, sel.Trigger, rest, selected, selectedInRest)
	sel.Popup(func(panel mygoui.Element) {
		widget.SelectPanel(panel, p, 188)
		widget.SelectHead(c, p, locales.ProxiesRegionMenuTitle())
		for _, f := range rest {
			s.regionMenuItem(c, p, sel, f)
		}
	})
}

// regionInRest 在「其他」地区里查找当前选中项；返回找到的 facet 与是否存在。
func regionInRest(rest []app.RegionFacet, label string) (app.RegionFacet, bool) {
	if label == "" {
		return app.RegionFacet{}, false
	}
	for _, f := range rest {
		if f.Label == label {
			return f, true
		}
	}
	return app.RegionFacet{}, false
}

// regionMoreTrigger 绘制「其他 N」触发器：未选中时显示剩余地区数，
// 选中了其中某个地区时改为显示该地区，便于再次点击取消。
func regionMoreTrigger(
	c *mygoui.Context, p theme.Palette, trigger mygoui.Element,
	rest []app.RegionFacet, selected app.RegionFacet, active bool,
) {
	trigger.
		Height(22).
		Padding(0, 8).
		Radius(6).
		AlignItems(mygoui.Center).
		Label(locales.ProxiesRegionMenuTitle())
	fg := p.TextMuted
	switch {
	case active:
		trigger.Background(p.AccentSoft).Border(1, p.AccentBorder)
		fg = p.AccentInk
	case trigger.Hovered():
		trigger.Background(p.FillStrong)
	default:
		trigger.Background(p.Fill)
	}
	label := locales.ProxiesRegionMore(len(rest))
	if active {
		label = regionFacetText(selected)
	}
	trigger.Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextMicro).
			FontWeight(b2i(active, 600, 500)).
			TextColor(fg).
			SingleLine()
		mygoui.Icon(c, icons.Chevron).FontSize(9).TextColor(p.TextFaint)
	})
}

// regionMenuItem 绘制「其他」下拉里的一行：地区名与节点数。
func (s *Shell) regionMenuItem(
	c *mygoui.Context, p theme.Palette, sel mygoui.SelectParts[string], f app.RegionFacet,
) {
	item := sel.Item(f.Label).
		Padding(6, 8).Radius(theme.RadiusButton).
		Gap(theme.SpaceS).AlignItems(mygoui.Center).
		Label(regionFacetA11y(f))
	if item.Highlighted() {
		item.Background(p.Fill)
	}
	item.Children(func() {
		mygoui.Text(c, regionFacetText(f)).
			FontSize(theme.TextBody).TextColor(p.Text).Grow(1).SingleLine()
		widget.Badge(c, p, strconv.Itoa(f.Count))
	})
	if item.Clicked() {
		s.pickRegion(f.Label)
	}
}

// regionFacetText 把地区 facet 拼成「旗帜 名称」；未标注地区没有旗帜。
func regionFacetText(f app.RegionFacet) string {
	if f.Flag == "" {
		return f.Label
	}
	return f.Flag + " " + f.Label
}

// regionFacetA11y 返回地区选项的读屏名：地区名与节点数。下拉项的可见文字
// 与卡片上的地区 chip 同名，读屏名带上计数即可区分两者。
func regionFacetA11y(f app.RegionFacet) string {
	return regionFacetText(f) + "，" + strconv.Itoa(f.Count)
}

// proxiesSortOptions 与 proxiesFilterOptions 是与 ui_state.json 枚举一致的候选值。
var (
	proxiesSortOptions = []string{
		uistate.ProxySortDefault, uistate.ProxySortDelay,
		uistate.ProxySortName, uistate.ProxySortRegion,
	}
	proxiesFilterOptions = []string{
		uistate.ProxyFilterAll, uistate.ProxyFilterAvailable,
		uistate.ProxyFilterUntested, uistate.ProxyFilterAttention,
	}
)

// proxySortLabel 返回排序枚举的展示名。
func proxySortLabel(mode string) string {
	switch mode {
	case uistate.ProxySortDelay:
		return locales.ProxiesSortDelay()
	case uistate.ProxySortName:
		return locales.ProxiesSortName()
	case uistate.ProxySortRegion:
		return locales.ProxiesSortRegion()
	default:
		return locales.ProxiesSortDefault()
	}
}

// proxyFilterLabel 返回筛选枚举的展示名。
func proxyFilterLabel(filter string) string {
	switch filter {
	case uistate.ProxyFilterAvailable:
		return locales.ProxiesFilterAvailable()
	case uistate.ProxyFilterUntested:
		return locales.ProxiesFilterUntested()
	case uistate.ProxyFilterAttention:
		return locales.ProxiesFilterAttention()
	default:
		return locales.ProxiesFilterAll()
	}
}

// proxiesDensityLabel 返回密度枚举的展示名。
func proxiesDensityLabel(density string) string {
	if density == uistate.ProxyDensityCompact {
		return locales.ProxiesDensityCompact()
	}
	return locales.ProxiesDensityDetailed()
}
