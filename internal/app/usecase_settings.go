package app

import (
	"strings"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
)

// RefreshSettings 从磁盘重新加载 verge.yaml 与 ui_state.json 的设置段并发布快照。
func (a *App) RefreshSettings() error {
	dir := a.DataDir()
	cfg := verge.Default()
	if dir != "" {
		loaded, err := verge.Load(verge.Path(dir))
		if err != nil {
			return err
		}
		cfg = loaded
	}
	st := uistate.Default()
	if dir != "" {
		if loaded, err := uistate.Load(uistate.Path(dir)); err == nil {
			st = loaded
		}
	}
	a.publishSettingsConfig(cfg, st.Settings)
	a.applyUnlockUIState(st.Unlock)
	return nil
}

// UpdateSettings 串行读取 verge.yaml、执行 mutate、原子保存并同步到快照。
func (a *App) UpdateSettings(mutate func(*verge.Config) error) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	dir := a.DataDir()
	cfg := a.Snapshot().Settings.Config
	if dir != "" {
		loaded, err := verge.Load(verge.Path(dir))
		if err != nil {
			return err
		}
		cfg = loaded
	} else {
		cfg = cfg.Normalize()
	}

	if mutate != nil {
		if err := mutate(&cfg); err != nil {
			return err
		}
	}
	cfg = cfg.Normalize()
	if dir != "" {
		if err := verge.Save(verge.Path(dir), cfg); err != nil {
			return err
		}
	}
	a.publishSettingsConfig(cfg, a.currentSettingsUIState())
	return nil
}

// SaveSettingsGroup 记忆最近一次打开的设置分组 ID。
func (a *App) SaveSettingsGroup(group string) error {
	group = strings.TrimSpace(group)
	if group == "" {
		group = uistate.DefaultSettingsGroup
	}
	err := a.updateSettingsUIState(func(st *uistate.SettingsState) {
		st.Group = group
	})
	a.publish(func(s *Snapshot) {
		s.Settings.ActiveGroup = group
	})
	return err
}

// SaveLastPage 记忆最近一次访问的主路由，供启动页「记住上次」恢复（ST-25）。
func (a *App) SaveLastPage(route string) error {
	route = strings.TrimSpace(route)
	if route == "" {
		return nil
	}
	err := a.updateSettingsUIState(func(st *uistate.SettingsState) {
		st.LastPage = route
	})
	a.publish(func(s *Snapshot) {
		s.Settings.LastPage = route
	})
	return err
}

// SetLanguage 切换界面语言并持久化（ST-20）。
func (a *App) SetLanguage(lang string) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.Language = strings.TrimSpace(lang)
		return nil
	})
}

// SetGlassStyle 切换 goglass 组件风格（solid/liquid/lens）并持久化。
func (a *App) SetGlassStyle(style string) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.GlassStyle = style
		return nil
	})
}

// SetEarthRotation 开启或关闭背景 3D 地球持续缓慢自转并持久化。
func (a *App) SetEarthRotation(enabled bool) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableEarthRotation = enabled
		return nil
	})
}

// SetReduceMotion 开启或关闭应用内「减少动态效果」并持久化。
func (a *App) SetReduceMotion(enabled bool) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.ReduceMotion = enabled
		return nil
	})
}

// SaveThemeSetting 校验并保存主题预设与自定义令牌（ST-22）。
func (a *App) SaveThemeSetting(ts verge.ThemeSetting) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.ThemeSetting = ts
		return nil
	})
}

// SaveLayoutSetting 保存界面与托盘布局开关（ST-23）。
func (a *App) SaveLayoutSetting(ls verge.LayoutSetting) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.Layout = ls
		return nil
	})
}

// SetWindowFocused 更新主窗口聚焦状态，供「失焦暂停流量渲染」判断（ST-23）。
func (a *App) SetWindowFocused(focused bool) {
	a.windowBlurred.Store(!focused)
}

// SetDashboardVisible 更新主窗口是否处于聚焦且正在展示首页仪表盘的状态。
func (a *App) SetDashboardVisible(visible bool) {
	a.dashboardVisible.Store(visible)
}

// IsDashboardVisible 报告主窗口当前是否需要响应实时流量仪表盘重绘。
func (a *App) IsDashboardVisible() bool {
	return a.dashboardVisible.Load()
}

// IsTrafficRenderPaused 报告当前是否因窗口失焦而暂停流量图重绘。
func (a *App) IsTrafficRenderPaused() bool {
	if !a.windowBlurred.Load() {
		return false
	}
	return a.Snapshot().Settings.Config.Layout.ShouldPauseTrafficOnBlur()
}

// publishSettingsConfig 把 verge.Config 与设置页状态同步到 Snapshot.Verge 与 Snapshot.Settings。
func (a *App) publishSettingsConfig(cfg verge.Config, uiSt uistate.SettingsState) {
	a.mu.RLock()
	host, port := a.proxyHost, a.proxyPort
	appVer := a.expectedVersion
	a.mu.RUnlock()
	if host == "" {
		host = cfg.ProxyHost
	}
	if port <= 0 {
		port = cfg.MixedPort
	}
	a.publish(func(s *Snapshot) {
		s.Verge = Settings{
			GlassStyle:          cfg.GlassStyle,
			Language:            cfg.Language,
			StartPage:           cfg.StartPage,
			TrayClick:           cfg.TrayClick,
			AutoCloseConnection: cfg.ShouldAutoCloseConnection(),
		}
		s.Settings.Config = cfg
		s.Settings.ActiveGroup = uiSt.Group
		s.Settings.LastPage = uiSt.LastPage
		s.Settings.EffectiveHost = host
		s.Settings.EffectivePort = port
		if appVer != "" {
			s.Settings.AppVersion = appVer
		}
	})
}

// currentSettingsUIState 返回快照中缓存的设置界面状态。
func (a *App) currentSettingsUIState() uistate.SettingsState {
	snap := a.Snapshot()
	return uistate.SettingsState{
		Group:    snap.Settings.ActiveGroup,
		LastPage: snap.Settings.LastPage,
	}.Normalize()
}

// updateSettingsUIState 串行读改写 ui_state.json 的 settings 段。
func (a *App) updateSettingsUIState(mutate func(*uistate.SettingsState)) error {
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()

	path := uistate.Path(dir)
	st, err := uistate.Load(path)
	if err != nil {
		st = uistate.Default()
	}
	mutate(&st.Settings)
	return uistate.Save(path, st)
}
