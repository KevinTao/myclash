package ui

import (
	"fmt"
	"math"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/button"
	ggcard "github.com/kevintao/goglass/card"
	ggprogress "github.com/kevintao/goglass/progress"
	ggseparator "github.com/kevintao/goglass/separator"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// homeSubscriptionCard 绘制右上「当前订阅」卡片：订阅名、上次更新、手动更新、流量进度与到期信息。
func (s *Shell) homeSubscriptionCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	prof := snap.Home.Profile
	u := prof.Usage
	curUID, updating := currentProfileMeta(snap)

	return homeCard(c, p, p.Purple,
		ggcard.Title("当前订阅"),
		ggcard.Action(func() {
			if ggbutton.New(c, locales.HomeImportAction(), ggbutton.Outline, ggbutton.SM,
				buttonSkin(p),
				ggbutton.Leading(icons.Plus),
			).Clicked() {
				s.importDlg.Open = true
			}
		}),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(14).Children(func() {
				// 订阅名称与更新按钮行。
				mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
					mygoui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
						name := prof.Name
						if name == "" {
							name = "—"
						}
						mygoui.Text(c, name).
							FontSize(16).
							FontWeight(600).
							TextColor(gt.Foreground).
							SingleLine()
						mygoui.Text(c, subscriptionUpdatedText(prof.UpdatedAt)).
							FontSize(theme.TextMicro).
							TextColor(gt.MutedText).
							SingleLine()
					})
					if ggbutton.New(c, "更新", ggbutton.Outline, ggbutton.SM,
						buttonSkin(p),
						ggbutton.Leading(icons.Refresh),
						ggbutton.Loading(updating),
						ggbutton.Disabled(curUID == ""),
					).Clicked() && curUID != "" {
						uid := curUID
						go func() {
							logUIFailure("更新订阅失败", s.app.UpdateProfile(uid))
						}()
					}
				})

				// 流量进度区。
				if u.HasQuota {
					pct := int(math.Round(u.Fraction * 100))
					mygoui.Column(c).Gap(8).Children(func() {
						mygoui.Row(c).AlignItems(mygoui.Baseline).Gap(8).Children(func() {
							mygoui.Text(c, fmt.Sprintf("%s / %s", u.Used, u.Total)).
								FontSize(theme.TextBody).
								FontWeight(500).
								TextColor(gt.MutedText).
								SingleLine()
							mygoui.Spacer(c)
							mygoui.Text(c, fmt.Sprintf("%d%%", pct)).
								FontSize(theme.TextBody).
								FontWeight(600).
								TextColor(quotaTextColor(u.Fraction, p)).
								SingleLine()
						})
						ggprogress.New(c, u.Fraction,
							ggprogress.MD,
							progressSkin(p),
							ggprogress.Tint(quotaTint(u.Fraction, p)),
							ggprogress.Label(fmt.Sprintf("订阅流量已使用 %d%%", pct)),
						).FillWidth()
					})
				} else if u.Remaining != "" {
					mygoui.Row(c).AlignItems(mygoui.Baseline).Gap(8).Children(func() {
						mygoui.Text(c, "剩余流量").
							FontSize(theme.TextSmall).
							TextColor(gt.MutedText).
							SingleLine()
						mygoui.Spacer(c)
						mygoui.Text(c, u.Remaining).
							FontSize(theme.TextBody).
							FontWeight(600).
							TextColor(gt.Foreground).
							SingleLine()
					})
				}

				ggseparator.New(c)

				// 底部剩余流量与到期时间行。
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(10).Children(func() {
					remText := "剩余 —"
					if u.Remaining != "" {
						remText = "剩余 " + u.Remaining
					}
					mygoui.Text(c, remText).
						FontSize(theme.TextSmall).
						TextColor(gt.MutedText).
						SingleLine()
					mygoui.Spacer(c)
					ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(14))
					mygoui.Spacer(c)
					expText, expColor := subscriptionExpiryText(u, p, gt)
					mygoui.Text(c, expText).
						FontSize(theme.TextSmall).
						FontWeight(500).
						TextColor(expColor).
						SingleLine()
				})
			})
		}),
	)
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
