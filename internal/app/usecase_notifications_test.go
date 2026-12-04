package app

import (
	"errors"
	"strings"
	"testing"
)

func TestSysproxyToggle_SendsSystemNotificationOnlyOnStateChange(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())
	var rec notificationRecorder
	a.SetNotifyFunc(rec.record)

	mgr := &fakeProxy{done: make(chan struct{}, 4)}
	a.SetSysproxy(mgr, "127.0.0.1", 7897)

	// 首次开启：应发送系统通知，且不进入应用内 Toast 队列。
	a.ApplySysproxy(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy && s.Sysproxy.Enabled })
	calls := rec.list()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "系统代理已开启|") {
		t.Fatalf("首次开启系统代理通知不符：%v", calls)
	}
	if len(a.Snapshot().Notices) != 0 {
		t.Fatalf("系统代理开启不应产生应用内 Toast：%+v", a.Snapshot().Notices)
	}

	// 已开启时重复应用：状态未变，不应重复发送通知。
	a.ApplySysproxy(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy && s.Sysproxy.Enabled })
	if got := len(rec.list()); got != 1 {
		t.Fatalf("重复应用系统代理不应再次通知，got %d (%v)", got, rec.list())
	}

	// 关闭：应发送关闭通知。
	a.ApplySysproxy(false)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy && !s.Sysproxy.Enabled })
	calls = rec.list()
	if len(calls) != 2 || !strings.HasPrefix(calls[1], "系统代理已关闭|") {
		t.Fatalf("关闭系统代理通知不符：%v", calls)
	}
}

func TestHighFreqCopyAndSave_SilentOnSuccessErrorToastOnFailure(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())
	var rec notificationRecorder
	a.SetNotifyFunc(rec.record)

	// 复制成功：静默，无系统通知也无应用内 Toast。
	a.SetClipboardFunc(func(string) error { return nil })
	if err := a.CopyConnectionText("1.1.1.1:443"); err != nil {
		t.Fatalf("CopyConnectionText: %v", err)
	}
	a.FlushForTest()
	if len(a.Snapshot().Notices) != 0 || len(rec.list()) != 0 {
		t.Fatalf("复制成功应静默：notices=%+v sys=%v", a.Snapshot().Notices, rec.list())
	}

	// 复制失败：仅产生一条应用内 error Toast，不发系统通知。
	a.SetClipboardFunc(func(string) error { return errors.New("clipboard locked") })
	if err := a.CopyConnectionText("1.1.1.1:443"); err == nil {
		t.Fatal("期望复制返回错误")
	}
	a.FlushForTest()
	notices := a.Snapshot().Notices
	if len(notices) != 1 || notices[0].Kind != "error" || notices[0].Title != "复制失败" {
		t.Fatalf("复制失败应产生单条错误 Toast：%+v", notices)
	}
	if len(rec.list()) != 0 {
		t.Fatalf("复制失败不应发系统通知：%v", rec.list())
	}

	// 保存配置正文失败：产生应用内 error Toast，不发系统通知。
	if err := a.SaveProfileBody("missing-uid", "mixed-port: 7897\n"); err == nil {
		t.Fatal("期望保存不存在的配置返回错误")
	}
	a.FlushForTest()
	notices = a.Snapshot().Notices
	if len(notices) != 2 || notices[1].Kind != "error" || notices[1].Title != "保存配置失败" {
		t.Fatalf("保存配置失败应追加错误 Toast：%+v", notices)
	}
	if len(rec.list()) != 0 {
		t.Fatalf("保存失败不应发系统通知：%v", rec.list())
	}
}
