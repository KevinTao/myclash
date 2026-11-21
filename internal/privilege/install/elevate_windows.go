//go:build windows

package install

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/myclash/myclash/internal/errs"
)

// shellExecuteExInfo 是 SHELLEXECUTEINFOW 的最小映射。
type shellExecuteExInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           windows.Handle
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       windows.Handle
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      windows.Handle
	dwHotKey       uint32
	hIconOrMonitor windows.Handle
	hProcess       windows.Handle
}

// SEE_MASK_NOCLOSEPROCESS 让 ShellExecuteExW 返回进程句柄。
const seeMaskNoCloseProcess = 0x00000040

// shellExecuteRunas 用 ShellExecuteW 的 runas 动词启动提权进程并等待退出。
func shellExecuteRunas(ctx context.Context, file string, args []string) error {
	proc := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return errs.Wrap(errs.KindNoPrivilege, "提权执行", err)
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return errs.Wrap(errs.KindNoPrivilege, "提权执行", err)
	}
	paramPtr, err := windows.UTF16PtrFromString(joinWindowsArgs(args))
	if err != nil {
		return errs.Wrap(errs.KindNoPrivilege, "提权执行", err)
	}

	info := shellExecuteExInfo{
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verb,
		lpFile:       filePtr,
		lpParameters: paramPtr,
		nShow:        windows.SW_HIDE,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	ret, _, callErr := proc.Call(uintptr(unsafe.Pointer(&info)))
	if ret == 0 {
		return errs.Wrap(errs.KindNoPrivilege, "提权执行", userCancelled(callErr))
	}
	if info.hProcess == 0 {
		return nil
	}
	defer windows.CloseHandle(info.hProcess) //nolint:errcheck // 关闭失败不影响结果

	if err := waitProcess(ctx, info.hProcess); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return errs.Wrap(errs.KindNoPrivilege, "提权执行", err)
	}
	if code != 0 {
		return errs.Wrap(errs.KindNoPrivilege, "提权执行",
			fmt.Errorf("提权进程退出码 %d", code))
	}
	return nil
}

// waitProcess 等待进程退出，期间响应上下文取消。
func waitProcess(ctx context.Context, handle windows.Handle) error {
	for {
		event, err := windows.WaitForSingleObject(handle, 100)
		if err != nil {
			return errs.Wrap(errs.KindNoPrivilege, "提权执行", err)
		}
		switch event {
		case windows.WAIT_OBJECT_0:
			return nil
		case uint32(windows.WAIT_TIMEOUT):
			select {
			case <-ctx.Done():
				return errs.Wrap(errs.KindTimeout, "提权执行", ctx.Err())
			default:
			}
		default:
			return errs.Wrap(errs.KindNoPrivilege, "提权执行",
				errors.New("等待提权进程失败"))
		}
	}
}

// joinWindowsArgs 把参数拼成 Windows 命令行。
func joinWindowsArgs(args []string) string {
	out := ""
	for i, arg := range args {
		if i > 0 {
			out += " "
		}
		out += windows.EscapeArg(arg)
	}
	return out
}

// userCancelled 把 UAC 取消映射成「授权被拒」。
func userCancelled(callErr error) error {
	if errors.Is(callErr, windows.ERROR_CANCELLED) {
		return errors.New("用户取消了管理员授权")
	}
	return fmt.Errorf("无法启动提权进程: %w", callErr)
}
