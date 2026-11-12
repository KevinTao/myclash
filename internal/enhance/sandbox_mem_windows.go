//go:build windows

package enhance

import (
	"fmt"
	"syscall"
	"unsafe"
)

const processQueryLimitedInformation = 0x1000

// processMemoryCounters 对应 PROCESS_MEMORY_COUNTERS。
type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	psapi                    = syscall.NewLazyDLL("psapi.dll")
	procOpenProcess          = kernel32.NewProc("OpenProcess")
	procCloseHandle          = kernel32.NewProc("CloseHandle")
	procGetProcessMemoryInfo = psapi.NewProc("GetProcessMemoryInfo")
)

// platformRSS 用 GetProcessMemoryInfo 读取进程工作集大小。
func platformRSS(pid int) (int64, error) {
	handle, _, callErr := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return 0, fmt.Errorf("OpenProcess(%d): %w", pid, callErr)
	}
	defer procCloseHandle.Call(handle)

	var counters processMemoryCounters
	counters.cb = uint32(unsafe.Sizeof(counters))
	ok, _, callErr := procGetProcessMemoryInfo.Call(
		handle,
		uintptr(unsafe.Pointer(&counters)),
		uintptr(counters.cb),
	)
	if ok == 0 {
		return 0, fmt.Errorf("GetProcessMemoryInfo(%d): %w", pid, callErr)
	}
	return int64(counters.workingSetSize), nil
}
