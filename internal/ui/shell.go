// Package ui 是应用的全部界面。
//
// 视图只读取 app.Snapshot，不做 I/O、排序或格式化；所有变更由 app 的
// Publisher 提交后触发重绘。
package ui

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"

	ggtabs "github.com/kevintao/goglass/components/tabs"
	ggtoast "github.com/kevintao/goglass/components/toast"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/ui/assets"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// Shell 是主窗口的骨架：顶部工具栏 + 标签导航 + 内容区。
type Shell struct {
	app            *app.App
	router         *mygoui.Router
	pageTransition pageTransition
	// pageMotion 随正在构建的页面传给工具栏和主体容器。
	pageMotion pageMotion

	// importDlg 是订阅导入对话框的界面状态，只在主线程读写。
	importDlg dialog.Import
	// proxyOn 是系统代理开关的编辑值，非应用期间由快照同步。
	proxyOn bool
	// locate 记录跨页定位到指定策略组时的高亮截止时间。
	locate proxyLocateState
	// proxies 是代理页组栏与各组网格的纯视图状态。
	proxies proxiesViewState
	// profileList 是配置页列表的滚动与选择状态。
	profileList pageListState
	// logsList、rulesList、connsList 是日志、规则、连接三页虚拟列表的滚动与
	// 行高缓存。它们不放进 ui.Local：mygo dev 的热重载会序列化 Local，而
	// ListState 的 heights.blocks 是框架私有指针切片、留不下来，ids 却会
	// 恢复，导致恢复后首次布局越界；Shell 字段随进程重建，不参与这份序列化。
	logsList  pageListState
	rulesList pageListState
	connsList pageListState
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
	// reduceMotionOn 是减少动态效果开关的编辑值。
	reduceMotionOn bool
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
	// customSiteDlg 是站点检测页「添加自定义站点」弹窗状态。
	customSiteDlg dialog.CustomSite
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
	// earth 负责绘制 3D 地球 GPU 着色器背景与旋转计时。
	earth earthGlobeRenderer
	// earthTakeover 驱动首页地球与地平线之间的接管过渡。
	earthTakeover earthTween
	// solar 与 solarCamera 保存主窗口资源和当前太阳系镜头。
	solar       *solarBackdrop
	solarCamera solarCamera
	// homeConnectProgress 同步连接动画中的地球背景与流量组件。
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
	// ruleEditorDlg、ruleDeleteDlg 与 rulesManagerDlg 是代理规则增删改与管理弹窗状态。
	ruleEditorDlg   dialog.RuleEditor
	ruleDeleteDlg   dialog.RuleDelete
	rulesManagerDlg dialog.RulesManager
	// chainsManagerDlg、chainEditorDlg 与 chainDeleteConfirm 是可视化链式节点管理与编辑弹窗状态。
	chainsManagerDlg       dialog.ChainsManager
	chainEditorDlg         dialog.ChainEditor
	chainDeleteConfirm     dialog.Confirm
	pendingDeleteChainUID  string
	pendingDeleteChainName string
	// win 是主窗口，供托盘与单实例唤醒使用。
	win *mygo.Window
	// 只在对应的主窗口页面可见且聚焦时启用采样与实时重绘。
	connectionsWatching bool
	sysInfoWatching     bool
	dashboardWatching   bool
	earthGeo            earthGeoCache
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
	// toasts 是右下角自动消失的堆叠提示队列；toastIDs 记录已同步的 Notice.ID。
	toasts   ggtoast.Stack
	toastIDs map[string]int
	// homePendingGroup 与 homePendingNode 是已提交但尚未被快照确认的节点选择。
	homePendingGroup string
	homePendingNode  string
	homePendingSeq   uint64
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
	homeNodeList        mygoui.ListState
	homeNodeListKey     homeNodeFilter
	// homeNodeSearch 是首页「切换节点」弹出层内的搜索词。
	homeNodeSearch string
	// homeNodeFavoritesOnly 保留首页节点浮层的收藏筛选。
	homeNodeFavoritesOnly bool
	// popover 是托盘快捷面板的纯视图状态，只在弹层窗口的主线程读写。
	popover popoverViewState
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
func (s *Shell) Attach(win *mygo.Window) {
	if s.solar != nil {
		s.solar.release()
		s.solar = nil
	}
	s.win = win
	if win == nil {
		s.releaseClosedDialogs()
		s.releaseWindowPageData(true)
		s.earth = earthGlobeRenderer{resumeAtNode: true}
		return
	}
	backdrop := &solarBackdrop{win: win}
	s.solar = backdrop
	backdrop.offHide = win.OnHide(func() {
		if s.win == win {
			s.resetEarthBackdrop()
		}
	})
}

// setVisibleSamplers 按当前可见且聚焦的页面同步开关连接明细、系统信息后台采样与首页仪表盘重绘。
func (s *Shell) setVisibleSamplers(connections, sysInfo, dashboard bool) {
	if s.connectionsWatching != connections {
		s.connectionsWatching = connections
		s.app.SetConnectionsActive(connections)
	}
	if s.sysInfoWatching != sysInfo {
		s.sysInfoWatching = sysInfo
		s.app.SetSysInfoActive(sysInfo)
	}
	if s.dashboardWatching != dashboard {
		s.dashboardWatching = dashboard
		s.app.SetDashboardVisible(dashboard)
	}
}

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
	s.releaseClosedDialogs()
	if c.WindowHidden() {
		s.releaseWindowPageData(false)
		return
	}
	snap := s.app.Snapshot()
	theme.Apply(c)
	// 主窗口由不透明的 3D 地球/深空底图铺满，不依赖系统级窗口透明与 NSGlassEffectView；
	// 只要未开启「减少透明度」，窗口内组件仍使用半透明玻璃色板，使 Solid/Liquid/Lens
	// 材质在地球背景上正常生效。
	p := theme.DarkPalette()
	if !c.Preferences().ReduceTransparency {
		p = theme.GlassPalette(p)
	}
	ts := snap.Settings.Config.ThemeSetting
	p = theme.ApplyCustom(p, theme.CustomTokens{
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

	connected := isProxyTakeoverConfirmed(snap)
	targetConnect := float32(0)
	if connected {
		targetConnect = 1
	}
	reduceMotion := s.reduceMotion(c, snap)
	root := mygoui.Column(c).Fill()
	focused := c.WindowActive()
	animateEarth := focused && !reduceMotion
	path := routeFor(s.router.Path()).Path
	s.advancePageTransition(path, c.Now(), reduceMotion)
	onHome := path == "/"
	homeDashboard := connected && onHome && snap.Home.Profile.HasProfile
	targetBody := solarPageBody(path)
	pose, originBody, flightProgress := s.solarCamera.advance(c.Now(), targetBody, reduceMotion)
	earthInFlight := targetBody == solarEarth || originBody == solarEarth
	connectProgress, connecting := s.earthTakeover.advance(c.Now(), targetConnect, earthTakeoverDuration,
		mygoui.EaseInOut, reduceMotion || !earthInFlight)
	s.homeConnectProgress = connectProgress
	horizon := connectProgress * s.solarCamera.earthWeight
	if s.solar == nil {
		s.solar = &solarBackdrop{win: s.win}
	}
	s.setVisibleSamplers(
		focused && path == "/connections",
		focused && s.win != nil && onHome && snap.Home.Profile.HasProfile,
		focused && homeDashboard,
	)
	if c.Vibrancy() {
		// 让系统材质透出来，再覆盖一层统一氛围光底色。
		c.Root().Background(mygoui.Transparent)
	}
	// 在收集地球航线前先解析首页策略组，确保新启动首帧与持久化活动组保持一致。
	s.homeGroupView(snap)
	s.syncHomeNodeSelection(snap.Proxies.Selection)
	if !onHome {
		s.clearHomeNodeSelection()
	}
	pendingNode := s.earthNodePreview(onHome && flightProgress == 1)
	var geoScene earthGeoScene
	if earthInFlight {
		geoScene = s.earthGeo.collectEarthGeoScene(snap, s.homeGroup, pendingNode)
	} else if s.earth.yawInitialized {
		s.earth.backdrop.invalidate()
		s.earth.yawInitialized, s.earth.resumeAtNode = false, true
	}
	sunColor := theme.PresetLightColor(ts.Preset)
	// 节点聚焦期间地球可以主动请求帧。切页和接管由外壳动画驱动。
	root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		s.paintWindowBackdrop(pt, r, pose, originBody, targetBody, flightProgress, sunColor, horizon, animateEarth, geoScene)
	})
	if connecting && earthInFlight || flightProgress < 1 {
		s.solar.stats.frameRequests++
		c.AnimationFrame()
	}
	root.Children(func() {
		s.topbar(c, snap, p)
		if s.tunGuideOpen && !homeDashboard {
			s.tunGuide(c, p)
		}
		s.content(c, snap, p, path)
		s.homeStatusBar(c, snap, p)
	})
	s.overlay(c, snap)
}

// resetEarthBackdrop discards hidden-window animation state and the retained surface.
func (s *Shell) resetEarthBackdrop() {
	backdrop := s.earth.backdrop
	backdrop.invalidate()
	s.earth = earthGlobeRenderer{resumeAtNode: true, backdrop: backdrop}
	s.earthTakeover, s.solarCamera = earthTween{}, solarCamera{}
	if s.solar != nil {
		s.solar.suspend()
	}
	s.clearHomeNodeSelection()
}

// reduceMotion 报告当前是否应减少动态效果（系统无障碍偏好或应用设置任一开启）。
func (s *Shell) reduceMotion(c *mygoui.Context, snap app.Snapshot) bool {
	return c.Preferences().ReduceMotion || snap.Settings.Config.ReduceMotion
}

// isProxyConnected 报告现有前景状态使用的接管偏好与运行状态。
func isProxyConnected(snap app.Snapshot) bool {
	return snap.ProxyTakeoverEnabled()
}

// isProxyTakeoverConfirmed 只在系统代理或 TUN 实际生效时允许进入地平线。
func isProxyTakeoverConfirmed(snap app.Snapshot) bool {
	return snap.Sysproxy.Enabled || snap.System.Tun.Active
}

// paintWindowBackdrop draws the shared scene and preserves the home horizon's existing shading and routes.
func (s *Shell) paintWindowBackdrop(
	pt *mygoui.Painter, r mygoui.Rect, cam solarLook, from, to solarBody, progress float32,
	sunColor mygoui.Color, horizon float32, animateEarth bool, geo earthGeoScene,
) {
	shades, requests, captures := s.earth.shades, s.earth.frameRequests, s.earth.backdrop.renders
	defer func() {
		s.solar.stats.earthShades += s.earth.shades - shades
		s.solar.stats.frameRequests += s.earth.frameRequests - requests
		s.solar.stats.earthSurfaceRenders += s.earth.backdrop.renders - captures
	}()
	disc := cam.project(r, solarEarth)
	if progress == 1 && to == solarEarth {
		disc = solarStationDisc(r, solarEarth)
	}
	earthVisible := (from == solarEarth || to == solarEarth) && (disc.onScreen(r, solarEarth) || horizon > 0)
	earthLayer := earthVisible && pt.Accelerated()
	if horizon == 1 {
		s.solar.suspend()
		if earthLayer && s.earth.draw(pt, r, sunColor, 1, 0, animateEarth, geo) {
			return
		}
		if img := assets.Backdrop(true); img != nil {
			pt.Image(img, r, mygoui.Cover)
			pt.Fill(r, mygoui.RGBA(8, 12, 28, .24), 0)
			return
		}
	}
	var drawEarth func(*mygoui.Painter, solarDisc)
	if earthLayer {
		drawEarth = func(p *mygoui.Painter, d solarDisc) {
			opacity := solarBodyOpacity(solarEarth, from, to, progress)
			if opacity <= 0 {
				return
			}
			if d.radius <= 0 {
				d = solarStationDisc(r, solarEarth)
			}
			s.earth.drawAt(p, r, sunColor, horizon, 0, animateEarth, geo, earthPlacement{
				disc: &d, inFlight: progress < 1, opacity: opacity,
			})
		}
	}
	s.solar.paint(pt, r, cam, from, to, progress, drawEarth)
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
	inTabRoute := false
	items := make([]ggtabs.Item, len(routes))
	for i, r := range routes {
		if r.Path == path {
			current = i
			inTabRoute = true
		}
		items[i] = ggtabs.Item{Label: r.Label(), Leading: r.Icon}
	}
	s.navTab = current

	tabBar := ggtabs.New(c, &s.navTab, items,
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
	// 处于「设置」等非标签栏路由时，再次点击原模块标签不会改变选中索引，
	// OnChange 不会触发；检测到标签栏按下且未发生切档时直接回到该模块。
	if !inTabRoute && !tabBar.Changed() && tabBar.PressedInside() {
		s.returnFromSettings()
	}
}

// returnFromSettings 从「设置」等非标签栏路由返回之前所在的模块页面。
func (s *Shell) returnFromSettings() {
	routes := navRoutes()
	if s.navTab >= 0 && s.navTab < len(routes) {
		s.Navigate(routes[s.navTab].Path)
		return
	}
	s.Navigate("/")
}

// pageToolbar 绘制页面标题栏：标题、左侧动作、弹性空隙、右侧动作。
func (s *Shell) pageToolbar(c *mygoui.Context, p theme.Palette, title string, left, right func()) {
	offset := s.pageMotion.side(c)
	mygoui.Row(c).
		Height(theme.ToolbarHeight).
		Padding(0, theme.SpaceXL).
		Gap(theme.SpaceM).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Row(c).Gap(theme.SpaceM).Translate(-offset, 0).Children(func() {
				mygoui.Text(c, title).
					FontSize(theme.TextRow).
					FontWeight(600).
					LetterSpacing(-0.065).
					TextColor(p.TextMuted).
					SingleLine()
				if left != nil {
					left()
				}
			})
			mygoui.Spacer(c)
			if right != nil {
				mygoui.Row(c).Gap(theme.SpaceM).Translate(offset, 0).Children(right)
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

// page 绘制首页以外的模块，未实现的页面使用统一占位。
func (s *Shell) page(c *mygoui.Context, snap app.Snapshot, p theme.Palette, path string) {
	switch path {
	case "/proxies":
		s.proxiesPage(c, snap, p)
	case "/profiles":
		s.profilesPage(c, snap, p)
	case "/unlock":
		s.unlockPage(c, snap, p)
	case "/settings":
		s.settingsPage(c, snap, p)
	default:
		s.obsOrPlaceholderPage(c, p, snap, routeFor(path))
	}
}

// overlay 绘制对话框等覆盖层。
// 它必须在页面之后绘制，才能盖在内容之上。
func (s *Shell) overlay(c *mygoui.Context, snap app.Snapshot) {
	s.obsOverlay(c, snap)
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
	dialog.CustomSiteDialog(c, &s.customSiteDlg, dialog.CustomSiteActions{
		Submit: func(name, rawURL string) error {
			_, err := s.app.AddCustomUnlockSite(name, rawURL)
			return err
		},
	})
	s.migrationOverlay(c, snap)
	s.chainsOverlay(c, snap)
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
