package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// profilesPage 渲染配置列表、空态与删除确认。
func (s *Shell) profilesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.NavProfiles(), nil, func() {
		s.profileActions(c, p)
	}, func() {
		s.profilesBody(c, snap, p)
	})
}

// profileActions 绘制导入与新建入口。
func (s *Shell) profileActions(c *mygoui.Context, p theme.Palette) {
	if widget.SmallButton(c, p, icons.File, locales.HomeImportUrl(), false).Clicked() {
		s.importDlg.Open = true
	}
	if widget.SmallButton(c, p, icons.Plus, locales.ProfilesNew(), false).Clicked() {
		s.app.CreateLocalProfile(locales.ProfilesNewName())
	}
}

// profilesBody 绘制空态或配置列表。
func (s *Shell) profilesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if len(snap.Profiles.Rows) == 0 {
		mygoui.Column(c).Grow(1).Center().Padding(24, 0, 48).Children(func() {
			widget.EmptyState(c, p, icons.Profiles,
				locales.ProfilesEmptyTitle(), locales.ProfilesEmptyBody(), 520,
				func() {
					if widget.SmallButton(c, p, icons.File, locales.HomeImportUrl(), true).Clicked() {
						s.importDlg.Open = true
					}
				})
		})
		return
	}
	rows := snap.Profiles.Rows
	s.profileList.Key = func(i int) any {
		if i < 0 || i >= len(rows) {
			return i
		}
		return rows[i].UID
	}
	mygoui.List(c, &s.profileList, len(rows), func(i int) {
		s.profileRow(c, rows[i], p)
	}).Grow(1)
}

// profileRow 绘制一行配置。
func (s *Shell) profileRow(c *mygoui.Context, row app.ProfileRow, p theme.Palette) {
	widget.Card(c, p).Padding(14).Gap(6).Children(func() {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, row.Name).FontSize(14).FontWeight(600).TextColor(p.Text).SingleLine()
			if row.IsCurrent {
				widget.Pill(c, p, locales.ProfilesCurrent(), p.GreenText, p.GreenSoft, p.Green)
			}
			if row.AutoUpdatePaused {
				widget.Pill(c, p, locales.ProfilesPaused(), p.OrangeText, p.OrangeSoft, p.Orange)
			}
			mygoui.Spacer(c)
			if !row.IsCurrent {
				if widget.SmallButton(c, p, nil, locales.ProfilesSwitch(), false).Clicked() {
					s.app.ActivateProfile(row.UID)
				}
			}
			if widget.SmallButton(c, p, nil, locales.ProfilesDelete(), false).Clicked() {
				s.pendingDelete = []string{row.UID}
				s.confirm = dialog.Confirm{
					Open: true, Title: locales.ProfilesDeleteTitle(),
					Body:         locales.ProfilesDeleteBody(row.Name),
					ConfirmLabel: locales.ProfilesDelete(), Danger: true,
				}
			}
		})
		meta := row.Type
		if row.UpdatedAt != "" {
			meta += " · " + locales.ProfilesUpdatedAt(row.UpdatedAt)
		}
		if row.NextUpdate != "" {
			meta += " · " + row.NextUpdate
		}
		mygoui.Text(c, meta).FontSize(11).TextColor(p.TextMuted).SingleLine()
		if row.LastError != "" {
			mygoui.Text(c, row.LastError).FontSize(11).TextColor(p.RedText).Lines(0, 2)
		}
		if row.Usage.Has {
			mygoui.Text(c, row.Usage.Used+"/"+row.Usage.Total+" · "+row.Usage.Expire).
				FontSize(11).TextColor(p.TextMuted).SingleLine()
		}
	})
}

// profileIndex 是列表序号转文本的小工具，保留给后续排序提示使用。
func profileIndex(i int) string { return strconv.Itoa(i + 1) }
