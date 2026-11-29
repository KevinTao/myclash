package theme

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
)

// 内置主题预设标识常量（ST-22）。
const (
	PresetDefault  = "default"
	PresetNeon     = "neon"
	PresetAurora   = "aurora"
	PresetAmber    = "amber"
	PresetGraphite = "graphite"
)

// CustomTokens 描述用户可定制的主题预设与令牌覆盖（与 verge.ThemeSetting 同构）。
type CustomTokens struct {
	// Preset 是内置主题预设名。
	Preset string
	// PrimaryColor 覆盖主强调色（#RRGGBB）。
	PrimaryColor string
	// SecondaryColor 覆盖辅助紫/次要强调色（#RRGGBB）。
	SecondaryColor string
	// InfoColor 覆盖辅助蓝信息色（#RRGGBB）。
	InfoColor string
	// WarningColor 覆盖警告橙色（#RRGGBB）。
	WarningColor string
	// ErrorColor 覆盖错误红色（#RRGGBB）。
	ErrorColor string
	// SuccessColor 覆盖成功绿色（#RRGGBB）。
	SuccessColor string
	// RadiusScale 是圆角档位：compact/default/large。
	RadiusScale string
	// Density 是间距密度：compact/default/comfortable。
	Density string
}

// PresetNames 返回全部内置主题预设名称列表。
func PresetNames() []string {
	return []string{PresetDefault, PresetNeon, PresetAurora, PresetAmber, PresetGraphite}
}

// PresetLabel 返回主题预设的中文展示名。
func PresetLabel(preset string) string {
	switch preset {
	case PresetNeon:
		return "赛博霓虹"
	case PresetAurora:
		return "极地极光"
	case PresetAmber:
		return "落日琥珀"
	case PresetGraphite:
		return "液态石墨"
	default:
		return "流光壁纸"
	}
}

// PresetSwatch 返回预设的代表色，用于设置页按钮前的色点预览。
func PresetSwatch(preset string) mygoui.Color {
	switch preset {
	case PresetNeon:
		return mygoui.Hex("#C084FC")
	case PresetAurora:
		return mygoui.Hex("#0EA5E9")
	case PresetAmber:
		return mygoui.Hex("#F59E0B")
	case PresetGraphite:
		return mygoui.Hex("#64748B")
	default:
		return mygoui.Hex("#3B82F6")
	}
}

// presetAccent 按深浅模式返回预设的主色与辅色：
// 深色取通透发光色，浅色取深墨高对比色，避免浅色下刺眼或对比度不足。
func presetAccent(preset string, dark bool) (primary, secondary string) {
	switch preset {
	case PresetNeon:
		if dark {
			return "#22D3EE", "#C084FC"
		}
		return "#0891B2", "#7C3AED"
	case PresetAurora:
		if dark {
			return "#38BDF8", "#2DD4BF"
		}
		return "#0284C7", "#0D9488"
	case PresetAmber:
		if dark {
			return "#F59E0B", "#FB7185"
		}
		return "#B45309", "#C2410C"
	case PresetGraphite:
		if dark {
			return "#94A3B8", "#64748B"
		}
		return "#475569", "#334155"
	default:
		return "", ""
	}
}

// applyPresetAtmosphere 为每个内置预设配置独立的底布明度、氛围光晕、高光强度与图表配色。
//
// 浅色模式统一采用柔和的中浅画布（L ≈ 0.90）与克制的低饱和光晕，让亮白玻璃卡片自然浮现；
// 深色模式则根据风格拉开暗夜反差与光束强度。
func applyPresetAtmosphere(p *Palette, preset string) {
	if preset == "" {
		preset = PresetDefault
	}
	p.Preset = preset

	vibrant := p.BgFrom.A < 255
	blendBg := func(c mygoui.Color, alpha float32) mygoui.Color {
		if vibrant {
			return mygoui.RGBA(c.R, c.G, c.B, alpha)
		}
		return c
	}

	switch preset {
	case PresetNeon:
		if p.Dark {
			p.RimAlpha = 0.68
			p.BgFrom = blendBg(mygoui.Hex("#180D30"), 0.66)
			p.BgMid = blendBg(mygoui.Hex("#111630"), 0.60)
			p.BgTo = blendBg(mygoui.Hex("#0A202D"), 0.66)
			p.GlowPurple = mygoui.RGBA(198, 68, 255, 0.36)
			p.GlowBlue = mygoui.RGBA(34, 211, 238, 0.32)
			p.GlowTeal = mygoui.RGBA(45, 212, 191, 0.26)
			p.GlowWarm = mygoui.RGBA(236, 72, 153, 0.24)
			p.ChartDown = mygoui.Hex("#38BDF8")
			p.ChartDownTop = mygoui.RGBA(56, 189, 248, 0.30)
			p.ChartUp = mygoui.Hex("#C084FC")
			p.ChartUpTop = mygoui.RGBA(192, 132, 252, 0.28)
		} else {
			p.RimAlpha = 0.38
			p.BgFrom = blendBg(mygoui.Hex("#E1DCF2"), 0.66)
			p.BgMid = blendBg(mygoui.Hex("#E8E5F3"), 0.60)
			p.BgTo = blendBg(mygoui.Hex("#D9ECF2"), 0.66)
			p.GlowPurple = mygoui.RGBA(139, 92, 246, 0.14)
			p.GlowBlue = mygoui.RGBA(8, 145, 178, 0.13)
			p.GlowTeal = mygoui.RGBA(13, 148, 136, 0.11)
			p.GlowWarm = mygoui.RGBA(192, 38, 211, 0.08)
			p.ChartDown = mygoui.Hex("#0891B2")
			p.ChartDownTop = mygoui.RGBA(8, 145, 178, 0.22)
			p.ChartUp = mygoui.Hex("#7C3AED")
			p.ChartUpTop = mygoui.RGBA(124, 58, 237, 0.20)
		}

	case PresetAurora:
		if p.Dark {
			p.RimAlpha = 0.50
			p.BgFrom = blendBg(mygoui.Hex("#0B1B24"), 0.66)
			p.BgMid = blendBg(mygoui.Hex("#0E222B"), 0.60)
			p.BgTo = blendBg(mygoui.Hex("#0C251F"), 0.66)
			p.GlowPurple = mygoui.RGBA(14, 165, 233, 0.30)
			p.GlowBlue = mygoui.RGBA(20, 184, 166, 0.30)
			p.GlowTeal = mygoui.RGBA(52, 211, 153, 0.24)
			p.GlowWarm = mygoui.RGBA(56, 189, 248, 0.18)
			p.ChartDown = mygoui.Hex("#38BDF8")
			p.ChartDownTop = mygoui.RGBA(56, 189, 248, 0.28)
			p.ChartUp = mygoui.Hex("#2DD4BF")
			p.ChartUpTop = mygoui.RGBA(45, 212, 191, 0.26)
		} else {
			p.RimAlpha = 0.30
			p.BgFrom = blendBg(mygoui.Hex("#DBEBF5"), 0.66)
			p.BgMid = blendBg(mygoui.Hex("#E3EFF2"), 0.60)
			p.BgTo = blendBg(mygoui.Hex("#DFEDE9"), 0.66)
			p.GlowPurple = mygoui.RGBA(2, 132, 199, 0.13)
			p.GlowBlue = mygoui.RGBA(13, 148, 136, 0.12)
			p.GlowTeal = mygoui.RGBA(5, 150, 105, 0.10)
			p.GlowWarm = mygoui.RGBA(14, 165, 233, 0.08)
			p.ChartDown = mygoui.Hex("#0284C7")
			p.ChartDownTop = mygoui.RGBA(2, 132, 199, 0.22)
			p.ChartUp = mygoui.Hex("#0D9488")
			p.ChartUpTop = mygoui.RGBA(13, 148, 136, 0.20)
		}

	case PresetAmber:
		if p.Dark {
			p.RimAlpha = 0.46
			p.BgFrom = blendBg(mygoui.Hex("#221517"), 0.66)
			p.BgMid = blendBg(mygoui.Hex("#1E161E"), 0.60)
			p.BgTo = blendBg(mygoui.Hex("#1B1510"), 0.66)
			p.GlowPurple = mygoui.RGBA(236, 72, 153, 0.22)
			p.GlowBlue = mygoui.RGBA(245, 158, 11, 0.28)
			p.GlowTeal = mygoui.RGBA(249, 115, 22, 0.22)
			p.GlowWarm = mygoui.RGBA(251, 113, 133, 0.20)
			p.ChartDown = mygoui.Hex("#F59E0B")
			p.ChartDownTop = mygoui.RGBA(245, 158, 11, 0.28)
			p.ChartUp = mygoui.Hex("#FB7185")
			p.ChartUpTop = mygoui.RGBA(251, 113, 133, 0.26)
		} else {
			// 浅色落日琥珀采用护眼暖砂纸质感，降低蓝光与眩光。
			p.RimAlpha = 0.28
			p.BgFrom = blendBg(mygoui.Hex("#ECE5DA"), 0.68)
			p.BgMid = blendBg(mygoui.Hex("#EFEAE1"), 0.62)
			p.BgTo = blendBg(mygoui.Hex("#EAE2DB"), 0.68)
			p.GlowPurple = mygoui.RGBA(194, 65, 12, 0.08)
			p.GlowBlue = mygoui.RGBA(217, 119, 6, 0.12)
			p.GlowTeal = mygoui.RGBA(234, 88, 12, 0.09)
			p.GlowWarm = mygoui.RGBA(190, 24, 93, 0.07)
			p.ChartDown = mygoui.Hex("#B45309")
			p.ChartDownTop = mygoui.RGBA(180, 83, 9, 0.22)
			p.ChartUp = mygoui.Hex("#C2410C")
			p.ChartUpTop = mygoui.RGBA(194, 65, 12, 0.20)
		}

	case PresetGraphite:
		if p.Dark {
			p.RimAlpha = 0.22
			p.BgFrom = blendBg(mygoui.Hex("#14161A"), 0.66)
			p.BgMid = blendBg(mygoui.Hex("#171A20"), 0.60)
			p.BgTo = blendBg(mygoui.Hex("#12151A"), 0.66)
			p.GlowPurple = mygoui.RGBA(203, 213, 225, 0.14)
			p.GlowBlue = mygoui.RGBA(148, 163, 184, 0.12)
			p.GlowTeal = mygoui.RGBA(148, 163, 184, 0.08)
			p.GlowWarm = mygoui.RGBA(148, 163, 184, 0.08)
			p.ChartDown = mygoui.Hex("#94A3B8")
			p.ChartDownTop = mygoui.RGBA(148, 163, 184, 0.24)
			p.ChartUp = mygoui.Hex("#64748B")
			p.ChartUpTop = mygoui.RGBA(100, 116, 139, 0.22)
		} else {
			p.RimAlpha = 0.18
			p.BgFrom = blendBg(mygoui.Hex("#E3E7ED"), 0.68)
			p.BgMid = blendBg(mygoui.Hex("#E9ECF1"), 0.62)
			p.BgTo = blendBg(mygoui.Hex("#E1E5EC"), 0.68)
			p.GlowPurple = mygoui.RGBA(255, 255, 255, 0.45)
			p.GlowBlue = mygoui.RGBA(100, 116, 139, 0.08)
			p.GlowTeal = mygoui.RGBA(100, 116, 139, 0.06)
			p.GlowWarm = mygoui.RGBA(100, 116, 139, 0.06)
			p.ChartDown = mygoui.Hex("#475569")
			p.ChartDownTop = mygoui.RGBA(71, 85, 105, 0.20)
			p.ChartUp = mygoui.Hex("#64748B")
			p.ChartUpTop = mygoui.RGBA(100, 116, 139, 0.18)
		}
	}
}

// ParseHex 解析 #RRGGBB 十六进制颜色；非法时返回 false。
func ParseHex(raw string) (mygoui.Color, bool) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return mygoui.Color{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return mygoui.Color{}, false
	}
	r := uint8((v >> 16) & 0xff)
	g := uint8((v >> 8) & 0xff)
	b := uint8(v & 0xff)
	return mygoui.RGB(r, g, b), true
}

// ApplyCustom 将内置预设与用户自定义色值叠加到色板副本上，保留明暗对比度。
func ApplyCustom(base Palette, custom CustomTokens) Palette {
	out := base
	applyPresetAtmosphere(&out, custom.Preset)
	pHex, sHex := presetAccent(custom.Preset, out.Dark)
	if custom.PrimaryColor != "" {
		pHex = custom.PrimaryColor
	}
	if custom.SecondaryColor != "" {
		sHex = custom.SecondaryColor
	}
	if c, ok := ParseHex(pHex); ok {
		applyPrimary(&out, c)
	}
	if c, ok := ParseHex(sHex); ok {
		out.Purple = c
		out.PurpleSoft = c.Alpha(0.16)
		out.PurpleText = c
	}
	applySemantic(&out, custom)
	return out
}

// applyPrimary 同步更新主色及其柔和底色、描边与渐变端点。
func applyPrimary(p *Palette, c mygoui.Color) {
	p.Accent = c
	p.AccentSoft = c.Alpha(0.16)
	p.AccentBorder = c.Alpha(0.40)
	p.AccentPressed = c.Alpha(0.85)
	p.AccentInk = c
	p.PrimaryFrom = c
	p.PrimaryTo = c.Alpha(0.88)
}

// applySemantic 应用信息、警告、错误与成功语义色覆盖。
func applySemantic(p *Palette, custom CustomTokens) {
	if c, ok := ParseHex(custom.InfoColor); ok {
		p.Blue = c
	}
	if c, ok := ParseHex(custom.WarningColor); ok {
		p.Orange = c
		p.OrangeSoft = c.Alpha(0.16)
		p.OrangeText = c
	}
	if c, ok := ParseHex(custom.ErrorColor); ok {
		p.Red = c
		p.RedSoft = c.Alpha(0.16)
		p.RedText = c
	}
	if c, ok := ParseHex(custom.SuccessColor); ok {
		p.Green = c
		p.GreenSoft = c.Alpha(0.16)
		p.GreenText = c
	}
}
