package app

import (
	"context"
	"errors"
	"testing"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// fakeProxy 是同步返回结果的系统代理实现，done 在调用后关闭。
type fakeProxy struct {
	done   chan struct{}
	status sysproxy.Status
	curErr error
	actErr error
	got    sysproxy.Config
}

func (f *fakeProxy) Enable(_ context.Context, cfg sysproxy.Config) error {
	f.got = cfg
	defer close(f.done)
	return f.actErr
}

func (f *fakeProxy) Disable(context.Context) error {
	defer close(f.done)
	return f.actErr
}

func (f *fakeProxy) Current(context.Context) (sysproxy.Status, error) {
	defer close(f.done)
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

	f := &fakeProxy{done: make(chan struct{})}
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
		done:   make(chan struct{}),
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
		done:   make(chan struct{}),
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
