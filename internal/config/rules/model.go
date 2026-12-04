// Package rules 定义自定义分流规则覆写层模型、规则解析/格式化与 YAML 操作。
package rules

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Position 表示新增规则在规则列表中的插入位置。
type Position string

// 支持的规则插入位置。
const (
	PositionPrepend Position = "prepend"
	PositionAppend  Position = "append"
)

// SupportedTypes 是可视化规则编辑器支持的 mihomo 规则类型列表。
var SupportedTypes = []string{
	"DOMAIN",
	"DOMAIN-SUFFIX",
	"DOMAIN-KEYWORD",
	"DOMAIN-REGEX",
	"DOMAIN-WILDCARD",
	"GEOSITE",
	"GEOIP",
	"IP-CIDR",
	"IP-CIDR6",
	"IP-ASN",
	"SRC-IP-CIDR",
	"DST-PORT",
	"SRC-PORT",
	"IN-PORT",
	"PROCESS-NAME",
	"PROCESS-PATH",
	"NETWORK",
	"UID",
	"RULE-SET",
	"SUB-RULE",
	"AND",
	"OR",
	"NOT",
	"MATCH",
}

// BuiltinPolicies 是 mihomo 内置的固定策略名列表。
var BuiltinPolicies = []string{
	"DIRECT",
	"REJECT",
	"REJECT-DROP",
	"PASS",
}

// noResolveTypes 记录支持 no-resolve 附加参数的规则类型。
var noResolveTypes = []string{
	"IP-CIDR",
	"IP-CIDR6",
	"GEOIP",
	"IP-ASN",
	"SRC-IP-CIDR",
	"RULE-SET",
}

// Rule 表示一条结构化的分流规则。
type Rule struct {
	// Type 是规则类型（如 DOMAIN-SUFFIX、IP-CIDR、MATCH）。
	Type string `yaml:"type"`
	// Payload 是匹配参数；MATCH 类型为空。
	Payload string `yaml:"payload,omitempty"`
	// Proxy 是目标策略组或内置策略名。
	Proxy string `yaml:"proxy"`
	// NoResolve 表示是否附加 no-resolve 标志。
	NoResolve bool `yaml:"no-resolve,omitempty"`
}

// Replacement 表示将原规则按原位置替换为新规则的记录。
type Replacement struct {
	// Match 是被替换原规则的规范化文本。
	Match string `yaml:"match"`
	// Rule 是替换后的新规则。
	Rule Rule `yaml:"rule"`
}

// Config 是独立自定义规则覆写层（rules_config.yaml）的完整数据。
type Config struct {
	// Prepend 是插入到规则列表最前方的自定义规则。
	Prepend []Rule `yaml:"prepend,omitempty"`
	// Append 是插入到 MATCH 之前（或列表末尾）的自定义规则。
	Append []Rule `yaml:"append,omitempty"`
	// Replaced 是针对基础配置规则的原位替换记录。
	Replaced []Replacement `yaml:"replaced,omitempty"`
	// Disabled 是被用户删除/屏蔽的基础配置规则（规范化文本）。
	Disabled []string `yaml:"disabled,omitempty"`
}

// Default 返回空的自定义规则配置。
func Default() Config { return Config{} }

// Empty 报告自定义规则配置是否没有任何生效条目。
func (c Config) Empty() bool {
	return len(c.Prepend) == 0 && len(c.Append) == 0 &&
		len(c.Replaced) == 0 && len(c.Disabled) == 0
}

// Normalize 清洗所有规则条目并去除空白项。
func (c Config) Normalize() Config {
	out := Config{
		Prepend:  normalizeRuleSlice(c.Prepend),
		Append:   normalizeRuleSlice(c.Append),
		Replaced: normalizeReplacements(c.Replaced),
		Disabled: normalizeDisabled(c.Disabled),
	}
	return out
}

// normalizeRuleSlice 归一化规则切片并过滤类型或策略为空的无效项。
func normalizeRuleSlice(src []Rule) []Rule {
	if len(src) == 0 {
		return nil
	}
	out := make([]Rule, 0, len(src))
	for _, r := range src {
		nr := NormalizeRuleStruct(r)
		if nr.Type == "" || nr.Proxy == "" {
			continue
		}
		out = append(out, nr)
	}
	return out
}

// normalizeReplacements 归一化替换记录并去除无效条目。
func normalizeReplacements(src []Replacement) []Replacement {
	if len(src) == 0 {
		return nil
	}
	out := make([]Replacement, 0, len(src))
	for _, rep := range src {
		match := NormalizeRaw(rep.Match)
		nr := NormalizeRuleStruct(rep.Rule)
		if match == "" || nr.Type == "" || nr.Proxy == "" {
			continue
		}
		out = append(out, Replacement{Match: match, Rule: nr})
	}
	return out
}

// normalizeDisabled 归一化并去重被屏蔽的规则列表。
func normalizeDisabled(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(src))
	out := make([]string, 0, len(src))
	for _, raw := range src {
		norm := NormalizeRaw(raw)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out
}

// NormalizeRuleStruct 清洗单条规则的空白与类型大小写。
func NormalizeRuleStruct(r Rule) Rule {
	r.Type = CanonicalType(r.Type)
	r.Payload = strings.TrimSpace(r.Payload)
	r.Proxy = strings.TrimSpace(r.Proxy)
	if !RequiresPayload(r.Type) {
		r.Payload = ""
	}
	if !SupportsNoResolve(r.Type) {
		r.NoResolve = false
	}
	return r
}

// canonicalTypeAliases 将 mihomo 运行时驼峰名或小写名映射为标准配置大写类型名。
var canonicalTypeAliases = map[string]string{
	"domain":         "DOMAIN",
	"domainsuffix":   "DOMAIN-SUFFIX",
	"domain-suffix":  "DOMAIN-SUFFIX",
	"domainkeyword":  "DOMAIN-KEYWORD",
	"domain-keyword": "DOMAIN-KEYWORD",
	"domainregex":    "DOMAIN-REGEX",
	"domain-regex":   "DOMAIN-REGEX",
	"domainwildcard": "DOMAIN-WILDCARD",
	"ruleset":        "RULE-SET",
	"rule-set":       "RULE-SET",
	"ipcidr":         "IP-CIDR",
	"ip-cidr":        "IP-CIDR",
	"ipcidr6":        "IP-CIDR6",
	"ip-cidr6":       "IP-CIDR6",
	"ipasn":          "IP-ASN",
	"ip-asn":         "IP-ASN",
	"srcipcidr":      "SRC-IP-CIDR",
	"src-ip-cidr":    "SRC-IP-CIDR",
	"dstport":        "DST-PORT",
	"dst-port":       "DST-PORT",
	"srcport":        "SRC-PORT",
	"src-port":       "SRC-PORT",
	"inport":         "IN-PORT",
	"in-port":        "IN-PORT",
	"processname":    "PROCESS-NAME",
	"process-name":   "PROCESS-NAME",
	"processpath":    "PROCESS-PATH",
	"process-path":   "PROCESS-PATH",
	"subrule":        "SUB-RULE",
	"sub-rule":       "SUB-RULE",
	"match":          "MATCH",
}

// CanonicalType 将 mihomo 运行时或用户输入的规则类型统一为配置格式大写名。
func CanonicalType(raw string) string {
	t := strings.TrimSpace(raw)
	if t == "" {
		return ""
	}
	if mapped, ok := canonicalTypeAliases[strings.ToLower(t)]; ok {
		return mapped
	}
	return strings.ToUpper(t)
}

// RequiresPayload 报告给定规则类型是否需要匹配参数（MATCH 无需参数）。
func RequiresPayload(ruleType string) bool {
	return CanonicalType(ruleType) != "MATCH"
}

// SupportsNoResolve 报告给定规则类型是否支持 no-resolve 附加标志。
func SupportsNoResolve(ruleType string) bool {
	return slices.Contains(noResolveTypes, CanonicalType(ruleType))
}

// ValidateRule 校验单条结构化规则的必填字段是否完整合法。
func ValidateRule(r Rule) error {
	r = NormalizeRuleStruct(r)
	if r.Type == "" {
		return errors.New("规则类型不能为空")
	}
	if RequiresPayload(r.Type) && r.Payload == "" {
		return fmt.Errorf("%s 规则必须填写匹配内容", r.Type)
	}
	if r.Proxy == "" {
		return errors.New("目标策略不能为空")
	}
	return nil
}

// FormatRule 将结构化规则格式化为 Clash/mihomo 配置中的单行规则文本。
func FormatRule(r Rule) string {
	r = NormalizeRuleStruct(r)
	if !RequiresPayload(r.Type) {
		return r.Type + "," + r.Proxy
	}
	parts := []string{r.Type, r.Payload, r.Proxy}
	if r.NoResolve {
		parts = append(parts, "no-resolve")
	}
	return strings.Join(parts, ",")
}

// ParseRule 将 Clash/mihomo 规则文本解析为结构化 Rule。
func ParseRule(raw string) (Rule, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Rule{}, errors.New("规则内容为空")
	}
	head, rest, _ := strings.Cut(trimmed, ",")
	ruleType := CanonicalType(head)
	// Mihomo 将 DOMAIN-REGEX 的最后一段当作策略，正则本身可以包含逗号。
	if ruleType == "DOMAIN-REGEX" {
		at := strings.LastIndexByte(rest, ',')
		if at < 0 {
			return Rule{}, fmt.Errorf("规则缺少目标策略：%s", trimmed)
		}
		return NormalizeRuleStruct(Rule{Type: ruleType, Payload: rest[:at], Proxy: rest[at+1:]}), nil
	}
	var parts []string
	if IsDomainRule(ruleType) {
		parts = strings.Split(trimmed, ",")
	} else {
		parts = splitRuleParts(trimmed)
	}
	if len(parts) < 2 {
		return Rule{}, fmt.Errorf("无法解析规则：%s", trimmed)
	}
	if !RequiresPayload(ruleType) {
		return NormalizeRuleStruct(Rule{Type: ruleType, Proxy: parts[1]}), nil
	}
	if len(parts) < 3 {
		return Rule{}, fmt.Errorf("规则缺少目标策略：%s", trimmed)
	}
	r := Rule{
		Type:    ruleType,
		Payload: parts[1],
		Proxy:   parts[2],
	}
	for _, extra := range parts[3:] {
		if strings.EqualFold(extra, "no-resolve") {
			r.NoResolve = true
		}
	}
	return NormalizeRuleStruct(r), nil
}

// NormalizeRaw 将任意原始规则文本规范化，用于可靠比对与去重。
func NormalizeRaw(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if parsed, err := ParseRule(trimmed); err == nil {
		return FormatRule(parsed)
	}
	return trimmed
}

// SameRule 比较两条规则文本是否指向同一条规则（忽略类型别名、空白与 no-resolve 差异）。
func SameRule(a, b string) bool {
	pa, errA := ParseRule(a)
	pb, errB := ParseRule(b)
	if errA == nil && errB == nil {
		if pa.Type != pb.Type || !strings.EqualFold(pa.Proxy, pb.Proxy) {
			return false
		}
		if pa.Type == "DOMAIN-REGEX" {
			// 正则转义（如 \d 与 \D）和内嵌区分大小写选项会改变匹配语义。
			return pa.Payload == pb.Payload
		}
		return strings.EqualFold(pa.Payload, pb.Payload)
	}
	na, nb := NormalizeRaw(a), NormalizeRaw(b)
	if na == "" || nb == "" {
		return false
	}
	return strings.EqualFold(na, nb)
}

// splitRuleParts 按逗号切分规则文本，保留括号嵌套表达式（AND/OR/NOT）内部逗号。
func splitRuleParts(raw string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(raw[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(raw[start:]))
	return parts
}
