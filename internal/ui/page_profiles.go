package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// profilesPage 渲染配置列表、空态与删除确认。
func (s *Shell) profilesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.NavProfiles(), nil, func() {
		s.profileActions(c, p, snap)
	}, func() {
		s.profilesBody(c, snap, p)
	})
}

// profileActions 绘制导入、新建、全部更新与刷新入口。
func (s *Shell) profileActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if widget.SmallButton(c, p, icons.File, locales.HomeImportUrl(), false).Clicked() {
		s.importDlg.Open = true
	}
	if widget.SmallButton(c, p, icons.Plus, locales.ProfilesNew(), false).Clicked() {
		s.app.CreateLocalProfile(locales.ProfilesNewName())
	}
	if hasRemoteProfile(snap.Profiles.Rows) {
		if widget.SmallButton(c, p, icons.Refresh, locales.ProfilesUpdateAll(), false).Clicked() {
			go s.app.UpdateAllProfiles()
		}
	}
	if widget.SmallButton(c, p, icons.Refresh, locales.ProfilesRefresh(), false).Clicked() {
		s.app.RefreshProfiles()
	}
}

// hasRemoteProfile 判断列表中是否至少有一份远程订阅。
func hasRemoteProfile(rows []app.ProfileRow) bool {
	for _, row := range rows {
		if row.Type == string(profiles.SourceRemote) {
			return true
		}
	}
	return false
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

// profileRow 绘制一行配置，并提供右键动作。
func (s *Shell) profileRow(c *mygoui.Context, row app.ProfileRow, p theme.Palette) {
	meta := row.Type
	if row.UpdatedAt != "" {
		meta += " · " + locales.ProfilesUpdatedAt(row.UpdatedAt)
	}
	if row.NextUpdate != "" {
		meta += " · " + row.NextUpdate
	}
	usage := ""
	if row.Usage.Has {
		usage = row.Usage.Used + "/" + row.Usage.Total + " · " + row.Usage.Expire
	}

	card := mygoui.Column(c).Children(func() {
		widget.ProfileCard(c, p, widget.ProfileCardData{
			Name: row.Name, Meta: meta, Error: row.LastError, Usage: usage,
			Current: row.IsCurrent, Paused: row.AutoUpdatePaused, Updating: row.Updating,
		}, widget.ProfileCardActions{
			Switch: func() { s.activateProfile(row.UID) },
			Delete: func() { s.confirmDelete(row) },
		})
	})
	card.ContextMenu(func(m *mygoui.Menu) {
		canUpdate := row.Type == string(profiles.SourceRemote) && !row.AutoUpdatePaused && !row.Updating
		if m.Item(locales.ProfilesUpdate()).Disabled(!canUpdate).Chosen() {
			go func() { _ = s.app.UpdateProfile(row.UID) }()
		}
		if row.LastError != "" {
			if m.Item(locales.ProfilesRetry()).Disabled(!canUpdate).Chosen() {
				go func() { _ = s.app.UpdateProfile(row.UID) }()
			}
		}
		if m.Item(locales.ProfilesEditFields()).Chosen() {
			s.editProfile(row.UID)
		}
		if m.Item(locales.ProfilesEditYaml()).Chosen() {
			s.openProfileEditor(row.UID)
		}
		m.Separator()
		if m.Item(locales.ProfilesDelete()).Danger().Chosen() {
			s.confirmDelete(row)
		}
	})
}

// confirmDelete 打开删除确认框。
func (s *Shell) confirmDelete(row app.ProfileRow) {
	s.pendingDelete = []string{row.UID}
	s.confirm = dialog.Confirm{
		Open: true, Title: locales.ProfilesDeleteTitle(),
		Body:         locales.ProfilesDeleteBody(row.Name),
		ConfirmLabel: locales.ProfilesDelete(), Danger: true,
	}
}

// editProfile 打开订阅字段表单并回填当前值。
func (s *Shell) editProfile(uid string) {
	edit, err := s.app.LoadProfileEdit(uid)
	if err != nil {
		return
	}
	s.profileFormOption = edit.Option
	s.profileForm = dialog.ProfileForm{
		Open: true, UID: uid,
		Name: edit.Name, Desc: edit.Desc, URL: edit.URL,
		UserAgent: edit.Option.UserAgent, Icon: edit.Icon,
		Timeout:   strconv.Itoa(edit.Option.Timeout),
		Interval:  strconv.Itoa(edit.Option.UpdateInterval),
		WithProxy: edit.Option.WithProxy, SelfProxy: edit.Option.SelfProxy,
		IgnoreCert: edit.Option.IgnoreCert, AutoUpdate: edit.Option.AutoUpdateEnabled(),
	}
}

// saveProfileForm 把表单值写回索引。
func (s *Shell) saveProfileForm(values dialog.ProfileFormValues) error {
	opt := s.profileFormOption
	opt.UpdateInterval = values.Interval
	opt.Timeout = values.Timeout
	opt.UserAgent = values.UserAgent
	opt.WithProxy = values.WithProxy
	opt.SelfProxy = values.SelfProxy
	opt.IgnoreCert = values.IgnoreCert
	opt.AllowAutoUpdate = profiles.Bool(values.AutoUpdate)

	return s.app.SaveProfileOption(s.profileForm.UID, app.ProfileEdit{
		Name: values.Name, Desc: values.Desc, URL: values.URL,
		Icon: values.Icon, Option: opt,
	})
}
