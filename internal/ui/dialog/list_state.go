package dialog

import mygoui "github.com/egoist/mygo/ui"

// suspendList 释放模态框的行构造回调，重新显示时仍从同一行开始。
func suspendList(list *mygoui.ListState, detached bool) {
	handle := list.Handle
	if detached {
		handle = mygoui.Handle{}
	}
	if list.Key == nil {
		list.Handle = handle
		return
	}
	first, last := list.Visible()
	*list = mygoui.ListState{Handle: handle, KeepOffset: list.KeepOffset}
	if first <= last {
		list.ScrollTo(first, mygoui.Start)
	}
}
