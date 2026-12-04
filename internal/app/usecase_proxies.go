package app

import (
	"log/slog"
	"slices"

	"github.com/myclash/myclash/internal/config/uistate"
)

// defaultProxiesPrefs 返回代理页默认视图偏好：详细密度、默认排序、
// 全部成员、本组搜索作用域。
func defaultProxiesPrefs() ProxiesPrefs {
	def := uistate.DefaultProxies()
	return ProxiesPrefs{
		Sort:    def.Sort,
		Density: def.Density,
		Filter:  def.Filter,
		Scope:   def.Scope,
	}
}

// normalizeProxiesPrefs 校验枚举值，非法值回退默认；搜索词与地区保持原样。
func normalizeProxiesPrefs(p ProxiesPrefs) ProxiesPrefs {
	if !uistate.ValidProxySort(p.Sort) {
		p.Sort = uistate.ProxySortDefault
	}
	if !uistate.ValidProxyDensity(p.Density) {
		p.Density = uistate.ProxyDensityDetailed
	}
	if !uistate.ValidProxyFilter(p.Filter) {
		p.Filter = uistate.ProxyFilterAll
	}
	if !uistate.ValidProxyScope(p.Scope) {
		p.Scope = uistate.ProxyScopeGroup
	}
	return p
}

// proxiesPrefsFromState 把持久化偏好转换成快照内的视图偏好。
func proxiesPrefsFromState(st uistate.ProxiesState) ProxiesPrefs {
	return normalizeProxiesPrefs(ProxiesPrefs{
		ActiveGroup: st.ActiveGroup,
		Sort:        st.Sort,
		Density:     st.Density,
		Filter:      st.Filter,
		Scope:       st.Scope,
	})
}

// reloadProxies 按当前偏好重建代理页快照。只在 publish 闭包里调用。
func (a *App) rebuildProxies(s *Snapshot) {
	prefs := s.Proxies.Prefs
	if len(a.allGroups) > 0 {
		// 配置换过或组被改名后，持久化的活动组可能已不存在：按 data-model
		// 的规则回退首个组，并让快照偏好与实际生效组保持一致。回退不写回
		// ui_state.json，原选择保留到用户主动切换或组重新出现。
		prefs.ActiveGroup = uistate.ResolveActiveGroup(
			prefs.ActiveGroup, groupNames(a.allGroups))
	}
	frozen := a.freezeDelayOrder(prefs)
	view := buildProxiesViewWith(a.allGroups, prefs, frozen, a.proxyFavorites)
	view.RouteNodes = s.Proxies.RouteNodes
	view.Selection = s.Proxies.Selection
	view.Testing = a.testProgress
	view.LocatedGroup = s.Proxies.LocatedGroup
	view.LocateSeq = s.Proxies.LocateSeq
	s.Proxies = view
}

// freezeDelayOrder 在「全部测速」期间返回各组的显示顺序快照，让按延时排序
// 的卡片不随结果陆续返回而跳动；测速结束后清空冻结，重建时按新结果重排
// 一次。排序不是延时时不需要冻结。
func (a *App) freezeDelayOrder(prefs ProxiesPrefs) map[string][]string {
	if !a.testProgress.Testing {
		a.testingOrder = nil
		return nil
	}
	if prefs.Sort != uistate.ProxySortDelay {
		return nil
	}
	if a.testingOrder == nil {
		a.testingOrder = captureNodeOrder(a.allGroups, prefs.Sort)
	}
	return a.testingOrder
}

// SetProxyQuery 更新搜索词并重建代理页快照。搜索词不持久化。
func (a *App) SetProxyQuery(query string) {
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.Query = query
		a.rebuildProxies(s)
	})
}

// SetProxyRegion 更新地区筛选并重建快照。地区筛选不持久化。
func (a *App) SetProxyRegion(region string) {
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.Region = region
		a.rebuildProxies(s)
	})
}

// SetProxyScope 切换搜索作用域并持久化；非法值回退 group。
func (a *App) SetProxyScope(scope string) {
	if !uistate.ValidProxyScope(scope) {
		scope = uistate.ProxyScopeGroup
	}
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.Scope = scope
		a.rebuildProxies(s)
	})
	a.saveProxiesUIState(func(p *uistate.ProxiesState) { p.Scope = scope })
}

// SetProxySort 切换节点排序并持久化；非法值回退 default。
func (a *App) SetProxySort(sort string) {
	if !uistate.ValidProxySort(sort) {
		sort = uistate.ProxySortDefault
	}
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.Sort = sort
		a.rebuildProxies(s)
	})
	a.saveProxiesUIState(func(p *uistate.ProxiesState) { p.Sort = sort })
}

// SetProxyDensity 切换卡片密度并持久化；非法值回退 detailed。
func (a *App) SetProxyDensity(density string) {
	if !uistate.ValidProxyDensity(density) {
		density = uistate.ProxyDensityDetailed
	}
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.Density = density
		a.rebuildProxies(s)
	})
	a.saveProxiesUIState(func(p *uistate.ProxiesState) { p.Density = density })
}

// SetProxyFilter 切换成员筛选条件并持久化；非法值回退 all。
func (a *App) SetProxyFilter(filter string) {
	if !uistate.ValidProxyFilter(filter) {
		filter = uistate.ProxyFilterAll
	}
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.Filter = filter
		a.rebuildProxies(s)
	})
	a.saveProxiesUIState(func(p *uistate.ProxiesState) { p.Filter = filter })
}

// SetProxyFavorite 保存一个节点的收藏状态，并刷新所有成员视图。
func (a *App) SetProxyFavorite(name string, favorite bool) error {
	if name == "" {
		return nil
	}
	a.mu.RLock()
	path := a.uistatePath
	a.mu.RUnlock()

	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if path != "" {
		st, err := uistate.Load(path)
		if err != nil {
			return err
		}
		if favorite {
			if !slices.Contains(st.Proxies.Favorites, name) {
				st.Proxies.Favorites = append(st.Proxies.Favorites, name)
			}
		} else {
			st.Proxies.Favorites = slices.DeleteFunc(st.Proxies.Favorites, func(saved string) bool { return saved == name })
		}
		if err := uistate.Save(path, st); err != nil {
			return err
		}
	}
	a.publish(func(s *Snapshot) {
		if favorite {
			if a.proxyFavorites == nil {
				a.proxyFavorites = make(map[string]bool)
			}
			a.proxyFavorites[name] = true
		} else {
			delete(a.proxyFavorites, name)
		}
		a.rebuildProxies(s)
	})
	return nil
}

// SetProxyActiveGroup 切换活动组并持久化。组不存在时回退第一个组，
// 因此持久化的值为空串，下次启动仍会按回退规则选择。
func (a *App) SetProxyActiveGroup(name string) {
	target := ""
	if groupNamed(a.Snapshot().Proxies.Groups, name) {
		target = name
	}
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.ActiveGroup = target
		a.rebuildProxies(s)
	})
	a.saveProxiesUIState(func(p *uistate.ProxiesState) { p.ActiveGroup = target })
}

// EnterProxyGroup 切换活动组但不写偏好：进入嵌套子组只是当前会话内的
// 导航，重启后仍回到持久化的活动组。组不存在时忽略，保持当前组不变。
func (a *App) EnterProxyGroup(name string) {
	if !groupNamed(a.Snapshot().Proxies.Groups, name) {
		return
	}
	a.publish(func(s *Snapshot) {
		s.Proxies.Prefs.ActiveGroup = name
		a.rebuildProxies(s)
	})
}

// groupNamed 报告组列表里是否存在指定名称。
func groupNamed(groups []GroupView, name string) bool {
	if name == "" {
		return false
	}
	for _, g := range groups {
		if g.Name == name {
			return true
		}
	}
	return false
}

// groupNames 提取组名清单，供偏好校验与回退使用。
func groupNames(groups []GroupView) []string {
	names := make([]string, len(groups))
	for i, g := range groups {
		names[i] = g.Name
	}
	return names
}

// saveProxiesUIState 读取现有界面偏好，修改 proxies 段后原子写回；
// 保留连接页偏好、未知顶层与段内字段。写入失败只告警，不阻塞界面。
func (a *App) saveProxiesUIState(mutate func(*uistate.ProxiesState)) {
	a.mu.RLock()
	path := a.uistatePath
	a.mu.RUnlock()
	if path == "" {
		return
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	st, _ := uistate.Load(path)
	mutate(&st.Proxies)
	if err := uistate.Save(path, st); err != nil {
		slog.Warn("保存代理页偏好失败", "path", path, "err", err)
	}
}
