package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
	"github.com/myclash/myclash/internal/privilege/proto"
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

// sysproxyInterval 是系统代理状态的校验周期：用户在系统设置里手动改过之后，
// 界面最多在这个周期内跟上（需求 FR-019）。
const sysproxyInterval = 5 * time.Second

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
	m, wantPort := a.proxy, a.proxyPort
	a.mu.RUnlock()

	if m == nil {
		return
	}

	go func() {
		st, err := m.Current(context.Background())
		if err != nil {
			kind := errs.KindOf(err)
			a.publish(func(s *Snapshot) {
				if s.Sysproxy.Kind == string(kind) && s.Sysproxy.Busy {
					return
				}
				s.Sysproxy = SysproxyView{Host: st.Host, Port: st.Port, Kind: string(kind)}
			})
			return
		}
		enabled := st.Enabled
		if enabled && st.PACURL == "" && wantPort > 0 && st.Port > 0 && st.Port != wantPort {
			enabled = false
		}
		bypassSummary := strings.Join(st.Bypass, ", ")
		next := SysproxyView{
			Enabled:       enabled,
			Host:          st.Host,
			Port:          st.Port,
			PACURL:        st.PACURL,
			BypassSummary: bypassSummary,
		}
		a.publish(func(s *Snapshot) {
			// 值没变就不写，避免每 5 秒触发一次无意义重绘。
			if s.Sysproxy == next {
				return
			}
			s.Sysproxy = next
			s.Settings.SysproxyDetail = SysproxyDetailView{
				Enabled:       st.Enabled,
				Host:          st.Host,
				Port:          st.Port,
				PACURL:        st.PACURL,
				BypassSummary: bypassSummary,
			}
		})
	}()
}

// startSysproxyWatch 周期校验系统代理状态，直到 stopSysproxyWatch。
func (a *App) startSysproxyWatch() {
	a.stopSysproxyWatch()

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.sysproxyCancel = cancel
	a.mu.Unlock()

	go func() {
		ticker := time.NewTicker(sysproxyInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.RefreshSysproxy()
			}
		}
	}()
}

// stopSysproxyWatch 停止周期校验；可重复调用。
func (a *App) stopSysproxyWatch() {
	a.mu.Lock()
	cancel := a.sysproxyCancel
	a.sysproxyCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// adoptLeftoverSysproxy 处理上次异常退出留下的系统代理。
//
// 应用在写入系统代理后落一个标记；正常退出会删掉它。启动时若标记还在，
// 说明上次是被强杀或崩溃的，此时把系统代理还原，避免把用户机器留在
// 「指向一个没在运行的内核」的状态（需求 FR-025）。
func (a *App) adoptLeftoverSysproxy() {
	path := a.sysproxyMarkerPath()
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}

	a.mu.RLock()
	m := a.proxy
	a.mu.RUnlock()
	if m != nil {
		_ = m.Disable(context.Background())
	}
	_ = os.Remove(path)
	slog.Info("检测到上次异常退出，已还原系统代理")
}

// sysproxyMarkerPath 返回残留标记的路径；没有数据目录时为空。
func (a *App) sysproxyMarkerPath() string {
	dir := a.DataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "sysproxy.active")
}

// writeSysproxyMarker 在开启系统代理后落标记，关闭时删除。
func (a *App) writeSysproxyMarker(active bool) {
	path := a.sysproxyMarkerPath()
	if path == "" {
		return
	}
	// 数据目录已不存在（退出或测试收尾）时不再重建文件。
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		return
	}
	if !active {
		_ = os.Remove(path)
		return
	}
	if err := os.WriteFile(path, []byte("active\n"), 0o600); err != nil {
		slog.Warn("写入系统代理标记失败", "err", err)
	}
}

// selftestCheck 让 errs 与 log 在本文件被引用。
var _ = errs.KindUnknown

// ApplySysproxy 按 enabled 启用或关闭系统代理，过程写进快照。
//
// 权限不足且提权服务可用时，经 helper 的特权路径重试一次（FR-034）；
// 其它错误不转投，避免把普通失败变成服务故障。
func (a *App) ApplySysproxy(enabled bool) {
	a.mu.RLock()
	m := a.proxy
	a.mu.RUnlock()
	if m == nil {
		a.publish(func(s *Snapshot) {
			s.Sysproxy = SysproxyView{Kind: string(errs.KindUnsupported)}
		})
		return
	}

	if !enabled {
		a.proxyDesired.Store(false)
	}
	a.publish(func(s *Snapshot) {
		s.Sysproxy.Busy = true
		s.Sysproxy.Kind = ""
	})

	go func() {
		err := a.applySysproxyWithFallback(context.Background(), enabled)
		a.finishSysproxyApply(enabled, err)
	}()
}

// applySysproxyWithFallback 先本进程写入，权限不足时经服务重试一次。
func (a *App) applySysproxyWithFallback(ctx context.Context, enabled bool) error {
	err := a.applySysproxyOnce(ctx, enabled)
	if err == nil || errs.KindOf(err) != errs.KindNoPrivilege {
		return err
	}
	if retryErr := a.applySysproxyViaService(ctx, enabled); retryErr == nil {
		return nil
	}
	return err
}

// finishSysproxyApply 根据写入结果更新快照、标记与失败项。
func (a *App) finishSysproxyApply(enabled bool, err error) {
	if err != nil {
		slog.Warn("应用系统代理失败", "enabled", enabled, "err", logger.Sanitize(err.Error()))
		kind := errs.KindOf(err)
		a.publish(func(s *Snapshot) {
			s.Sysproxy.Busy = false
			s.Sysproxy.Kind = string(kind)
		})
		if kind == errs.KindNoPrivilege {
			a.AddFailure(PendingFailure{
				ID: "sysproxy:write", Kind: "service",
				Message: "写入系统代理需要管理员权限",
				Detail:  logger.Sanitize(err.Error()), Action: "retryService",
			})
		}
		return
	}
	a.mu.RLock()
	host, port := a.proxyHost, a.proxyPort
	a.mu.RUnlock()
	a.proxyDesired.Store(enabled)
	a.writeSysproxyMarker(enabled)
	slog.Info("系统代理已更新", "enabled", enabled, "host", host, "port", port)
	a.publish(func(s *Snapshot) {
		s.Sysproxy = SysproxyView{Enabled: enabled, Host: host, Port: port}
	})
	a.maybeAutoCloseConnections("sysproxy")
	a.triggerAutoNetDiag()
}

// applySysproxyOnce 用本进程权限写入一次系统代理。
func (a *App) applySysproxyOnce(ctx context.Context, enabled bool) error {
	a.mu.RLock()
	m, host, port := a.proxy, a.proxyHost, a.proxyPort
	a.mu.RUnlock()
	if m == nil {
		return errs.Wrap(errs.KindUnsupported, "应用系统代理", errors.New("系统代理不可用"))
	}
	if enabled {
		if pacURL := a.effectivePACURL(); pacURL != "" {
			return m.Enable(ctx, sysproxy.Config{PACURL: pacURL})
		}
		return m.Enable(ctx, sysproxy.Config{Host: host, Port: port, Bypass: a.effectiveBypassList()})
	}
	return m.Disable(ctx)
}

// applySysproxyViaService 经提权服务重试一次系统代理写入。
func (a *App) applySysproxyViaService(ctx context.Context, enabled bool) error {
	a.mu.RLock()
	cli, host, port := a.serviceClient, a.proxyHost, a.proxyPort
	a.mu.RUnlock()
	if cli == nil {
		return errs.Wrap(errs.KindServiceAbsent, "经服务写入系统代理", errors.New("服务不可用"))
	}
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := cli.Ping(pingCtx); err != nil {
		return err
	}
	if enabled {
		_, err := cli.SetProxy(ctx, proto.SetProxyRequest{
			Host: host, Port: port, Bypass: sysproxy.DefaultBypass(),
		})
		return err
	}
	_, err := cli.ClearProxy(ctx)
	return err
}
