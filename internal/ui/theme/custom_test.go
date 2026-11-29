package theme

import "testing"

func TestParseHex_ValidAndInvalid(t *testing.T) {
	t.Parallel()

	if _, ok := ParseHex("#0EA5E9"); !ok {
		t.Fatal("合法十六进制颜色解析失败")
	}
	for _, bad := range []string{"", "0EA5E9", "#fff", "#GGGGGG", "blue"} {
		if _, ok := ParseHex(bad); ok {
			t.Fatalf("非法颜色 %q 不应通过", bad)
		}
	}
}

func TestApplyCustom_PresetAndOverridesAndReset(t *testing.T) {
	t.Parallel()

	base := LightPalette()
	// 默认预设且无自定义时保持原色板一致。
	same := ApplyCustom(base, CustomTokens{Preset: PresetDefault})
	if same.Accent != base.Accent || same.Purple != base.Purple {
		t.Fatal("default 预设不应改动基础主色")
	}

	// 内置预设会按深浅模式分别更新主色、辅色与氛围底布。
	auroraLight := ApplyCustom(base, CustomTokens{Preset: PresetAurora})
	wantAuroraLight, _ := ParseHex("#0284C7")
	if auroraLight.Accent != wantAuroraLight {
		t.Fatalf("Aurora 浅色预设主色未生效：%v != %v", auroraLight.Accent, wantAuroraLight)
	}
	if auroraLight.BgFrom == base.BgFrom {
		t.Fatal("Aurora 预设背景渐变未生效")
	}
	auroraDark := ApplyCustom(DarkPalette(), CustomTokens{Preset: PresetAurora})
	if auroraDark.Accent == auroraLight.Accent {
		t.Fatal("Aurora 深浅模式应区分发光色与深墨色")
	}
	neon := ApplyCustom(DarkPalette(), CustomTokens{Preset: PresetNeon})
	if neon.BgFrom == DarkPalette().BgFrom || neon.GlowPurple == DarkPalette().GlowPurple {
		t.Fatal("Neon 预设深色氛围光效未生效")
	}
	if neon.Preset != PresetNeon || neon.RimAlpha <= DarkPalette().RimAlpha {
		t.Fatalf("Neon 预设应提升高光描边强度：%v", neon.RimAlpha)
	}

	// 自定义颜色优先于预设，且覆盖语义色。
	custom := ApplyCustom(DarkPalette(), CustomTokens{
		Preset:       PresetAmber,
		PrimaryColor: "#2563EB",
		ErrorColor:   "#E11D48",
		SuccessColor: "#16A34A",
	})
	wantCustom, _ := ParseHex("#2563EB")
	wantErr, _ := ParseHex("#E11D48")
	wantOK, _ := ParseHex("#16A34A")
	if custom.Accent != wantCustom || custom.Red != wantErr || custom.Green != wantOK {
		t.Fatal("自定义主色或语义色未生效")
	}
	if len(PresetNames()) < 4 {
		t.Fatalf("预设数量不足：%v", PresetNames())
	}
}
