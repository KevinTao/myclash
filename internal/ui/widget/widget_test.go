package widget

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
)

func TestWidgets_Render(t *testing.T) {
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		p := theme.LightPalette()
		mygoui.Column(c).Padding(20).Gap(12).Children(func() {
			CardTitled(c, p, "Section", func() {
				mygoui.Text(c, "Card body")
				Pill(c, p, "On", p.GreenText, p.GreenSoft, p.Green)
				Divider(c, p)
				TypeBadge(c, p, "Manual", p.AccentInk, p.AccentSoft)
			})
			mygoui.Row(c).Gap(8).Children(func() {
				SmallButton(c, p, icons.Check, "Apply", true)
				IconButton(c, p, icons.Settings, "Settings", false)
				IconTile(c, 36, 10, p.Accent, p.Purple, p.AccentText, icons.Bolt, 18)
			})
			EmptyState(c, p, icons.Sparkle, "Empty", "Nothing here yet.", 420, nil)
		})
	}, 640, 620)

	for _, want := range []string{"Section", "Card body", "On", "Manual", "Apply", "Empty"} {
		if !tt.HasText(want) {
			t.Errorf("缺少文本 %q", want)
		}
	}
}
