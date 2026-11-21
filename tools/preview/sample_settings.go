package main

import (
	"time"

	"github.com/myclash/myclash/internal/app"
)

// sampleSettingsSnapshot 在通用样例上叠加「系统与权限」的真实状态，
// 供设置页截图与渲染断言使用。
func sampleSettingsSnapshot() app.Snapshot {
	snap := sampleSnapshot()
	now := time.Now()
	snap.System.Service = app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true, ProtoVersion: 1,
		CheckedAt: now.Unix(),
	}
	snap.System.Mode = app.ModeView{
		Preference: app.ModeService, Actual: app.ModeService, Since: now.Unix(),
	}
	snap.System.Tun = app.TunView{
		Enabled: true, Active: true, Interface: "utun3",
		Settings: app.TunSettingsView{
			Stack: "mips", AutoRoute: true, AutoDetectInterface: true,
			DNSHijack: []string{"any:53"}, MTU: 1500,
			RouteExcludeAddress: []string{"10.0.0.0/8", "192.168.0.0/16"},
		},
	}
	snap.System.Guard = app.GuardView{
		Enabled: true, IntervalSeconds: 30,
		LastCheck:   now.Add(-12 * time.Second).Unix(),
		LastRestore: now.Add(-2 * time.Minute).Unix(),
	}
	snap.System.Failures = []app.PendingFailure{{
		ID: "tun:verify", Kind: "tun", At: now.Add(-3 * time.Minute).Unix(),
		Message: "网络变化后未核实到 TUN 接管", Action: "retryTun",
	}}
	return snap
}
