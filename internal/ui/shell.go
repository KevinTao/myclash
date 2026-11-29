// Package ui 是应用的全部界面。
//
// 视图只读取 app.Snapshot，不做 I/O、排序或格式化；所有变更由 app 的
// Publisher 提交后触发重绘。
package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"

	ggtabs "github.com/kevintao/goglass/tabs"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/ui/assets"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// Shell 是主窗口的骨架：顶部工具栏 + 标签导航 + 内容区。
type Shell struct {
	app    *app.App
	router *mygoui.Router

	// importDlg 是订阅导入对话框的界面状态，只在主线程读写。
	importDlg dialog.Import
	// proxyOn 是系统代理开关的编辑值，非应用期间由快照同步。
	proxyOn bool
	// locate 记录跨页定位到指定策略组时的高亮截止时间。
	locate proxyLocateState
	// proxies 是代理页组栏与各组网格的纯视图状态。
	proxies proxiesViewState
	// profileList 是配置页列表的滚动与选择状态。
	profileList mygoui.ListState
	// logsList、rulesList、connsList 是日志、规则、连接三页虚拟列表的滚动与
	// 行高缓存。它们不放进 ui.Local：mygo dev 的热重载会序列化 Local，而
	// ListState 的 heights.blocks 是框架私有指针切片、留不下来，ids 却会
	// 恢复，导致恢复后首次布局越界；Shell 字段随进程重建，不参与这份序列化。
	logsList  mygoui.ListState
	rulesList mygoui.ListState
	connsList mygoui.ListState
	// profileSel 是配置页多选的稳定键（uid）；批量删除后清空。
	profileSel mygoui.Selection[string]
	// profileIcons 按 uid+hash 缓存配置页图标，避免每帧解码。
	profileIcons profileIconCache
	// confirm 是当前确认框状态。
	confirm dialog.Confirm
	// serviceConfirm 是卸载提权服务的二次确认。
	serviceConfirm dialog.Confirm
	// tunOn 是 TUN 开关的编辑值。
	tunOn bool
	// tunDlg 是 TUN 设置对话框状态。
	tunDlg dialog.TunSettings
	// tunGuideOpen 控制顶栏的「需要提权服务」引导卡片。
	tunGuideOpen bool
	// tunGuideWhy 控制引导卡片里的原因说明是否展开。
	tunGuideWhy bool
	// navTab 是顶栏居中模块标签栏的选中档；每帧由路由校正，拦截未保存修改时自动回弹。
	navTab int
	// guardOn 是代理守卫开关的编辑值。
	guardOn bool
	// guardInterval 是守卫周期的编辑值（秒）。
	guardInterval float64
	// autoLaunchOn 与 silentStartOn 是开机自启与静默启动开关的编辑值。
	autoLaunchOn  bool
	silentStartOn bool
	// settings 保存设置页当前分组、搜索词与 2 秒高亮状态。
	settings settingsViewState
	// sysproxyDlg 是系统代理细节与 PAC 编辑对话框状态。
	sysproxyDlg dialog.SysproxyDetail
	// clashBasic 与 clashDlgs 是 Clash 内核设置表单与 6 个弹窗的状态。
	clashBasic clashBasicDraft
	clashDlgs  clashDialogs
	// appearanceDlgs 是外观与布局分组的 2 个弹窗状态。
	appearanceDlgs appearanceDialogs
	// generalDlgs 是基础与热键分组的 2 个弹窗状态与脚本草稿。
	generalDlgs generalDialogs
	// lwDlg 是轻量模式设置弹窗的状态。
	lwDlg dialog.Lightweight
	// m6Dlgs 是 M6 备份确认、WebDAV 与应用更新弹窗状态。
	m6Dlgs m6Dialogs
	// migration 是迁移/修复向导的界面状态。
	migration dialog.ServiceMigration
	// migrationFingerprint 是向导已同步的指纹，避免每帧重置草稿。
	migrationFingerprint string
	// pendingDelete 是等待确认删除的配置。
	pendingDelete []string
	// profileForm 是订阅字段表单的界面状态。
	profileForm dialog.ProfileForm
	// profileFormOption 保存表单打开时的完整订阅字段，避免覆盖未展示的开关。
	profileFormOption profiles.Option
	// earth 负责绘制默认主题的 3D 地球 GPU 着色器背景与旋转计时。
	earth earthGlobeRenderer
	// homeConnectProgress 是本帧首页连接过渡动画进度（0=待机，1=已连接），
	// 与 3D 地球姿态共享同一条缓动曲线。
	homeConnectProgress float32
	// editor 是 YAML 编辑器会话；正文缓冲只在这里持有。
	editor dialog.ProfileEditor
	// overrides 是全局/配置级覆写对话框的编辑状态。
	overrides dialog.Overrides
	// runtimeDlg 是运行时配置查看对话框的状态。
	runtimeDlg dialog.RuntimeConfig
	// unsaved 是未保存修改的保存/放弃/取消提示。
	unsaved dialog.Unsaved
	// pendingAction 是处理完未保存修改后要继续执行的动作。
	pendingAction func()
	// duplicate 是重复 URL 对话框状态。
	duplicate dialog.Duplicate
	// pendingImport 是等待重复确认的导入地址。
	pendingImport string
	// connColsDlg 是连接表列显隐与排序管理弹窗状态。
	connColsDlg dialog.ConnColumns
	// win 是主窗口，供托盘与单实例唤醒使用。
	win *mygo.Window
	// logo 是顶栏显示的品牌标志；未设置时退回内置闪电图标。
	logo *mygoui.SVG
	// modeIndex 是模式分段控件的编辑值。
	modeIndex int
	// pendingMode 是已发出但尚未被快照确认的模式；非空时不从快照覆盖控件。
	pendingMode string
	// filter 是搜索框的编辑值。
	filter string
	// homeGroup 是首页快捷控制正在操作的策略组名。
	homeGroup string
	// homePendingGroup 与 homePendingNode 是已提交但尚未被快照确认的节点选择。
	homePendingGroup string
	homePendingNode  string
	// homeTakeoverTab 是首页「接管方式」分段控件的当前选中项（0=关闭, 1=系统代理, 2=TUN）。
	homeTakeoverTab int
	// homeTakeoverPending 是接管方式异步切换中的目标索引（-1 表示空闲）。
	homeTakeoverPending int
	// homeTakeoverRejectSeq 每次接管方式切换被拒绝/失败时递增，触发分段控件抖动回弹。
	homeTakeoverRejectSeq int
	// modeRejectSeen 记录界面已消费的分流模式失败序号，用于清空 pendingMode。
	modeRejectSeen int
	// homeNodePopoverOpen 控制首页「切换节点」弹出层的开关。
	homeNodePopoverOpen bool
	// homeNodeSearch 是首页「切换节点」弹出层内的搜索词。
	homeNodeSearch string
}

// New 创建外壳。
func New(a *app.App) *Shell {
	return &Shell{
		app:                 a,
		router:              mygoui.NewRouter("/"),
		homeTakeoverPending: -1,
	}
}

// Attach 绑定主窗口，供「显示窗口」等动作使用。
func (s *Shell) Attach(win *mygo.Window) { s.win = win }

// SetLogo 设置顶栏显示的品牌标志。
func (s *Shell) SetLogo(logo *mygoui.SVG) { s.logo = logo }

// Show 把主窗口带到前台；处于轻量模式时先通过窗口工厂重建窗口。
func (s *Shell) Show() {
	if s.app.IsLightweightMode() {
		s.app.ExitLightweightMode()
		return
	}
	s.app.CancelAutoLightweight()
	if s.win == nil {
		return
	}
	s.win.Show()
	s.win.Focus()
}

// ToggleVisible 切换主窗口显示或隐藏，供全局热键调用（ST-28）。
func (s *Shell) ToggleVisible() {
	if s.win == nil {
		return
	}
	if s.win.IsVisible() {
		s.win.Hide()
		return
	}
	s.Show()
}

// View 绘制整窗。它每帧被调用，因此只允许读取快照与调用控件。
func (s *Shell) View(c *mygoui.Context) {
	snap := s.app.Snapshot()
	theme.Apply(c, snap.Verge.ThemeMode)
	p := theme.PaletteFor(c)
	ts := snap.Settings.Config.ThemeSetting
	p = theme.ApplyCustom(p, theme.CustomTokens{
		Preset:         ts.Preset,
		PrimaryColor:   ts.PrimaryColor,
		SecondaryColor: ts.SecondaryColor,
		InfoColor:      ts.InfoColor,
		WarningColor:   ts.WarningColor,
		ErrorColor:     ts.ErrorColor,
		SuccessColor:   ts.SuccessColor,
		RadiusScale:    ts.RadiusScale,
		Density:        ts.Density,
	})
	p.GlassStyle = snap.Verge.GlassStyle

	connected := isProxyConnected(snap)
	targetConnect := float32(0)
	if connected {
		targetConnect = 1
	}
	root := mygoui.Column(c).Fill()
	connectProgress := root.AnimateWith("earth-connect", targetConnect, 850*time.Millisecond, mygoui.EaseInOut)
	s.homeConnectProgress = connectProgress
	animateEarth := s.router.Path() == "/"
	if c.Vibrancy() {
		// 让系统材质透出来，再覆盖一层统一氛围光底色。
		c.Root().Background(mygoui.Transparent)
	}
	geoScene := collectEarthGeoScene(snap, s.homeGroup, s.homePendingNode)
	root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		s.paintWindowBackdrop(pt, r, p, connected, connectProgress, animateEarth, geoScene)
	})
	root.Children(func() {
		s.topbar(c, snap, p)
		if s.tunGuideOpen {
			s.tunGuide(c, p)
		}
		s.content(c, snap, p)
		s.homeStatusBar(c, snap, p)
	})
	s.overlay(c, snap)
}

// isProxyConnected 判断当前是否已开启代理接管（系统代理或 TUN 任一生效）。
func isProxyConnected(snap app.Snapshot) bool {
	return snap.Sysproxy.Enabled || snap.System.Tun.Enabled || snap.System.Tun.Active
}

// paintWindowBackdrop 按当前主题预设绘制差异化的底图或光影构图：
// - default（3D 地球）：GPU 着色器实时渲染自转 3D 地球，连接开启时前滚放大至赛博地平线
// - neon（赛博霓虹）：强对角双极霓虹光束（左上洋红紫 + 右下电光青）
// - aurora（极地极光）：窗口顶部横向天幕光向下漫射，底部沉静
// - amber（落日琥珀）：右上大面积暖阳暮光 + 左下柔和暖霞
// - graphite（液态石墨）：无彩光，仅顶部单束冷白漫射顶光
func (s *Shell) paintWindowBackdrop(pt *mygoui.Painter, r mygoui.Rect, p theme.Palette, connected bool, connectProgress float32, animateEarth bool, geo earthGeoScene) {
	if p.Preset == "" || p.Preset == theme.PresetDefault {
		if !testing.Testing() && s.earth.draw(pt, r, p.Dark, connectProgress, animateEarth, geo) {
			return
		}
		if img := assets.Backdrop(p.Dark, connected); img != nil {
			pt.Image(img, r, mygoui.Cover)
			// 叠加极轻薄纱以稳定文字与玻璃卡片的对比度。
			switch {
			case p.Dark && connected:
				pt.Fill(r, mygoui.RGBA(8, 12, 28, 0.24), 0)
			case p.Dark:
				pt.Fill(r, mygoui.RGBA(10, 12, 24, 0.22), 0)
			case connected:
				pt.Fill(r, mygoui.RGBA(232, 240, 250, 0.20), 0)
			default:
				pt.Fill(r, mygoui.RGBA(230, 236, 246, 0.22), 0)
			}
			return
		}
	}

	angle := float32(135)
	switch p.Preset {
	case theme.PresetAurora, theme.PresetGraphite:
		angle = 180
	case theme.PresetAmber:
		angle = 120
	case theme.PresetNeon:
		angle = 130
	}

	pt.FillGradient(r, mygoui.LinearGradient{
		Angle: angle,
		Stops: []mygoui.GradientStop{
			{Color: p.BgFrom, At: 0},
			{Color: p.BgMid, At: 0.52},
			{Color: p.BgTo, At: 1},
		},
	}, 0)

	span := max(r.W, r.H)
	if span <= 0 {
		span = 1000
	}

	type lightOrb struct {
		center mygoui.Point
		radius float32
		color  mygoui.Color
	}

	var orbs []lightOrb
	switch p.Preset {
	case theme.PresetNeon:
		// 强烈对角双极光束：左上紫红 + 右下电光青 + 右上冷蓝点缀。
		orbs = []lightOrb{
			{mygoui.Point{X: 0.04, Y: 0.08}, span * 0.68, p.GlowPurple},
			{mygoui.Point{X: 0.96, Y: 0.88}, span * 0.66, p.GlowBlue},
			{mygoui.Point{X: 0.82, Y: 0.04}, span * 0.42, p.GlowTeal},
		}
	case theme.PresetAurora:
		// 极地天幕光：光源集中在窗口顶部横向倾泻，底部保持清澈沉静。
		orbs = []lightOrb{
			{mygoui.Point{X: 0.28, Y: -0.06}, span * 0.62, p.GlowPurple},
			{mygoui.Point{X: 0.72, Y: -0.04}, span * 0.60, p.GlowBlue},
		}
	case theme.PresetAmber:
		// 落日暮光：右上大暖阳光晕 + 左下柔和暖霞。
		orbs = []lightOrb{
			{mygoui.Point{X: 0.90, Y: 0.14}, span * 0.72, p.GlowBlue},
			{mygoui.Point{X: 0.12, Y: 0.90}, span * 0.56, p.GlowPurple},
		}
	case theme.PresetGraphite:
		// 极简工作室：仅顶部单束冷白漫射顶光，零彩色干扰。
		orbs = []lightOrb{
			{mygoui.Point{X: 0.50, Y: -0.08}, span * 0.58, p.GlowPurple},
		}
	default:
		orbs = []lightOrb{
			{mygoui.Point{X: 0.08, Y: 0.06}, span * 0.60, p.GlowPurple},
			{mygoui.Point{X: 0.92, Y: 0.10}, span * 0.62, p.GlowBlue},
			{mygoui.Point{X: 0.84, Y: 0.92}, span * 0.54, p.GlowTeal},
		}
	}

	for _, orb := range orbs {
		pt.FillRadialGradient(r, mygoui.RadialGradient{
			Center: orb.center,
			Radius: orb.radius,
			Stops: []mygoui.GradientStop{
				{Color: orb.color, At: 0},
				{Color: mygoui.Transparent, At: 1},
			},
		}, 0)
	}
}

// navRoutes 返回居中导航栏展示的路由（不含右侧独立的「设置」按钮）。
func navRoutes() []Route {
	out := make([]Route, 0, len(Routes))
	for _, r := range Routes {
		if r.Path == "/settings" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// navTabs 绘制居中模块标签栏：goglass Tabbar，嵌入顶部单行工具栏中央。
func (s *Shell) navTabs(c *mygoui.Context, p theme.Palette) {
	routes := navRoutes()
	current := s.navTab
	if current < 0 || current >= len(routes) {
		current = 0
	}
	path := routeFor(s.router.Path()).Path
	items := make([]ggtabs.Item, len(routes))
	for i, r := range routes {
		if r.Path == path {
			current = i
		}
		items[i] = ggtabs.Item{Label: r.Label(), Leading: r.Icon}
	}
	s.navTab = current

	ggtabs.New(c, &s.navTab, items,
		ggtabs.LG,
		ggtabs.Top,
		tabsSkin(p),
		ggtabs.Name(locales.NavSections()),
		ggtabs.OnChange(func(i int) {
			if i < 0 || i >= len(routes) {
				return
			}
			s.Navigate(routes[i].Path)
		}),
	)
}

// content 绘制与顶栏、导航栏共享同一玻璃底布的页面区域。
func (s *Shell) content(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).Grow(1).AlignItems(mygoui.Stretch).Children(func() {
		s.page(c, snap, p)
	})
}

// pageToolbar 绘制页面标题栏：标题、左侧动作、弹性空隙、右侧动作。
func (s *Shell) pageToolbar(c *mygoui.Context, p theme.Palette, title string, left, right func()) {
	mygoui.Row(c).
		Height(theme.ToolbarHeight).
		Padding(0, theme.SpaceXL).
		Gap(theme.SpaceM).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, title).
				FontSize(theme.TextRow).
				FontWeight(600).
				LetterSpacing(-0.065).
				TextColor(p.TextMuted).
				SingleLine()
			if left != nil {
				left()
			}
			mygoui.Spacer(c)
			if right != nil {
				right()
			}
		})
}

// pageShell 把无分割线的标题栏与页面主体组合在同一玻璃画布上。
func (s *Shell) pageShell(
	c *mygoui.Context, p theme.Palette, title string,
	left, right, body func(),
) {
	mygoui.Column(c).Fill().Children(func() {
		s.pageToolbar(c, p, title, left, right)
		body()
	})
}

// page 按当前路由绘制页面。已实现的页面走各自函数，其余走统一占位。
func (s *Shell) page(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	r := routeFor(s.router.Path())
	switch r.Path {
	case "/":
		s.homePage(c, snap, p)
	case "/proxies":
		s.proxiesPage(c, snap, p)
	case "/profiles":
		s.profilesPage(c, snap, p)
	case "/unlock":
		s.unlockPage(c, snap, p)
	case "/settings":
		s.settingsPage(c, snap, p)
	default:
		s.obsOrPlaceholderPage(c, p, snap, r)
	}
}

// overlay 绘制对话框等覆盖层。
// 它必须在页面之后绘制，才能盖在内容之上。
func (s *Shell) overlay(c *mygoui.Context, snap app.Snapshot) {
	s.obsOverlay(c)
	dialog.ConfirmDialog(c, &s.confirm, s.runPendingDelete)
	dialog.ConfirmDialog(c, &s.serviceConfirm, func() { s.app.UninstallService() })
	dialog.TunSettingsDialog(c, &s.tunDlg, dialog.TunSettingsActions{Save: s.saveTunSettings})
	dialog.SysproxyDetailDialog(c, &s.sysproxyDlg, dialog.SysproxyDetailActions{
		Save: s.app.SaveSysproxyDetail,
	})
	s.clashOverlay(c)
	s.appearanceOverlay(c)
	s.generalOverlay(c)
	s.advancedOverlay(c)
	s.m6Overlay(c, snap)
	s.migrationOverlay(c, snap)
	dialog.DuplicateDialog(c, &s.duplicate, dialog.DuplicateActions{
		Update: func() { s.app.ImportURLWith(s.pendingImport, s.importDlg.AddOnly) },
		Create: func() { s.app.ImportURLNewWith(s.pendingImport, s.importDlg.AddOnly) },
	})
	dialog.ProfileFormDialog(c, &s.profileForm, dialog.ProfileFormActions{
		Save: s.saveProfileForm,
	})
	dialog.ProfileEditorDialog(c, &s.editor, s.profileEditorActions())
	dialog.OverridesDialog(c, &s.overrides, s.overridesActions())
	dialog.RuntimeConfigDialog(c, &s.runtimeDlg, snap.Runtime, s.runtimeActions())
	dialog.UnsavedDialog(c, &s.unsaved, dialog.UnsavedActions{
		Save:    s.saveAndContinue,
		Discard: s.runPendingAction,
		Cancel:  func() { s.pendingAction = nil },
	})
	dialog.ImportDialog(c, &s.importDlg, snap.Home.Import, s.importDialogActions())
	s.noticeToast(c, snap)
}

// runPendingDelete 在用户确认后执行待删除列表，并清理选择状态。
func (s *Shell) runPendingDelete() {
	if len(s.pendingDelete) == 0 {
		return
	}
	uids := s.pendingDelete
	s.pendingDelete = nil
	if err := s.app.DeleteProfiles(uids); err == nil {
		for _, uid := range uids {
			s.profileSel.Remove(uid)
		}
	}
}

// saveAndContinue 保存当前打开的未保存编辑，并在成功后执行挂起动作。
func (s *Shell) saveAndContinue() error {
	if err := s.saveUnsavedDialogs(); err != nil {
		return err
	}
	s.runPendingAction()
	return nil
}

// importDialogActions 组装导入对话框的提交、选文件与粘贴回调。
func (s *Shell) importDialogActions() dialog.ImportActions {
	return dialog.ImportActions{
		Submit: func(raw string) {
			s.importDlg.Open = false
			if _, ok := s.app.FindProfileByURL(raw); ok {
				s.pendingImport = raw
				s.duplicate.Open = true
				return
			}
			s.app.ImportURLWith(raw, s.importDlg.AddOnly)
		},
		PickFile: s.pickAndImport,
		Paste: func() {
			data, err := mygo.Clipboard.ReadFormat(transfer.Text)
			if err == nil {
				s.importDlg.URL = strings.TrimSpace(string(data))
			}
		},
	}
}

// pickAndImport 在后台打开系统文件选择器，并把所选文件交给导入用例。
func (s *Shell) pickAndImport() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: locales.HomeImportFile(),
			Filters: []mygo.FileFilter{
				{Name: "YAML", Extensions: []string{"yaml", "yml"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		s.app.ImportFile(paths[0])
	}()
}
