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

// profilesPage 渲染订阅列表、空态与删除确认。
//
// 版式对齐设计稿：一行分区标题，下面是一张装多行的卡片，最后一行是
// 「添加订阅或本地文件」。卡片由行自己画边，滚动时首尾仍保持圆角。
func (s *Shell) profilesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pruneProfileSelection(snap.Profiles.Rows)
	s.profileIcons.prune(snap.Profiles.Rows)
	s.pageShell(c, p, locales.NavProfiles(), func() {
		s.profileHint(c, p, snap)
	}, func() {
		s.profileActions(c, p, snap)
	}, func() {
		s.profilesBody(c, snap, p)
	})
}

// profileActions 绘制工具条：有选中项时只显示批量动作，回到列表级动作时
// 才显示导入、新建等入口，避免选中后七个按钮挤在同一行。
func (s *Shell) profileActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if s.profileSel.Len() == 0 {
		s.profileTopActions(c, p, snap)
	}
	s.profileSelectionActions(c, p, snap)
}

// profileHint 在工具条左侧显示排序提示；有选中项时换成选中计数。
func (s *Shell) profileHint(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if n := s.profileSel.Len(); n > 0 {
		mygoui.Text(c, locales.ProfilesSelected(n)).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).SingleLine()
		return
	}
	if len(snap.Profiles.Rows) > 1 {
		mygoui.Text(c, locales.ProfilesReorderHint()).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine()
	}
}

// profileTopActions 绘制顶部的列表级按钮。
//
// 工具条只留三枚常用动作（导入、新建、全部更新），刷新、覆写与运行时配置
// 收进「更多」：低频动作不占一行，六枚同权重按钮并排时会失去主次。
func (s *Shell) profileTopActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if widget.SmallButton(c, p, icons.Link, locales.HomeImportAction(), true).Clicked() {
		s.importDlg.Open = true
	}
	if widget.SmallButton(c, p, icons.Plus, locales.ProfilesNew(), false).Clicked() {
		s.app.CreateLocalProfile(locales.ProfilesNewName())
	}
	if hasRemoteProfile(snap.Profiles.Rows) {
		if widget.SmallButton(c, p, icons.Download, locales.ProfilesUpdateAll(), false).
			Clicked() {
			go s.app.UpdateAllProfiles()
		}
	}
	s.profileMoreButton(c, p, snap)
}

// profileMoreButton 绘制低频动作的「更多」菜单入口。
func (s *Shell) profileMoreButton(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	more := widget.SmallButton(c, p, icons.More, locales.ProfilesMore(), false)
	more.Menu(func(m *mygoui.Menu) {
		if m.Item(locales.ProfilesRefresh()).Chosen() {
			s.app.RefreshProfiles()
		}
		if m.Item(locales.ProfilesOverrides()).
			Disabled(snap.Profiles.Current == "").Chosen() {
			s.openOverrides(snap.Profiles.Current)
		}
		if m.Item(locales.ProfilesEditRules()).
			Disabled(snap.Profiles.Current == "").Chosen() {
			s.openRulesManager(snap.Profiles.Current)
		}
		if m.Item(locales.ProfilesRuntime()).Chosen() {
			s.openRuntime()
		}
	})
}

// profileSelectionActions 绘制多选计数、批量删除与取消选择。
func (s *Shell) profileSelectionActions(c *mygoui.Context, p theme.Palette, snap app.Snapshot) {
	if n := s.profileSel.Len(); n > 0 {
		if widget.DangerButton(c, p, icons.Trash, locales.ProfilesDeleteMany()).Clicked() {
			s.confirmDeleteSelected(snap.Profiles.Rows)
		}
		if widget.SmallButton(c, p, nil, locales.ProfilesClearSelection(), false).Clicked() {
			s.profileSel.Clear()
		}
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

// profilesBody 绘制空态或订阅列表。
func (s *Shell) profilesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if len(snap.Profiles.Rows) == 0 {
		s.profileList.release()
		s.profileIcons = profileIconCache{}
		mygoui.Column(c).Grow(1).Center().Padding(24, 0, 48).Translate(s.pageMotion.list(c), 0).Children(func() {
			widget.EmptyState(c, p, icons.Profiles,
				locales.ProfilesEmptyTitle(), locales.ProfilesEmptyBody(), 520,
				func() {
					if widget.SmallButton(c, p, icons.Link, locales.HomeImportAction(), true).Clicked() {
						s.importDlg.Open = true
					}
				})
		})
		return
	}
	rows := snap.Profiles.Rows
	s.conflictBanner(c, p, snap.Runtime.Discarded)
	s.prepareProfileList(rows)
	s.profilesList(c, p, rows)
}

// prepareProfileList 配置列表的多选与拖拽；末尾的「添加」行不参与排序。
func (s *Shell) prepareProfileList(rows []app.ProfileRow) {
	s.profileList.Selection = &s.profileSel
	// 右键菜单只作用于被点的行，不改变多选，避免编辑字段后留下意外选中。
	s.profileList.MenuKeepsSelection = true
	s.profileList.Reorder = func(moved []int, to int) {
		keep := make([]int, 0, len(moved))
		for _, i := range moved {
			if i >= 0 && i < len(rows) {
				keep = append(keep, i)
			}
		}
		if len(keep) == 0 {
			return
		}
		_ = s.app.ReorderProfilesMany(keep, min(to, len(rows)))
	}
}

// profilesList 绘制分区标题与 Liquid Glass 订阅列表。
func (s *Shell) profilesList(
	c *mygoui.Context, p theme.Palette, rows []app.ProfileRow,
) {
	mygoui.Column(c).Grow(1).
		Padding(theme.PagePaddingY, theme.PagePaddingX, theme.PagePaddingBottom).
		Translate(s.pageMotion.list(c), 0).
		Children(func() {
			widget.SectionTitle(c, p, locales.ProfilesSectionTitle())
			options := widget.ListOptions{
				Rows:        len(rows) + 1,
				AccessLabel: locales.NavProfiles(),
				Key: func(i int) any {
					if i < 0 || i >= len(rows) {
						return "add"
					}
					return rows[i].UID
				},
				Label: func(i int) string {
					if i < 0 || i >= len(rows) {
						return locales.ProfilesAddRow()
					}
					return rows[i].Name
				},
				Row: func(i int) {
					if i == len(rows) {
						s.addProfileRow(c, p)
						return
					}
					s.profileRow(c, rows[i], p, i)
				},
			}
			widget.List(c, p, s.profileList.restore(options.Rows, options.Key), options)
		})
}

// addProfileRow 绘制订阅卡片末尾的「添加订阅或本地文件」行。
func (s *Shell) addProfileRow(c *mygoui.Context, p theme.Palette) {
	row := widget.AddRow(c, p, locales.ProfilesAddRow())
	row.OnClick(func() { s.importDlg.Open = true })
}

// profileRow 绘制一行订阅，并提供右键动作。
func (s *Shell) profileRow(
	c *mygoui.Context, row app.ProfileRow, p theme.Palette, index int,
) {
	icon := s.profileIcons.image(row.UID, row.IconHash, row.Icon)
	shouldUpdate := row.Type == string(profiles.SourceRemote) &&
		!row.AutoUpdatePaused && !row.Updating

	doc := widget.DocRow(c, p, widget.DocRowData{
		Name: row.Name, Desc: profileDesc(row), Error: row.LastError,
		Icon: icon, Local: row.Type != string(profiles.SourceRemote),
		Index: index, Current: row.IsCurrent, CanUpdate: shouldUpdate,
		Paused: row.AutoUpdatePaused, Updating: row.Updating,
		Selected: s.profileSel.Has(row.UID),
	}, widget.DocRowActions{
		Switch: switchAction(row, s.activateProfile),
		Update: func() { go func() { _ = s.app.UpdateProfile(row.UID) }() },
		Menu:   func(m *mygoui.Menu) { s.profileRowMenu(m, row) },
	})
	doc.ContextMenu(func(m *mygoui.Menu) {
		s.profileRowMenu(m, row)
	})
}

// switchAction 返回「切换」动作；当前项已是生效项，不显示切换按钮。
func switchAction(row app.ProfileRow, activate func(string)) func() {
	if row.IsCurrent {
		return nil
	}
	return func() { activate(row.UID) }
}

// profileDesc 把来源、更新时间、用量与下次更新拼成一行说明。
func profileDesc(row app.ProfileRow) string {
	desc := row.Type
	if row.UpdatedAt != "" {
		desc = locales.ProfilesUpdatedAt(row.UpdatedAt)
	}
	if row.Type == string(profiles.SourceRemote) &&
		(row.Usage.Used != "" || row.Usage.Total != "" || row.Usage.Expire != "") {
		desc += " · " + row.Usage.Used + "/" + row.Usage.Total + " · " + row.Usage.Expire
		if row.Usage.ExpiringSoon {
			desc += " · " + locales.ProfilesExpireSoon(row.Usage.DaysLeft)
		}
	}
	if row.NextUpdate != "" {
		desc += " · " + row.NextUpdate
	}
	return desc
}

// profileRowMenu 绘制配置行的右键动作；没有主页时不显示打开主页。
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
	if m.Item(locales.ProfilesEditRules()).Chosen() {
		s.openRulesManager(row.UID)
	}
	if m.Item(locales.ProfilesEditChains()).Chosen() {
		s.openChainsManager(row.UID)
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
		Open: true, UID: uid, Local: edit.Local,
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
