package client

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// RuleRaw 表示 GET /rules 返回的单条分流规则记录。
type RuleRaw struct {
	// Index 是内核返回的 0-based 规则顺序索引。
	Index int `json:"index"`
	// Type 是规则类型，如 GEOIP、RuleSet、DOMAIN-SUFFIX、Match。
	Type string `json:"type"`
	// Payload 是规则匹配参数或规则集名称。
	Payload string `json:"payload"`
	// Proxy 是命中的出站策略组或内置策略名。
	Proxy string `json:"proxy"`
	// Size 在 GEOIP/GEOSITE 规则上为词库条目数，其余规则上为 -1。
	Size int `json:"size"`
}

// RuleProviderRaw 表示 GET /providers/rules 返回的单个规则集元数据。
type RuleProviderRaw struct {
	// Behavior 为规则行为模式（domain、ipcidr、classical）。
	Behavior string `json:"behavior"`
	// Format 为底层格式（yaml、text、mrs）；Inline 类型可能为空串。
	Format string `json:"format"`
	// Name 为规则集名称。
	Name string `json:"name"`
	// RuleCount 为规则集中包含的条目数。
	RuleCount int `json:"ruleCount"`
	// Type 为 Provider 大类，通常为 Rule。
	Type string `json:"type"`
	// VehicleType 为更新载体类型：HTTP、File、Inline 或 Compatible。
	VehicleType string `json:"vehicleType"`
	// UpdatedAt 为最近更新时间；Inline/未更新时可能为零值时间。
	UpdatedAt time.Time `json:"updatedAt"`
}

// Rules 查询当前内核加载的全部生效分流规则列表。
func (c *Client) Rules(ctx context.Context) ([]RuleRaw, error) {
	var out struct {
		Rules []RuleRaw `json:"rules"`
	}
	if err := c.do(ctx, http.MethodGet, "/rules", nil, &out); err != nil {
		return nil, err
	}
	return out.Rules, nil
}

// RuleProviders 查询全部已注册规则集的运行元数据，键为规则集名称。
func (c *Client) RuleProviders(ctx context.Context) (map[string]RuleProviderRaw, error) {
	var out struct {
		Providers map[string]RuleProviderRaw `json:"providers"`
	}
	if err := c.do(ctx, http.MethodGet, "/providers/rules", nil, &out); err != nil {
		return nil, err
	}
	return out.Providers, nil
}

// UpdateRuleProvider 触发内核刷新指定名称的规则集。
func (c *Client) UpdateRuleProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodPut, "/providers/rules/"+url.PathEscape(name), nil, nil)
}
