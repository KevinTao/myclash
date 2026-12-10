// Package icons 提供界面使用的矢量图标。
//
// 图标在包初始化时解析一次，视图只引用不可变的 *ui.SVG。
// 所有图标都绘制在 16×16 的画布上，用 currentColor 跟随文字颜色。
package icons

import (
	mygoui "github.com/egoist/mygo/ui"
)

// 导航图标。
var (
	Home = icon(
		`<path d="M3 7.4 8 2.8l5 4.6V13a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7.4Z"/>` +
			`<path d="M6.4 14V9.4h3.2V14"/>`,
	)
	Proxies  = icon(`<path d="M8 2.5v11M5 5.5 8 2.5l3 3M11 10.5 8 13.5l-3-3"/>`)
	Profiles = icon(
		`<path d="M4.6 11.6A2.6 2.6 0 0 1 4.6 6.4a3.6 3.6 0 0 1 6.9-.9` +
			` 2.7 2.7 0 0 1-.4 6.1H4.6Z"/>`,
	)
	Connections = icon(`<circle cx="6" cy="8" r="3.2"/><circle cx="10" cy="8" r="3.2"/>`)
	Rules       = icon(`<path d="M3 5h10M3 8h10M3 11h6"/>`)
	Logs        = icon(
		`<rect x="3.5" y="2.5" width="9" height="11" rx="1.6"/>` +
			`<path d="M6 6h4M6 8.4h4M6 10.8h2"/>`,
	)
	Unlock = icon(
		`<rect x="3.5" y="7" width="9" height="6.4" rx="1.6"/>` +
			`<path d="M5.9 7V5.3a2.6 2.6 0 0 1 5.1-.7"/>`,
	)
	Settings = icon(
		`<path d="M8.15 1.33h-.3a1.33 1.33 0 0 0-1.33 1.33v.12a1.33 1.33 0 0 1-.67 1.15l-.29.17a1.33 1.33 0 0 1-1.33 0l-.1-.05a1.33 1.33 0 0 0-1.82.49l-.15.25a1.33 1.33 0 0 0 .49 1.82l.1.07a1.33 1.33 0 0 1 .67 1.15v.34a1.33 1.33 0 0 1-.67 1.16l-.1.06a1.33 1.33 0 0 0-.49 1.82l.15.25a1.33 1.33 0 0 0 1.82.49l.1-.05a1.33 1.33 0 0 1 1.33 0l.29.17a1.33 1.33 0 0 1 .67 1.15v.12a1.33 1.33 0 0 0 1.33 1.33h.3a1.33 1.33 0 0 0 1.33-1.33v-.12a1.33 1.33 0 0 1 .67-1.15l.29-.17a1.33 1.33 0 0 1 1.33 0l.1.05a1.33 1.33 0 0 0 1.82-.49l.15-.26a1.33 1.33 0 0 0-.49-1.82l-.1-.05a1.33 1.33 0 0 1-.67-1.16v-.33a1.33 1.33 0 0 1 .67-1.16l.1-.06a1.33 1.33 0 0 0 .49-1.82l-.15-.25a1.33 1.33 0 0 0-1.82-.49l-.1.05a1.33 1.33 0 0 1-1.33 0l-.29-.17a1.33 1.33 0 0 1-.67-1.15v-.12a1.33 1.33 0 0 0-1.33-1.33Z"/>` +
			`<circle cx="8" cy="8" r="2"/>`,
	)
)

// 通用动作与状态图标。
var (
	Bolt = icon(
		`<path d="M8.9 1.4 3.7 9.1h3.5l-1 5.5 5.2-7.7H7.9l1-5.5Z"/>`,
	)
	Search = icon(
		`<circle cx="7" cy="7" r="4"/><path d="m10.2 10.2 2.6 2.6"/>`,
	)
	Refresh = icon(
		`<path d="M13.2 8A5.2 5.2 0 1 1 11.5 4.3M13.2 2.4v2.8h-2.8"/>`,
	)
	Check    = icon(`<path d="m3.4 8.3 3 3 6.2-6.6"/>`)
	Star     = icon(`<path d="m8 1.8 1.9 3.9 4.3.6-3.1 3 .7 4.3L8 11.6l-3.8 2 .7-4.3-3.1-3 4.3-.6z"/>`)
	StarFill = icon(`<path fill="currentColor" d="m8 1.8 1.9 3.9 4.3.6-3.1 3 .7 4.3L8 11.6l-3.8 2 .7-4.3-3.1-3 4.3-.6z"/>`)
	Pin      = icon(`<path d="M9.8 2.4 13.6 6.2 12.2 7.6l-1.2-.4-2.4 2.4.4 1.6-1.2 1.2-2.2-2.2-2.6 2.6-.8-.8 2.6-2.6-2.2-2.2 1.2-1.2 1.6.4 2.4-2.4-.4-1.2 1.4-1.4Z"/>`)
	PinFill  = icon(`<path fill="currentColor" d="M9.8 2.4 13.6 6.2 12.2 7.6l-1.2-.4-2.4 2.4.4 1.6-1.2 1.2-2.2-2.2-2.6 2.6-.8-.8 2.6-2.6-2.2-2.2 1.2-1.2 1.6.4 2.4-2.4-.4-1.2 1.4-1.4Z"/>`)
	Chevron  = icon(`<path d="m4.5 6.5 3.5 3.5 3.5-3.5"/>`)
	Plus     = icon(`<path d="M8 3.2v9.6M3.2 8h9.6"/>`)
	Power    = icon(
		`<path d="M8 2.2v5.6"/><path d="M5.2 3.8a5 5 0 1 0 5.6 0"/>`,
	)
	Download = icon(
		`<path d="M8 2.6v7.2M5 7.2 8 10.2l3-3M3 13.2h10"/>`,
	)
	Upload = icon(
		`<path d="M8 13.4V6.2M5 8.8 8 5.8l3 3M3 2.8h10"/>`,
	)
	Link = icon(
		`<path d="M6.7 9.3a2.7 2.7 0 0 0 3.8 0l1.5-1.5a2.7 2.7 0 0 0-3.8-3.8l-.8.8"/>` +
			`<path d="M9.3 6.7a2.7 2.7 0 0 0-3.8 0L4 8.2a2.7 2.7 0 0 0 3.8 3.8l.8-.8"/>`,
	)
	File = icon(
		`<path d="M4 2.8h5l3 3v7.4H4z"/><path d="M9 2.8v3h3"/>`,
	)
	Globe = icon(
		`<circle cx="8" cy="8" r="5.4"/><path d="M2.6 8h10.8M8 2.6c1.7 1.5 2.6 3.3 2.6 5.4` +
			`s-.9 3.9-2.6 5.4c-1.7-1.5-2.6-3.3-2.6-5.4s.9-3.9 2.6-5.4Z"/>`,
	)
	Sliders = icon(
		`<path d="M3 4.5h10M3 8h10M3 11.5h10"/>` +
			`<circle cx="6" cy="4.5" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="10" cy="8" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="7" cy="11.5" r="1.4" fill="currentColor" stroke="none"/>`,
	)
	Shield = icon(
		`<path d="M8 2.2 13 4v3.7c0 3-2.1 5.3-5 6.1-2.9-.8-5-3.1-5-6.1V4l5-1.8Z"/>`,
	)
	Sparkle = icon(
		`<path d="M8 2.2 9.1 6l3.7 1.1-3.7 1.1L8 12l-1.1-3.8-3.7-1.1L6.9 6 8 2.2Z"/>` +
			`<path d="M12.4 10.6l.5 1.7 1.7.5-1.7.5-.5 1.7-.5-1.7-1.7-.5` +
			`1.7-.5.5-1.7Z"/>`,
	)
	Trash = icon(
		`<path d="M3.4 4.8h9.2M6.3 4.8V3.4h3.4v1.4"/>` +
			`<path d="M4.9 4.8l.5 8.2h5.2l.5-8.2"/><path d="M6.7 7.2v3.4M9.3 7.2v3.4"/>`,
	)
	Clipboard = icon(
		`<rect x="4" y="3.4" width="8" height="10.2" rx="1.6"/>` +
			`<path d="M6.4 3.4v-1h3.2v1M6.2 7.4h3.6M6.2 9.8h2.4"/>`,
	)
	More = icon(
		`<circle cx="3.6" cy="8" r="1" fill="currentColor" stroke="none"/>` +
			`<circle cx="8" cy="8" r="1" fill="currentColor" stroke="none"/>` +
			`<circle cx="12.4" cy="8" r="1" fill="currentColor" stroke="none"/>`,
	)
	Info = icon(
		`<circle cx="8" cy="8" r="5.6"/><path d="M8 7.3v4M8 4.9v.6"/>`,
	)
	Warning = icon(
		`<path d="M8 2.6 14 13H2L8 2.6Z"/><path d="M8 6.3v3.1M8 11.1v.5"/>`,
	)
	Pause = icon(
		`<path d="M5.5 3.6v8.8M10.5 3.6v8.8"/>`,
	)
	Play = icon(
		`<path d="M5 3.4 12.2 8 5 12.6Z"/>`,
	)
	Columns = icon(
		`<rect x="2.6" y="3.2" width="10.8" height="9.6" rx="1.5"/>` +
			`<path d="M6.2 3.2v9.6M9.8 3.2v9.6"/>`,
	)
	Folder = icon(
		`<path d="M2.6 4.4a1.2 1.2 0 0 1 1.2-1.2h3l1.4 1.4h4` +
			`a1.2 1.2 0 0 1 1.2 1.2v5.8a1.2 1.2 0 0 1-1.2 1.2H3.8a1.2 1.2 0 0 1-1.2-1.2V4.4Z"/>`,
	)
	ArrowUp = icon(
		`<path d="M8 12.8V3.4M4.4 6.8 8 3.2l3.6 3.6"/>`,
	)
	ArrowDown = icon(
		`<path d="M8 3.2v9.4M4.4 9.2 8 12.8l3.6-3.6"/>`,
	)
	ArrowLeft = icon(
		`<path d="M12.8 8H3.4M6.8 4.4 3.2 8l3.6 3.6"/>`,
	)
	ArrowRight = icon(
		`<path d="M3.2 8h9.4M9.2 4.4 12.8 8l-3.6 3.6"/>`,
	)
	Close = icon(
		`<path d="M4.2 4.2l7.6 7.6M11.8 4.2l-7.6 7.6"/>`,
	)
	Lock = icon(
		`<rect x="3.6" y="7" width="8.8" height="6.2" rx="1.6"/>` +
			`<path d="M5.6 7V5.2a2.4 2.4 0 0 1 4.8 0V7"/>`,
	)
)

// 代理页的组类型图标：手动选择、自动测速、故障转移、负载均衡与链式。
var (
	GroupSelect = icon(
		`<path d="M3 4.5h10M3 8h10M3 11.5h6.4"/>` +
			`<path d="m10.6 11.2 1.7 1.7 2.2-2.6"/>`,
	)
	GroupAuto = icon(
		`<path d="M2.8 12.2a5.2 5.2 0 1 1 10.4 0"/>` +
			`<path d="M8 9.2 10.6 6"/>` +
			`<circle cx="8" cy="9.8" r="0.9" fill="currentColor" stroke="none"/>`,
	)
	GroupFallback = icon(
		`<path d="M8 2.4 13 4v3.7c0 3-2.1 5.3-5 6.1-2.9-.8-5-3.1-5-6.1V4l5-1.6Z"/>` +
			`<path d="m5.9 8.1 1.6 1.5 2.8-3"/>`,
	)
	GroupBalance = icon(
		`<path d="M8 2.8v10.4M4.4 5.6h7.2M6.2 13.2h3.6"/>` +
			`<path d="m4.4 5.6-2 4.2h4l-2-4.2ZM11.6 5.6l-2 4.2h4l-2-4.2Z"/>`,
	)
	GroupRelay = icon(
		`<circle cx="4.6" cy="8" r="2.3"/><circle cx="11.4" cy="8" r="2.3"/>` +
			`<path d="M6.9 8h2.2"/>`,
	)
)

// icon 把 SVG 正文包成 16×16、使用 currentColor 的描边图标。
func icon(body string) *mygoui.SVG {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"` +
		` viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6"` +
		` stroke-linecap="round" stroke-linejoin="round">`
	return mygoui.MustParseSVG([]byte(head + body + `</svg>`))
}
