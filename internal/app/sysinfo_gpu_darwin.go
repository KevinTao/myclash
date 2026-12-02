//go:build darwin

package app

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

const (
	cfAllocatorDefault   uintptr = 0
	cfStringEncodingUTF8 uint32  = 0x08000100
	cfNumberSInt64Type   int64   = 4
	ioKernSuccess        int32   = 0
)

var (
	darwinGPUOnce  sync.Once
	darwinGPUReady bool

	fnIOServiceMatching               func(name string) uintptr
	fnIOServiceGetMatchingServices    func(mainPort uint32, matching uintptr, existing *uint32) int32
	fnIOIteratorNext                  func(iterator uint32) uint32
	fnIORegistryEntryGetChildIterator func(entry uint32, plane string, iterator *uint32) int32
	fnIORegistryEntryCreateCFProperty func(entry uint32, key uintptr, allocator uintptr, options uint32) uintptr
	fnIOObjectRelease                 func(object uint32) int32

	fnCFStringCreateWithCString func(alloc uintptr, cStr string, encoding uint32) uintptr
	fnCFStringGetCString        func(theString uintptr, buffer *byte, bufferSize int64, encoding uint32) bool
	fnCFGetTypeID               func(cf uintptr) uintptr
	fnCFStringGetTypeID         func() uintptr
	fnCFArrayGetTypeID          func() uintptr
	fnCFDictionaryGetTypeID     func() uintptr
	fnCFNumberGetTypeID         func() uintptr
	fnCFArrayGetCount           func(theArray uintptr) int64
	fnCFArrayGetValueAtIndex    func(theArray uintptr, idx int64) uintptr
	fnCFDictionaryGetValue      func(theDict uintptr, key uintptr) uintptr
	fnCFNumberGetValue          func(number uintptr, theType int64, valuePtr *int64) bool
	fnCFRelease                 func(cf uintptr)

	cfKeyCreator            uintptr
	cfKeyAppUsage           uintptr
	cfKeyAccumulatedGPUTime uintptr

	cfTypeIDString uintptr
	cfTypeIDArray  uintptr
	cfTypeIDDict   uintptr
	cfTypeIDNumber uintptr
)

// initDarwinGPU 通过 purego 惰性加载 macOS IOKit 与 CoreFoundation 符号。
func initDarwinGPU() {
	darwinGPUOnce.Do(func() {
		iokit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}

		purego.RegisterLibFunc(&fnIOServiceMatching, iokit, "IOServiceMatching")
		purego.RegisterLibFunc(&fnIOServiceGetMatchingServices, iokit, "IOServiceGetMatchingServices")
		purego.RegisterLibFunc(&fnIOIteratorNext, iokit, "IOIteratorNext")
		purego.RegisterLibFunc(&fnIORegistryEntryGetChildIterator, iokit, "IORegistryEntryGetChildIterator")
		purego.RegisterLibFunc(&fnIORegistryEntryCreateCFProperty, iokit, "IORegistryEntryCreateCFProperty")
		purego.RegisterLibFunc(&fnIOObjectRelease, iokit, "IOObjectRelease")

		purego.RegisterLibFunc(&fnCFStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&fnCFStringGetCString, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&fnCFGetTypeID, cf, "CFGetTypeID")
		purego.RegisterLibFunc(&fnCFStringGetTypeID, cf, "CFStringGetTypeID")
		purego.RegisterLibFunc(&fnCFArrayGetTypeID, cf, "CFArrayGetTypeID")
		purego.RegisterLibFunc(&fnCFDictionaryGetTypeID, cf, "CFDictionaryGetTypeID")
		purego.RegisterLibFunc(&fnCFNumberGetTypeID, cf, "CFNumberGetTypeID")
		purego.RegisterLibFunc(&fnCFArrayGetCount, cf, "CFArrayGetCount")
		purego.RegisterLibFunc(&fnCFArrayGetValueAtIndex, cf, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&fnCFDictionaryGetValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&fnCFNumberGetValue, cf, "CFNumberGetValue")
		purego.RegisterLibFunc(&fnCFRelease, cf, "CFRelease")

		cfKeyCreator = fnCFStringCreateWithCString(cfAllocatorDefault, "IOUserClientCreator", cfStringEncodingUTF8)
		cfKeyAppUsage = fnCFStringCreateWithCString(cfAllocatorDefault, "AppUsage", cfStringEncodingUTF8)
		cfKeyAccumulatedGPUTime = fnCFStringCreateWithCString(cfAllocatorDefault, "accumulatedGPUTime", cfStringEncodingUTF8)
		if cfKeyCreator == 0 || cfKeyAppUsage == 0 || cfKeyAccumulatedGPUTime == 0 {
			return
		}

		cfTypeIDString = fnCFStringGetTypeID()
		cfTypeIDArray = fnCFArrayGetTypeID()
		cfTypeIDDict = fnCFDictionaryGetTypeID()
		cfTypeIDNumber = fnCFNumberGetTypeID()
		darwinGPUReady = true
	})
}

// processGPUTime 返回当前进程在 macOS 上累计消耗的 GPU 时间（纳秒）及是否支持采样。
// 使用 purego 直接调用 IOKit 与 CoreFoundation，在 CGO_ENABLED=0 下同样生效。
func processGPUTime() (time.Duration, bool) {
	return processGPUTimeForPID(os.Getpid())
}

// processGPUTimeForPID 遍历 IOAccelerator 子节点累加指定 PID 的 GPU 耗时。
func processGPUTimeForPID(pid int) (time.Duration, bool) {
	initDarwinGPU()
	if !darwinGPUReady {
		return 0, false
	}

	matching := fnIOServiceMatching("IOAccelerator")
	if matching == 0 {
		return 0, false
	}
	var iter uint32
	if fnIOServiceGetMatchingServices(0, matching, &iter) != ioKernSuccess {
		return 0, false
	}
	defer fnIOObjectRelease(iter)

	var total int64
	var buf [256]byte
	for {
		service := fnIOIteratorNext(iter)
		if service == 0 {
			break
		}
		var childIter uint32
		if fnIORegistryEntryGetChildIterator(service, "IOService", &childIter) == ioKernSuccess {
			for {
				child := fnIOIteratorNext(childIter)
				if child == 0 {
					break
				}
				if matchUserClientPID(child, pid, &buf) {
					total += readAppUsageGPUTimeNS(child)
				}
				fnIOObjectRelease(child)
			}
			fnIOObjectRelease(childIter)
		}
		fnIOObjectRelease(service)
	}
	if total < 0 {
		total = 0
	}
	return time.Duration(total), true
}

// matchUserClientPID 判断 IOAccelerator UserClient 条目是否归属目标 PID。
func matchUserClientPID(child uint32, pid int, buf *[256]byte) bool {
	creator := fnIORegistryEntryCreateCFProperty(child, cfKeyCreator, cfAllocatorDefault, 0)
	if creator == 0 {
		return false
	}
	defer fnCFRelease(creator)
	if fnCFGetTypeID(creator) != cfTypeIDString {
		return false
	}
	if !fnCFStringGetCString(creator, &buf[0], int64(len(buf)), cfStringEncodingUTF8) {
		return false
	}
	n := bytes.IndexByte(buf[:], 0)
	if n < 0 {
		n = len(buf)
	}
	s := string(buf[:n])
	rest, ok := strings.CutPrefix(s, "pid ")
	if !ok {
		return false
	}
	if comma := strings.IndexByte(rest, ','); comma >= 0 {
		rest = rest[:comma]
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(rest))
	return err == nil && parsed == pid
}

// readAppUsageGPUTimeNS 读取 UserClient 的 AppUsage 数组并汇总累计 GPU 纳秒数。
func readAppUsageGPUTimeNS(child uint32) int64 {
	appUsage := fnIORegistryEntryCreateCFProperty(child, cfKeyAppUsage, cfAllocatorDefault, 0)
	if appUsage == 0 {
		return 0
	}
	defer fnCFRelease(appUsage)
	if fnCFGetTypeID(appUsage) != cfTypeIDArray {
		return 0
	}
	var total int64
	count := fnCFArrayGetCount(appUsage)
	for i := int64(0); i < count; i++ {
		item := fnCFArrayGetValueAtIndex(appUsage, i)
		if item == 0 || fnCFGetTypeID(item) != cfTypeIDDict {
			continue
		}
		val := fnCFDictionaryGetValue(item, cfKeyAccumulatedGPUTime)
		if val == 0 || fnCFGetTypeID(val) != cfTypeIDNumber {
			continue
		}
		var ns int64
		if fnCFNumberGetValue(val, cfNumberSInt64Type, &ns) && ns > 0 {
			total += ns
		}
	}
	return total
}
