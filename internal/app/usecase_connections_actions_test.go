package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/myclash/myclash/internal/config/uistate"
)

func TestConnectionColumns_SetResetAndMinOneGuard(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)

	// 尝试传入全部 13 列且均隐藏的列偏好：Normalize 必须保底恢复第 1 列可见。
	allHidden := make([]ConnColumnVM, len(a.Snapshot().Conns.Columns))
	for i, col := range a.Snapshot().Conns.Columns {
		allHidden[i] = ConnColumnVM{ID: col.ID, Visible: false}
	}
	// 将 Process 交换到首位以确认保底作用于当前首列。
	allHidden[0], allHidden[1] = allHidden[1], allHidden[0]
	a.SetConnectionColumns(allHidden)
	a.flush()

	cols := a.Snapshot().Conns.Columns
	if len(cols) != 13 {
		t.Fatalf("补齐后列数 = %d, want 13", len(cols))
	}
	if cols[0].ID != uistate.ColProcess || !cols[0].Visible {
		t.Fatalf("全隐藏保底后首列应保持 Process 且可见: %+v", cols[0])
	}

	// 验证落盘到 ui_state.json 且新实例能加载相同配置。
	saved, err := uistate.Load(filepath.Join(dir, "ui_state.json"))
	if err != nil {
		t.Fatalf("读取 ui_state.json: %v", err)
	}
	if saved.Connections.Columns[0].ID != uistate.ColProcess || !saved.Connections.Columns[0].Visible {
		t.Fatalf("持久化内容不符合预期: %+v", saved.Connections.Columns[0])
	}

	// 重置为默认列配置。
	a.ResetConnectionColumns()
	a.flush()
	resetCols := a.Snapshot().Conns.Columns
	if resetCols[0].ID != uistate.ColHost {
		t.Fatalf("重置后首列应回到 host: %+v", resetCols[0])
	}
}

func TestFormatConnectionRulesAndCopySanitized(t *testing.T) {
	t.Parallel()

	domainItem := ConnectionItem{
		Host:        "sub.example.com?token=secret123",
		Rule:        "DOMAIN-SUFFIX",
		RulePayload: "example.com",
		Process:     "curl",
		Chains:      []string{"ProxyGroup", "HK-01"},
	}
	if got := FormatConnectionDomainRule(domainItem); got != "DOMAIN-SUFFIX,sub.example.com?token=***,ProxyGroup" {
		t.Fatalf("域名规则不正确: %q", got)
	}
	if got := FormatConnectionRuleSnippet(domainItem); got != "DOMAIN-SUFFIX,sub.example.com?token=***,ProxyGroup" {
		t.Fatalf("自动规则片段不正确: %q", got)
	}
	if got := FormatConnectionProcessRule(domainItem); got != "PROCESS-NAME,curl,ProxyGroup" {
		t.Fatalf("进程规则不正确: %q", got)
	}
	if got := FormatConnectionMatchedRule(domainItem); got != "DOMAIN-SUFFIX,example.com,ProxyGroup" {
		t.Fatalf("命中规则不正确: %q", got)
	}

	v4Item := ConnectionItem{
		Host:          "1.1.1.1",
		DestinationIP: "1.1.1.1",
		Chains:        []string{"Manual"},
	}
	if got := FormatConnectionDomainRule(v4Item); got != "" {
		t.Fatalf("纯 IP 不应生成 DOMAIN 规则: %q", got)
	}
	if got := FormatConnectionIPRule(v4Item); got != "IP-CIDR,1.1.1.1/32,Manual,no-resolve" {
		t.Fatalf("IPv4 规则不正确: %q", got)
	}
	if got := FormatConnectionRuleSnippet(v4Item); got != "IP-CIDR,1.1.1.1/32,Manual,no-resolve" {
		t.Fatalf("IPv4 自动片段不正确: %q", got)
	}

	v6Item := ConnectionItem{
		Host:          "[2001:db8::1]",
		DestinationIP: "2001:db8::1",
		Chains:        []string{"DIRECT"},
	}
	if got := FormatConnectionIPRule(v6Item); got != "IP-CIDR6,2001:db8::1/128,DIRECT,no-resolve" {
		t.Fatalf("IPv6 规则不正确: %q", got)
	}

	a := New()
	var copied string
	a.SetClipboardFunc(func(s string) error {
		copied = s
		return nil
	})
	if err := a.CopyConnectionText("https://host.example.com?auth=tok999"); err != nil {
		t.Fatalf("CopyConnectionText: %v", err)
	}
	if copied != "https://host.example.com?auth=***" {
		t.Fatalf("复制内容未脱敏: %q", copied)
	}

	a.SetClipboardFunc(func(string) error { return errors.New("clip err") })
	if err := a.CopyConnectionText("1.1.1.1:443"); err == nil {
		t.Fatal("剪贴板报错时应透出错误")
	}
}
