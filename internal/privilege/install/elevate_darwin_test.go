//go:build darwin

package install

import (
	"os/exec"
	"strings"
	"testing"
)

// TestDarwinScriptQuoting_ExecutesCorrectly 用 osascript 实跑一遍引号拼接。
//
// 不带 administrator privileges，只验证「整条命令是一个 AppleScript 字符串」
// 这一语法要求；真实授权框无法在自动化里点击。
func TestDarwinScriptQuoting_ExecutesCorrectly(t *testing.T) {
	t.Parallel()

	command := shellQuote("/bin/echo") + shellJoin([]string{"hello world"})
	script := "do shell script " + osascriptQuote(command)
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("osascript: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "hello world" {
		t.Fatalf("输出 = %q, want %q", got, "hello world")
	}
}

// TestDarwinElevateSpec_CommandIsSingleString 断言提权脚本不会拆成多个字符串。
func TestDarwinElevateSpec_CommandIsSingleString(t *testing.T) {
	t.Parallel()

	spec, err := buildElevateSpec("darwin", "/tmp/my helper", []string{"install", "--force"})
	if err != nil {
		t.Fatalf("buildElevateSpec: %v", err)
	}
	script := spec.Args[1]
	if strings.Contains(script, `" '`) {
		t.Fatalf("命令被拆成多个字符串：%q", script)
	}
	if !strings.Contains(script, `'/tmp/my helper'`) {
		t.Fatalf("含空格的路径未被整体引用：%q", script)
	}
}
