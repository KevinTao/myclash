package app

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
)

func TestUsageOf_ComputesFractionRemainingAndExpired(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	item := profiles.Item{Extra: map[string]string{
		"upload":   strconv.FormatInt(25*1024*1024*1024, 10),
		"download": strconv.FormatInt(75*1024*1024*1024, 10),
		"total":    strconv.FormatInt(200*1024*1024*1024, 10),
		"expire":   strconv.FormatInt(now.Add(-24*time.Hour).Unix(), 10),
	}}
	got := usageOf(item, now)
	if !got.HasQuota || math.Abs(got.Fraction-0.5) > 0.001 {
		t.Fatalf("配额比例 = HasQuota:%v Fraction:%v", got.HasQuota, got.Fraction)
	}
	if got.Remaining != "100.0 GiB" {
		t.Fatalf("剩余流量 = %q, want 100.0 GiB", got.Remaining)
	}
	if !got.Expired || got.ExpiringSoon {
		t.Fatalf("过期状态 = %+v", got)
	}
}

func TestParseUsageFromYAML_ExtractsInfoProxyNodes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 28, 1, 0, 0, 0, time.Local)
	raw := []byte(`
proxies:
  - { name: '剩余流量：139.18 GB', type: hysteria2, server: 1.1.1.1, port: 443 }
  - { name: '距离下次重置剩余：16 天', type: hysteria2, server: 1.1.1.1, port: 443 }
  - { name: '套餐到期：2026-12-13', type: hysteria2, server: 1.1.1.1, port: 443 }
  - { name: '🇭🇰 香港 01', type: trojan, server: 2.2.2.2, port: 443 }
`)
	base := ProfileUsage{Used: usagePlaceholder, Total: usagePlaceholder, Expire: usagePlaceholder}
	got := parseUsageFromYAML(raw, base, now)
	if !got.Has || got.HasQuota {
		t.Fatalf("状态 = %+v", got)
	}
	if got.Remaining != "139.18 GB" {
		t.Fatalf("剩余流量 = %q", got.Remaining)
	}
	if got.ResetDays != 16 {
		t.Fatalf("重置天数 = %d, want 16", got.ResetDays)
	}
	if got.Expire != "2026-12-13" || got.Expired {
		t.Fatalf("到期信息 = %+v", got)
	}
}
