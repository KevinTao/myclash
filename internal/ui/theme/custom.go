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

// CustomTokens 描述用户可定制的主题令牌覆盖（与 verge.ThemeSetting 同构）。
type CustomTokens struct {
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

// PresetLightColor 返回预设的地球光照颜色，也用于设置页的色点预览。
func PresetLightColor(preset string) mygoui.Color {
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

// ApplyCustom 将用户自定义色值叠加到色板副本上。
func ApplyCustom(base Palette, custom CustomTokens) Palette {
	out := base
	if c, ok := ParseHex(custom.PrimaryColor); ok {
		applyPrimary(&out, c)
	}
	if c, ok := ParseHex(custom.SecondaryColor); ok {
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
