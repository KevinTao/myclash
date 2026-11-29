package app

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/profiles"
)

var (
	reRemainingTraffic = regexp.MustCompile(
		`(?i)(?:剩余流量|流量剩余|remaining)\s*[:：]\s*([0-9]+(?:\.[0-9]+)?\s*[KMGT]?i?B)`,
	)
	reExpireDate = regexp.MustCompile(
		`(?i)(?:套餐到期|到期时间|过期时间|expire)\s*[:：]\s*(\d{4}[-/.]\d{1,2}[-/.]\d{1,2})`,
	)
	reResetDays = regexp.MustCompile(
		`(?:距离下次重置剩余|下次重置|重置剩余)\s*[:：]?\s*(\d+)\s*天`,
	)
)

// mergeUsageFallback 在 HTTP Subscription-Userinfo 缺失部分字段时，从配置
// YAML 顶部的信息伪节点名里兜底提取剩余流量、重置天数与到期日期。
func mergeUsageFallback(
	dir string, it profiles.Item, u ProfileUsage, now time.Time,
) ProfileUsage {
	if dir == "" || (u.HasQuota && u.Expire != usagePlaceholder && u.ResetDays > 0) {
		return u
	}
	body, err := profiles.ReadItemBody(dir, it)
	if err != nil || len(body) == 0 {
		return u
	}
	return parseUsageFromYAML(body, u, now)
}

// parseUsageFromYAML 扫描 YAML 前 10 条 proxies 名称并补齐缺失的订阅信息。
func parseUsageFromYAML(body []byte, u ProfileUsage, now time.Time) ProfileUsage {
	var doc struct {
		Proxies []struct {
			Name string `yaml:"name"`
		} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return u
	}
	limit := min(len(doc.Proxies), 10)
	for i := 0; i < limit; i++ {
		parseUsageFromProxyName(doc.Proxies[i].Name, &u, now)
	}
	return u
}

// parseUsageFromProxyName 从单条伪节点名里尝试提取剩余流量、到期或重置天数。
func parseUsageFromProxyName(name string, u *ProfileUsage, now time.Time) {
	if !u.HasQuota && u.Remaining == "" {
		if m := reRemainingTraffic.FindStringSubmatch(name); len(m) == 2 {
			u.Remaining = strings.TrimSpace(m[1])
			u.Has = true
		}
	}
	if u.Expire == usagePlaceholder {
		if m := reExpireDate.FindStringSubmatch(name); len(m) == 2 {
			if t, ok := parseFallbackDate(m[1]); ok {
				applyExpireTime(u, t, now)
			}
		}
	}
	if u.ResetDays == 0 {
		if m := reResetDays.FindStringSubmatch(name); len(m) == 2 {
			if days, err := strconv.Atoi(m[1]); err == nil && days > 0 {
				u.ResetDays = days
				u.Has = true
			}
		}
	}
}

// parseFallbackDate 解析 YYYY-MM-DD / YYYY/MM/DD / YYYY.MM.DD 为本地日期末尾时刻。
func parseFallbackDate(raw string) (time.Time, bool) {
	norm := strings.NewReplacer("/", "-", ".", "-").Replace(strings.TrimSpace(raw))
	t, err := time.ParseInLocation("2006-1-2", norm, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t.Add(24*time.Hour - time.Second), true
}
