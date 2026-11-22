package app

import (
	"errors"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
)

// fakeAutostart 是系统登录项的测试替身。
type fakeAutostart struct {
	openAtLogin      bool
	wasOpenedAtLogin bool
	setErr           error
	setCalls         []bool
}

func (f *fakeAutostart) OpenAtLogin() bool      { return f.openAtLogin }
func (f *fakeAutostart) WasOpenedAtLogin() bool { return f.wasOpenedAtLogin }
func (f *fakeAutostart) SetOpenAtLogin(open bool) error {
	f.setCalls = append(f.setCalls, open)
	if f.setErr != nil {
		return f.setErr
	}
	f.openAtLogin = open
	return nil
}

func TestSetAutoLaunch_PersistsAndRollsBackOnError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	fake := &fakeAutostart{}
	a.SetAutostart(fake)

	if err := a.SetAutoLaunch(true); err != nil {
		t.Fatalf("SetAutoLaunch(true): %v", err)
	}
	a.flush()
	if !a.Snapshot().Settings.AutoLaunch || !a.Snapshot().Settings.Config.EnableAutoLaunch {
		t.Fatalf("开启自启未同步：%+v", a.Snapshot().Settings)
	}

	// 写入登录项失败时回滚，不覆盖磁盘偏好。
	fake.setErr = errors.New("login item denied")
	if err := a.SetAutoLaunch(false); err == nil {
		t.Fatal("期望 SetAutoLaunch 失败")
	}
	a.flush()
	if !a.Snapshot().Settings.AutoLaunch {
		t.Fatal("失败后快照应回退真实登录项状态")
	}
	loaded, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("Load verge: %v", err)
	}
	if !loaded.EnableAutoLaunch {
		t.Fatal("失败后磁盘偏好不应被改写")
	}
}

func TestShouldStartSilently_RequiresLoginLaunchAndPreference(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	fake := &fakeAutostart{wasOpenedAtLogin: false}
	a.SetAutostart(fake)

	if err := a.SetSilentStart(true); err != nil {
		t.Fatalf("SetSilentStart(true): %v", err)
	}
	if a.ShouldStartSilently() {
		t.Fatal("手动启动时不应静默")
	}

	fake.wasOpenedAtLogin = true
	if !a.ShouldStartSilently() {
		t.Fatal("登录项拉起且开启静默启动时应返回 true")
	}

	if err := a.SetSilentStart(false); err != nil {
		t.Fatalf("SetSilentStart(false): %v", err)
	}
	if a.ShouldStartSilently() {
		t.Fatal("关闭静默启动后不应静默")
	}
}
