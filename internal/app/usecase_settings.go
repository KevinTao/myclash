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
			ThemeMode:           cfg.ThemeMode,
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
