//go:build windows

package install

import (
	"log/slog"

	"golang.org/x/sys/windows"
)

// currentIdentity 返回当前进程用户的 SID；unix 字段为 0。
func currentIdentity() (uint32, uint32, string) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		slog.Warn("读取当前用户令牌失败", "err", err)
		return 0, 0, ""
	}
	defer token.Close() //nolint:errcheck // 关闭失败不影响判定

	user, err := token.GetTokenUser()
	if err != nil || user.User.Sid == nil {
		slog.Warn("读取当前用户 SID 失败", "err", err)
		return 0, 0, ""
	}
	return 0, 0, user.User.Sid.String()
}
