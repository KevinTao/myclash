package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/net/sysproxy"
)

// waitNote 等待快照里出现包含 want 的提示。
func waitNote(t *testing.T, a *App, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		a.flush()
		for _, note := range a.Snapshot().System.Notes {
			if note == want {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待提示超时：%v", a.Snapshot().System.Notes)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestNotifyNetworkChange_OfflineSkipsWrites(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	a, _ := guardApp(t, proxy)
	a.startNetworkWatcher(context.Background(), 10*time.Millisecond)
	t.Cleanup(a.StopNetworkWatch)

	a.NotifyNetworkChange(false)
	waitNote(t, a, "网络离线，已暂停代理校验")
	if proxy.enableCount() != 0 {
		t.Fatal("离线不应重写系统代理")
	}
}

func TestNotifyNetworkChange_OnlineRewritesAndVerifiesTun(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: false}}
	a, dir := guardApp(t, proxy)
	// 用户已开启系统代理和 TUN，切换网络后系统代理丢失。
	a.proxyDesired.Store(true)
	a.publish(func(s *Snapshot) {
		s.Sysproxy = SysproxyView{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}
		s.System.Tun = TunView{Enabled: true, Active: true}
	})
	a.flush()
	a.SetTunVerifier(func(context.Context, TunSettingsView) (string, error) {
		return "", errors.New("missing interface")
	})
	a.startNetworkWatcher(context.Background(), 10*time.Millisecond)
	t.Cleanup(a.StopNetworkWatch)

	a.NotifyNetworkChange(true)
	deadline := time.Now().Add(3 * time.Second)
	for proxy.enableCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("在线后未重写系统代理：%+v", a.Snapshot().Sysproxy)
		}
		time.Sleep(5 * time.Millisecond)
	}
	deadline = time.Now().Add(3 * time.Second)
	for {
		found := false
		for _, f := range a.Failures() {
			if f.ID == failureTunVerify {
				found = true
			}
		}
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("TUN 核实失败应写入失败项：%+v", a.Failures())
		}
		time.Sleep(5 * time.Millisecond)
	}
	_ = dir
}

func TestRevalidateNetworkState_NoWritesWhenSysproxyOff(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: false}}
	a, _ := guardApp(t, proxy)
	a.publish(func(s *Snapshot) { s.Sysproxy = SysproxyView{Enabled: false} })
	a.flush()
	a.RevalidateNetworkState(context.Background())
	if proxy.enableCount() != 0 {
		t.Fatal("系统代理关闭时不应重写")
	}
}

func TestRevalidateNetworkState_DisabledBeforeSnapshotCommit(t *testing.T) {
	proxy := &guardProxy{}
	a, _ := guardApp(t, proxy)
	a.publish(func(s *Snapshot) { s.Sysproxy.Enabled = true })
	a.flush()
	a.proxyDesired.Store(true)
	published := make(chan struct{}, 16)
	a.onPublish = func() { published <- struct{}{} }
	a.ApplySysproxy(false)
	<-published // 开始关闭
	<-published // 关闭完成，界面还未刷新
	seq := a.sysproxySeq.Load()
	a.RevalidateNetworkState(context.Background())
	if a.sysproxySeq.Load() != seq {
		t.Fatal("网络事件根据旧的界面状态重新提交了开启请求")
	}
}

func TestNotifyNetworkChange_BurstTriggersOnce(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: false}}
	a, _ := guardApp(t, proxy)
	a.publish(func(s *Snapshot) {
		s.Sysproxy = SysproxyView{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}
	})
	a.flush()
	w := a.startNetworkWatcher(context.Background(), 30*time.Millisecond)
	t.Cleanup(a.StopNetworkWatch)

	for i := 0; i < 6; i++ {
		a.NotifyNetworkChange(i%2 == 0)
		time.Sleep(2 * time.Millisecond)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		_, fired := w.Stats()
		if fired > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("事件未触发重校验")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(80 * time.Millisecond)
	_, fired := w.Stats()
	if fired != 1 {
		t.Fatalf("重校验次数 = %d, want 1", fired)
	}
}
