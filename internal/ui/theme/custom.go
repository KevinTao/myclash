package theme

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
)

// 内置主题预设标识常量（ST-22）。
const (
	PresetDefault  = "default"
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
	return []string{PresetDefault, PresetAurora, PresetAmber, PresetGraphite}
}

// presetAccent 返回预设对应的默认主色与辅色；default 返回空串保持原始色板。
func presetAccent(preset string) (primary, secondary string) {
	switch preset {
	case PresetAurora:
		return "#0EA5E9", "#14B8A6"
	case PresetAmber:
		return "#D97706", "#EA580C"
	case PresetGraphite:
		return "#64748B", "#475569"
	default:
		return "", ""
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
	pHex, sHex := presetAccent(custom.Preset)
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
