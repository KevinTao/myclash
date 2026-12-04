package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// fakeProxy 是同步返回结果的系统代理实现，done 在每次调用后收到一个信号。
type fakeProxy struct {
	done   chan struct{}
	status sysproxy.Status
	curErr error
	actErr error
	got    sysproxy.Config
}

// signal 通知一次调用完成；用发送而不是关闭，允许多次调用。
func (f *fakeProxy) signal() {
	select {
	case f.done <- struct{}{}:
	default:
	}
}

func (f *fakeProxy) Enable(_ context.Context, cfg sysproxy.Config) error {
	f.got = cfg
	defer f.signal()
	return f.actErr
}

func (f *fakeProxy) Disable(context.Context) error {
	defer f.signal()
	return f.actErr
}

func (f *fakeProxy) Current(context.Context) (sysproxy.Status, error) {
	defer f.signal()
	return f.status, f.curErr
}

func newProxyTestApp(f *fakeProxy) (*App, <-chan struct{}) {
	a := New()
	a.schedule = func(*App) {}
	a.SetSysproxy(f, "127.0.0.1", 7897)

	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }
	return a, published
}

func TestApplySysproxy_Enable_UpdatesState(t *testing.T) {
	t.Parallel()

	f := &fakeProxy{done: make(chan struct{}, 4)}
	a, published := newProxyTestApp(f)

	a.ApplySysproxy(true)
	<-published
	a.flush()

	if !a.Snapshot().Sysproxy.Busy {
		t.Fatal("应用期间应为进行中")
	}

	<-f.done
	<-published
	a.flush()

	snap := a.Snapshot().Sysproxy
	if snap.Busy || !snap.Enabled {
		t.Fatalf("状态 = %+v, want 已启用且非进行中", snap)
	}
	if f.got.Host != "127.0.0.1" || f.got.Port != 7897 {
		t.Fatalf("写入的地址 = %+v", f.got)
	}
}

func TestApplySysproxy_PrivilegeDenied_ReportsKind(t *testing.T) {
	t.Parallel()

	f := &fakeProxy{
		done:   make(chan struct{}, 4),
		actErr: errs.Wrap(errs.KindNoPrivilege, "设置系统代理", errors.New("must be root")),
	}
	a, published := newProxyTestApp(f)

	a.ApplySysproxy(true)
	<-published
	a.flush()
	<-f.done
	<-published
	a.flush()

	snap := a.Snapshot().Sysproxy
	if snap.Kind != string(errs.KindNoPrivilege) {
		t.Fatalf("Kind = %q, want %q", snap.Kind, errs.KindNoPrivilege)
	}
	if snap.Enabled {
		t.Fatal("失败时不应报告为已启用")
	}
}

func TestRefreshSysproxy_ReflectsSystemState(t *testing.T) {
	t.Parallel()

	f := &fakeProxy{
		done:   make(chan struct{}, 4),
		status: sysproxy.Status{Enabled: true, Host: "127.0.0.1", Port: 7897},
	}
	a, published := newProxyTestApp(f)

	a.RefreshSysproxy()
	<-f.done
	<-published
	a.flush()

	snap := a.Snapshot().Sysproxy
	if !snap.Enabled || snap.Port != 7897 {
		t.Fatalf("状态 = %+v, want 已启用 7897", snap)
	}
}

func TestApplySysproxy_WithoutManager_ReportsUnsupported(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.ApplySysproxy(true)
	a.flush()

	if got := a.Snapshot().Sysproxy.Kind; got != string(errs.KindUnsupported) {
		t.Fatalf("Kind = %q, want %q", got, errs.KindUnsupported)
	}
}

func TestApplySysproxy_WritesAndClearsMarker(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)
	f := &fakeProxy{done: make(chan struct{}, 4)}
	a.SetSysproxy(f, "127.0.0.1", 7897)

	published := make(chan struct{}, 8)
	a.onPublish = func() { published <- struct{}{} }

	a.ApplySysproxy(true)
	<-published
	<-f.done
	<-published
	a.flush()

	marker := filepath.Join(dir, "sysproxy.active")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("开启系统代理后应留下标记：%v", err)
	}

	a.ApplySysproxy(false)
	<-published
	<-f.done
	<-published
	a.flush()

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("关闭系统代理后标记应删除，err=%v", err)
	}
}

func TestAdoptLeftoverSysproxy_ClearsAfterCrash(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)
	f := &fakeProxy{done: make(chan struct{}, 4)}
	a.SetSysproxy(f, "127.0.0.1", 7897)

	marker := filepath.Join(dir, "sysproxy.active")
	if err := os.WriteFile(marker, []byte("active\n"), 0o600); err != nil {
		t.Fatalf("伪造残留标记: %v", err)
	}

	a.adoptLeftoverSysproxy()

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("处理后标记应删除，err=%v", err)
	}
	select {
	case <-f.done:
	default:
		t.Fatal("应调用一次 Disable 还原系统代理")
	}
}

type blockingCurrentProxy struct {
	fakeProxy
	currentStarted chan struct{}
	releaseCurrent chan struct{}
	disableStarted chan struct{}
	releaseDisable chan struct{}
	enableCalls    int
}

func (b *blockingCurrentProxy) Enable(ctx context.Context, cfg sysproxy.Config) error {
	b.enableCalls++
	return b.fakeProxy.Enable(ctx, cfg)
}

func (b *blockingCurrentProxy) Disable(ctx context.Context) error {
	if b.disableStarted != nil {
		close(b.disableStarted)
	}
	if b.releaseDisable != nil {
		<-b.releaseDisable
	}
	return b.fakeProxy.Disable(ctx)
}

func (b *blockingCurrentProxy) Current(ctx context.Context) (sysproxy.Status, error) {
	if b.currentStarted != nil {
		select {
		case b.currentStarted <- struct{}{}:
		default:
		}
	}
	if b.releaseCurrent != nil {
		<-b.releaseCurrent
	}
	return b.fakeProxy.Current(ctx)
}

func TestRefreshSysproxyAndNetworkRevalidate_DoNotReenableAfterDisable(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	f := &blockingCurrentProxy{
		fakeProxy: fakeProxy{
			done:   make(chan struct{}, 4),
			status: sysproxy.Status{Enabled: true, Host: "127.0.0.1", Port: 7897},
		},
		currentStarted: make(chan struct{}, 2),
		releaseCurrent: make(chan struct{}),
		disableStarted: make(chan struct{}),
		releaseDisable: make(chan struct{}),
	}
	a.SetSysproxy(f, "127.0.0.1", 7897)
	a.publish(func(s *Snapshot) {
		s.Sysproxy = SysproxyView{Enabled: true, Host: "127.0.0.1", Port: 7897}
	})
	a.flush()

	// 1. 先触发一次 RefreshSysproxy，让它在 Disable 之前读到旧的 Enabled=true 并卡住。
	a.RefreshSysproxy()
	<-f.currentStarted

	// 2. 用户关闭系统代理；Disable 正在进行时模拟 utun 卸载触发网络变化重校验。
	a.ApplySysproxy(false)
	<-f.disableStarted
	a.RevalidateNetworkState(context.Background())
	<-f.currentStarted // 网络重校验已在关闭期间发起第二次读取。

	// 3. 放行 Disable，再放行之前过期的 RefreshSysproxy。
	close(f.releaseDisable)
	<-f.done
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy && !s.Sysproxy.Enabled })
	close(f.releaseCurrent)
	time.Sleep(30 * time.Millisecond)
	a.flush()

	if f.enableCalls != 0 {
		t.Fatalf("关闭系统代理期间网络重校验不应重新开启系统代理，enableCalls=%d", f.enableCalls)
	}
	if a.Snapshot().Sysproxy.Enabled {
		t.Fatalf("过期 RefreshSysproxy 不应把已关闭的系统代理翻回开启：%+v", a.Snapshot().Sysproxy)
	}
}

func TestAdoptLeftoverSysproxy_NoMarker_DoesNothing(t *testing.T) {
	t.Parallel()

	a := New()
	a.SetDataDir(t.TempDir())
	f := &fakeProxy{done: make(chan struct{}, 4)}
	a.SetSysproxy(f, "127.0.0.1", 7897)

	a.adoptLeftoverSysproxy()

	select {
	case <-f.done:
		t.Fatal("没有残留标记时不应触碰系统代理")
	default:
	}
}

func TestRefreshSysproxy_IgnoresMismatchedPort(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	f := &fakeProxy{
		done:   make(chan struct{}, 2),
		status: sysproxy.Status{Enabled: true, Host: "127.0.0.1", Port: 9999},
	}
	a.SetSysproxy(f, "127.0.0.1", 7897)
	a.RefreshSysproxy()
	<-f.done
	a.flush()

	if a.Snapshot().Sysproxy.Enabled {
		t.Fatalf("系统代理端口与内核不一致时不应显示已开启：%+v", a.Snapshot().Sysproxy)
	}
}
