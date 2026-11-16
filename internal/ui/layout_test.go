package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func checkLayout(t *testing.T, tt *mygoui.Tester, width, height float32, labels []string) {
	t.Helper()
	for _, label := range labels {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("缺少文本 %q；当前 %q", label, tt.Texts())
			continue
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > width+0.5 || r.Y+r.H > height+0.5 {
			t.Errorf("%q 超出窗口: %+v", label, r)
		}
	}
}

func TestShell_LayoutFitsWindow(t *testing.T) {
	cases := []struct {
		name   string
		route  string
		snap   app.Snapshot
		labels []string
		dialog bool
	}{
		{"home-empty", "/", app.DefaultSnapshot(), []string{
			locales.HomeEmptyTitle(), locales.HomeEmptyBody(), locales.HomeImportUrl(), locales.HomeImportFile(),
		}, false},
		{"home-ready", "/", layoutSnapshot(), []string{
			locales.HeroEyebrow(), "🇭🇰 香港 01 · IPLC",
			locales.HomeSubscription("Airport · 主订阅"),
			locales.HomeQuickMode(), locales.HomeQuickGroup(), locales.HomeQuickNode(),
			locales.TrafficTitle(), locales.HomeVolumeTitle(),
			locales.HomePeakDown(), "9.6 MB/s",
			locales.HomeSessionDown(), locales.HomeActiveConnectionsSuffix(),
		}, false},
		{"proxies-ready", "/proxies", layoutSnapshot(), []string{
			"🚀 节点选择", "🇭🇰 香港 01 · IPLC", "42 ms", locales.ProxiesTestAll(),
		}, false},
		{"dialog", "/", app.DefaultSnapshot(), []string{
			locales.ImportDialogTitle(), locales.ImportDialogBody(), locales.ImportConfirm(), locales.ImportCancel(),
		}, true},
		{"proxies-empty", "/proxies", app.DefaultSnapshot(), []string{
			locales.ProxiesEmptyTitle(), locales.ProxiesEmptyBody(), locales.HomeImportUrl(),
		}, false},
		{"placeholder", "/unlock", layoutSnapshot(), []string{
			locales.PlaceholderTitle(), "v0.4", locales.NavUnlock(),
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shell := New(app.NewWithState(tc.snap))
			shell.router.Push(tc.route)
			shell.importDlg.Open = tc.dialog
			tt := mygoui.NewTester(shell.View, 1180, 760)
			checkLayout(t, tt, 1180, 760, tc.labels)
		})
	}

	// 内核失败态。
	t.Run("proxies-failed", func(t *testing.T) {
		snap := layoutSnapshot()
		snap.Run.Phase = app.PhaseFailed
		snap.Run.FailureDetail = "rules[138] [GEOIP,CN,DIRECT] error: can't download MMDB"
		shell := New(app.NewWithState(snap))
		shell.router.Push("/proxies")
		tt := mygoui.NewTester(shell.View, 1180, 760)
		checkLayout(t, tt, 1180, 760, []string{
			locales.CoreFailedTitle(), locales.CoreFailedHint(), locales.CoreRetry(), snap.Run.FailureDetail,
		})
	})

	// 900×600 是窗口允许的最小尺寸，双栏仍不得出现横向溢出。
	t.Run("proxies-900x600", func(t *testing.T) {
		snap := layoutSnapshot()
		shell := New(app.NewWithState(snap))
		shell.router.Push("/proxies")
		tt := mygoui.NewTester(shell.View, 900, 600)
		checkLayout(t, tt, 900, 600, []string{
			locales.NavProxies(), "🚀 节点选择", "🇭🇰 香港 01 · IPLC",
			locales.ProxiesTestAll(), locales.ProxiesTestGroup(),
		})
	})
}

// layoutSnapshot 构造一个有配置、有策略组与流量历史的展示快照。
func layoutSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{
		HasProfile: true, Name: "Airport · 主订阅", Usable: true, UpdatedAt: "3 分钟前",
	}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	snap.Run.Nodes = 17
	snap.Run.MixedPort = 7890
	snap.Sysproxy = app.SysproxyView{Enabled: true, Host: "127.0.0.1", Port: 7890}

	groups := []app.GroupView{
		{Name: "🚀 节点选择", Type: "Selector", Now: "🇭🇰 香港 01 · IPLC", Nodes: []app.NodeView{
			{Name: "🇭🇰 香港 01 · IPLC", Delay: 42, Available: true},
			{Name: "🇭🇰 香港 02 · IPLC", Delay: 48, Available: true},
			{Name: "🇭🇰 香港 03 · BGP", Delay: 58, Available: true},
			{Name: "🇯🇵 东京 01", Delay: 86, Available: true},
			{Name: "🇯🇵 东京 02", Delay: 92, Available: true},
			{Name: "🇯🇵 大阪 01", Delay: 104, Available: true},
			{Name: "🇸🇬 新加坡 01", Delay: 163, Available: true},
			{Name: "🇸🇬 新加坡 02", Delay: 178, Available: true},
			{Name: "🇺🇸 洛杉矶 01", Delay: 186, Available: true},
			{Name: "🇺🇸 洛杉矶 03", Available: false},
			{Name: "🇩🇪 法兰克福 01", Delay: 248, Available: true},
			{Name: "🇬🇧 伦敦 01", Available: false},
		}},
		{Name: "♻️ 自动选择", Type: "URLTest", Now: "🇭🇰 香港 01 · IPLC", Nodes: []app.NodeView{
			{Name: "🇭🇰 香港 01 · IPLC", Delay: 42, Available: true},
			{Name: "🇭🇰 香港 02", Delay: 58, Available: true},
			{Name: "🇯🇵 东京 02", Delay: 86, Available: true},
		}},
		{Name: "🌍 国外流量", Type: "Fallback", Now: "♻️ 自动选择", Nodes: []app.NodeView{
			{Name: "🚀 节点选择", Delay: 42, Available: true, GroupType: "Selector"},
			{Name: "♻️ 自动选择", Delay: 42, Available: true, GroupType: "URLTest"},
		}},
	}

	for i := 0; i < app.TrafficSamples; i++ {
		d := 6.0 + 2.4*float64(i%17)/17
		u := 1.0 + 0.6*float64(i%11)/11
		if i > 40 {
			d += 2
		}
		snap.Traffic.DownHistory[i] = d * 1024 * 1024
		snap.Traffic.UpHistory[i] = u * 1024 * 1024
	}
	snap.Traffic.Count = app.TrafficSamples
	snap.Traffic.Ready = true
	snap.Traffic.Down = snap.Traffic.DownHistory[59]
	snap.Traffic.Up = snap.Traffic.UpHistory[59]
	snap.Traffic.DownValue, snap.Traffic.DownUnit = "8.61", "MB/s"
	snap.Traffic.UpValue, snap.Traffic.UpUnit = "1.24", "MB/s"
	snap.Traffic.TotalDownText, snap.Traffic.TotalUpText = "1.2 GB", "340 MB"
	snap.Traffic.TotalDownValue, snap.Traffic.TotalDownUnit = "1.2", "GB"
	snap.Traffic.TotalUpValue, snap.Traffic.TotalUpUnit = "340", "MB"
	snap.Traffic.PeakDownText, snap.Traffic.PeakUpText = "9.6 MB/s", "1.8 MB/s"
	snap.Traffic.AvgDownText, snap.Traffic.AvgUpText = "6.9 MB/s", "1.2 MB/s"
	snap.Traffic.Active = 18
	snap.Traffic.YMax = 16 * 1024 * 1024
	snap.Traffic.YLabels = [5]string{"16M", "12M", "8.0M", "4.0M", "0"}
	for i := range snap.Traffic.MinuteDown {
		snap.Traffic.MinuteDown[i] = float64(120+i%40) * 1024 * 1024
		snap.Traffic.MinuteUp[i] = float64(20+i%15) * 1024 * 1024
	}
	snap.Traffic.MinuteCount = app.TrafficMinutes
	snap.Traffic.MinutePeakText = "180 MB"
	snap.Traffic.MinuteYMax = 200 * 1024 * 1024
	snap.Traffic.MinuteYLabels = [5]string{"200M", "150M", "100M", "50M", "0"}

	snap.Proxies.Groups = groups
	snap.Proxies.Total = 17
	snap.Proxies.Online = 15
	snap.Proxies.ActiveGroup = "🚀 节点选择"
	snap.Proxies.ActiveNode = "🇭🇰 香港 01 · IPLC"
	snap.Proxies.ActiveDelay = 42
	snap.Proxies.ActiveAvailable = true
	snap.Proxies.AverageDelay = 108
	for _, g := range groups {
		snap.Proxies.Rows = append(snap.Proxies.Rows, app.ProxyRow{
			Kind: app.RowGroup, Group: g.Name, Name: g.Name, Nodes: len(g.Nodes), Now: g.Now,
		})
		for _, n := range g.Nodes {
			snap.Proxies.Rows = append(snap.Proxies.Rows, app.ProxyRow{
				Kind: app.RowNode, Group: g.Name, Name: n.Name,
				Delay: n.Delay, Available: n.Available, Selected: n.Name == g.Now,
			})
		}
	}
	return snap
}

func TestShell_NarrowLayoutFitsWindow(t *testing.T) {
	snap := layoutSnapshot()
	for _, tc := range []struct {
		name  string
		route string
		dark  bool
	}{
		{"home", "/", false},
		{"home-dark", "/", true},
		{"proxies", "/proxies", false},
		{"proxies-dark", "/proxies", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := New(app.NewWithState(snap))
			shell.router.Push(tc.route)
			tt := mygoui.NewTester(shell.View, 900, 600)
			tt.SetDark(tc.dark)
			tt.SetSize(900, 600)
			labels := []string{locales.NavHome(), locales.NavProxies(), locales.NavSettings()}
			if tc.route == "/proxies" {
				labels = append(labels, "🚀 节点选择", locales.ProxiesTestAll())
			} else {
				labels = append(labels, locales.TrafficTitle(), locales.TrafficDown(),
					locales.TrafficUp(), locales.HomeVolumeTitle())
			}
			checkLayout(t, tt, 900, 600, labels)
		})
	}
}

func TestShell_PortFallbackFitsNarrowWindow(t *testing.T) {
	snap := layoutSnapshot()
	snap.Run.PortFallback = true
	snap.Run.PreferredPort = 7897
	snap.Run.MixedPort = 17897
	shell := New(app.NewWithState(snap))
	shell.router.Push("/proxies")
	tt := mygoui.NewTester(shell.View, 900, 600)
	checkLayout(t, tt, 900, 600, []string{
		locales.PortFallbackNotice(7897, 17897), "🚀 节点选择",
	})
}

func TestShell_GlassLayoutFitsWindow(t *testing.T) {
	shell := New(app.NewWithState(layoutSnapshot()))
	shell.router.Push("/proxies")
	tt := mygoui.NewTester(shell.View, 1180, 760)
	tt.SetVibrancy(true)
	tt.Frame()
	checkLayout(t, tt, 1180, 760, []string{
		locales.NavProxies(), "🚀 节点选择", locales.ProxiesTestAll(),
	})
}

func TestShell_TopbarClearsWindowControls(t *testing.T) {
	shell := New(app.NewWithState(layoutSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)
	tt.SetVibrancy(true)
	tt.SetTitleBar(mygoui.TitleBar{Height: 66, Left: 79, Right: 120})
	tt.Frame()

	title, ok := tt.Find("MyClash")
	if !ok {
		t.Fatalf("缺少应用标题")
	}
	if title.X < 97 {
		t.Fatalf("应用标题与窗口控件重叠：%+v", title)
	}
	settings, ok := tt.Find(locales.NavSettings())
	if !ok {
		t.Fatalf("缺少设置入口")
	}
	if settings.X+settings.W > 1180-120 {
		t.Fatalf("设置入口与窗口控件重叠：%+v", settings)
	}
}
