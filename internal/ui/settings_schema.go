package ui

import (
	"strings"

	"github.com/myclash/myclash/locales"
)

// 设置页 7 个分组的稳定 ID 常量（ADR-013）。
const (
	settingsGroupSystem     = "system"
	settingsGroupClash      = "clash"
	settingsGroupAppearance = "appearance"
	settingsGroupGeneral    = "general"
	settingsGroupBackup     = "backup"
	settingsGroupAdvanced   = "advanced"
	settingsGroupAbout      = "about"
)

// settingsGroupDef 描述设置页左侧的一个分组入口。
type settingsGroupDef struct {
	id    string
	label func() string
}

// settingItemDef 描述单个可搜索、可定位的设置项元数据。
type settingItemDef struct {
	id       string
	group    string
	title    func() string
	keywords string
}

// settingSearchHit 是一条设置搜索命中结果。
type settingSearchHit struct {
	item       settingItemDef
	title      string
	groupLabel string
}

// settingsGroups 按展示顺序定义全部 7 个设置分组。
var settingsGroups = []settingsGroupDef{
	{id: settingsGroupSystem, label: locales.SettingsGroupSystem},
	{id: settingsGroupClash, label: locales.SettingsGroupClash},
	{id: settingsGroupAppearance, label: locales.SettingsGroupAppearance},
	{id: settingsGroupGeneral, label: locales.SettingsGroupGeneral},
	{id: settingsGroupBackup, label: locales.SettingsGroupBackup},
	{id: settingsGroupAdvanced, label: locales.SettingsGroupAdvanced},
	{id: settingsGroupAbout, label: locales.SettingsGroupAbout},
}

// settingsCatalog 是全部设置项的声明式目录，同时驱动搜索索引与高亮定位。
var settingsCatalog = []settingItemDef{
	{
		id: "system.mode", group: settingsGroupSystem,
		title: locales.ModeLabel, keywords: "runtime mode embedded service 运行模式 进程内 服务模式",
	},
	{
		id: "system.service", group: settingsGroupSystem,
		title: locales.ServiceLabel, keywords: "privileged helper install uninstall 提权服务 安装 卸载 修复",
	},
	{
		id: "system.tun", group: settingsGroupSystem,
		title: locales.TunLabel, keywords: "tun mtu stack dns hijack route 虚拟网卡 协议栈 路由",
	},
	{
		id: "system.guard", group: settingsGroupSystem,
		title: locales.GuardLabel, keywords: "proxy guard interval 代理守卫 校验周期",
	},
	{
		id: "system.autolaunch", group: settingsGroupSystem,
		title: locales.SettingsAutoLaunchLabel, keywords: "autostart login item boot 开机自启 自启动 登录项",
	},
	{
		id: "system.silent", group: settingsGroupSystem,
		title: locales.SettingsSilentStartLabel, keywords: "silent start minimize tray 静默启动 后台启动 托盘",
	},
	{
		id: "system.sysproxy", group: settingsGroupSystem,
		title:    locales.SettingsSysproxyDetailButton,
		keywords: "sysproxy pac bypass host 系统代理 绕过 忽略列表 自动配置脚本",
	},
	{
		id: "clash.core", group: settingsGroupClash,
		title: locales.SettingsGroupClash,
		keywords: "allow-lan ipv6 unified-delay log-level port controller " +
			"cors webui geo dns tunnels 端口 外部控制器 隧道",
	},
	{
		id: "appearance.theme", group: settingsGroupAppearance,
		title: locales.SettingsGroupAppearance,
		keywords: "language theme dark earth lighting motion animation reduce color radius density layout tray glass solid liquid lens " +
			"语言 主题 深色 地球 光照 动画 动效 减少动态效果 配色 布局 托盘 组件风格 玻璃 烟熏 液态 折射",
	},
	{
		id: "general.hotkeys", group: settingsGroupGeneral,
		title: locales.SettingsGroupGeneral,
		keywords: "hotkey shortcut tray click start page log clean builtin enhanced " +
			"热键 快捷键 托盘点击 启动页 日志清理 内置增强",
	},
	{
		id: "backup.sync", group: settingsGroupBackup,
		title: locales.SettingsGroupBackup, keywords: "backup restore webdav zip 备份 恢复 同步",
	},
	{
		id: "advanced.tools", group: settingsGroupAdvanced,
		title:    locales.SettingsGroupAdvanced,
		keywords: "lightweight env bash powershell diagnostic directory restart 轻量模式 环境变量 诊断 目录 重启",
	},
	{
		id: "about.info", group: settingsGroupAbout,
		title: locales.SettingsGroupAbout, keywords: "version license docs github 关于 版本 许可 文档",
	},
}

// settingsGroupLabel 返回分组 ID 对应的本地化名称；未知时回落系统分组。
func settingsGroupLabel(id string) string {
	for _, g := range settingsGroups {
		if g.id == id {
			return g.label()
		}
	}
	return locales.SettingsGroupSystem()
}

// validSettingsGroup 报告 id 是否属于 7 个合法分组之一。
func validSettingsGroup(id string) bool {
	for _, g := range settingsGroups {
		if g.id == id {
			return true
		}
	}
	return false
}

// searchSettings 按不区分大小写的词元在标题、分组名与中英文关键词中检索设置项。
func searchSettings(query string) []settingSearchHit {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(tokens) == 0 {
		return nil
	}
	hits := make([]settingSearchHit, 0, len(settingsCatalog))
	for _, item := range settingsCatalog {
		title := item.title()
		groupLabel := settingsGroupLabel(item.group)
		haystack := strings.ToLower(title + " " + groupLabel + " " + item.keywords)
		if matchAllTokens(haystack, tokens) {
			hits = append(hits, settingSearchHit{
				item:       item,
				title:      title,
				groupLabel: groupLabel,
			})
		}
	}
	return hits
}

// matchAllTokens 报告 haystack 是否包含全部检索词元。
func matchAllTokens(haystack string, tokens []string) bool {
	for _, tok := range tokens {
		if !strings.Contains(haystack, tok) {
			return false
		}
	}
	return true
}
