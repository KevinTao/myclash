package app

import (
	"fmt"
	"math"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/mihomo/client"
)

const maxClosedConnections = 500

// connSample 保存上一轮采样的连接收发总字节基线，用于 500ms 差分测速。
type connSample struct {
	down int64
	up   int64
}

// computeConnectionStats 计算全球唯一 4 张统计卡数值及预格式化文本。
func computeConnectionStats(
	raw client.ConnectionSnapshot,
	prevDown, prevUp int64,
	prevTime, now time.Time,
	hasPrev bool,
) ConnectionStats {
	var dlSpeed, ulSpeed int64
	if hasPrev {
		dt := now.Sub(prevTime).Seconds()
		dlSpeed = diffSpeed(raw.DownloadTotal, prevDown, dt)
		ulSpeed = diffSpeed(raw.UploadTotal, prevUp, dt)
	}
	return ConnectionStats{
		ActiveCount:       len(raw.Connections),
		DownloadSpeed:     dlSpeed,
		UploadSpeed:       ulSpeed,
		DownloadSpeedText: rateText(float64(dlSpeed)),
		UploadSpeedText:   rateText(float64(ulSpeed)),
		DownloadTotal:     raw.DownloadTotal,
		UploadTotal:       raw.UploadTotal,
		DownloadTotalText: formatBytes(raw.DownloadTotal),
		UploadTotalText:   formatBytes(raw.UploadTotal),
		Memory:            raw.Memory,
		MemoryText:        formatBytes(clampUint64ToInt64(raw.Memory)),
	}
}

// diffSpeed 根据前后累计字节与采样耗时计算非负实时速率（字节/秒）。
func diffSpeed(cur, prev int64, dt float64) int64 {
	if dt <= 0 {
		return 0
	}
	delta := cur - prev
	if delta <= 0 {
		return 0
	}
	return int64(float64(delta) / dt)
}

// buildActiveConnections 把内核原始连接快照映射为带预格式化与速率的视图模型。
func buildActiveConnections(
	raws []client.ConnectionRaw,
	prev map[string]connSample,
	dt float64,
	hasPrev bool,
	now time.Time,
	groups []GroupView,
) ([]ConnectionItem, map[string]connSample) {
	items := make([]ConnectionItem, 0, len(raws))
	nextPrev := make(map[string]connSample, len(raws))
	for _, r := range raws {
		var dlSpeed, ulSpeed int64
		if p, ok := prev[r.ID]; hasPrev && ok {
			dlSpeed = diffSpeed(r.Download, p.down, dt)
			ulSpeed = diffSpeed(r.Upload, p.up, dt)
		}
		nextPrev[r.ID] = connSample{down: r.Download, up: r.Upload}
		items = append(items, rawToConnectionItem(r, dlSpeed, ulSpeed, now, groups))
	}
	return items, nextPrev
}

// rawToConnectionItem 把单条 mihomo 原始连接转换为只读 ConnectionItem。
func rawToConnectionItem(
	r client.ConnectionRaw,
	dlSpeed, ulSpeed int64,
	now time.Time,
	groups []GroupView,
) ConnectionItem {
	meta := r.Metadata
	host := firstNonEmpty(meta.Host, meta.DestinationIP)
	chains := reverseChains(r.Chains)
	locate := pickLocateGroup(chains, groups)
	groupOut := firstOutbound(chains)
	return ConnectionItem{
		ID:                r.ID,
		Host:              host,
		Target:            formatHostPort(host, meta.DestinationPort),
		Type:              formatConnType(meta.Type, meta.Network),
		Network:           meta.Network,
		InboundType:       meta.Type,
		Rule:              r.Rule,
		RulePayload:       r.RulePayload,
		MatchedRuleText:   formatMatchedRule(r.Rule, r.RulePayload),
		RuleSnippetText:   buildAutoRuleSnippet(meta, groupOut),
		Chains:            chains,
		ChainsText:        strings.Join(chains, " → "),
		LocateGroup:       locate,
		Process:           meta.Process,
		ProcessPath:       meta.ProcessPath,
		Source:            formatHostPort(meta.SourceIP, meta.SourcePort),
		SourceIP:          meta.SourceIP,
		DestinationIP:     meta.DestinationIP,
		DestinationPort:   meta.DestinationPort,
		DownloadTotal:     r.Download,
		UploadTotal:       r.Upload,
		DownloadTotalText: formatBytes(r.Download),
		UploadTotalText:   formatBytes(r.Upload),
		DownloadSpeed:     dlSpeed,
		UploadSpeed:       ulSpeed,
		DownloadSpeedText: rateText(float64(dlSpeed)),
		UploadSpeedText:   rateText(float64(ulSpeed)),
		Start:             r.Start,
		ElapsedText:       formatConnElapsed(r.Start, now),
	}
}

// archiveMissingConnections 把本轮不再存在于内核的上一轮活动连接转入已关闭列表。
func archiveMissingConnections(
	prevActive, nextActive, prevClosed []ConnectionItem,
	closedAt time.Time,
) []ConnectionItem {
	alive := make(map[string]struct{}, len(nextActive))
	for _, item := range nextActive {
		alive[item.ID] = struct{}{}
	}
	fresh := make([]ConnectionItem, 0, len(prevActive))
	for _, old := range prevActive {
		if _, ok := alive[old.ID]; ok {
			continue
		}
		fresh = append(fresh, markItemClosed(old, closedAt))
	}
	return prependClosedItems(fresh, prevClosed)
}

// markItemClosed 返回清零实时速率并打上关闭时间戳的已关闭连接副本。
func markItemClosed(item ConnectionItem, closedAt time.Time) ConnectionItem {
	item.Closed = true
	item.ClosedAt = closedAt
	item.DownloadSpeed = 0
	item.UploadSpeed = 0
	item.DownloadSpeedText = rateText(0)
	item.UploadSpeedText = rateText(0)
	item.ElapsedText = formatConnElapsed(item.Start, closedAt)
	if len(item.Chains) > 0 {
		item.Chains = append([]string(nil), item.Chains...)
	}
	return item
}

// prependClosedItems 将新关闭连接置于最前并合并去重，上限严格限制为 500 条。
func prependClosedItems(fresh, existing []ConnectionItem) []ConnectionItem {
	if len(fresh) == 0 && len(existing) <= maxClosedConnections {
		return existing
	}
	seen := make(map[string]struct{}, len(fresh)+len(existing))
	out := make([]ConnectionItem, 0, min(len(fresh)+len(existing), maxClosedConnections))
	appendUnique := func(src []ConnectionItem) {
		for _, item := range src {
			if _, ok := seen[item.ID]; ok {
				continue
			}
			seen[item.ID] = struct{}{}
			out = append(out, item)
			if len(out) >= maxClosedConnections {
				return
			}
		}
	}
	appendUnique(fresh)
	if len(out) < maxClosedConnections {
		appendUnique(existing)
	}
	return out
}

// filterAndSortConnections 按关键词过滤并以确定性比较规则排序，绝不依赖内核无序返回。
func filterAndSortConnections(
	src []ConnectionItem, query, sortKey string, closed bool,
) []ConnectionItem {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]ConnectionItem, 0, len(src))
	for _, item := range src {
		if q == "" || matchConnectionQuery(item, q) {
			out = append(out, item)
		}
	}
	sortConnections(out, sortKey, closed)
	return out
}

// matchConnectionQuery 不区分大小写匹配连接主要观测字段。
func matchConnectionQuery(item ConnectionItem, q string) bool {
	fields := [...]string{
		item.Host,
		item.Target,
		item.DestinationIP,
		item.DestinationPort,
		item.Process,
		item.ProcessPath,
		item.Rule,
		item.RulePayload,
		item.MatchedRuleText,
		item.ChainsText,
		item.Source,
		item.InboundType,
		item.Network,
		item.Type,
	}
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

// sortConnections 按指定排序模式稳定排序，最终总能以 Start 与 ID 唯一打破平局。
func sortConnections(items []ConnectionItem, sortKey string, closed bool) {
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch sortKey {
		case ConnSortDlSpeed:
			if a.DownloadSpeed != b.DownloadSpeed {
				return a.DownloadSpeed > b.DownloadSpeed
			}
			if a.DownloadTotal != b.DownloadTotal {
				return a.DownloadTotal > b.DownloadTotal
			}
		case ConnSortUlSpeed:
			if a.UploadSpeed != b.UploadSpeed {
				return a.UploadSpeed > b.UploadSpeed
			}
			if a.UploadTotal != b.UploadTotal {
				return a.UploadTotal > b.UploadTotal
			}
		}
		return compareConnDefault(a, b, closed)
	})
}

// compareConnDefault 定义确定性兜底序：已关闭按 ClosedAt 降序，其次 Start 降序，再 ID 升序。
func compareConnDefault(a, b ConnectionItem, closed bool) bool {
	if closed && !a.ClosedAt.Equal(b.ClosedAt) {
		return a.ClosedAt.After(b.ClosedAt)
	}
	if !a.Start.Equal(b.Start) {
		return a.Start.After(b.Start)
	}
	return a.ID < b.ID
}

// reverseChains 把 mihomo 由内到外的链路倒序为从策略组到出口节点的可读链。
func reverseChains(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, len(raw))
	for i := range raw {
		out[i] = raw[len(raw)-1-i]
	}
	return out
}

// pickLocateGroup 从最外层链路寻找首个可跨页定位的非内置策略组。
func pickLocateGroup(chains []string, groups []GroupView) string {
	if len(groups) > 0 {
		set := make(map[string]struct{}, len(groups))
		for _, g := range groups {
			if !isBuiltinPolicy(g.Name) {
				set[g.Name] = struct{}{}
			}
		}
		for _, name := range chains {
			if _, ok := set[name]; ok {
				return name
			}
		}
	}
	for i, name := range chains {
		if !isBuiltinPolicy(name) && (i == 0 || len(chains) > 1 && i < len(chains)-1) {
			return name
		}
	}
	return ""
}

// isBuiltinPolicy 判断名称是否为 mihomo 内置固定出口策略。
func isBuiltinPolicy(name string) bool {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE":
		return true
	default:
		return false
	}
}

// firstOutbound 返回链路中最外层策略名称，空链时兜底返回 PROXY。
func firstOutbound(chains []string) string {
	if len(chains) > 0 && chains[0] != "" {
		return chains[0]
	}
	return "PROXY"
}

// buildAutoRuleSnippet 根据连接特征生成默认的一键 Clash 分流规则片段。
func buildAutoRuleSnippet(meta client.ConnectionMetadata, group string) string {
	if meta.Host != "" {
		return fmt.Sprintf("DOMAIN-SUFFIX,%s,%s", meta.Host, group)
	}
	if meta.DestinationIP != "" {
		if addr, err := netip.ParseAddr(meta.DestinationIP); err == nil {
			if addr.Is4() {
				return fmt.Sprintf("IP-CIDR,%s/32,%s,no-resolve", addr.String(), group)
			}
			return fmt.Sprintf("IP-CIDR6,%s/128,%s,no-resolve", addr.String(), group)
		}
	}
	if meta.Process != "" {
		return fmt.Sprintf("PROCESS-NAME,%s,%s", meta.Process, group)
	}
	return ""
}

// firstNonEmpty 在主值非空时返回主值，否则回退备用值。
func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// formatHostPort 按主机与端口拼装 addr:port 文本，缺端口时仅返回主机。
func formatHostPort(host, port string) string {
	if host == "" {
		return ""
	}
	if port == "" {
		return host
	}
	return host + ":" + port
}

// formatConnType 把入站类型与传输层协议合并为单行可读标签。
func formatConnType(inbound, network string) string {
	if inbound != "" && network != "" {
		return inbound + " · " + network
	}
	return firstNonEmpty(inbound, network)
}

// formatMatchedRule 把命中的规则类型与载荷拼装为列表展示文本。
func formatMatchedRule(rule, payload string) string {
	if payload == "" {
		return rule
	}
	if rule == "" {
		return payload
	}
	return rule + " · " + payload
}

// formatConnElapsed 将连接建立至指定时刻的经过时长格式化为简短文本。
func formatConnElapsed(start, end time.Time) string {
	if start.IsZero() {
		return "0s"
	}
	d := end.Sub(start)
	if d < 0 {
		d = 0
	}
	totalSec := int(d.Seconds())
	if totalSec < 60 {
		return fmt.Sprintf("%ds", totalSec)
	}
	if totalSec < 3600 {
		return fmt.Sprintf("%dm%ds", totalSec/60, totalSec%60)
	}
	return fmt.Sprintf("%dh%dm", totalSec/3600, (totalSec%3600)/60)
}

// removeConnByID 从切片中按连接 ID 移除首个匹配项，返回新切片、原条目与是否命中。
func removeConnByID(list []ConnectionItem, id string) ([]ConnectionItem, ConnectionItem, bool) {
	for i, item := range list {
		if item.ID == id {
			out := make([]ConnectionItem, 0, len(list)-1)
			out = append(out, list[:i]...)
			out = append(out, list[i+1:]...)
			return out, item, true
		}
	}
	return list, ConnectionItem{}, false
}

// removeArchivedByIDAndTime 在回滚失败关闭动作时仅移除同一关闭时间点的归档项。
func removeArchivedByIDAndTime(
	list []ConnectionItem, id string, closedAt time.Time,
) []ConnectionItem {
	for i, item := range list {
		if item.ID == id && item.ClosedAt.Equal(closedAt) {
			out := make([]ConnectionItem, 0, len(list)-1)
			out = append(out, list[:i]...)
			out = append(out, list[i+1:]...)
			return out
		}
	}
	return list
}

// hasConnID 报告切片中是否已经包含指定 ID 的连接记录。
func hasConnID(list []ConnectionItem, id string) bool {
	for _, item := range list {
		if item.ID == id {
			return true
		}
	}
	return false
}

// clampUint64ToInt64 将无符号字节计数值安全钳制至 math.MaxInt64 以内避免溢出转换。
func clampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}
