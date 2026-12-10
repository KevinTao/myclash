package ui

import (
	"math"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func TestPageTransition_HomeSpreadsAndDestinationRises(t *testing.T) {
	for _, tc := range []struct {
		name, path, tab, action, rightLabel string
		width                               int
		connected, reduceMotion, split      bool
	}{
		{"connected", "/proxies", locales.NavProxies(), locales.ProxiesTestAll(), locales.TrafficDown() + " 8.61 MB/s", 900, true, false, true},
		{"connections", "/connections", locales.NavConnections(), locales.ConnsColumns(), locales.TrafficDown() + " 8.61 MB/s", 1180, true, false, true},
		{"standby", "/profiles", locales.NavProfiles(), locales.ProfilesNew(), "当前订阅", 1180, false, false, true},
		{"narrow-standby", "/profiles", locales.NavProfiles(), locales.ProfilesNew(), "当前订阅", 760, false, false, false},
		{"reduced-motion", "/proxies", locales.NavProxies(), locales.ProxiesTestAll(), locales.TrafficDown() + " 8.61 MB/s", 900, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := layoutSnapshot()
			snap.Sysproxy.Enabled = tc.connected
			shell := New(app.NewWithState(snap))
			tt := mygoui.NewTesterWith(shell.View, tc.width, 760, mygoui.TesterOptions{
				Preferences: mygoui.Preferences{ReduceMotion: tc.reduceMotion},
			})
			left, right := pageTransitionHomeBounds(t, tt, tc.rightLabel)
			navBefore, _ := tt.AccessByRole(mygoui.RoleTabList, locales.NavSections())
			observeAt := 170 * time.Millisecond
			if tc.reduceMotion {
				observeAt = 100 * time.Millisecond
			}

			shell.Navigate(tc.path)
			tt.Frame()
			tt.Advance(observeAt)
			leftOut, rightOut := pageTransitionHomeBounds(t, tt, tc.rightLabel)
			assertHomeSpread(t, left, right, leftOut, rightOut, tc.split)
			if _, ok := tt.AccessByRole(mygoui.RoleButton, locales.HomeNodeSelect()); ok {
				t.Fatal("离场首页的节点选择按钮不应出现在无障碍树中")
			}
			nav, ok := tt.AccessByRole(mygoui.RoleTabList, locales.NavSections())
			center := nav.Bounds.X + nav.Bounds.W/2
			if !ok || !navTab(t, tt, tc.tab).Selected || nav.Bounds.Y != navBefore.Bounds.Y ||
				center < float32(tc.width)/2-1 || center > float32(tc.width)/2+1 {
				t.Fatalf("切页时导航栏应留在原位：%+v → %+v", navBefore.Bounds, nav.Bounds)
			}
			during, ok := tt.AccessByRole(mygoui.RoleButton, tc.action)
			if !ok || during.Disabled {
				t.Fatal("入场中的目标页应可操作")
			}

			tt.Advance(pageRiseDuration + pageExitDuration)
			settled, ok := tt.AccessByRole(mygoui.RoleButton, tc.action)
			dy := during.Bounds.Y - settled.Bounds.Y
			if !ok || tc.reduceMotion && dy != 0 || !tc.reduceMotion && dy <= 0 || during.Bounds.X != settled.Bounds.X {
				t.Fatalf("目标页应按动态效果偏好从下方进入或原地淡入：%+v → %+v", during.Bounds, settled.Bounds)
			}
			if tt.HasText("代理控制") {
				t.Fatal("切页结束后不应继续渲染首页")
			}

			shell.Navigate("/")
			tt.Frame()
			tt.Advance(observeAt)
			leftIn, rightIn := pageTransitionHomeBounds(t, tt, tc.rightLabel)
			if leftIn.X != left.X || rightIn.X != right.X ||
				tc.reduceMotion && (leftIn.Y != left.Y || rightIn.Y != right.Y) ||
				!tc.reduceMotion && (leftIn.Y <= left.Y || rightIn.Y <= right.Y) {
				t.Fatalf("首页应从下方进入或原地淡入：%+v / %+v → %+v / %+v", leftIn, rightIn, left, right)
			}
			tt.Advance(pageRiseDuration)
			leftIn, rightIn = pageTransitionHomeBounds(t, tt, tc.rightLabel)
			assertHomeSpread(t, left, right, leftIn, rightIn, false)
		})
	}
}

func TestPageTransition_ReturnsFromCurrentHomePosition(t *testing.T) {
	shell := New(app.NewWithState(layoutSnapshot()))
	tt := mygoui.NewTester(shell.View, 900, 600)
	rightLabel := locales.TrafficDown() + " 8.61 MB/s"
	left, right := pageTransitionHomeBounds(t, tt, rightLabel)
	shell.Navigate("/proxies")
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	leftOut, rightOut := pageTransitionHomeBounds(t, tt, rightLabel)
	assertHomeSpread(t, left, right, leftOut, rightOut, true)

	shell.Navigate("/")
	tt.Frame()
	leftIn, rightIn := pageTransitionHomeBounds(t, tt, rightLabel)
	if math.Abs(float64(leftIn.X-leftOut.X)) > 0.01 || math.Abs(float64(rightIn.X-rightOut.X)) > 0.01 ||
		leftIn.Y != leftOut.Y || rightIn.Y != rightOut.Y {
		t.Fatalf("反向时卡片不应跳变：%+v → %+v，%+v → %+v", leftOut, leftIn, rightOut, rightIn)
	}
	tt.Advance(pageRiseDuration + time.Second/60)
	leftIn, rightIn = pageTransitionHomeBounds(t, tt, rightLabel)
	assertHomeSpread(t, left, right, leftIn, rightIn, false)
}

func TestPageTransition_FromProfileListToConnections(t *testing.T) {
	snap := layoutSnapshot()
	snap.Profiles.Rows = []app.ProfileRow{{UID: "a", Name: "测试订阅", Type: "remote"}}
	snap.Conns.ActiveTotal = 1
	snap.Conns.Rows = []app.ConnectionItem{{ID: "c1", Host: "api.example.test"}}
	shell := New(app.NewWithState(snap))
	shell.Navigate("/profiles")
	tt := mygoui.NewTester(shell.View, 1180, 760)
	if !tt.HasText(locales.ProfilesAddRow()) {
		t.Fatal("配置列表应渲染末尾的添加行")
	}

	for i, label := range []string{locales.NavConnections(), locales.NavProfiles(), locales.NavConnections()} {
		tab := navTab(t, tt, label).Bounds
		tt.ClickAt(tab.X+tab.W/2, tab.Y+tab.H/2)
		tt.Advance(50 * time.Millisecond)
		if !navTab(t, tt, label).Selected {
			t.Fatalf("未选中 %q 标签", label)
		}
		if i == 0 && !tt.HasText("api.example.test") {
			t.Fatal("首次选择连接标签时应显示当前快照中的连接记录")
		}
		if i == 2 && !tt.HasText(locales.ConnsTitle()) {
			t.Fatal("旧快照释放后，返回连接标签仍应显示连接页")
		}
	}
}

func TestPageTransition_WaitsForHalfExit(t *testing.T) {
	shell := New(app.NewWithState(layoutSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)
	shell.Navigate("/proxies")
	tt.Frame()
	start := shell.pageTransition.incoming.start
	tt.Advance(100 * time.Millisecond)
	incoming, outgoing := shell.pageTransition.poses(tt.Now(), false)
	if incoming.opacity != 0 || incoming.rise != pageRiseDistance || outgoing.spread <= 0 || outgoing.spread >= 0.5 {
		t.Fatalf("旧页移动未过半时目标页应等待：离场 %+v，入场 %+v", outgoing, incoming)
	}

	shell.Navigate("/connections")
	tt.Frame()
	if got := shell.pageTransition.incoming.start; got != start {
		t.Fatalf("连切时目标页应沿用旧页的位移进度，入场时间偏移 %v", got.Sub(start))
	}
	incoming, outgoing = shell.pageTransition.poses(start, false)
	if math.Abs(float64(outgoing.spread)-0.5) > 0.001 || incoming.opacity != 0 {
		t.Fatalf("目标页应在旧页移动一半时起步：离场 %+v，入场 %+v", outgoing, incoming)
	}
	tt.Advance(start.Sub(tt.Now()) + 20*time.Millisecond)
	incoming, _ = shell.pageTransition.poses(tt.Now(), false)
	if incoming.opacity <= 0 || incoming.rise >= pageRiseDistance || !navTab(t, tt, locales.NavConnections()).Selected {
		t.Fatalf("过半后最近选中的连接页应从下方滑入：%+v", incoming)
	}
}

func TestPageTransition_ModuleExitDirections(t *testing.T) {
	snap := layoutSnapshot()
	snap.Profiles.Rows = []app.ProfileRow{{UID: "a", Name: "测试订阅"}, {UID: "b", Name: "另一份订阅"}}
	snap.Conns.Rows = []app.ConnectionItem{{ID: "c1", Host: "connection.example.test"}}
	snap.Rules.Rules = []app.RuleItem{{Index: 1, Type: "DOMAIN", Payload: "rule.example.test", Proxy: "DIRECT"}}
	snap.Logs.Source = app.LogSourceApp
	snap.Logs.Entries = []app.LogEntryVM{{Seq: 1, Message: "切页日志", Level: "info", Source: app.LogSourceApp}}
	first, second, third := snap.Unlock.Items[0].Name, snap.Unlock.Items[1].Name, snap.Unlock.Items[2].Name

	type movingLabel struct {
		text      string
		direction int
	}
	for _, tc := range []struct {
		path   string
		width  int
		labels []movingLabel
	}{
		{"/proxies", 1180, []movingLabel{{locales.TrayGroups(), -1}, {locales.ProxiesDensityDetailed(), 1}}},
		{"/proxies", 760, []movingLabel{{locales.ProxiesDensityDetailed(), 1}}},
		{"/unlock", 1180, []movingLabel{{first, -1}, {second, 0}, {third, 1}}},
		{"/unlock", 1000, []movingLabel{{first, -1}, {second, 1}}},
		{"/unlock", 760, []movingLabel{{first, 1}}},
		{"/profiles", 1180, []movingLabel{{locales.ProfilesReorderHint(), -1}, {locales.ProfilesNew(), 1}, {"测试订阅", 1}}},
		{"/connections", 1180, []movingLabel{
			{locales.ConnsStatActive(), -1}, {locales.ConnsStatDownSpeed(), -1},
			{locales.ConnsStatUpSpeed(), 1}, {locales.ConnsStatMemory(), 1}, {"connection.example.test", 1},
		}},
		{"/logs", 1180, []movingLabel{{"切页日志", 1}}},
		{"/rules", 1180, []movingLabel{{"rule.example.test", 1}}},
		{"/settings", 1180, []movingLabel{{locales.SettingsGroupsTitle(), -1}, {locales.SettingsSystemBody(), 1}}},
		{"/settings", 760, []movingLabel{{locales.SettingsGroupSystem(), 1}, {locales.SettingsSystemBody(), 1}}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			shell := New(app.NewWithState(snap))
			shell.Navigate(tc.path)
			tt := mygoui.NewTester(shell.View, tc.width, 760)
			before := make([]mygoui.Rect, len(tc.labels))
			for i, label := range tc.labels {
				before[i] = transitionLabelBounds(t, tt, label.text)
			}
			// 往站点检测或规则页切，避免目标页与旧页使用同名标签。
			destination := "/unlock"
			if tc.path == destination {
				destination = "/rules"
			}
			shell.Navigate(destination)
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
			for i, label := range tc.labels {
				after := transitionLabelBounds(t, tt, label.text)
				dx := after.X - before[i].X
				if label.direction == 0 && dx != 0 || label.direction != 0 && dx*float32(label.direction) <= 0 || after.Y != before[i].Y {
					t.Errorf("宽度 %d 的 %q 离场方向应为 %d：%+v → %+v", tc.width, label.text, label.direction, before[i], after)
				}
			}
		})
	}
}

func TestPageTransition_RapidNavigationKeepsLatestPage(t *testing.T) {
	snap := layoutSnapshot()
	snap.Profiles.Rows = []app.ProfileRow{{UID: "a", Name: "测试订阅"}}
	shell := New(app.NewWithState(snap))
	shell.Navigate("/profiles")
	tt := mygoui.NewTester(shell.View, 1180, 760)
	for _, path := range []string{"/connections", "/logs", "/profiles", "/rules", "/settings", "/connections"} {
		shell.Navigate(path)
		tt.Frame()
		tt.Advance(30 * time.Millisecond)
		if got := shell.pageTransition.incoming.path; got != path || shell.pageTransition.outgoing.path == path {
			t.Fatalf("当前切换应交给 %s：%+v", path, shell.pageTransition)
		}
	}
	if _, ok := tt.AccessByRole(mygoui.RoleButton, locales.ProfilesNew()); ok {
		t.Fatal("离场配置页的按钮不应暴露给辅助功能")
	}
	if !navTab(t, tt, locales.NavConnections()).Selected {
		t.Fatal("快速切换后应选中连接页")
	}
	tt.Advance(pageRiseDuration + pageExitDuration)
	if shell.pageTransition.outgoing.path != "" || tt.HasText("测试订阅") || shell.profileList.Key != nil {
		t.Fatal("切换完成后应释放旧配置页和列表数据")
	}
}

func TestPageTransition_HideReleasesBothLayers(t *testing.T) {
	snap := layoutSnapshot()
	snap.Logs.Source = app.LogSourceApp
	snap.Logs.Entries = []app.LogEntryVM{{Seq: 1, Message: "离场日志"}}
	snap.Conns.Rows = []app.ConnectionItem{{ID: "c1", Host: "connection.example.test"}}
	shell := New(app.NewWithState(snap))
	shell.Navigate("/logs")
	tt := mygoui.NewTester(shell.View, 900, 600)
	shell.Navigate("/connections")
	tt.Frame()
	if shell.pageTransition.outgoing.path != "/logs" || shell.logsList.Key == nil || shell.connsList.Key == nil {
		t.Fatal("测试需要在两页仍在构建时隐藏窗口")
	}

	tt.SetWindowHidden(true)
	shell.app.FlushForTest()
	if shell.pageTransition.incoming.path != "" || shell.pageTransition.outgoing.path != "" ||
		shell.logsList.Key != nil || shell.connsList.Key != nil ||
		shell.app.ConnectionsPollingActiveForTest() || shell.app.Snapshot().Conns.Rows != nil {
		t.Fatal("隐藏窗口时应结束过渡、释放两页数据并停止采样")
	}
	tt.SetWindowHidden(false)
	if shell.pageTransition.incoming.path != "/connections" || shell.pageTransition.outgoing.path != "" ||
		tt.HasText("离场日志") || !shell.app.ConnectionsPollingActiveForTest() {
		t.Fatal("恢复窗口时只应重建目标页")
	}
}

func transitionLabelBounds(t *testing.T, tt *mygoui.Tester, text string) mygoui.Rect {
	t.Helper()
	if bounds, ok := tt.Find(text); ok {
		return bounds
	}
	t.Fatalf("缺少用于检查位移的内容 %q，当前 %q", text, tt.Texts())
	return mygoui.Rect{}
}

func pageTransitionHomeBounds(t *testing.T, tt *mygoui.Tester, rightLabel string) (mygoui.Rect, mygoui.Rect) {
	t.Helper()
	left, hasLeft := tt.Find("代理控制")
	right, hasRight := tt.Find(rightLabel)
	if !hasLeft || !hasRight {
		t.Fatalf("找不到首页卡片，代理控制 %v，%s %v", hasLeft, rightLabel, hasRight)
	}
	return left, right
}

func assertHomeSpread(t *testing.T, left, right, movingLeft, movingRight mygoui.Rect, split bool) {
	t.Helper()
	if movingLeft.Y != left.Y || movingRight.Y != right.Y {
		t.Fatalf("首页卡片不应上下移动：%+v → %+v，%+v → %+v", left, movingLeft, right, movingRight)
	}
	if split && (movingLeft.X >= left.X || movingRight.X <= right.X) ||
		!split && (movingLeft.X != left.X || movingRight.X != right.X) {
		t.Fatalf("首页卡片水平运动不符，分向移动 %v：%+v → %+v，%+v → %+v", split, left, movingLeft, right, movingRight)
	}
}
