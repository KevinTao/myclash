package dialog

import (
	"fmt"

	mygoui "github.com/egoist/mygo/ui"
	ggprogress "github.com/kevintao/goglass/components/progress"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/internal/updater"
	"github.com/myclash/myclash/locales"
)

// Updater 保存应用自动更新弹窗的显隐状态（ST-37）。
type Updater struct {
	// Open 控制弹窗是否可见。
	Open bool
}

// UpdaterActions 是应用更新弹窗的操作回调集合。
type UpdaterActions struct {
	// Retry 重新检查新版本。
	Retry func()
	// Download 开始下载、验签并安装新版本。
	Download func()
	// Cancel 中止正在进行的下载。
	Cancel func()
	// Relaunch 重启应用使已安装的新版本生效。
	Relaunch func()
	// OpenReleases 在系统浏览器打开项目 Releases 页面。
	OpenReleases func()
}

// UpdaterDialog 按当前 updater.State 阶段绘制应用更新弹窗（ST-37）。
func UpdaterDialog(c *mygoui.Context, d *Updater, st updater.State, act UpdaterActions) {
	renderSettingsModal(c, &d.Open, 520, locales.UpdaterTitle(), st.Error,
		func(p theme.Palette) {
			updaterBody(c, p, st)
		},
		func(p theme.Palette) {
			updaterFooter(c, p, d, st, act)
		},
	)
}

// updaterBody 渲染不同更新阶段的提示文本、分级版本说明与下载进度。
func updaterBody(c *mygoui.Context, p theme.Palette, st updater.State) {
	switch st.Phase {
	case updater.PhaseChecking:
		mygoui.Text(c, locales.UpdaterChecking()).FontSize(theme.TextBody).TextColor(p.TextMuted)
	case updater.PhaseUpToDate:
		mygoui.Text(c, locales.UpdaterUpToDate()).FontSize(theme.TextBody).TextColor(p.GreenText)
	case updater.PhaseDisabled:
		mygoui.Text(c, locales.UpdaterDisabled()).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 3)
	case updater.PhaseAvailable:
		updaterReleaseNotes(c, p, st)
	case updater.PhaseDownloading:
		updaterProgress(c, p, st)
	case updater.PhaseReadyRelaunch:
		mygoui.Text(c, locales.UpdaterReadyRelaunch()).
			FontSize(theme.TextBody).TextColor(p.GreenText).Lines(0, 2)
	default:
		mygoui.Text(c, locales.UpdaterChecking()).FontSize(theme.TextSmall).TextColor(p.TextMuted)
	}
}

// updaterReleaseNotes 展示新版本号、日期与按严重级别着色的版本说明。
func updaterReleaseNotes(c *mygoui.Context, p theme.Palette, st updater.State) {
	header := locales.UpdaterNewVersion() + " v" + st.Version
	if st.Date != "" {
		header += " · " + st.Date
	}
	mygoui.Text(c, header).FontSize(theme.TextRow).FontWeight(600).TextColor(p.Text)
	mygoui.Column(c).Gap(6).Children(func() {
		for _, line := range st.Notes {
			fg, bg := p.Text, p.Fill
			switch line.Severity {
			case updater.SeverityWarning:
				fg, bg = p.RedText, p.RedSoft
			case updater.SeverityInfo:
				fg, bg = p.AccentInk, p.AccentSoft
			}
			mygoui.Row(c).Padding(6, 10).Radius(theme.RadiusRow).Background(bg).Children(func() {
				mygoui.Text(c, line.Text).FontSize(theme.TextSmall).TextColor(fg).Lines(0, 3)
			})
		}
	})
}

// updaterProgress 使用 Liquid Glass 进度条展示下载字节数与百分比。
func updaterProgress(c *mygoui.Context, p theme.Palette, st updater.State) {
	mygoui.Text(c, locales.UpdaterDownloading()).FontSize(theme.TextBody).TextColor(p.Text)
	frac := float64(-1)
	pct := 0
	if st.Total > 0 {
		frac = float64(st.Downloaded) / float64(st.Total)
		pct = int((st.Downloaded * 100) / st.Total)
	}
	ggprogress.New(c, frac, ggprogress.Liquid(true), ggprogress.MD,
		ggprogress.Label(locales.UpdaterDownloading())).FillWidth()
	detail := fmt.Sprintf("%d%% (%d / %d B)", pct, st.Downloaded, st.Total)
	mygoui.Text(c, detail).FontSize(theme.TextSmall).TextColor(p.TextMuted)
}

// updaterFooter 按阶段渲染下载/取消/重启/重试/关闭按钮。
func updaterFooter(
	c *mygoui.Context, p theme.Palette, d *Updater, st updater.State, act UpdaterActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		if st.Phase == updater.PhaseDisabled && act.OpenReleases != nil {
			if widget.SmallButton(c, p, nil, locales.UpdaterOpenReleases(), false).Clicked() {
				act.OpenReleases()
			}
		}
		mygoui.Spacer(c)
		updaterPrimaryButtons(c, p, d, st, act)
	})
}

// updaterPrimaryButtons 渲染右侧阶段主操作与关闭按钮。
func updaterPrimaryButtons(
	c *mygoui.Context, p theme.Palette, d *Updater, st updater.State, act UpdaterActions,
) {
	switch st.Phase {
	case updater.PhaseAvailable:
		if widget.SmallButton(c, p, nil, locales.UpdaterLater(), false).Clicked() {
			d.Open = false
		}
		clickAction(c, p, locales.UpdaterDownloadInstall(), true, act.Download)
	case updater.PhaseDownloading:
		clickAction(c, p, locales.UpdaterCancelDownload(), false, act.Cancel)
	case updater.PhaseReadyRelaunch:
		clickAction(c, p, locales.UpdaterRelaunchNow(), true, act.Relaunch)
	case updater.PhaseError:
		clickAction(c, p, locales.UpdaterRetry(), true, act.Retry)
	default:
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
	}
}

// clickAction 绘制按钮并在点击且 fn 非空时执行回调。
func clickAction(c *mygoui.Context, p theme.Palette, label string, primary bool, fn func()) {
	if widget.SmallButton(c, p, nil, label, primary).Clicked() && fn != nil {
		fn()
	}
}
