package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/locales"
)

// Route 是一个页面在导航中的定义。
type Route struct {
	// Path 是路由路径，同时是侧栏项的稳定标识。
	Path string
	// Label 返回当前语言下的导航标题。
	Label func() string
	// Icon 是导航项与占位页使用的图标。
	Icon *mygoui.SVG
	// Planned 是占位页显示的预计版本；空表示本阶段已实现。
	Planned string
}

// Routes 是导航的唯一来源：标签栏、路由匹配与页面标题都从这里派生。
var Routes = []Route{
	{Path: "/", Label: locales.NavHome, Icon: icons.Home},
	{Path: "/proxies", Label: locales.NavProxies, Icon: icons.Proxies},
	{Path: "/profiles", Label: locales.NavProfiles, Icon: icons.Profiles, Planned: "v0.2"},
	{Path: "/connections", Label: locales.NavConnections, Icon: icons.Connections, Planned: "v0.3"},
	{Path: "/rules", Label: locales.NavRules, Icon: icons.Rules, Planned: "v0.3"},
	{Path: "/logs", Label: locales.NavLogs, Icon: icons.Logs, Planned: "v0.3"},
	{Path: "/unlock", Label: locales.NavUnlock, Icon: icons.Unlock, Planned: "v0.4"},
	{Path: "/settings", Label: locales.NavSettings, Icon: icons.Settings, Planned: "v0.2"},
}

// routeFor 返回 path 对应的路由；未知路径回落到首页。
func routeFor(path string) Route {
	for _, r := range Routes {
		if r.Path == path {
			return r
		}
	}
	return Routes[0]
}
