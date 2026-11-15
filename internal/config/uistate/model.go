// Package uistate 读写连接表列偏好与界面持久状态（ui_state.json）。
//
// 所有持久化均保留文件中的未知 JSON 字段，并在配置损坏或全隐藏时
// 自动回退到合法默认状态，确保跨版本与异常场景下数据不丢失。
package uistate

import "encoding/json"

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

// State 是 ui_state.json 的完整内存模型，同时保留未识别的顶层扩展键。
type State struct {
	// Connections 保存连接表格相关偏好。
	Connections ConnectionsState `json:"connections"`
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
		Unknown: cloneRawMap(s.Unknown),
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
