package ui

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// connColLabel 根据列 ID 返回当前语言标题，未命中注册表时回退原 ID。
func connColLabel(id string) string {
	if spec, ok := connColumnRegistry[id]; ok {
		return spec.title()
	}
	return id
}

// openConnColumnsDialog 使用当前连接列配置打开列管理弹窗。
func (s *Shell) openConnColumnsDialog(cols []app.ConnColumnVM) {
	s.connColsDlg.Load(cols, connColLabel)
}

// connColumnsActions 构造列管理弹窗绑定应用层持久化的保存与重置回调。
func (s *Shell) connColumnsActions() dialog.ConnColumnsActions {
	return dialog.ConnColumnsActions{
		Save:  s.app.SetConnectionColumns,
		Reset: s.app.ResetConnectionColumns,
	}
}

// connRowContextMenu 构建单条连接行的右键上下文菜单，覆盖多类复制、定位策略组与断开动作。
func (s *Shell) connRowContextMenu(item app.ConnectionItem, m *mygoui.Menu) {
	copyText := func(v string) { _ = s.app.CopyConnectionText(v) }

	addConnCopyMenuItem(m, locales.ConnCtxCopyHost(), item.Host, copyText)
	addConnCopyMenuItem(m, locales.ConnCtxCopyTarget(), item.Target, copyText)
	addConnCopyMenuItem(
		m, locales.ConnCtxCopyRuleSnippet(), app.FormatConnectionRuleSnippet(item), copyText,
	)
	addConnCopyMenuItem(
		m, locales.ConnCtxCopyDomainRule(), app.FormatConnectionDomainRule(item), copyText,
	)
	addConnCopyMenuItem(m, locales.ConnCtxCopyIPRule(), app.FormatConnectionIPRule(item), copyText)
	addConnCopyMenuItem(
		m, locales.ConnCtxCopyProcessRule(), app.FormatConnectionProcessRule(item), copyText,
	)

	locateEmpty := strings.TrimSpace(item.LocateGroup) == ""
	if m.Item(locales.ConnCtxLocateGroup()).Disabled(locateEmpty).Chosen() {
		s.app.LocateProxyGroup(item.LocateGroup)
		s.Navigate("/proxies")
	}
	if !item.Closed && m.Item(locales.ConnCtxClose()).Chosen() {
		s.app.CloseConnection(item.ID)
	}
}

// addConnCopyMenuItem 向菜单添加一条可复制文本项；当待复制内容为空时自动禁用该菜单项。
func addConnCopyMenuItem(m *mygoui.Menu, label, value string, copyFn func(string)) {
	clean := strings.TrimSpace(value)
	if m.Item(label).Disabled(clean == "").Chosen() {
		copyFn(clean)
	}
}
