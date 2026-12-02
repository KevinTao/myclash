package widget

import (
	mygoui "github.com/egoist/mygo/ui"
	ggcapsule "github.com/kevintao/goglass/components/capsule"

	"github.com/myclash/myclash/internal/ui/theme"
)

// LiquidGaugeOption 配置液态玻璃余量/额度胶囊组件的可选外观与行为。
type LiquidGaugeOption func(*liquidGaugeConfig)

// liquidGaugeConfig 保存液态玻璃余量胶囊组件的全部配置项。
type liquidGaugeConfig struct {
	width     float32
	height    float32
	label     string
	valueText string
	hasValue  bool
	tint      mygoui.Color
	hasTint   bool
	autoTint  bool
	phase     float64
	animate   bool
	animKey   string
	tooltip   string
}

// LiquidGaugeSize 指定胶囊宽高（DIP），圆角自动取 min(w, h)/2 保持完整胶囊形态。
func LiquidGaugeSize(w, h float32) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		if w > 0 {
			cfg.width = w
		}
		if h > 0 {
			cfg.height = h
		}
	}
}

// LiquidGaugeLabel 设置胶囊下方的简短说明标签（例如「余量」「本月」「W」）。
func LiquidGaugeLabel(label string) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.label = label
	}
}

// LiquidGaugeValueText 覆盖胶囊中心显示的数值文本（默认按百分比格式化为「83%」）。
func LiquidGaugeValueText(text string) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.valueText = text
		cfg.hasValue = true
	}
}

// LiquidGaugeTint 指定液体的自定义着色；不传时使用中性雾面液态玻璃质感。
func LiquidGaugeTint(col mygoui.Color) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.tint = col
		cfg.hasTint = true
	}
}

// LiquidGaugeAutoTint 开启按余量阈值自动着色的语义模式：
// 余量 ≤ 5% 使用临界红，≤ 20% 使用警告橙，其余保持通透雾面玻璃色。
func LiquidGaugeAutoTint(enabled bool) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.autoTint = enabled
	}
}

// LiquidGaugePhase 设置初始波浪相位（弧度），多枚胶囊并排时用于错开波峰。
func LiquidGaugePhase(rad float64) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.phase = rad
	}
}

// LiquidGaugeAnimate 控制是否启用液面缓慢波动动画（默认开启）。
func LiquidGaugeAnimate(enabled bool) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.animate = enabled
	}
}

// LiquidGaugeKey 指定同容器内多枚胶囊的独立状态键。
func LiquidGaugeKey(key string) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.animKey = key
	}
}

// LiquidGaugeTooltip 设置鼠标悬停提示文案。
func LiquidGaugeTooltip(text string) LiquidGaugeOption {
	return func(cfg *liquidGaugeConfig) {
		cfg.tooltip = text
	}
}

// LiquidGauge 渲染一枚基于 goglass/capsule 的液态玻璃胶囊进度瓶，
// 自动适配当前项目的玻璃材质风格（Solid / Liquid / Lens）。
func LiquidGauge(
	c *mygoui.Context, p theme.Palette, fraction float64, opts ...LiquidGaugeOption,
) mygoui.Element {
	cfg := liquidGaugeConfig{animate: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.animKey != "" {
		c.Key(cfg.animKey)
	}
	gOpts := make([]ggcapsule.Option, 0, 8)
	gOpts = append(gOpts, capsuleSkin(p), ggcapsule.Animated(cfg.animate))
	if cfg.width > 0 || cfg.height > 0 {
		gOpts = append(gOpts, ggcapsule.Dimensions(cfg.width, cfg.height))
	}
	if cfg.label != "" {
		gOpts = append(gOpts, ggcapsule.Caption(cfg.label))
	}
	if cfg.hasValue {
		gOpts = append(gOpts, ggcapsule.ValueText(cfg.valueText))
	}
	if cfg.hasTint {
		gOpts = append(gOpts, ggcapsule.Tint(cfg.tint))
	} else if cfg.autoTint {
		gOpts = append(gOpts, ggcapsule.AutoTint(true))
	}
	if cfg.phase != 0 {
		gOpts = append(gOpts, ggcapsule.Phase(cfg.phase))
	}
	if cfg.tooltip != "" {
		gOpts = append(gOpts, ggcapsule.Tooltip(cfg.tooltip))
	}
	return ggcapsule.New(c, fraction, gOpts...).Element
}

// capsuleSkin 返回匹配当前材质风格的胶囊壳体选项。
func capsuleSkin(p theme.Palette) ggcapsule.Option {
	if p.Card == p.CardSolid {
		return ggcapsule.Solid(true)
	}
	switch p.GlassStyle {
	case "solid":
		return ggcapsule.Solid(true)
	case "lens":
		return ggcapsule.Lens(true)
	default:
		return ggcapsule.Liquid(true)
	}
}
