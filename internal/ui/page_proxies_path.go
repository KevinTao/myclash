package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesChainSep 是链路条里组与组之间的分隔箭头。
const proxiesChainSep = "›"

// proxiesPath 绘制常驻链路条：模式 · 组1 › 组2 › … › 节点 · 延时。
func (s *Shell) proxiesPath(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	chain := snap.Proxies.Chain
	mygoui.Row(c).
		Height(theme.PathbarHeight).
		Padding(0, theme.PagePaddingX).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center).
		Children(func() {
			widget.Pill(c, p, modeText(snap.Run.Mode), p.AccentInk, p.AccentSoft,
				mygoui.Transparent)
			if len(chain.Steps) == 0 {
				mygoui.Text(c, locales.ProxiesGroupNone()).
					FontSize(theme.TextSmall).
					TextColor(p.TextFaint).
					SingleLine()
				return
			}
			// 链路可能很长：限定在剩余宽度内并裁剪，保证不出现横向滚动。
			mygoui.Row(c).Grow(1).MinWidth(0).Clip().Gap(theme.SpaceXS).
				AlignItems(mygoui.Center).Children(func() {
				pathSteps(c, chain, p)
			})
			if chain.Loop || chain.Truncated {
				chainError(c, p)
				return
			}
			terminalDelay(c, chain, p)
		})
}

// pathSteps 绘制链路上的组与节点 chips。
func pathSteps(c *mygoui.Context, chain app.ChainView, p theme.Palette) {
	for i, step := range chain.Steps {
		if i > 0 {
			mygoui.Text(c, proxiesChainSep).
				FontSize(theme.TextSmall).
				TextColor(p.TextFaint)
		}
		stepChip(c, step, p)
	}
}

// stepChip 绘制链路中的一层：组用弱化文字，节点用浅底胶囊。
func stepChip(c *mygoui.Context, step app.ChainStep, p theme.Palette) {
	fg, bg := p.TextMuted, mygoui.Transparent
	if step.Kind == app.ChainStepNode {
		fg, bg = p.Text, p.Fill
	}
	mygoui.Row(c).
		Height(theme.PillHeight).
		Padding(0, 7).
		Radius(theme.RadiusBadge).
		Center().
		Background(bg).
		Children(func() {
			mygoui.Text(c, step.Name).
				FontSize(theme.TextMicro).
				TextColor(fg).
				SingleLine().
				MaxWidth(170)
		})
}

// chainError 提示链路解析异常（循环或超过深度上限）。
func chainError(c *mygoui.Context, p theme.Palette) {
	mygoui.Icon(c, icons.Warning).FontSize(12).TextColor(p.RedText)
	mygoui.Text(c, locales.ProxiesChainError()).
		FontSize(theme.TextSmall).
		TextColor(p.RedText).
		SingleLine()
}

// terminalDelay 绘制链路末端节点的延时；不可用与未测分别有明确文案。
func terminalDelay(c *mygoui.Context, chain app.ChainView, p theme.Palette) {
	n := chain.Terminal
	if n.Name == "" {
		return
	}
	mygoui.Text(c, proxiesChainSep).
		FontSize(theme.TextSmall).
		TextColor(p.TextFaint)
	fg, bg := latencyLook(n, p)
	mygoui.Row(c).
		Height(20).
		Padding(0, 7).
		Radius(6).
		Center().
		Background(bg).
		Children(func() {
			mygoui.Text(c, proxyDelayText(n)).
				FontSize(theme.TextMicro).
				TextColor(fg).
				SingleLine()
		})
}

// modeText 把代理模式映射为中文文案。
func modeText(mode string) string {
	switch mode {
	case "global":
		return locales.TrayModeGlobal()
	case "direct":
		return locales.TrayModeDirect()
	default:
		return locales.TrayModeRule()
	}
}
