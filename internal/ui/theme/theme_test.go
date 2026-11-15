package theme

import (
	"math"
	"testing"

	mygoui "github.com/egoist/mygo/ui"
)

func TestThemes_HaveContrastingTextAndBackground(t *testing.T) {
	for name, th := range map[string]*mygoui.Theme{"light": Light(), "dark": Dark()} {
		if th.Text == th.Background {
			t.Errorf("%s 的主题文字与背景同色", name)
		}
		if th.Accent == mygoui.Transparent {
			t.Errorf("%s 的主题缺少强调色", name)
		}
	}
}

func TestPalettes_DifferByAppearance(t *testing.T) {
	light, dark := LightPalette(), DarkPalette()
	if light.Dark || !dark.Dark {
		t.Fatal("色板的 Dark 标记不正确")
	}
	if light.Card == dark.Card || light.Text == dark.Text {
		t.Fatal("浅色与深色色板没有区分")
	}
}

func TestApply_UsesRequestedAppearance(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode string
		dark bool
	}{
		{"light", ModeLight, false},
		{"dark", ModeDark, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotDark bool
			var gotPalette bool
			mygoui.NewTester(func(c *mygoui.Context) {
				Apply(c, tc.mode)
				gotDark = c.Theme().Dark
				gotPalette = PaletteFor(c).Dark
			}, 80, 40)
			if gotDark != tc.dark || gotPalette != tc.dark {
				t.Fatalf("模式 %q：主题深色=%v，色板深色=%v", tc.mode, gotDark, gotPalette)
			}
		})
	}
}

func TestApply_SystemFollowsDesktop(t *testing.T) {
	var gotDark bool
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		Apply(c, ModeSystem)
		gotDark = c.Theme().Dark
	}, 80, 40)
	tt.SetDark(true)
	tt.Frame()
	if !gotDark {
		t.Fatal("系统深色时没有使用深色主题")
	}
}

func TestPaletteFor_GlassIsSemiTransparent(t *testing.T) {
	var glass, opaque Palette
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		Apply(c, ModeLight)
		glass = PaletteFor(c)
	}, 80, 40)
	tt.SetVibrancy(true)
	tt.Frame()

	plain := mygoui.NewTester(func(c *mygoui.Context) {
		Apply(c, ModeLight)
		opaque = PaletteFor(c)
	}, 80, 40)
	plain.Frame()

	if glass.Window.A == 255 || glass.Content.A == 255 || glass.Card.A == 255 {
		t.Fatalf("玻璃色板应为半透明：window=%d content=%d card=%d",
			glass.Window.A, glass.Content.A, glass.Card.A)
	}
	if glass.CardSolid.A != 255 {
		t.Fatalf("吸附组头应使用不透明卡片：%d", glass.CardSolid.A)
	}
	if opaque.Window.A != 255 || opaque.Card.A != 255 {
		t.Fatal("无材质时色板应保持不透明")
	}
}

// contrast 返回两色的对比度，按 WCAG 2.1 的相对亮度公式。
func contrast(fg, bg mygoui.Color) float64 {
	luminance := func(c mygoui.Color) float64 {
		channel := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	}
	a, b := luminance(fg), luminance(bg)
	hi, lo := math.Max(a, b), math.Min(a, b)
	return (hi + 0.05) / (lo + 0.05)
}

// over 把半透明色叠在不透明底色上，返回实际显示的颜色。
func over(fg, bg mygoui.Color) mygoui.Color {
	blend := func(f, b uint8) uint8 {
		return uint8(math.Round(float64(f)*float64(fg.A)/255 + float64(b)*(1-float64(fg.A)/255)))
	}
	return mygoui.RGBA(blend(fg.R, bg.R), blend(fg.G, bg.G), blend(fg.B, bg.B), 255)
}

// TestPalettes_TextIsReadable 断言正文、次要文字与状态徽标在三种底色上都达到
// WCAG AA 的 4.5:1。色板一旦被调浅，这里会先失败，而不是等界面上的小字看不清。
func TestPalettes_TextIsReadable(t *testing.T) {
	for name, p := range map[string]Palette{"light": LightPalette(), "dark": DarkPalette()} {
		t.Run(name, func(t *testing.T) {
			for _, bg := range []struct {
				name  string
				color mygoui.Color
			}{
				{"card", over(p.Card, p.Content)},
				{"content", p.Content},
				{"fill", over(p.Fill, p.Card)},
			} {
				if got := contrast(over(p.TextMuted, bg.color), bg.color); got < 4.5 {
					t.Errorf("次要文字在 %s 上对比度 %.2f < 4.5", bg.name, got)
				}
			}
			for _, chip := range []struct {
				name string
				fg   mygoui.Color
				bg   mygoui.Color
			}{
				{"green", p.GreenText, over(p.GreenSoft, p.Card)},
				{"orange", p.OrangeText, over(p.OrangeSoft, p.Card)},
				{"red", p.RedText, over(p.RedSoft, p.Card)},
				{"accent", p.AccentInk, over(p.AccentSoft, p.Card)},
				{"purple", p.PurpleText, over(p.PurpleSoft, p.Card)},
			} {
				if got := contrast(chip.fg, chip.bg); got < 4.5 {
					t.Errorf("%s 徽标文字对比度 %.2f < 4.5", chip.name, got)
				}
			}
		})
	}
}
