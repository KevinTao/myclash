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
	s.pruneProfileSelection(snap.Profiles.Rows)
	s.profileIcons.prune(snap.Profiles.Rows)
	s.pageShell(c, p, locales.NavProfiles(), nil, func() {
		s.profileActions(c, p, snap)
	}, func() {
		s.profilesBody(c, snap, p)
	})
}

// profileActions 绘制导入、新建、全部更新、刷新与多选动作。
func (s *Shell) profileActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	s.profileTopActions(c, p, snap)
	s.profileSelectionActions(c, p, snap)
}

// profileTopActions 绘制顶部的列表级按钮。
func (s *Shell) profileTopActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if widget.SmallButton(c, p, icons.File, locales.HomeImportUrl(), false).Clicked() {
		s.importDlg.Open = true
	}
	if widget.SmallButton(c, p, icons.Plus, locales.ProfilesNew(), false).Clicked() {
		s.app.CreateLocalProfile(locales.ProfilesNewName())
	}
	if hasRemoteProfile(snap.Profiles.Rows) &&
		widget.SmallButton(c, p, icons.Refresh, locales.ProfilesUpdateAll(), false).Clicked() {
		go s.app.UpdateAllProfiles()
	}
	if widget.SmallButton(c, p, icons.Refresh, locales.ProfilesRefresh(), false).Clicked() {
		s.app.RefreshProfiles()
	}
	s.profileOverrideButton(c, p, snap)
	if widget.SmallButton(c, p, icons.File, locales.ProfilesRuntime(), false).Clicked() {
		s.openRuntime()
	}
}

// profileOverrideButton 绘制「覆写」入口；无当前配置时禁用。
func (s *Shell) profileOverrideButton(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	btn := widget.SmallButton(c, p, icons.Sliders, locales.ProfilesOverrides(), false)
	btn.Disabled(snap.Profiles.Current == "")
	if btn.Clicked() && snap.Profiles.Current != "" {
		s.openOverrides(snap.Profiles.Current)
	}
}

// profileSelectionActions 绘制多选计数、批量删除与取消选择。
func (s *Shell) profileSelectionActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if n := s.profileSel.Len(); n > 0 {
		mygoui.Text(c, locales.ProfilesSelected(n)).
			FontSize(11.5).TextColor(p.TextMuted).SingleLine()
		if widget.SmallButton(c, p, icons.Check, locales.ProfilesDeleteMany(), false).Clicked() {
			s.confirmDeleteSelected(snap.Profiles.Rows)
		}
		if widget.SmallButton(c, p, nil, locales.ProfilesClearSelection(), false).Clicked() {
			s.profileSel.Clear()
		}
		return
	}
	if len(snap.Profiles.Rows) > 1 {
		mygoui.Text(c, locales.ProfilesReorderHint()).FontSize(11).TextColor(p.TextFaint).SingleLine()
	}
}

// pruneProfileSelection 去掉已不在列表中的选中键，避免计数与删除目标失真。
func (s *Shell) pruneProfileSelection(rows []app.ProfileRow) {
	if s.profileSel.Len() == 0 {
		return
	}
	keep := make(map[string]bool, len(rows))
	for _, row := range rows {
		keep[row.UID] = true
	}
	for uid := range s.profileSel.All() {
		if !keep[uid] {
			s.profileSel.Remove(uid)
		}
	}
}

// selectedUIDs 按列表顺序返回选中的 uid。
func (s *Shell) selectedUIDs(rows []app.ProfileRow) []string {
	out := make([]string, 0, s.profileSel.Len())
	for _, row := range rows {
		if s.profileSel.Has(row.UID) {
			out = append(out, row.UID)
		}
	}
	return out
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
	s.conflictBanner(c, p, snap.Runtime.Discarded)
	s.profileList.Key = func(i int) any {
		if i < 0 || i >= len(rows) {
			return i
		}
		return rows[i].UID
	}
	s.profileList.Selection = &s.profileSel
	// 右键菜单只作用于被点的行，不改变多选，避免编辑字段后留下意外选中。
	s.profileList.MenuKeepsSelection = true
	s.profileList.Reorder = func(moved []int, to int) {
		_ = s.app.ReorderProfilesMany(moved, to)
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
	if row.Type == string(profiles.SourceRemote) &&
		(row.Usage.Used != "" || row.Usage.Total != "" || row.Usage.Expire != "") {
		usage = row.Usage.Used + "/" + row.Usage.Total + " · " + row.Usage.Expire
		if row.Usage.ExpiringSoon {
			usage += " · " + locales.ProfilesExpireSoon(row.Usage.DaysLeft)
		}
	}
	icon := s.profileIcons.image(row.UID, row.IconHash, row.Icon)

	card := mygoui.Column(c).Children(func() {
		widget.ProfileCard(c, p, widget.ProfileCardData{
			Name: row.Name, Meta: meta, Error: row.LastError, Usage: usage,
			Icon:    icon,
			Current: row.IsCurrent, Paused: row.AutoUpdatePaused, Updating: row.Updating,
			Selected: s.profileSel.Has(row.UID),
		}, widget.ProfileCardActions{
			Switch: func() { s.activateProfile(row.UID) },
			Delete: func() { s.confirmDelete(row) },
		})
	})
	card.ContextMenu(func(m *mygoui.Menu) {
		s.profileRowMenu(m, row)
	})
}

// profileRowMenu 绘制配置卡的右键动作；没有主页时不显示打开主页。
func (s *Shell) profileRowMenu(m *mygoui.Menu, row app.ProfileRow) {
	canUpdate := row.Type == string(profiles.SourceRemote) &&
		!row.AutoUpdatePaused && !row.Updating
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
	if row.Home != "" {
		if m.Item(locales.ProfilesOpenHome()).Chosen() {
			go func() { _ = s.app.OpenProfileHome(row.UID) }()
		}
	}
	m.Separator()
	if m.Item(locales.ProfilesDelete()).Danger().Chosen() {
		s.confirmDelete(row)
	}
}

// confirmDelete 打开删除确认框；只有删除当前项时才提示转发会停止。
func (s *Shell) confirmDelete(row app.ProfileRow) {
	body := locales.ProfilesDeleteBody(row.Name)
	if row.IsCurrent {
		body = locales.ProfilesDeleteCurrentBody(row.Name)
	}
	s.pendingDelete = []string{row.UID}
	s.confirm = dialog.Confirm{
		Open: true, Title: locales.ProfilesDeleteTitle(),
		Body:         body,
		ConfirmLabel: locales.ProfilesDeleteConfirm(), Danger: true,
	}
}

// confirmDeleteSelected 打开批量删除确认框；含当前项时说明转发会停止。
func (s *Shell) confirmDeleteSelected(rows []app.ProfileRow) {
	uids := s.selectedUIDs(rows)
	if len(uids) == 0 {
		return
	}
	count, withCurrent := s.app.ProfileDeleteSummary(uids)
	if count == 0 {
		s.profileSel.Clear()
		return
	}
	body := locales.ProfilesDeleteManyBody(count)
	if withCurrent {
		body = locales.ProfilesDeleteManyCurrentBody(count)
	}
	s.pendingDelete = uids
	s.confirm = dialog.Confirm{
		Open: true, Title: locales.ProfilesDeleteManyTitle(count),
		Body: body, ConfirmLabel: locales.ProfilesDeleteConfirm(), Danger: true,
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
