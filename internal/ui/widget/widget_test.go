package widget

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
)

func TestCapsuleButton_RadiusFollowsHeight(t *testing.T) {
	mygoui.NewTester(func(c *mygoui.Context) {
		text := CapsuleButton(c, "Apply", ggbutton.SM)
		icon := CapsuleButton(c, "", ggbutton.IconXS, ggbutton.Leading(icons.Settings))
		if got := text.CornerRadius(); got != 14 {
			t.Errorf("28 DIP 高的文字按钮圆角 = %g，期望 14", got)
		}
		if got := icon.CornerRadius(); got != 12 {
			t.Errorf("24 DIP 圆形图标按钮圆角 = %g，期望 12", got)
		}
	}, 220, 100)
}

func TestWidgets_Render(t *testing.T) {
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		p := theme.DarkPalette()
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
