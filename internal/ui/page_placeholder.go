package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// placeholderPage 是尚未实现页面的统一占位，说明预计可用的版本。
func (s *Shell) placeholderPage(c *mygoui.Context, p theme.Palette, r Route) {
	var right func()
	if r.Planned != "" {
		right = func() {
			widget.Pill(c, p, r.Planned, p.TextMuted, p.Fill, mygoui.Transparent)
		}
	}

	s.pageShell(c, p, r.Label(), nil, right, func() {
		mygoui.Column(c).Grow(1).Center().Padding(24, 0, 48).Children(func() {
			widget.EmptyState(c, p, r.Icon,
				locales.PlaceholderTitle(),
				locales.PlaceholderBody(r.Planned),
				520,
				nil,
			)
		})
	})
}
