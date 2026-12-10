package ui

import (
	"fmt"
	"math"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggprogress "github.com/kevintao/goglass/components/progress"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// homeSubscriptionCard 展示订阅名、更新操作、配额和到期时间。
func (s *Shell) homeSubscriptionCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	prof := snap.Home.Profile
	return homeCard(c, p, p.Purple, ggcard.Small(true), ggcard.Content(func() {
		mygoui.Column(c).Gap(7).Children(func() {
			homeInfoHeading(c, "当前订阅", gt, func() {
				if widget.CapsuleButton(c, locales.HomeImportAction(), ggbutton.Outline, ggbutton.XS,
					buttonSkin(p), ggbutton.Leading(icons.Plus),
				).Clicked() {
					s.importDlg.Open = true
				}
			})
			s.homeSubscriptionName(c, snap, p, gt)
			if prof.Usage.HasQuota {
				homeSubscriptionQuota(c, prof.Usage, p, gt)
			}
			homeSubscriptionFooter(c, prof.Usage, p, gt)
		})
	}))
}

// homeSubscriptionName 显示当前订阅名、最近更新与手动更新按钮。
func (s *Shell) homeSubscriptionName(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, gt ggtheme.Theme,
) {
	prof := snap.Home.Profile
	name := prof.Name
	if name == "" {
		name = "—"
	}
	uid, updating := currentProfileMeta(snap)
	mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
		mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			mygoui.Text(c, name).FontSize(theme.TextRow).FontWeight(600).
				TextColor(gt.Foreground).SingleLine().Tooltip(name)
			mygoui.Text(c, subscriptionUpdatedText(prof.UpdatedAt)).FontSize(theme.TextMicro).
				TextColor(gt.MutedText).SingleLine()
		})
		if widget.CapsuleButton(c, "", ggbutton.Outline, ggbutton.IconXS,
			buttonSkin(p), ggbutton.Leading(icons.Refresh),
			ggbutton.Loading(updating), ggbutton.Disabled(uid == ""),
			ggbutton.Name("更新订阅"), ggbutton.Tooltip("更新订阅"),
		).Clicked() && uid != "" {
			go func() {
				logUIFailure("更新订阅失败", s.app.UpdateProfile(uid))
			}()
		}
	})
}

// homeSubscriptionQuota 显示已使用流量与占比，数据缺失时由底栏展示剩余量。
func homeSubscriptionQuota(
	c *mygoui.Context, u app.ProfileUsage, p theme.Palette, gt ggtheme.Theme,
) {
	pct := int(math.Round(u.Fraction * 100))
	mygoui.Column(c).Gap(3).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Baseline).Gap(6).Children(func() {
			mygoui.Text(c, fmt.Sprintf("%s / %s", u.Used, u.Total)).
				FontSize(theme.TextSmall).FontWeight(500).TextColor(gt.MutedText).SingleLine()
			mygoui.Spacer(c)
			mygoui.Text(c, fmt.Sprintf("%d%%", pct)).FontSize(theme.TextSmall).
				FontWeight(600).TextColor(quotaTextColor(u.Fraction, p)).SingleLine()
		})
		ggprogress.New(c, u.Fraction, ggprogress.SM, progressSkin(p),
			ggprogress.Tint(quotaTint(u.Fraction, p)),
			ggprogress.Label(fmt.Sprintf("订阅流量已使用 %d%%", pct)),
		).FillWidth()
	})
}

// homeSubscriptionFooter 显示剩余流量和到期信息。
func homeSubscriptionFooter(
	c *mygoui.Context, u app.ProfileUsage, p theme.Palette, gt ggtheme.Theme,
) {
	remaining := u.Remaining
	if remaining == "" {
		remaining = "—"
	}
	expiry, color := subscriptionExpiryText(u, p, gt)
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, "剩余 "+remaining).FontSize(theme.TextMicro).
			TextColor(gt.MutedText).SingleLine().Shrink(0)
		mygoui.Text(c, expiry).FontSize(theme.TextMicro).FontWeight(500).
			TextColor(color).SingleLine().Grow(1).Shrink(1).MinWidth(0).
			TextAlign(mygoui.End).Tooltip(expiry)
	})
}

// currentProfileMeta 返回当前生效订阅的 UID 以及是否正在更新。
func currentProfileMeta(snap app.Snapshot) (uid string, updating bool) {
	uid = snap.Profiles.Current
	if uid == "" {
		for _, r := range snap.Profiles.Rows {
			if r.IsCurrent {
				uid = r.UID
				updating = r.Updating
				return uid, updating
			}
		}
		return "", false
	}
	if snap.Profiles.Busy[uid] == "update" {
		return uid, true
	}
	for _, r := range snap.Profiles.Rows {
		if r.UID == uid {
			return uid, r.Updating
		}
	}
	return uid, false
}

// subscriptionUpdatedText 格式化「上次更新」文案。
func subscriptionUpdatedText(updatedAt string) string {
	updatedAt = strings.TrimSpace(updatedAt)
	if updatedAt == "" {
		return "上次更新 —"
	}
	// 如为 "2006-01-02 15:04"，截取更紧凑的 "15:04" 或原样展示。
	if parts := strings.Split(updatedAt, " "); len(parts) == 2 && len(parts[1]) == 5 {
		return "上次更新 " + parts[1]
	}
	return "上次更新 " + updatedAt
}

// subscriptionExpiryText 返回到期文案与语义颜色。
func subscriptionExpiryText(u app.ProfileUsage, p theme.Palette, gt ggtheme.Theme) (string, mygoui.Color) {
	if u.Expire == "" || u.Expire == "—" {
		return "到期 —", gt.MutedText
	}
	switch {
	case u.Expired:
		return "已过期 " + u.Expire, p.RedText
	case u.ExpiringSoon:
		return fmt.Sprintf("到期 %s · %s", u.Expire, locales.ProfilesExpireSoon(u.DaysLeft)), p.OrangeText
	default:
		return "到期 " + u.Expire, gt.MutedText
	}
}

// quotaTint 根据已用比例返回进度条填充色：常规蓝、高占比橙、临界红。
func quotaTint(frac float64, p theme.Palette) mygoui.Color {
	switch {
	case frac >= 0.95:
		return p.Red
	case frac >= 0.80:
		return p.Orange
	default:
		return p.ChartDown
	}
}

// quotaTextColor 根据已用比例返回百分比文字颜色。
func quotaTextColor(frac float64, p theme.Palette) mygoui.Color {
	switch {
	case frac >= 0.95:
		return p.RedText
	case frac >= 0.80:
		return p.OrangeText
	default:
		return p.TextMuted
	}
}
