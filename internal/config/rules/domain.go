package rules

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/rules/common"
	"golang.org/x/net/idna"
)

// 域名表单使用的匹配方式，前缀和仅子域名保存时会转换为内核类型。
const (
	DomainExact      = "DOMAIN"
	DomainSuffix     = "DOMAIN-SUFFIX"
	DomainKeyword    = "DOMAIN-KEYWORD"
	DomainPrefix     = "domain-prefix"
	DomainSubdomains = "domain-subdomains"
)

const directSubdomainPattern = `^[^.]+\.`

var (
	// ErrInvalidDomain 表示输入不是有效的主机名。
	ErrInvalidDomain = errors.New("invalid domain")
	// ErrInvalidDomainParent 表示用来限定前缀范围的域名无效。
	ErrInvalidDomainParent = errors.New("invalid parent domain")
	// ErrInvalidDomainFragment 表示前缀或关键字包含无效字符。
	ErrInvalidDomainFragment = errors.New("invalid domain fragment")
)

// DomainCondition 是可以用结构化表单编辑的域名匹配条件。
type DomainCondition struct {
	// Mode 是表单选中的域名匹配方式。
	Mode string
	// Value 是待匹配的域名、前缀或关键字。
	Value string
	// Parent 是域名前缀可选的范围限制。
	Parent string
	// DirectChildren 为真时仅匹配一级子域名。
	DirectChildren bool
}

// DomainConditionFromRule 只把可无损转换的已有规则回填到域名表单。
func DomainConditionFromRule(r Rule) (DomainCondition, bool) {
	switch r.Type {
	case DomainExact, DomainSuffix, DomainKeyword:
		return DomainCondition{Mode: r.Type, Value: r.Payload}, true
	case "DOMAIN-WILDCARD":
		before, after, _ := strings.Cut(r.Payload, "*")
		condition := DomainCondition{Mode: DomainPrefix, Value: before, Parent: strings.TrimPrefix(after, ".")}
		if before == "" {
			condition = DomainCondition{Mode: DomainSubdomains, Value: condition.Parent}
		}
		return exactDomainCondition(r, condition)
	case "DOMAIN-REGEX":
		if tail, ok := strings.CutPrefix(r.Payload, directSubdomainPattern); ok {
			if domain, ok := strings.CutSuffix(tail, "$"); ok {
				return exactDomainCondition(r, DomainCondition{
					Mode: DomainSubdomains, Value: strings.ReplaceAll(domain, `\.`, "."), DirectChildren: true,
				})
			}
		}
	}
	return DomainCondition{}, false
}

// exactDomainCondition 确认表单重新生成的条件与原表达式完全一致。
func exactDomainCondition(r Rule, condition DomainCondition) (DomainCondition, bool) {
	generated, err := condition.Rule(r.Proxy)
	if err != nil || generated.Type != r.Type || generated.Payload != r.Payload {
		return DomainCondition{}, false
	}
	return condition, true
}

// Rule 将域名条件转换为 mihomo 原生规则，校验插入表达式的字面值。
func (d DomainCondition) Rule(policy string) (Rule, error) {
	r := Rule{Type: d.Mode, Proxy: strings.TrimSpace(policy)}
	switch d.Mode {
	case DomainPrefix, DomainKeyword:
		value := strings.ToLower(strings.TrimSpace(d.Value))
		if !validDomainFragment(value) {
			return Rule{}, ErrInvalidDomainFragment
		}
		r.Payload = value
		if d.Mode == DomainPrefix {
			r.Type, r.Payload = "DOMAIN-WILDCARD", value+"*"
			if parent := strings.TrimSpace(d.Parent); parent != "" {
				domain, err := normalizeDomain(parent)
				if err != nil {
					return Rule{}, ErrInvalidDomainParent
				}
				r.Payload += "." + domain
			}
		}
	case DomainExact, DomainSuffix, DomainSubdomains:
		domain, err := normalizeDomain(d.Value)
		if err != nil {
			return Rule{}, err
		}
		r.Payload = domain
		if d.Mode == DomainSubdomains {
			if d.DirectChildren {
				r.Type = "DOMAIN-REGEX"
				r.Payload = directSubdomainPattern + regexp.QuoteMeta(domain) + "$"
			} else {
				r.Type, r.Payload = "DOMAIN-WILDCARD", "*."+domain
			}
		}
	default:
		return Rule{}, ErrInvalidDomain
	}
	return r, nil
}

// validDomainFragment 校验匹配前缀与关键字使用的字面字符。
func validDomainFragment(value string) bool {
	return len(value) > 0 && len(value) <= 253 && strings.ContainsFunc(value, func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
	}) && !strings.ContainsFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_')
	})
}

// normalizeDomain 校验域名并转换为内核可比较的 ASCII 主机名。
func normalizeDomain(value string) (string, error) {
	host, err := idna.Lookup.ToASCII(strings.TrimSpace(value))
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if err != nil || len(host) == 0 || len(host) > 253 {
		return "", ErrInvalidDomain
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", ErrInvalidDomain
		}
	}
	return host, nil
}

// DomainTestHost 提取测试输入中的主机名，忽略 URL 的端口、路径和查询参数。
func DomainTestHost(input string) (string, error) {
	input = strings.TrimSpace(input)
	if !strings.Contains(input, "://") {
		input = "//" + input
	}
	u, err := url.Parse(input)
	if err != nil {
		return "", ErrInvalidDomain
	}
	return normalizeDomain(u.Hostname())
}

// IsDomainRule 报告规则是否可以仅凭主机名测试。
func IsDomainRule(ruleType string) bool {
	switch ruleType {
	case DomainExact, DomainSuffix, DomainKeyword, "DOMAIN-WILDCARD", "DOMAIN-REGEX":
		return true
	}
	return false
}

// CompileDomainMatcher 构造与内核一致的域名匹配器，限制手写正则的预览耗时。
func CompileDomainMatcher(r Rule) (func(string) (bool, error), error) {
	typ, payload, target, _ := common.ParseRulePayload(FormatRule(r), true)
	var matcher C.Rule
	switch typ {
	case DomainExact:
		matcher = common.NewDomain(payload, target)
	case DomainSuffix:
		matcher = common.NewDomainSuffix(payload, target)
	case DomainKeyword:
		matcher = common.NewDomainKeyword(payload, target)
	case "DOMAIN-WILDCARD":
		wildcard, err := common.NewDomainWildcard(payload, target)
		if err != nil {
			return nil, err
		}
		matcher = wildcard
	case "DOMAIN-REGEX":
		re, err := regexp2.Compile(payload, regexp2.IgnoreCase)
		if err != nil {
			return nil, err
		}
		re.MatchTimeout = 30 * time.Millisecond
		return re.MatchString, nil
	default:
		return nil, ErrInvalidDomain
	}
	return func(host string) (bool, error) {
		matched, _ := matcher.Match(&C.Metadata{Host: host}, C.RuleMatchHelper{})
		return matched, nil
	}, nil
}
