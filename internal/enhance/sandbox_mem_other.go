//go:build !linux && !darwin && !windows

package enhance

// platformRSS 在不支持读取 RSS 的平台返回 errRSSUnsupported。
func platformRSS(int) (int64, error) { return 0, errRSSUnsupported }
