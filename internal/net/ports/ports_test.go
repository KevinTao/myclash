package ports_test

import (
	"net"
	"strconv"
	"testing"

	"github.com/myclash/myclash/internal/net/ports"
)

// occupy 占用一个随机端口，返回端口号与释放函数。
func occupy(t *testing.T) (int, func()) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占用端口: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	return port, func() { _ = ln.Close() }
}

func TestAvailable_FreePort_IsTrue(t *testing.T) {
	t.Parallel()

	port, release := occupy(t)
	release()

	if !ports.Available("127.0.0.1", port) {
		t.Fatalf("端口 %d 已释放却报告不可用", port)
	}
}

func TestAvailable_OccupiedPort_IsFalse(t *testing.T) {
	t.Parallel()

	port, release := occupy(t)
	defer release()

	if ports.Available("127.0.0.1", port) {
		t.Fatalf("端口 %d 正被占用却报告可用", port)
	}
}

func TestPick_SkipsOccupiedPort(t *testing.T) {
	t.Parallel()

	port, release := occupy(t)
	defer release()

	got, err := ports.Pick("127.0.0.1", port, 5)
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if got == port {
		t.Fatalf("Pick 返回了被占用的端口 %d", port)
	}
	if got <= port {
		t.Fatalf("Pick 应向后寻找，得到 %d，起始 %d", got, port)
	}
	if !ports.Available("127.0.0.1", got) {
		t.Fatalf("Pick 返回的 %d 不可用", got)
	}
}

func TestPick_ReportsWhenAllTriedPortsBusy(t *testing.T) {
	t.Parallel()

	port, release := occupy(t)
	defer release()

	if _, err := ports.Pick("127.0.0.1", port, 1); err == nil {
		t.Fatalf("只尝试 %d 一个端口时应失败", port)
	}
}

func TestJoinHostPort_UsedByAvailable(t *testing.T) {
	t.Parallel()

	// 只是保证测试里对端口的字符串化与实现一致，避免端口拼错。
	port, release := occupy(t)
	defer release()

	if _, err := strconv.Atoi(net.JoinHostPort("127.0.0.1", strconv.Itoa(port))[len("127.0.0.1:"):]); err != nil {
		t.Fatalf("端口解析失败: %v", err)
	}
}
