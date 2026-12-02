package app

import (
	"runtime"
	"testing"
)

func TestSetSysInfoActive_PopulatesMetricsAndVersions(t *testing.T) {
	a := newTestApp()
	t.Cleanup(func() { a.SetSysInfoActive(false) })
	a.SetSysInfoActive(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return s.SysInfo.MemoryBytes > 0 })
	snap := a.Snapshot()
	if snap.SysInfo.MemoryBytes == 0 || snap.SysInfo.MemoryText == "" || snap.SysInfo.MemoryText == "—" {
		t.Fatalf("应采样到非零内存占用：%#v", snap.SysInfo)
	}
	if snap.SysInfo.CPUText == "" || snap.SysInfo.CPUText == "—" {
		t.Fatalf("应初始化 CPU 文本：%#v", snap.SysInfo)
	}
	if snap.SysInfo.GPUText == "" {
		t.Fatalf("应初始化 GPU 文本：%#v", snap.SysInfo)
	}
	if runtime.GOOS == "darwin" && snap.SysInfo.GPUText == "—" {
		t.Fatalf("macOS 上不应回退为 —：%#v", snap.SysInfo)
	}
	if snap.SysInfo.OSVersion == "" {
		t.Fatalf("OSVersion 不应为空：%#v", snap.SysInfo)
	}
	if snap.SysInfo.CoreVersion == "" {
		t.Fatalf("CoreVersion 不应为空：%#v", snap.SysInfo)
	}
}
