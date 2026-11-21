package uistate

import (
	"encoding/json"
	"time"
)

// 运行模式偏好的合法取值，与 Snapshot.System.Mode 保持一致。
const (
	SystemModeEmbedded = "embedded"
	SystemModeService  = "service"

	// MaxFailureRecords 是持久化失败项的上限（spec Assumptions）。
	MaxFailureRecords = 50
)

// 失败项的类别与可执行动作取值（data-model §6）。
const (
	FailureKindCore    = "core"
	FailureKindService = "service"
	FailureKindTun     = "tun"
	FailureKindGuard   = "guard"
	FailureKindNetwork = "network"

	FailureActionRetryService  = "retryService"
	FailureActionRetryTun      = "retryTun"
	FailureActionRestartCore   = "restartCore"
	FailureActionReenableGuard = "reenableGuard"
)

// FailureRecord 是跨重启保留的待处理失败项。
//
// 它只保存已本地化的可读原因与脱敏细节；不含配置正文、订阅地址或密钥。
type FailureRecord struct {
	// ID 是稳定标识（如 core:start、tun:enable），用于去重。
	ID string `json:"id"`
	// Kind 取 core、service、tun、guard 或 network。
	Kind string `json:"kind"`
	// Message 是已本地化、可直接展示的原因。
	Message string `json:"message"`
	// Detail 是脱敏技术细节，可为空。
	Detail string `json:"detail,omitempty"`
	// At 是最近一次发生时间。
	At time.Time `json:"at"`
	// Action 是建议动作：retryService、retryTun、restartCore 或 reenableGuard。
	Action string `json:"action,omitempty"`
	// Resolved 表示问题已解决；已解决项在下次启动时清理。
	Resolved bool `json:"resolved,omitempty"`
}

// SystemState 是 ui_state.json 的 system 段：模式偏好、迁移指纹与失败项。
//
// 未知字段原样保留，保证跨版本与外部修改不丢数据。
type SystemState struct {
	// Mode 是运行模式偏好，取 embedded 或 service。
	Mode string `json:"mode"`
	// MigrationAck 是「不再提示」的指纹；空表示未确认。
	MigrationAck string `json:"migrationAck"`
	// ServiceVersionSeen 是最近一次成功握手的服务版本。
	ServiceVersionSeen string `json:"serviceVersionSeen"`
	// GuardStopped 表示守卫是否因连续失败而停止。
	GuardStopped bool `json:"guardStopped"`
	// Failures 是未清理的失败项，最多 50 条。
	Failures []FailureRecord `json:"failures"`
	// Unknown 保存 system 段内来自未来版本或外部修改的字段。
	Unknown map[string]json.RawMessage `json:"-"`
}

// DefaultSystem 返回默认系统段：进程内模式、无指纹、无失败项。
func DefaultSystem() SystemState {
	return SystemState{Mode: SystemModeEmbedded}
}

// ValidSystemMode 报告 mode 是否为合法的运行模式偏好。
func ValidSystemMode(mode string) bool {
	return mode == SystemModeEmbedded || mode == SystemModeService
}

// Normalize 校验枚举、清理非法失败项，并深拷贝未知键。
func (s SystemState) Normalize() SystemState {
	mode := s.Mode
	if !ValidSystemMode(mode) {
		mode = SystemModeEmbedded
	}
	return SystemState{
		Mode:               mode,
		MigrationAck:       s.MigrationAck,
		ServiceVersionSeen: s.ServiceVersionSeen,
		GuardStopped:       s.GuardStopped,
		Failures:           normalizeFailures(s.Failures),
		Unknown:            cloneRawMap(s.Unknown),
	}
}

// normalizeFailures 丢弃缺少标识或类别的条目，并只保留最新的上限条。
//
// 顺序保持稳定：从上一次记录里保留 ID 非空且类别合法的项，再截取尾部
// （越靠后越新）并保持原有相对顺序。
func normalizeFailures(in []FailureRecord) []FailureRecord {
	out := make([]FailureRecord, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, f := range in {
		if f.ID == "" || f.Kind == "" || seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		out = append(out, f)
	}
	if len(out) > MaxFailureRecords {
		out = out[len(out)-MaxFailureRecords:]
	}
	return out
}

// UnmarshalJSON 解析已知字段，并把 system 段内的未知字段收进 Unknown。
//
// 单个字段坏值不影响其它字段：非法 JSON 的那一项按缺省处理，避免一份
// 被外部改坏的文件让整个界面状态回退。
func (s *SystemState) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		return nil
	}
	known := map[string]any{
		"mode":               &s.Mode,
		"migrationAck":       &s.MigrationAck,
		"serviceVersionSeen": &s.ServiceVersionSeen,
		"guardStopped":       &s.GuardStopped,
		"failures":           &s.Failures,
	}
	for key, dst := range known {
		value, ok := raw[key]
		if !ok {
			continue
		}
		// 坏值忽略：保留该字段的缺省值，不中断整体解析。
		_ = json.Unmarshal(value, dst)
		delete(raw, key)
	}
	if len(raw) > 0 {
		s.Unknown = make(map[string]json.RawMessage, len(raw))
		for key, value := range raw {
			s.Unknown[key] = append([]byte(nil), value...)
		}
	}
	return nil
}

// MarshalJSON 写回已知字段，并附加保留下来的段内未知字段。
func (s SystemState) MarshalJSON() ([]byte, error) {
	out := make(map[string]json.RawMessage, len(s.Unknown)+5)
	for key, value := range s.Unknown {
		out[key] = value
	}
	failures := s.Failures
	if failures == nil {
		failures = []FailureRecord{}
	}
	for key, value := range map[string]any{
		"mode":               s.Mode,
		"migrationAck":       s.MigrationAck,
		"serviceVersionSeen": s.ServiceVersionSeen,
		"guardStopped":       s.GuardStopped,
		"failures":           failures,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		out[key] = encoded
	}
	return json.Marshal(out)
}
