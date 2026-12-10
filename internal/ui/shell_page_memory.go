package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/profiles"
)

// pageListState 把滚动位置与 mygo 持有上一帧行构造回调的列表状态分开。
type pageListState struct {
	mygoui.ListState
	saved     bool
	first     int
	key       any
	followEnd bool
}

// release saves the scroll anchor and drops the retained row builder.
func (s *pageListState) release() {
	if s.Key != nil {
		if first, last := s.Visible(); first <= last {
			s.saved, s.first, s.followEnd = true, first, s.FollowEnd && s.AtEnd()
			s.key = nil
			if !s.KeepOffset {
				s.key = s.Key(first)
			}
		}
	}
	// 保留绑定，重新进入页面时复用同一个窗口焦点句柄。
	s.ListState = mygoui.ListState{Handle: s.Handle}
}

// restore reattaches the list and restores its last visible row or tail position.
func (s *pageListState) restore(count int, key func(int) any) *mygoui.ListState {
	if count == 0 {
		s.release()
		return nil
	}
	if s.saved {
		if s.followEnd && s.FollowEnd {
			s.ScrollToEnd()
		} else {
			row := min(s.first, count-1)
			if s.key != nil && key != nil && key(row) != s.key {
				for i := range count {
					if key(i) == s.key {
						row = i
						break
					}
				}
			}
			s.ScrollTo(row, mygoui.Start)
		}
		s.saved, s.key = false, nil
	}
	return &s.ListState
}

// releasePageData 释放上一页引用的数据快照和绘制缓存，保留列表滚动位置和选择。
func (s *Shell) releasePageData(path string) {
	switch path {
	case "/":
		s.homeNodePopoverOpen = false
		s.resetHomeNodeList()
	case "/proxies":
		s.proxies.cards = nil
		s.proxies.groups = nil
		s.proxies.rail = mygoui.ListState{Handle: s.proxies.rail.Handle}
		for _, grid := range s.proxies.grids {
			*grid = mygoui.ListState{Handle: grid.Handle}
		}
	case "/profiles":
		s.profileIcons = profileIconCache{}
		s.profileList.release()
	case "/logs":
		s.logsList.release()
	case "/rules":
		s.rulesList.release()
	case "/connections":
		s.connsList.release()
		s.app.ReleaseConnectionsPage()
	}
}

// releaseWindowPageData 在窗口隐藏或销毁时结束过渡，释放当前和离场页。
func (s *Shell) releaseWindowPageData(detached bool) {
	s.setVisibleSamplers(false, false, false)
	s.releasePageData(s.pageTransition.incoming.path)
	s.releasePageData(s.pageTransition.outgoing.path)
	s.pageTransition = pageTransition{}
	s.earthGeo = earthGeoCache{}
	s.resetEarthBackdrop()
	s.rulesManagerDlg.SuspendList(detached)
	s.connColsDlg.SuspendList(detached)
	if detached {
		s.homeNodeList.Handle = mygoui.Handle{}
		s.profileList.Handle = mygoui.Handle{}
		s.logsList.Handle = mygoui.Handle{}
		s.rulesList.Handle = mygoui.Handle{}
		s.connsList.Handle = mygoui.Handle{}
	}
}

// releaseClosedDialogs 在新的一帧开始时释放已关闭的草稿。上一帧的模态框在
// 关闭动作之后可能还要布局，不能在该帧构建过程中重置它使用的列表。
func (s *Shell) releaseClosedDialogs() {
	if !s.rulesManagerDlg.Open {
		s.rulesManagerDlg.Reset()
	}
	if !s.connColsDlg.Open {
		s.connColsDlg.Reset()
	}
	if !s.chainEditorDlg.Open {
		s.chainEditorDlg.Reset()
	}
	clearClosedDialog(s.chainsManagerDlg.Open, &s.chainsManagerDlg)
	clearClosedDialog(s.ruleEditorDlg.Open, &s.ruleEditorDlg)
	clearClosedDialog(s.ruleDeleteDlg.Open, &s.ruleDeleteDlg)
	clearClosedDialog(s.runtimeDlg.Open, &s.runtimeDlg)
	if clearClosedDialog(s.profileForm.Open, &s.profileForm) {
		s.profileFormOption = profiles.Option{}
	}
	clearClosedDialog(s.customSiteDlg.Open, &s.customSiteDlg)
	clearClosedDialog(s.tunDlg.Open, &s.tunDlg)
	clearClosedDialog(s.sysproxyDlg.Open, &s.sysproxyDlg)
	clearClosedDialog(s.clashDlgs.ports.Open, &s.clashDlgs.ports)
	clearClosedDialog(s.clashDlgs.controller.Open, &s.clashDlgs.controller)
	clearClosedDialog(s.clashDlgs.dns.Open, &s.clashDlgs.dns)
	clearClosedDialog(s.clashDlgs.interfaces.Open, &s.clashDlgs.interfaces)
	clearClosedDialog(s.clashDlgs.tunnels.Open, &s.clashDlgs.tunnels)
	clearClosedDialog(s.clashDlgs.webui.Open, &s.clashDlgs.webui)
	clearClosedDialog(s.appearanceDlgs.themeCustom.Open, &s.appearanceDlgs.themeCustom)
	clearClosedDialog(s.appearanceDlgs.layout.Open, &s.appearanceDlgs.layout)
	clearClosedDialog(s.generalDlgs.hotkeys.Open, &s.generalDlgs.hotkeys)
	clearClosedDialog(s.generalDlgs.misc.Open, &s.generalDlgs.misc)
	clearClosedDialog(s.lwDlg.Open, &s.lwDlg)
	clearClosedDialog(s.m6Dlgs.webdav.Open, &s.m6Dlgs.webdav)
	if clearClosedDialog(s.confirm.Open, &s.confirm) {
		s.pendingDelete = nil
	}
	if clearClosedDialog(s.chainDeleteConfirm.Open, &s.chainDeleteConfirm) {
		s.pendingDeleteChainUID, s.pendingDeleteChainName = "", ""
	}
	if clearClosedDialog(s.m6Dlgs.restoreConfirm.Open, &s.m6Dlgs.restoreConfirm) {
		s.m6Dlgs.pendingRestore = nil
	}
	if !s.duplicate.Open {
		s.pendingImport = ""
	}
}

// clearClosedDialog drops a closed dialog's retained state.
func clearClosedDialog[T any](open bool, state *T) bool {
	if open {
		return false
	}
	var zero T
	*state = zero
	return true
}
