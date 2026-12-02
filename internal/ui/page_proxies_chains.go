package ui

import (
	"slices"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// openChainsManager 打开可视化链式节点管理弹窗；uid 为空时操作当前生效配置。
func (s *Shell) openChainsManager(uid string) {
	view, err := s.app.LoadProfileChains(uid)
	if err != nil {
		s.chainsManagerDlg = dialog.ChainsManager{
			Open:  true,
			UID:   uid,
			Error: err.Error(),
		}
		return
	}
	s.chainsManagerDlg = dialog.NewChainsManager(view)
}

// refreshChainsManagerIfOpen 在增删改或切换启用后同步刷新已打开的链式节点管理弹窗。
func (s *Shell) refreshChainsManagerIfOpen() {
	if !s.chainsManagerDlg.Open {
		return
	}
	view, err := s.app.LoadProfileChains(s.chainsManagerDlg.UID)
	if err != nil {
		s.chainsManagerDlg.Error = err.Error()
		return
	}
	s.chainsManagerDlg.ApplyView(view)
}

// chainsManagerActions 返回可视化链式节点管理弹窗的新增、编辑、切换与删除回调。
func (s *Shell) chainsManagerActions() dialog.ChainsManagerActions {
	return dialog.ChainsManagerActions{
		Add: func(view app.ProfileChainsView) {
			s.chainEditorDlg = dialog.NewChainEditorAdd(view)
		},
		Edit: func(view app.ProfileChainsView, row app.ChainRow) {
			s.chainEditorDlg = dialog.NewChainEditorEdit(view, row)
		},
		Toggle: func(uid, name string, enabled bool) error {
			if err := s.app.ToggleChain(uid, name, enabled); err != nil {
				return err
			}
			s.refreshChainsManagerIfOpen()
			if enabled {
				for _, row := range s.chainsManagerDlg.Rows {
					if row.Name == name {
						s.focusHomeGroupForChain(row.Groups)
						break
					}
				}
			}
			return nil
		},
		Delete: func(uid, name string) {
			s.pendingDeleteChainUID = uid
			s.pendingDeleteChainName = name
			s.chainDeleteConfirm = dialog.Confirm{
				Open:         true,
				Title:        locales.ChainsDeleteTitle(),
				Body:         locales.ChainsDeleteBody(name),
				ConfirmLabel: locales.ChainsDeleteConfirm(),
				Danger:       true,
			}
		},
	}
}

// chainEditorActions 返回可视化链式节点编辑弹窗的保存回调。
func (s *Shell) chainEditorActions() dialog.ChainEditorActions {
	return dialog.ChainEditorActions{
		Save: func(in app.ChainEditInput) error {
			if err := s.app.SaveChain(in); err != nil {
				return err
			}
			s.refreshChainsManagerIfOpen()
			if in.Chain.Enabled {
				s.focusHomeGroupForChain(in.Chain.Groups)
			}
			return nil
		},
	}
}

// focusHomeGroupForChain 在启用链式代理后同步首页快捷组，确保 3D 地球立即可见多跳航线。
func (s *Shell) focusHomeGroupForChain(groups []string) {
	s.homePendingGroup, s.homePendingNode = "", ""
	if len(groups) == 0 {
		return
	}
	if !slices.Contains(groups, s.homeGroup) {
		s.homeGroup = groups[0]
	}
}

// runPendingDeleteChain 执行已确认删除的链式节点。
func (s *Shell) runPendingDeleteChain() {
	uid, name := s.pendingDeleteChainUID, s.pendingDeleteChainName
	s.pendingDeleteChainUID, s.pendingDeleteChainName = "", ""
	if name == "" {
		return
	}
	if err := s.app.DeleteChain(uid, name); err != nil {
		s.chainsManagerDlg.Error = err.Error()
		return
	}
	s.refreshChainsManagerIfOpen()
}

// chainsOverlay 渲染链式节点管理、编辑与删除确认浮层。
func (s *Shell) chainsOverlay(c *mygoui.Context) {
	dialog.ChainsManagerDialog(c, &s.chainsManagerDlg, s.chainsManagerActions())
	dialog.ChainEditorDialog(c, &s.chainEditorDlg, s.chainEditorActions())
	dialog.ConfirmDialog(c, &s.chainDeleteConfirm, s.runPendingDeleteChain)
}
