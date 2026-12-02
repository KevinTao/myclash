package app

import (
	"context"
	"fmt"
	"runtime/metrics"
	"strings"
	"sync"
	"time"

	mihomoconst "github.com/metacubex/mihomo/constant"
)

// SystemInfoView 是首页「系统信息」卡片的只读视图：
// 展示当前程序占用的内存、CPU 与 GPU 资源、操作系统版本及代理内核版本。
type SystemInfoView struct {
	// MemoryBytes 是当前进程由 Go 运行时管理且尚未归还系统的内存字节数。
	MemoryBytes uint64
	// MemoryText 是预格式化的内存文本，例如 "86.4 MB"。
	MemoryText string
	// CPUPercent 是当前进程最近采样周期的 CPU 占用百分比（0..100*NumCPU）。
	CPUPercent float64
	// CPUText 是预格式化的 CPU 文本，例如 "1.8%"。
	CPUText string
	// GPUPercent 是当前进程最近采样周期的 GPU 占用百分比（0..100+）。
	GPUPercent float64
	// GPUText 是预格式化的 GPU 文本，例如 "2.4%"；不支持采样时为 "—"。
	GPUText string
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
		GPUText:     "—",
		OSVersion:   cachedOSVersion(),
		CoreVersion: defaultCoreVersion(),
	}
}

// currentProcessMemoryBytes 读取 Go 运行时尚未归还系统的内存字节数。
func currentProcessMemoryBytes() uint64 {
	samples := [...]metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	metrics.Read(samples[:])
	return samples[0].Value.Uint64() - samples[1].Value.Uint64()
}

// SetSysInfoActive 按首页系统信息卡的可见状态启停采样。
func (a *App) SetSysInfoActive(active bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !active {
		if a.sysInfoCancel != nil {
			a.sysInfoCancel()
			a.sysInfoCancel = nil
		}
		return
	}
	if a.sysInfoCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.sysInfoCancel = cancel
	go a.sampleSysInfo(ctx)
}

// sampleSysInfo 立即采样内存，并每 2 秒刷新内存、CPU 与 GPU 占用。
func (a *App) sampleSysInfo(ctx context.Context) {
	prevCPU := processCPUTime()
	prevGPU, gpuSupported := processGPUTime()
	prevAt := time.Now()
	a.publishSysInfo(ctx, currentProcessMemoryBytes(), 0, 0, gpuSupported, false)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			curCPU := processCPUTime()
			curGPU, curGPUSupported := processGPUTime()
			now := time.Now()
			wall := now.Sub(prevAt)
			var cpuPct float64
			if wall > 0 && curCPU >= prevCPU {
				cpuPct = (float64(curCPU-prevCPU) / float64(wall)) * 100.0
			}
			var gpuPct float64
			hasGPU := gpuSupported && curGPUSupported
			if hasGPU && wall > 0 && curGPU >= prevGPU {
				gpuPct = (float64(curGPU-prevGPU) / float64(wall)) * 100.0
			}
			prevCPU = curCPU
			prevGPU = curGPU
			gpuSupported = curGPUSupported
			prevAt = now
			a.publishSysInfo(ctx, currentProcessMemoryBytes(), cpuPct, gpuPct, curGPUSupported, true)
		}
	}
}

// publishSysInfo 将最新采样的内存、CPU、GPU 与版本信息发布到应用快照。
func (a *App) publishSysInfo(
	ctx context.Context, memBytes uint64, cpuPct, gpuPct float64, gpuSupported, refreshRates bool,
) {
	cpuPct, gpuPct = max(0, cpuPct), max(0, gpuPct)
	info := SystemInfoView{
		MemoryBytes: memBytes,
		MemoryText:  formatBytes(clampUint64ToInt64(memBytes)),
		CPUPercent:  cpuPct,
		CPUText:     fmt.Sprintf("%.1f%%", cpuPct),
		GPUPercent:  gpuPct,
		GPUText:     "—",
		OSVersion:   cachedOSVersion(),
	}
	if gpuSupported {
		info.GPUText = fmt.Sprintf("%.1f%%", gpuPct)
	}
	fallbackCore := defaultCoreVersion()

	a.publish(func(s *Snapshot) {
		if ctx.Err() != nil {
			return
		}
		info.CoreVersion = strings.TrimSpace(s.Settings.CoreVersion)
		if info.CoreVersion == "" {
			info.CoreVersion = fallbackCore
		}
		// 恢复可见时立即更新内存，CPU/GPU 占用沿用上一次完整采样直到新区间结束。
		if !refreshRates && s.SysInfo.CPUText != "—" {
			info.CPUPercent, info.CPUText = s.SysInfo.CPUPercent, s.SysInfo.CPUText
		}
		if !refreshRates && gpuSupported && s.SysInfo.GPUText != "—" {
			info.GPUPercent, info.GPUText = s.SysInfo.GPUPercent, s.SysInfo.GPUText
		}
		s.SysInfo = info
	})
}
