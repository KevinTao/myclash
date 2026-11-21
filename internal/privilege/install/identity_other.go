//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !windows

package install

// currentIdentity 在不支持的平台返回零值身份。
func currentIdentity() (uint32, uint32, string) { return 0, 0, "" }
