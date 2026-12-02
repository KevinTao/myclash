// Package chains 管理独立链式代理节点配置（chains_config.yaml）及 YAML 注入操作。
//
// 链式代理通过 mihomo 的 dialer-proxy 串联多个跳点：流量按
// 本机 → Hops[0]（前置/入口）→ Hops[1]（中转）→ ... → Hops[N-1]（落地/出口）→ 目标
// 依次转发。每条链的中间跳点与出口跳点由原始节点深拷贝生成，不破坏原节点定义，
// 且独立落盘，订阅更新时不会丢失。
package chains

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// MinHops 是构成一条链式代理所需的最少跳点数（入口 + 出口）。
const MinHops = 2

// MaxHops 是单条链式代理允许的最大跳点数，避免误配过长链路导致超时。
const MaxHops = 8

// Chain 是一条可视化链式代理节点定义。
type Chain struct {
	// Name 是链式代理的展示名，同时作为最终出口节点在 mihomo 中的节点名。
	Name string `yaml:"name"`
	// Enabled 控制该链式代理是否注入运行时配置。
	Enabled bool `yaml:"enabled"`
	// Hops 是按流量转发顺序排列的跳点名称列表（至少 2 跳）。
	// Hops[0] 可为任意代理节点或策略组；Hops[1:] 必须是配置 proxies 中的具体节点。
	Hops []string `yaml:"hops"`
	// Groups 是要将该链式节点注入的策略组名称列表；为空时仍可在 GLOBAL 与规则中使用。
	Groups []string `yaml:"groups,omitempty"`
}

// Config 是独立的 chains_config.yaml 数据模型。
type Config struct {
	// Chains 是用户配置的链式代理节点列表。
	Chains []Chain `yaml:"chains,omitempty"`
}

// Default 返回空的链式代理配置。
func Default() Config { return Config{} }

// Empty 报告配置中是否没有任何链式代理定义。
func (c Config) Empty() bool { return len(c.Chains) == 0 }

// HasEnabled 报告配置中是否存在至少一条已启用的链式代理。
func (c Config) HasEnabled() bool {
	for _, ch := range c.Chains {
		if ch.Enabled {
			return true
		}
	}
	return false
}

// Normalize 清理链式代理字段的空白与重复项，不修改原配置。
func (c Config) Normalize() Config {
	out := Config{}
	seen := make(map[string]bool, len(c.Chains))
	for _, raw := range c.Chains {
		ch := NormalizeChain(raw)
		if ch.Name == "" || seen[ch.Name] {
			continue
		}
		seen[ch.Name] = true
		out.Chains = append(out.Chains, ch)
	}
	return out
}

// NormalizeChain 清理单条链式代理名称、跳点与目标策略组中的空白和重复策略组。
func NormalizeChain(ch Chain) Chain {
	out := Chain{
		Name:    strings.TrimSpace(ch.Name),
		Enabled: ch.Enabled,
	}
	for _, h := range ch.Hops {
		h = strings.TrimSpace(h)
		if h != "" {
			out.Hops = append(out.Hops, h)
		}
	}
	seenGroup := make(map[string]bool, len(ch.Groups))
	for _, g := range ch.Groups {
		g = strings.TrimSpace(g)
		if g == "" || seenGroup[g] {
			continue
		}
		seenGroup[g] = true
		out.Groups = append(out.Groups, g)
	}
	return out
}

// ValidateChain 校验单条链式代理的基本结构约束（名称、跳点数、无重复跳点、无自引用）。
func ValidateChain(ch Chain) error {
	ch = NormalizeChain(ch)
	if ch.Name == "" {
		return errors.New("链式节点名称不能为空")
	}
	if len(ch.Hops) < MinHops {
		return fmt.Errorf("至少需要 %d 个跳点才能构成链式代理", MinHops)
	}
	if len(ch.Hops) > MaxHops {
		return fmt.Errorf("单条链式代理最多支持 %d 个跳点", MaxHops)
	}
	seen := make(map[string]bool, len(ch.Hops))
	for _, h := range ch.Hops {
		if h == ch.Name {
			return fmt.Errorf("链式节点名称 %q 不能与跳点名称相同", ch.Name)
		}
		if seen[h] {
			return fmt.Errorf("链路中存在重复跳点 %q", h)
		}
		seen[h] = true
	}
	if slices.Contains(ch.Groups, ch.Hops[0]) {
		return fmt.Errorf("入口跳点 %q 不能同时作为注入目标策略组（会产生循环代理）", ch.Hops[0])
	}
	return nil
}

// Find 按名称查找链式代理，返回下标；不存在时返回 -1。
func (c Config) Find(name string) int {
	name = strings.TrimSpace(name)
	for i, ch := range c.Chains {
		if ch.Name == name {
			return i
		}
	}
	return -1
}

// Upsert 新增或更新一条链式代理；oldName 非空表示重命名/编辑已有条目。
func (c Config) Upsert(oldName string, ch Chain) (Config, error) {
	ch = NormalizeChain(ch)
	if err := ValidateChain(ch); err != nil {
		return c, err
	}
	out := c.Normalize()
	oldName = strings.TrimSpace(oldName)
	if oldName == "" {
		if out.Find(ch.Name) >= 0 {
			return c, fmt.Errorf("链式节点 %q 已存在", ch.Name)
		}
		out.Chains = append(out.Chains, ch)
		return out, nil
	}
	idx := out.Find(oldName)
	if idx < 0 {
		return c, fmt.Errorf("找不到链式节点 %q", oldName)
	}
	if other := out.Find(ch.Name); other >= 0 && other != idx {
		return c, fmt.Errorf("链式节点 %q 已存在", ch.Name)
	}
	out.Chains[idx] = ch
	return out, nil
}

// Delete 删除指定名称的链式代理。
func (c Config) Delete(name string) (Config, bool) {
	out := c.Normalize()
	idx := out.Find(name)
	if idx < 0 {
		return out, false
	}
	out.Chains = slices.Delete(out.Chains, idx, idx+1)
	return out, true
}

// SetEnabled 切换指定链式代理的启用状态。
func (c Config) SetEnabled(name string, enabled bool) (Config, bool) {
	out := c.Normalize()
	idx := out.Find(name)
	if idx < 0 {
		return out, false
	}
	out.Chains[idx].Enabled = enabled
	return out, true
}
