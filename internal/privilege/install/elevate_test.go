package install

import (
	"context"
	"github.com/myclash/myclash/internal/errs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildElevateSpec_ThreePlatforms(t *testing.T) {
	t.Parallel()

	args := []string{"install", "--app", "/Applications/MyClash.app/Contents/MacOS/MyClash"}

	spec, err := buildElevateSpec("darwin", "/Library/PrivilegedHelperTools/myclash-helper", args)
	if err != nil {
		t.Fatalf("darwin: %v", err)
	}
	if spec.Command != "osascript" || len(spec.Args) != 2 || spec.Args[0] != "-e" {
		t.Fatalf("darwin spec = %+v", spec)
	}
	script := spec.Args[1]
	if !strings.Contains(script, "with administrator privileges") ||
		!strings.Contains(script, "/Library/PrivilegedHelperTools/myclash-helper") ||
		!strings.Contains(script, "--app") {
		t.Fatalf("AppleScript = %q", script)
	}
	// do shell script 只接受一个字符串：命令必须以单个 AppleScript 字符串
	// 传入（外层一对双引号），不能出现「" 'cmd'」这种相邻字符串写法。
	if !strings.HasPrefix(script, `do shell script "`) ||
		!strings.HasSuffix(script, `" with administrator privileges`) {
		t.Fatalf("AppleScript 不是单个字符串参数：%q", script)
	}
	if strings.Contains(script, `" '`) {
		t.Fatalf("AppleScript 把命令拆成了多个字符串（授权框不会弹出）：%q", script)
	}
	if !strings.Contains(script, `'/Library/PrivilegedHelperTools/myclash-helper'`) {
		t.Fatalf("helper 路径未被 shell 引号包裹：%q", script)
	}

	spec, err = buildElevateSpec("linux", "/usr/local/libexec/myclash-helper", args)
	if err != nil {
		t.Fatalf("linux: %v", err)
	}
	if spec.Command != "pkexec" || spec.Args[0] != "/usr/local/libexec/myclash-helper" {
		t.Fatalf("linux spec = %+v", spec)
	}

	spec, err = buildElevateSpec("windows", `/Program Files/MyClash/myclash-helper.exe`, args)
	if err != nil {
		t.Fatalf("windows: %v", err)
	}
	if spec.Command != "" {
		t.Fatalf("windows 应走 ShellExecute runas，得到 %+v", spec)
	}

	if _, err := buildElevateSpec("plan9", "/bin/helper", args); errs.KindOf(err) != errs.KindUnsupported {
		t.Fatalf("不支持的平台 KindOf = %q", errs.KindOf(err))
	}
}

func TestInstall_UsesElevation(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := Install(context.Background(), f.opts, true); err != nil {
		t.Fatalf("Install: %v", err)
	}
	commands := f.runner.commands()
	if len(commands) != 1 {
		t.Fatalf("提权命令数 = %d：%v", len(commands), commands)
	}
	switch runtime.GOOS {
	case "darwin":
		if !strings.HasPrefix(commands[0], "osascript ") ||
			!strings.Contains(commands[0], "administrator privileges") {
			t.Fatalf("macOS 提权命令 = %q", commands[0])
		}
	case "linux":
		if !strings.HasPrefix(commands[0], "pkexec ") {
			t.Fatalf("Linux 提权命令 = %q", commands[0])
		}
	default:
		t.Skip("本平台跳过提权命令断言")
	}
}

func TestCopyFileAtomic_CopiesContentAndMode(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "out", "dst")
	if err := os.WriteFile(src, []byte("hello"), 0o600); err != nil {
		t.Fatalf("写源文件: %v", err)
	}
	if err := CopyFileAtomic(src, dst, 0o755); err != nil {
		t.Fatalf("CopyFileAtomic: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("读取目标: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("内容 = %q", data)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("权限 = %v", info.Mode().Perm())
	}
}

func TestManualInstallHint_ContainsHelperAndSubcommand(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	hint := ManualInstallHint(f.opts)
	if !strings.Contains(hint, "install") || !strings.Contains(hint, "--force") {
		t.Fatalf("手动命令 = %q", hint)
	}
}

// firstRequiredCommand 返回第一条不可忽略的命令名。

func TestCopyFileAtomic_MissingSourceFails(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := CopyFileAtomic(filepath.Join(dir, "absent"), filepath.Join(dir, "out"), 0o755); err == nil {
		t.Fatal("源文件不存在应报错")
	}
}

func TestUninstall_UsesInstalledHelperAndSubcommand(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := LocalInstall(context.Background(), f.opts); err != nil {
		t.Fatalf("InstallLocal: %v", err)
	}
	f.runner.cmds = nil
	if err := Uninstall(context.Background(), f.opts); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	commands := f.runner.commands()
	if len(commands) != 1 {
		t.Fatalf("提权命令数 = %d：%v", len(commands), commands)
	}
	if !strings.Contains(commands[0], "uninstall") {
		t.Fatalf("应调用 uninstall 子命令：%q", commands[0])
	}
	if !strings.Contains(commands[0], f.opts.Paths.Helper) {
		t.Fatalf("应优先使用已安装的 helper：%q", commands[0])
	}
}
