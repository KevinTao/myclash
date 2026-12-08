// Package uistate 读写连接表列偏好与界面持久状态（ui_state.json）。
//
// 所有持久化均保留文件中的未知 JSON 字段，并在配置损坏或全隐藏时
// 自动回退到合法默认状态，确保跨版本与异常场景下数据不丢失。
package uistate

import (
	"encoding/json"
	"slices"
)

// 连接表 13 个支持列与默认排序键值常量。
const (
	ColHost    = "host"
	ColType    = "type"
	ColRule    = "rule"
	ColChains  = "chains"
	ColProcess = "process"
	ColSrc     = "src"
	ColDst     = "dst"
	ColDstPort = "dstPort"
	ColDlSpeed = "dlSpeed"
	ColUlSpeed = "ulSpeed"
	ColDlTotal = "dlTotal"
	ColUlTotal = "ulTotal"
	ColTime    = "time"

	SortDefault = "default"
	SortDlSpeed = "dlSpeed"
	SortUlSpeed = "ulSpeed"
)

// ColumnPref 描述单列的标识与可见状态。
type ColumnPref struct {
	// ID 是列的唯一标识，取值限定在 13 个内置列常量中。
	ID string `json:"id"`
	// Visible 控制该列是否在连接表渲染展示。
	Visible bool `json:"visible"`
}

// ConnectionsState 保存连接页面的列顺序、显隐开关与排序方式。
type ConnectionsState struct {
	// Columns 按展示先后顺序保存连接列偏好。
	Columns []ColumnPref `json:"columns"`
	// Sort 取 default、dlSpeed 或 ulSpeed。
	Sort string `json:"sort"`
}

// 代理页视图偏好的合法取值。与 Snapshot.Proxies.Prefs 保持一致。
const (
	ProxySortDefault = "default"
	ProxySortDelay   = "delay"
	ProxySortName    = "name"
	ProxySortRegion  = "region"

	ProxyDensityDetailed = "detailed"
	ProxyDensityCompact  = "compact"

	ProxyFilterAll       = "all"
	ProxyFilterAvailable = "available"
	ProxyFilterUntested  = "untested"
	ProxyFilterAttention = "attention"
	ProxyFilterFavorite  = "favorite"

	ProxyScopeGroup = "group"
	ProxyScopeAll   = "all"
)

// ProxiesState 保存代理页的活动组、排序、密度、筛选与搜索作用域。
//
// 搜索词与地区筛选不持久化：重启后回到完整列表，避免出现「空页面」。
// 未识别的段内字段原样保留，跨版本不丢数据。
type ProxiesState struct {
	// ActiveGroup 是上次浏览的策略组名；空表示回退第一个组。
	ActiveGroup string `json:"activeGroup"`
	// Sort 取 default、delay、name 或 region。
	Sort string `json:"sort"`
	// Density 取 detailed 或 compact。
	Density string `json:"density"`
	// Filter 取 all、available、untested、attention 或 favorite。
	Filter string `json:"filter"`
	// Scope 取 group 或 all。
	Scope string `json:"scope"`
	// Favorites 保存用户收藏的内核节点名。
	Favorites []string `json:"favorites,omitempty"`
	// Unknown 保存来自未来版本或外部修改的 proxies 段内字段。
	Unknown map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON 解析已知偏好，并把 proxies 段内的未知字段收进 Unknown。
func (p *ProxiesState) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		return nil
	}
	for key, dst := range map[string]*string{
		"activeGroup": &p.ActiveGroup,
		"sort":        &p.Sort,
		"density":     &p.Density,
		"filter":      &p.Filter,
		"scope":       &p.Scope,
	} {
		value, ok := raw[key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(value, dst); err != nil {
			return err
		}
		delete(raw, key)
	}
	if value, ok := raw["favorites"]; ok {
		if err := json.Unmarshal(value, &p.Favorites); err != nil {
			return err
		}
		delete(raw, "favorites")
	}
	if len(raw) > 0 {
		p.Unknown = make(map[string]json.RawMessage, len(raw))
		for key, value := range raw {
			p.Unknown[key] = append([]byte(nil), value...)
		}
	}
	return nil
}

// MarshalJSON 写回已知偏好，并附加保留下来的段内未知字段。
func (p ProxiesState) MarshalJSON() ([]byte, error) {
	out := make(map[string]json.RawMessage, len(p.Unknown)+6)
	for key, value := range p.Unknown {
		out[key] = value
	}
	for key, value := range map[string]string{
		"activeGroup": p.ActiveGroup,
		"sort":        p.Sort,
		"density":     p.Density,
		"filter":      p.Filter,
		"scope":       p.Scope,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		out[key] = encoded
	}
	if len(p.Favorites) > 0 {
		encoded, err := json.Marshal(p.Favorites)
		if err != nil {
			return nil, err
		}
		out["favorites"] = encoded
	}
	return json.Marshal(out)
}

// DefaultProxies 返回代理页的默认视图偏好：详细密度、默认排序、全部成员、
// 本组搜索作用域、活动组留空。
func DefaultProxies() ProxiesState {
	return ProxiesState{
		Sort:    ProxySortDefault,
		Density: ProxyDensityDetailed,
		Filter:  ProxyFilterAll,
		Scope:   ProxyScopeGroup,
	}
}

// Normalize 校验枚举值，非法值回退默认；未知段内字段深拷贝保留。
func (p ProxiesState) Normalize() ProxiesState {
	out := ProxiesState{
		ActiveGroup: p.ActiveGroup,
		Sort:        normalizeProxySort(p.Sort),
		Density:     normalizeProxyDensity(p.Density),
		Filter:      normalizeProxyFilter(p.Filter),
		Scope:       normalizeProxyScope(p.Scope),
		Favorites:   slices.Clone(p.Favorites),
		Unknown:     cloneRawMap(p.Unknown),
	}
	return out
}

// ResolveActiveGroup 在已知组名清单下解析活动组：名称仍在清单中时原样
// 返回，否则回退清单里的首个组；清单为空时返回空串，保留「尚未加载配置」
// 的形态。
//
// 回退只发生在内存里，不写回 ui_state.json：用户的原始选择原样保留，
// 组在下次配置中重新出现时仍能恢复。
func ResolveActiveGroup(active string, groups []string) string {
	if active != "" {
		for _, name := range groups {
			if name == active {
				return active
			}
		}
	}
	if len(groups) > 0 {
		return groups[0]
	}
	return ""
}

// ValidProxySort 报告 sort 是否为合法的代理排序模式。
func ValidProxySort(sort string) bool {
	switch sort {
	case ProxySortDefault, ProxySortDelay, ProxySortName, ProxySortRegion:
		return true
	}
	return false
}

// ValidProxyDensity 报告 density 是否为合法的卡片密度。
func ValidProxyDensity(density string) bool {
	return density == ProxyDensityDetailed || density == ProxyDensityCompact
}

// ValidProxyFilter 报告 filter 是否为合法的成员筛选条件。
func ValidProxyFilter(filter string) bool {
	switch filter {
	case ProxyFilterAll, ProxyFilterAvailable, ProxyFilterUntested, ProxyFilterAttention, ProxyFilterFavorite:
		return true
	}
	return false
}

// ValidProxyScope 报告 scope 是否为合法的搜索作用域。
func ValidProxyScope(scope string) bool {
	return scope == ProxyScopeGroup || scope == ProxyScopeAll
}

// normalizeProxySort 将未知排序模式回落为 default。
func normalizeProxySort(sort string) string {
	if ValidProxySort(sort) {
		return sort
	}
	return ProxySortDefault
}

// normalizeProxyDensity 将未知密度回落为 detailed。
func normalizeProxyDensity(density string) string {
	if ValidProxyDensity(density) {
		return density
	}
	return ProxyDensityDetailed
}

// normalizeProxyFilter 将未知筛选条件回落为 all。
func normalizeProxyFilter(filter string) string {
	if ValidProxyFilter(filter) {
		return filter
	}
	return ProxyFilterAll
}

// normalizeProxyScope 将未知搜索作用域回落为 group。
func normalizeProxyScope(scope string) string {
	if ValidProxyScope(scope) {
		return scope
	}
	return ProxyScopeGroup
}

// State 是 ui_state.json 的完整内存模型，同时保留未识别的顶层扩展键。
type State struct {
	// Connections 保存连接表格相关偏好。
	Connections ConnectionsState `json:"connections"`
	// Proxies 保存代理页视图偏好。
	Proxies ProxiesState `json:"proxies"`
	// System 保存运行模式偏好、迁移指纹与待处理失败项。
	System SystemState `json:"system"`
	// Settings 保存上次访问路由与上次打开的设置分组。
	Settings SettingsState `json:"settings"`
	// Unlock 保存站点检测页的自定义站点与首页固定站点。
	Unlock UnlockState `json:"unlock"`
	// Unknown 保存来自未来版本或外部修改的顶层 JSON 字段。
	Unknown map[string]json.RawMessage `json:"-"`
}

// defaultColumnOrder 按默认展示先后排列全部 13 列，其中前 7 列默认可见。
var defaultColumnOrder = []ColumnPref{
	{ID: ColHost, Visible: true},
	{ID: ColProcess, Visible: true},
	{ID: ColRule, Visible: true},
	{ID: ColChains, Visible: true},
	{ID: ColDlSpeed, Visible: true},
	{ID: ColUlSpeed, Visible: true},
	{ID: ColTime, Visible: true},
	{ID: ColType, Visible: false},
	{ID: ColSrc, Visible: false},
	{ID: ColDst, Visible: false},
	{ID: ColDstPort, Visible: false},
	{ID: ColDlTotal, Visible: false},
	{ID: ColUlTotal, Visible: false},
}

// Default 返回合法的初始界面偏好：默认 7 列可见、按默认顺序排列。
func Default() State {
	cols := make([]ColumnPref, len(defaultColumnOrder))
	copy(cols, defaultColumnOrder)
	return State{
		Connections: ConnectionsState{
			Columns: cols,
			Sort:    SortDefault,
		},
		Proxies:  DefaultProxies(),
		System:   DefaultSystem(),
		Settings: DefaultSettings(),
		Unlock:   DefaultUnlock(),
	}
}

// ValidColumn 报告 id 是否属于 13 个已知连接列。
func ValidColumn(id string) bool {
	for _, col := range defaultColumnOrder {
		if col.ID == id {
			return true
		}
	}
	return false
}

// ValidSort 报告 sort 是否为合法的连接排序模式。
func ValidSort(sort string) bool {
	return sort == SortDefault || sort == SortDlSpeed || sort == SortUlSpeed
}

// Normalize 清洗列配置与排序值，并执行防全隐藏兜底。
//
// 规则：
//  1. 过滤未知或重复列 ID，保留首次出现的合法顺序；
//  2. 把默认清单里缺失的新列按默认可见性追加到末尾；
//  3. 若全部列均为 false，强制第一列置为 true（至少保留 1 列可见）；
//  4. 无效排序值回退 default，并深拷贝未知键映射避免外部修改别名冲突。
func (s State) Normalize() State {
	out := State{
		Connections: ConnectionsState{
			Columns: normalizeColumns(s.Connections.Columns),
			Sort:    normalizeSort(s.Connections.Sort),
		},
		Proxies:  s.Proxies.Normalize(),
		System:   s.System.Normalize(),
		Settings: s.Settings.Normalize(),
		Unlock:   s.Unlock.Normalize(),
		Unknown:  cloneRawMap(s.Unknown),
	}
	return out
}

// normalizeColumns 执行列去重、补齐新列与全隐藏强制恢复第 1 列可见。
func normalizeColumns(in []ColumnPref) []ColumnPref {
	seen := make(map[string]bool, len(defaultColumnOrder))
	cols := make([]ColumnPref, 0, len(defaultColumnOrder))
	for _, col := range in {
		if !ValidColumn(col.ID) || seen[col.ID] {
			continue
		}
		seen[col.ID] = true
		cols = append(cols, col)
	}
	for _, def := range defaultColumnOrder {
		if !seen[def.ID] {
			cols = append(cols, def)
		}
	}
	ensureOneVisible(cols)
	return cols
}

// ensureOneVisible 在全部列被隐藏时把第一列恢复为可见。
func ensureOneVisible(cols []ColumnPref) {
	if VisibleCount(cols) == 0 && len(cols) > 0 {
		cols[0].Visible = true
	}
}

// normalizeSort 将未知排序模式回落为 default。
func normalizeSort(sort string) string {
	if ValidSort(sort) {
		return sort
	}
	return SortDefault
}

// cloneRawMap 复制顶层未知 JSON 映射，避免调用方修改原映射。
func cloneRawMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		dst[k] = append([]byte(nil), v...)
	}
	return dst
}

// VisibleCount 统计当前可见列总数。
func VisibleCount(cols []ColumnPref) int {
	n := 0
	for _, col := range cols {
		if col.Visible {
			n++
		}
	}
	return n
}

// MoveColumn 将下标 idx 的列移动 delta 步（通常为 -1 或 +1），返回新切片。
func MoveColumn(cols []ColumnPref, idx, delta int) []ColumnPref {
	out := make([]ColumnPref, len(cols))
	copy(out, cols)
	target := idx + delta
	if idx < 0 || idx >= len(out) || target < 0 || target >= len(out) || idx == target {
		return out
	}
	out[idx], out[target] = out[target], out[idx]
	return out
}
