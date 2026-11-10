// Package theme 构造界面主题。
//
// 主题的唯一来源：页面与控件不得自行设置主题，也不得出现颜色字面量。
package theme

import (
	mygoui "github.com/egoist/mygo/ui"
)

// 主题模式。与设置中的 theme_mode 取值一致。
const (
	ModeSystem = "system"
	ModeLight  = "light"
	ModeDark   = "dark"
)

// Apply 按 mode 设置窗口主题。system 表示跟随桌面，不做任何覆盖。
func Apply(c *mygoui.Context, mode string) {
	switch mode {
	case ModeLight:
		c.SetTheme(mygoui.LightTheme())
	case ModeDark:
		c.SetTheme(mygoui.DarkTheme())
	default:
		// 跟随系统：使用框架按桌面外观构造的主题。
	}
}
