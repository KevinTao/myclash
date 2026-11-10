package app

import (
	"context"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// sysproxyManager 是系统代理能力的最小接口，生产实现是 sysproxy.Manager。
type sysproxyManager interface {
	// Enable 把系统代理指向 cfg。
	Enable(ctx context.Context, cfg sysproxy.Config) error
	// Disable 关闭系统代理。
	Disable(ctx context.Context) error
	// Current 读取系统当前设置。
	Current(ctx context.Context) (sysproxy.Status, error)
}

// 默认的代理地址，与内核混合端口一致。
const (
	DefaultProxyHost = "127.0.0.1"
	DefaultProxyPort = 7897
)

// SetSysproxy 注入系统代理实现，并设置要写入的主机与端口。
func (a *App) SetSysproxy(m sysproxyManager, host string, port int) {
	a.mu.Lock()
	a.proxy = m
	a.proxyHost, a.proxyPort = host, port
	a.mu.Unlock()
}

// RefreshSysproxy 读取系统当前代理状态并写入快照。
//
// 它反映系统真实值：用户在系统设置里手动改过之后，这里也随之变化（FR-019）。
func (a *App) RefreshSysproxy() {
	a.mu.RLock()
	m := a.proxy
	a.mu.RUnlock()

	if m == nil {
		return
	}

	go func() {
		st, err := m.Current(context.Background())
		if err != nil {
			kind := errs.KindOf(err)
			a.publish(func(s *Snapshot) {
				s.Sysproxy = SysproxyView{Host: st.Host, Port: st.Port, Kind: string(kind)}
			})
			return
		}
		a.publish(func(s *Snapshot) {
			s.Sysproxy = SysproxyView{Enabled: st.Enabled, Host: st.Host, Port: st.Port}
		})
	}()
}

// ApplySysproxy 按 enabled 启用或关闭系统代理，过程写进快照。
func (a *App) ApplySysproxy(enabled bool) {
	a.mu.RLock()
	m, host, port := a.proxy, a.proxyHost, a.proxyPort
	a.mu.RUnlock()

	if m == nil {
		a.publish(func(s *Snapshot) {
			s.Sysproxy = SysproxyView{Kind: string(errs.KindUnsupported)}
		})
		return
	}

	a.publish(func(s *Snapshot) {
		s.Sysproxy.Busy = true
		s.Sysproxy.Kind = ""
	})

	go func() {
		var err error
		if enabled {
			err = m.Enable(context.Background(), sysproxy.Config{Host: host, Port: port})
		} else {
			err = m.Disable(context.Background())
		}
		if err != nil {
			kind := errs.KindOf(err)
			a.publish(func(s *Snapshot) {
				s.Sysproxy.Busy = false
				s.Sysproxy.Kind = string(kind)
			})
			return
		}
		a.publish(func(s *Snapshot) {
			s.Sysproxy = SysproxyView{Enabled: enabled, Host: host, Port: port}
		})
	}()
}
