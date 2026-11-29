package app

import (
	"context"
	"testing"
)

func TestStartSysInfoWatch_PopulatesMetricsAndVersions(t *testing.T) {
	a := New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	a.StartSysInfoWatch(ctx)
	a.FlushForTest()
	snap := a.Snapshot()
	if snap.SysInfo.MemoryBytes == 0 || snap.SysInfo.MemoryText == "" || snap.SysInfo.MemoryText == "—" {
		t.Fatalf("应采样到非零内存占用：%#v", snap.SysInfo)
	}
	if snap.SysInfo.CPUText == "" || snap.SysInfo.CPUText == "—" {
		t.Fatalf("应初始化 CPU 文本：%#v", snap.SysInfo)
	}
	if snap.SysInfo.OSVersion == "" {
		t.Fatalf("OSVersion 不应为空：%#v", snap.SysInfo)
	}
	if snap.SysInfo.CoreVersion == "" {
		t.Fatalf("CoreVersion 不应为空：%#v", snap.SysInfo)
	}
}
