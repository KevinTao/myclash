package main

import (
	"time"

	"github.com/myclash/myclash/internal/app"
)

// sampleObservability 填充连接、规则与日志三个运行态观测页的预览示例数据。
func sampleObservability(snap *app.Snapshot) {
	sampleConnections(snap)
	sampleRules(snap)
	sampleLogs(snap)
}

// sampleConnections 填充汇总统计卡与活动连接列表行。
func sampleConnections(snap *app.Snapshot) {
	now := time.Date(2026, 11, 15, 15, 0, 0, 0, time.Local)
	snap.Conns.View = app.ConnViewActive
	snap.Conns.Sort = app.ConnSortDefault
	snap.Conns.ActiveTotal = 18
	snap.Conns.ClosedTotal = 42
	snap.Conns.Stats = app.ConnectionStats{
		ActiveCount:       18,
		DownloadSpeed:     9028239,
		UploadSpeed:       1300234,
		DownloadSpeedText: "8.61 MB/s",
		UploadSpeedText:   "1.24 MB/s",
		Memory:            50541363,
		MemoryText:        "48.2 MB",
	}
	snap.Conns.Rows = []app.ConnectionItem{
		{
			ID: "c1", Host: "api.github.com", Target: "api.github.com:443",
			Type: "HTTPS · tcp", Process: "git", Rule: "DOMAIN-SUFFIX", RulePayload: "github.com",
			MatchedRuleText: "DOMAIN-SUFFIX · github.com",
			Chains:          []string{"🚀 节点选择", "🇭🇰 香港 01 · IPLC"}, ChainsText: "🚀 节点选择 → 🇭🇰 香港 01 · IPLC",
			LocateGroup: "🚀 节点选择", DownloadSpeedText: "4.20 MB/s", UploadSpeedText: "320 KB/s",
			ElapsedText: "1m24s", Start: now.Add(-84 * time.Second),
		},
		{
			ID: "c2", Host: "cdn.openai.com", Target: "cdn.openai.com:443",
			Type: "HTTPS · tcp", Process: "Arc", Rule: "RuleSet", RulePayload: "openai",
			MatchedRuleText: "RuleSet · openai",
			Chains:          []string{"🌍 国外媒体", "🇺🇸 美国 05 · 流媒体"}, ChainsText: "🌍 国外媒体 → 🇺🇸 美国 05 · 流媒体",
			LocateGroup: "🌍 国外媒体", DownloadSpeedText: "3.15 MB/s", UploadSpeedText: "612 KB/s",
			ElapsedText: "48s", Start: now.Add(-48 * time.Second),
		},
		{
			ID: "c3", Host: "1.1.1.1", DestinationIP: "1.1.1.1", Target: "1.1.1.1:443",
			Type: "TUN · udp", Process: "systemd-resolved", Rule: "IP-CIDR", RulePayload: "1.1.1.1/32",
			MatchedRuleText: "IP-CIDR · 1.1.1.1/32",
			Chains:          []string{"🚀 节点选择", "🇯🇵 东京 01"}, ChainsText: "🚀 节点选择 → 🇯🇵 东京 01",
			LocateGroup: "🚀 节点选择", DownloadSpeedText: "12.4 KB/s", UploadSpeedText: "4.8 KB/s",
			ElapsedText: "6s", Start: now.Add(-6 * time.Second),
		},
		{
			ID: "c4", Host: "mirrors.tuna.tsinghua.edu.cn", Target: "mirrors.tuna.tsinghua.edu.cn:443",
			Type: "HTTP · tcp", Process: "brew", Rule: "GEOIP", RulePayload: "CN",
			MatchedRuleText: "GEOIP · CN",
			Chains:          []string{"DIRECT"}, ChainsText: "DIRECT",
			DownloadSpeedText: "1.26 MB/s", UploadSpeedText: "42 KB/s",
			ElapsedText: "3m10s", Start: now.Add(-190 * time.Second),
		},
	}
}

// sampleRules 填充规则集卡片与生效分流规则表格，并同步首页规则数摘要。
func sampleRules(snap *app.Snapshot) {
	snap.Home.RulesCount = 1280
	snap.Rules = app.RulesVM{
		Total: 1280,
		Providers: []app.RuleProviderItem{
			{
				Name: "direct_cidr", Behavior: "ipcidr", VehicleType: "HTTP",
				Format: "mrs", RuleCount: 412, UpdatedAtText: "12 分钟前", CanUpdate: true,
			},
			{
				Name: "proxy_domains", Behavior: "domain", VehicleType: "HTTP",
				Format: "yaml", RuleCount: 685, UpdatedAtText: "12 分钟前", CanUpdate: true,
			},
			{
				Name: "reject_ads", Behavior: "domain", VehicleType: "File",
				Format: "mrs", RuleCount: 183, UpdatedAtText: "昨天 21:40", CanUpdate: true,
			},
		},
		Rules: []app.RuleItem{
			{
				Index: 1, Type: "DOMAIN-SUFFIX", Payload: "github.com",
				Proxy: "🚀 节点选择", Size: -1, SizeText: "—", CanLocate: true,
			},
			{
				Index: 2, Type: "RuleSet", Payload: "proxy_domains",
				Proxy: "🚀 节点选择", Size: -1, SizeText: "—", CanLocate: true,
			},
			{
				Index: 3, Type: "RuleSet", Payload: "reject_ads",
				Proxy: "REJECT", Size: -1, SizeText: "—", CanLocate: false,
			},
			{
				Index: 4, Type: "GEOIP", Payload: "CN",
				Proxy: "DIRECT", Size: 8420, SizeText: "8420", CanLocate: false,
			},
			{
				Index: 5, Type: "Match", Payload: "—",
				Proxy: "🚀 节点选择", Size: -1, SizeText: "—", CanLocate: true,
			},
		},
	}
}

// sampleLogs 填充多级别脱敏日志条目，供内核/应用日志页预览使用。
func sampleLogs(snap *app.Snapshot) {
	snap.Logs = app.LogsVM{
		Source:          app.LogSourceKernel,
		Level:           app.LogLevelAll,
		StreamConnected: true,
		Entries: []app.LogEntryVM{
			{
				Seq: 1, Time: "15:00:01", Level: app.LogLevelInfo, Source: app.LogSourceKernel,
				Message: "[TCP] 127.0.0.1:54122 --> api.github.com:443 " +
					"match DomainSuffix(github.com) using 🚀 节点选择[🇭🇰 香港 01 · IPLC]",
			},
			{
				Seq: 2, Time: "15:00:02", Level: app.LogLevelDebug, Source: app.LogSourceKernel,
				Message: "[DNS] resolve cdn.openai.com -> [104.18.22.141] via doh://1.1.1.1",
			},
			{
				Seq: 3, Time: "15:00:04", Level: app.LogLevelWarning, Source: app.LogSourceKernel,
				Message: "[RuleProvider] refresh " +
					"https://sub.example.com/get?token=*** slow (920ms)",
			},
			{
				Seq: 4, Time: "15:00:06", Level: app.LogLevelError, Source: app.LogSourceKernel,
				Message: "[Dial] 🇺🇸 洛杉矶 03 handshake timeout after 5000ms",
			},
		},
	}
}
