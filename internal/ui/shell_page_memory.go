package ui

import mygoui "github.com/egoist/mygo/ui"

// releasePageData 释放上一页引用的数据快照和绘制缓存，保留列表滚动位置和选择。
func (s *Shell) releasePageData(path string) {
	switch path {
	case "/":
		s.homeNodePopoverOpen = false
	case "/proxies":
		s.proxies.cards = nil
		s.proxies.groups = nil
		clearListData(&s.proxies.rail)
		for _, grid := range s.proxies.grids {
			clearListData(grid)
		}
	case "/profiles":
		s.profileIcons = profileIconCache{}
		clearListData(&s.profileList)
	case "/logs":
		clearListData(&s.logsList)
	case "/rules":
		clearListData(&s.rulesList)
	case "/connections":
		clearListData(&s.connsList)
	}
}

// clearListData 断开列表回调对旧行切片的引用，下一次绘制会绑定最新数据。
func clearListData(list *mygoui.ListState) {
	list.Key = nil
	list.Label = nil
	list.Reorder = nil
}
