package app

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	mihomoconst "github.com/metacubex/mihomo/constant"
)

// SystemInfoView 是首页「系统信息」卡片的只读视图：
// 展示当前程序占用的内存与 CPU 资源、操作系统版本及代理内核版本。
type SystemInfoView struct {
	// MemoryBytes 是当前进程占用的活跃内存字节数。
	MemoryBytes uint64
	// MemoryText 是预格式化的内存文本，例如 "86.4 MB"。
	MemoryText string
	// CPUPercent 是当前进程最近采样周期的 CPU 占用百分比（0..100*NumCPU）。
	CPUPercent float64
	// CPUText 是预格式化的 CPU 文本，例如 "1.8%"。
	CPUText string
	// OSVersion 是操作系统与架构版本文本，例如 "macOS 15.2 (arm64)"。
	OSVersion string
	// CoreVersion 是代理内核版本文本，例如 "Mihomo v1.19.33"。
	CoreVersion string
}

var (
	osVersionOnce  sync.Once
	osVersionCache string
)

// cachedOSVersion 返回缓存后的操作系统版本文本。
func cachedOSVersion() string {
	osVersionOnce.Do(func() {
		osVersionCache = detectOSVersion()
	})
	return osVersionCache
}

// defaultCoreVersion 返回内嵌 Mihomo 内核的默认版本字符串。
func defaultCoreVersion() string {
	v := strings.TrimSpace(mihomoconst.Version)
	if v == "" {
		return "Mihomo"
	}
	if strings.HasPrefix(strings.ToLower(v), "mihomo") {
		return v
	}
	return "Mihomo " + v
}

// defaultSystemInfoView 构造初始的系统信息展示视图。
func defaultSystemInfoView() SystemInfoView {
	return SystemInfoView{
		MemoryText:  "—",
		CPUText:     "—",
		OSVersion:   cachedOSVersion(),
		CoreVersion: defaultCoreVersion(),
	}
}

// currentProcessMemoryBytes 读取当前 Go 进程的活跃系统内存占用字节数。
func currentProcessMemoryBytes() uint64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	if ms.Sys > ms.HeapReleased {
		return ms.Sys - ms.HeapReleased
	}
	return ms.Alloc
}

// StartSysInfoWatch 启动后台系统信息采样器，每 2 秒刷新一次当前程序的内存与 CPU 占用。
func (a *App) StartSysInfoWatch(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	prevCPU := processCPUTime()
	prevAt := time.Now()
	a.publishSysInfo(currentProcessMemoryBytes(), 0, false)

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				curCPU := processCPUTime()
				wall := now.Sub(prevAt)
				var pct float64
				if wall > 0 && curCPU >= prevCPU {
					pct = (float64(curCPU-prevCPU) / float64(wall)) * 100.0
				}
				prevCPU = curCPU
				prevAt = now
				a.publishSysInfo(currentProcessMemoryBytes(), pct, true)
			}
		}
	}()
}

// publishSysInfo 将最新采样的内存、CPU 与版本信息发布到应用快照。
func (a *App) publishSysInfo(memBytes uint64, cpuPct float64, hasCPU bool) {
	memText := formatBytes(clampUint64ToInt64(memBytes))
	cpuText := "0.0%"
	if hasCPU {
		if cpuPct < 0 {
			cpuPct = 0
		}
		cpuText = fmt.Sprintf("%.1f%%", cpuPct)
	}
	osVer := cachedOSVersion()
	fallbackCore := defaultCoreVersion()

	a.publish(func(s *Snapshot) {
		coreVer := strings.TrimSpace(s.Settings.CoreVersion)
		if coreVer == "" {
			coreVer = fallbackCore
		}
		s.SysInfo = SystemInfoView{
			MemoryBytes: memBytes,
			MemoryText:  memText,
			CPUPercent:  cpuPct,
			CPUText:     cpuText,
			OSVersion:   osVer,
			CoreVersion: coreVer,
		}
	})
}
