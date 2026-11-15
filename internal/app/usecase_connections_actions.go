package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/core/logger"
)

const autoCloseTimeout = 2 * time.Second

// maybeAutoCloseConnections 在开关开启时向内核发出 2 秒超时全部断连请求；失败仅脱敏告警而不阻断主操作。
func (a *App) maybeAutoCloseConnections(reason string) {
	a.mu.RLock()
	enabled := a.snap.Verge.AutoCloseConnection
	cli := a.kernelClient
	a.mu.RUnlock()

	if !enabled || cli == nil {
		return
	}
	src, ok := cli.(connSource)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), autoCloseTimeout)
	defer cancel()

	if err := src.CloseAllConnections(ctx); err != nil {
		slog.Warn("自动关闭旧连接失败", "reason", reason, "err", logger.Sanitize(err.Error()))
		return
	}
	slog.Info("链路变更已自动清理旧连接", "reason", reason)
}

// SetConnectionColumns 清洗并应用连接表的列顺序与显隐偏好，并原子写入 ui_state.json。
func (a *App) SetConnectionColumns(cols []ConnColumnVM) {
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	norm := (uistate.State{
		Connections: uistate.ConnectionsState{
			Columns: cloneColPrefs(cols),
			Sort:    rt.sortMode,
		},
	}).Normalize()
	rt.columns = prefsToColumnVMs(norm.Connections.Columns)
	a.publishConnsLocked(rt)
	a.obsMu.Unlock()

	a.saveConnsUIState(norm.Connections.Columns, norm.Connections.Sort)
}

// ResetConnectionColumns 将连接表的 13 列恢复为默认展示顺序与 7 列可见配置并持久化。
func (a *App) ResetConnectionColumns() {
	def := uistate.Default().Connections
	a.SetConnectionColumns(prefsToColumnVMs(def.Columns))
}

// prefsToColumnVMs 把持久化层 ColumnPref 切片转换为视图层只读 ConnColumnVM 切片。
func prefsToColumnVMs(cols []uistate.ColumnPref) []ConnColumnVM {
	out := make([]ConnColumnVM, len(cols))
	for i, c := range cols {
		out[i] = ConnColumnVM{ID: c.ID, Visible: c.Visible}
	}
	return out
}

// FormatConnectionDomainRule 根据连接主机生成脱敏后的 DOMAIN-SUFFIX 规则片段；主机为纯 IP 或空时返回空。
func FormatConnectionDomainRule(item ConnectionItem) string {
	host := strings.TrimSpace(item.Host)
	if host == "" {
		return ""
	}
	if _, ok := extractIPAddr(host); ok {
		return ""
	}
	outbound := firstOutbound(item.Chains)
	return fmt.Sprintf("DOMAIN-SUFFIX,%s,%s", logger.Sanitize(host), outbound)
}

// FormatConnectionIPRule 根据目标 IP 生成 IP-CIDR（/32）或 IP-CIDR6（/128）规则片段。
func FormatConnectionIPRule(item ConnectionItem) string {
	addr, ok := extractIPAddr(item.DestinationIP)
	if !ok {
		addr, ok = extractIPAddr(item.Host)
	}
	if !ok {
		return ""
	}
	outbound := firstOutbound(item.Chains)
	if addr.Is4() {
		return fmt.Sprintf("IP-CIDR,%s/32,%s,no-resolve", addr.String(), outbound)
	}
	return fmt.Sprintf("IP-CIDR6,%s/128,%s,no-resolve", addr.String(), outbound)
}

// FormatConnectionProcessRule 根据连接关联进程生成 PROCESS-NAME 规则片段；无进程名时返回空。
func FormatConnectionProcessRule(item ConnectionItem) string {
	proc := strings.TrimSpace(item.Process)
	if proc == "" {
		return ""
	}
	outbound := firstOutbound(item.Chains)
	return fmt.Sprintf("PROCESS-NAME,%s,%s", logger.Sanitize(proc), outbound)
}

// FormatConnectionMatchedRule 生成连接当前实际命中的分流规则文本（含出站策略）。
func FormatConnectionMatchedRule(item ConnectionItem) string {
	rule := strings.TrimSpace(item.Rule)
	if rule == "" {
		return ""
	}
	outbound := firstOutbound(item.Chains)
	payload := strings.TrimSpace(item.RulePayload)
	if payload == "" || strings.EqualFold(rule, "MATCH") {
		return fmt.Sprintf("%s,%s", strings.ToUpper(rule), outbound)
	}
	return fmt.Sprintf("%s,%s,%s", rule, logger.Sanitize(payload), outbound)
}

// FormatConnectionRuleSnippet 自动按域名、目标 IP、进程名优先级生成一条可直接复制的 Clash 分流规则。
func FormatConnectionRuleSnippet(item ConnectionItem) string {
	if s := FormatConnectionDomainRule(item); s != "" {
		return s
	}
	if s := FormatConnectionIPRule(item); s != "" {
		return s
	}
	if s := FormatConnectionProcessRule(item); s != "" {
		return s
	}
	if s := FormatConnectionMatchedRule(item); s != "" {
		return s
	}
	return strings.TrimSpace(logger.Sanitize(item.RuleSnippetText))
}

// CopyConnectionText 将连接详情或规则片段脱敏后写入系统剪贴板，并在结果变更时发出通知。
func (a *App) CopyConnectionText(raw string) error {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil
	}
	if err := a.CopyText(text); err != nil {
		a.notify("error", "复制失败", logger.Sanitize(err.Error()), "")
		return err
	}
	a.notify("success", "已复制到剪贴板", logger.Sanitize(text), "")
	return nil
}

// extractIPAddr 解析纯 IP 字符串（支持方括号 IPv6 与 IPv4-mapped IPv6），无效则返回 false。
func extractIPAddr(raw string) (netip.Addr, bool) {
	clean := strings.TrimSpace(raw)
	clean = strings.TrimPrefix(strings.TrimSuffix(clean, "]"), "[")
	if clean == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(clean)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// ConnectionsPollingActiveForTest 返回连接页后台轮询开关当前是否处于激活态，仅用于黑盒 UI 导航测试。
func (a *App) ConnectionsPollingActiveForTest() bool {
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	return a.connsActive
}
