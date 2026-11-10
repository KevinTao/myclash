// Package verge 读写应用设置（verge.yaml）。
//
// 只描述本阶段使用的字段；写入时经 store.MergeYAMLKeepingUnknown 保留用户
// 手写的其他键，保证与 Clash Verge 的配置互相兼容。
package verge

import (
	"errors"
	"io/fs"

	"github.com/myclash/myclash/internal/config/store"
)

// Config 是应用设置。字段名与 Clash Verge 的 verge.yaml 一致。
type Config struct {
	// ThemeMode 取 light、dark 或 system；空表示跟随系统。
	ThemeMode string `yaml:"theme_mode"`
	// Language 是 BCP 47 标签；空表示跟随系统。
	Language string `yaml:"language"`
	// StartPage 是启动时显示的页面路径。
	StartPage string `yaml:"start_page"`
	// TrayClick 取 showWindow、menu 或 none。
	TrayClick string `yaml:"tray_event"`
}

// 设置项的默认值与合法取值。
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"

	TrayShowWindow = "showWindow"
	TrayMenu       = "menu"
	TrayNone       = "none"

	DefaultStartPage = "/"
)

// Default 返回默认设置：跟随系统外观与语言、启动进首页、点击托盘显示窗口。
func Default() Config {
	return Config{
		ThemeMode: ThemeSystem,
		StartPage: DefaultStartPage,
		TrayClick: TrayShowWindow,
	}
}

// Normalize 把非法或缺失的值回落到默认值，并保证 StartPage 非空。
func (c Config) Normalize() Config {
	out := c
	if out.ThemeMode != ThemeLight && out.ThemeMode != ThemeDark {
		out.ThemeMode = ThemeSystem
	}
	switch out.TrayClick {
	case TrayShowWindow, TrayMenu, TrayNone:
	default:
		out.TrayClick = TrayShowWindow
	}
	if out.StartPage == "" {
		out.StartPage = DefaultStartPage
	}
	return out
}

// Load 读取 path 的设置。文件不存在时返回默认值且不报错。
func Load(path string) (Config, error) {
	var c Config
	if err := store.ReadYAML(path, &c); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	return c.Normalize(), nil
}

// Save 写入设置，保留文件中的其他键。
func Save(path string, c Config) error {
	return store.MergeYAMLKeepingUnknown(path, c.Normalize())
}
