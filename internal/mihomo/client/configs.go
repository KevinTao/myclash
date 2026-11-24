package client

import (
	"context"
	"net/http"
)

// Configs 是 GET /configs 中本应用关心的子集。
type Configs struct {
	// Mode 是当前代理模式：rule、global 或 direct。
	Mode string `json:"mode"`
	// MixedPort 是混合端口。
	MixedPort int `json:"mixed-port"`
	// Tun 是 TUN 的运行状态。
	Tun TunConfig `json:"tun"`
}

// TunConfig 是内核实际生效的 TUN 配置。
type TunConfig struct {
	// Enable 表示内核是否真的启用了 TUN。
	Enable bool `json:"enable"`
}

// Configs 读取内核当前运行配置。
//
// 进程内（embed）模式下 mihomo 仍允许 GET，所以它是「实际是否接管」的
// 唯一可信来源（FR-022）。
func (c *Client) Configs(ctx context.Context) (Configs, error) {
	var out Configs
	if err := c.do(ctx, http.MethodGet, "/configs", nil, &out); err != nil {
		return Configs{}, err
	}
	return out, nil
}

// UpdateGeo 触发内核更新 GeoIP/GeoSite/ASN 地理数据库（ST-15）。
func (c *Client) UpdateGeo(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/configs/geo", nil, nil)
}
