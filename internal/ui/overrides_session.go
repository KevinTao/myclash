package ui

import (
	"errors"
	"strings"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// openOverrides 读取指定配置的覆写并打开对话框。
func (s *Shell) openOverrides(uid string) {
	vm, err := s.app.LoadOverrides(uid)
	if err != nil {
		return
	}
	s.overrides = *dialog.NewOverrides(vm)
}

// overridesActions 把覆写对话框的动作接到应用用例。
func (s *Shell) overridesActions() dialog.OverridesActions {
	return dialog.OverridesActions{
		Save: func(v dialog.OverridesValues) error {
			return s.app.SaveOverrides(app.OverridesEdit{
				UID: v.UID, Global: v.Global, Profile: v.Profile,
			})
		},
		Close: s.requestCloseOverrides,
	}
}

// requestCloseOverrides 处理覆写关闭按钮：有未保存修改时先提示。
func (s *Shell) requestCloseOverrides() {
	if !s.overrides.Open {
		return
	}
	if !s.overridesDirty() {
		s.closeOverridesNow()
		return
	}
	s.pendingAction = nil
	s.unsaved = dialog.Unsaved{Open: true}
}

// saveOverridesDialog 保存覆写并在失败时返回底层错误。
func (s *Shell) saveOverridesDialog() error {
	if !s.overrides.Open {
		return nil
	}
	if !s.overrides.Save(s.overridesActions()) {
		return errors.New(s.overrides.Error)
	}
	return nil
}

// closeOverridesNow 立即关闭并清空覆写对话框状态。
func (s *Shell) closeOverridesNow() { s.overrides = dialog.Overrides{} }

// overridesDirty 判断覆写对话框是否存在未保存修改。
func (s *Shell) overridesDirty() bool { return s.overrides.Open && s.overrides.Dirty() }

// openRuntime 打开只读的运行时配置对话框。
func (s *Shell) openRuntime() { s.runtimeDlg = dialog.RuntimeConfig{Open: true} }

// runtimeActions 把运行时配置对话框的动作接到系统剪贴板。
func (s *Shell) runtimeActions() dialog.RuntimeConfigActions {
	return dialog.RuntimeConfigActions{
		Copy: func(text string) error {
			mygo.Clipboard.WriteText(text)
			return nil
		},
		Close: func() { s.runtimeDlg.Open = false },
	}
}

// conflictBanner 在配置页顶部提示被覆写覆盖的界面字段，并提供运行时入口。
func (s *Shell) conflictBanner(c *mygoui.Context, p theme.Palette, fields []string) {
	if len(fields) == 0 {
		return
	}
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Padding(6, 20).Children(func() {
		mygoui.Icon(c, icons.Warning).FontSize(13).TextColor(p.OrangeText)
		mygoui.Text(c, locales.ProfilesConflictHint(strings.Join(fields, ", "))).
			FontSize(11.5).TextColor(p.OrangeText).Grow(1).Lines(0, 2)
		if widget.SmallButton(c, p, icons.File, locales.ProfilesRuntime(), false).Clicked() {
			s.openRuntime()
		}
	})
}
