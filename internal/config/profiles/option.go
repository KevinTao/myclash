package profiles

import (
	"fmt"
	"net/url"
	"strings"
)

// Option 是订阅的获取与更新偏好，字段名与 Clash Verge 的 PrfOption 对齐。
//
// 布尔指针用于区分「未设置」与「显式关闭」：未设置时按数据模型的默认值
// 解释（自动更新、Merge、Script 默认开启），显式 false 才关闭。
type Option struct {
	// UpdateInterval 是自动更新间隔，单位分钟；默认 1440，范围 1440～43200。
	UpdateInterval int `yaml:"update_interval,omitempty"`
	// UserAgent 是拉取订阅时使用的 UA；空表示使用默认值。
	UserAgent string `yaml:"user_agent,omitempty"`
	// Timeout 是单次拉取超时，单位秒；默认 30，范围 5～120。
	Timeout int `yaml:"timeout,omitempty"`
	// WithProxy 表示更新请求走系统代理。
	WithProxy bool `yaml:"with_proxy,omitempty"`
	// SelfProxy 表示更新请求走内核代理。
	SelfProxy bool `yaml:"self_proxy,omitempty"`
	// IgnoreCert 表示拉取时忽略证书错误。
	IgnoreCert bool `yaml:"ignore_cert,omitempty"`
	// AllowAutoUpdate 控制是否参与自动更新；nil 表示按来源默认。
	AllowAutoUpdate *bool `yaml:"allow_auto_update,omitempty"`
	// EnableMerge 控制配置级 Merge 是否启用；nil 表示文件存在即启用。
	EnableMerge *bool `yaml:"enable_merge,omitempty"`
	// EnableScript 控制配置级 Script 是否启用；nil 表示文件存在即启用。
	EnableScript *bool `yaml:"enable_script,omitempty"`
	// UseDNSOverride 控制本配置是否启用独立 DNS 覆写；nil 表示跟随全局（ST-19）。
	UseDNSOverride *bool `yaml:"use_dns_override,omitempty"`
}

// 订阅字段的边界与默认值。
const (
	MinUpdateInterval = 1440
	MaxUpdateInterval = 43200
	DefaultInterval   = 1440
	MinTimeout        = 5
	MaxTimeout        = 120
	DefaultTimeout    = 30
	MaxUserAgent      = 256
	MaxNameLength     = 128
)

// Bool 返回 v 的指针，便于给 Option 的布尔字段赋值。
func Bool(v bool) *bool { return &v }

// AutoUpdateEnabled 返回是否参与自动更新；未设置时默认开启。
func (o Option) AutoUpdateEnabled() bool {
	return o.AllowAutoUpdate == nil || *o.AllowAutoUpdate
}

// MergeEnabled 返回配置级 Merge 是否启用；未设置时默认启用。
func (o Option) MergeEnabled() bool {
	return o.EnableMerge == nil || *o.EnableMerge
}

// ScriptEnabled 返回配置级 Script 是否启用；未设置时默认启用。
func (o Option) ScriptEnabled() bool {
	return o.EnableScript == nil || *o.EnableScript
}

// Normalize 把缺失或越界的值收敛到可用范围。
//
// 越界值钳到边界而不是报错，保证旧数据与手写文件仍可加载；保存前必须再走
// Validate，避免把用户的非法输入静默改掉。
func (o *Option) Normalize() {
	if o.UpdateInterval == 0 {
		o.UpdateInterval = DefaultInterval
	}
	if o.UpdateInterval < MinUpdateInterval {
		o.UpdateInterval = MinUpdateInterval
	}
	if o.UpdateInterval > MaxUpdateInterval {
		o.UpdateInterval = MaxUpdateInterval
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Timeout < MinTimeout {
		o.Timeout = MinTimeout
	}
	if o.Timeout > MaxTimeout {
		o.Timeout = MaxTimeout
	}
	o.UserAgent = strings.TrimSpace(o.UserAgent)
}

// Validate 检查订阅字段是否可保存。
func (o Option) Validate() error {
	if o.UpdateInterval < MinUpdateInterval || o.UpdateInterval > MaxUpdateInterval {
		return fmt.Errorf("更新间隔必须在 %d～%d 分钟之间", MinUpdateInterval, MaxUpdateInterval)
	}
	if o.Timeout < MinTimeout || o.Timeout > MaxTimeout {
		return fmt.Errorf("超时必须在 %d～%d 秒之间", MinTimeout, MaxTimeout)
	}
	if len([]rune(o.UserAgent)) > MaxUserAgent {
		return fmt.Errorf("User-Agent 不能超过 %d 个字符", MaxUserAgent)
	}
	return nil
}

// ValidateURL 检查订阅地址是否为带主机名的 http(s) URL。
func ValidateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("地址无法解析: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("仅支持 http/https 地址")
	}
	if u.Host == "" {
		return fmt.Errorf("地址缺少主机名")
	}
	return nil
}
