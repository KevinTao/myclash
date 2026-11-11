package theme

import (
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
