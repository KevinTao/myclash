package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/errs"
)

// ChainRow 是可视化链式节点管理弹窗中的单条链路视图。
type ChainRow struct {
	// Name 是链式节点名称。
	Name string
	// Enabled 表示该链路当前是否启用。
	Enabled bool
	// Hops 是按流量方向排列的跳点名称列表。
	Hops []string
	// Groups 是要注入该链式节点的策略组名称列表。
	Groups []string
	// MissingHops 记录在当前配置中找不到的跳点名称，供界面提示。
	MissingHops []string
	// ConflictGroup 是会经入口绕回这条链路的目标组。
	ConflictGroup string
	// NameConflict 表示订阅中已有同名节点或策略组。
	NameConflict bool
}

// ProfileChainsView 是链式节点可视化管理与编辑弹窗加载的数据视图。
type ProfileChainsView struct {
	// UID 是目标配置唯一标识。
	UID string
	// Name 是目标配置展示名。
	Name string
	// IsCurrent 表示目标配置是否为当前生效配置。
	IsCurrent bool
	// Chains 是当前保存的所有链式代理列表。
	Chains []ChainRow
	// EntryCandidates 是第 1 跳（入口）可选列表（具体代理节点 + 策略组）。
	EntryCandidates []chains.ProxyCandidate
	// HopCandidates 是第 2..N 跳（中转/落地）可选列表（仅具体代理节点）。
	HopCandidates []chains.ProxyCandidate
	// GroupNames 是当前配置中可注入的目标策略组名称列表。
	GroupNames []string
}

// ChainEditInput 是新增或编辑单条链式节点的提交参数。
type ChainEditInput struct {
	// ProfileUID 是目标配置 UID；为空时使用当前生效配置。
	ProfileUID string
	// OldName 是编辑前的原链式节点名；新增时为空。
	OldName string
	// Chain 是目标链式代理定义。
	Chain chains.Chain
}

// CanSelectChain 报告运行中指定手动组是否有这条可选链路。
func (s Snapshot) CanSelectChain(group, name string) bool {
	if s.Run.Phase != PhaseReady || (group == "GLOBAL" && !strings.EqualFold(s.Run.Mode, "global")) {
		return false
	}
	g, ok := findGroup(s.Proxies.AllGroups, group)
	return ok && g.Selectable && slices.ContainsFunc(g.Nodes, func(n NodeView) bool { return n.Name == name })
}

// SelectChain 在指定订阅仍生效时，发起一次显式节点选择。
func (a *App) SelectChain(uid, group, name string) bool {
	return uid != "" && a.selectProxy(group, name, uid) != 0
}

// LoadProfileChains 读取指定配置（空串表示当前生效配置）的链式代理列表与可用跳点候选。
func (a *App) LoadProfileChains(uid string) (ProfileChainsView, error) {
	dir := a.DataDir()
	if dir == "" {
		return ProfileChainsView{}, errNoDataDir
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return ProfileChainsView{}, errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, ok := resolveRuleProfile(idx, uid)
	if !ok {
		return ProfileChainsView{}, errs.Wrap(errs.KindInvalidConfig, "加载链式节点", errors.New("找不到目标配置"))
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return ProfileChainsView{}, errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
	}
	cfg, err := chains.Load(chains.Path(dir))
	if err != nil {
		return ProfileChainsView{}, errs.Wrap(errs.KindInvalidConfig, "读取链式代理配置", err)
	}
	inputs, err := a.loadOverrideInputs(item)
	if err != nil {
		return ProfileChainsView{}, err
	}
	port := a.Snapshot().Run.MixedPort
	if port <= 0 {
		port = a.preferredPort()
	}
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()
	proxies, groups, err := enhance.ChainCandidates(ctx, a.runtimePipelineInput(body, port, item, inputs))
	if err != nil {
		return ProfileChainsView{}, err
	}
	entryCandidates := make([]chains.ProxyCandidate, 0, len(proxies)+len(groups))
	entryCandidates = append(entryCandidates, proxies...)
	entryCandidates = append(entryCandidates, groups...)

	groupNames := make([]string, 0, len(groups))
	for _, g := range groups {
		groupNames = append(groupNames, g.Name)
	}
	return ProfileChainsView{
		UID:             item.UID,
		Name:            item.Name,
		IsCurrent:       item.UID == idx.Current,
		Chains:          buildChainRows(cfg.Chains, proxies, groups),
		EntryCandidates: entryCandidates,
		HopCandidates:   proxies,
		GroupNames:      groupNames,
	}, nil
}

// SaveChain 新增或更新一条链式代理；经配置校验与 mihomo 管道预校验后落盘并热重载内核。
func (a *App) SaveChain(in ChainEditInput) error {
	ch := chains.NormalizeChain(in.Chain)
	if err := chains.ValidateChain(ch); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "校验链式节点", err)
	}
	title := "链式节点已新增"
	bodyMsg := "已保存链式代理并重新加载生效。"
	if in.OldName != "" {
		title = "链式节点已更新"
		bodyMsg = "已更新链式代理并重新加载生效。"
	}
	upsert := func(cur chains.Config) (chains.Config, *chains.Chain, error) {
		next, err := cur.Upsert(in.OldName, ch)
		if err != nil {
			return cur, nil, errs.Wrap(errs.KindInvalidConfig, "保存链式节点", err)
		}
		return next, &ch, nil
	}
	return a.mutateChains(in.ProfileUID, upsert, title, bodyMsg)
}

// ToggleChain 切换指定链式代理的启用/停用状态并热重载内核。
func (a *App) ToggleChain(uid, name string, enabled bool) error {
	title := "链式节点已停用"
	bodyMsg := "已停用链式代理并重新加载生效。"
	if enabled {
		title = "链式节点已启用"
		bodyMsg = "已启用链式代理并重新加载生效。"
	}
	return a.mutateChains(uid, func(cur chains.Config) (chains.Config, *chains.Chain, error) {
		idx := cur.Find(name)
		if idx < 0 {
			return cur, nil, errs.Wrap(errs.KindInvalidConfig, "切换链式节点", errors.New("找不到目标链式节点"))
		}
		next, _ := cur.SetEnabled(name, enabled)
		if enabled {
			return next, &next.Chains[idx], nil
		}
		return next, nil, nil
	}, title, bodyMsg)
}

// DeleteChain 删除指定链式代理并热重载内核。
func (a *App) DeleteChain(uid, name string) error {
	return a.mutateChains(uid, func(cur chains.Config) (chains.Config, *chains.Chain, error) {
		next, ok := cur.Delete(name)
		if !ok {
			return cur, nil, errs.Wrap(errs.KindInvalidConfig, "删除链式节点", errors.New("找不到目标链式节点"))
		}
		return next, nil, nil
	}, "链式节点已删除", "已移除链式代理并重新加载生效。")
}

// mutateChains 在锁保护下更新链式代理配置：校验编辑目标与当前配置后，保存并应用到当前内核。
func (a *App) mutateChains(
	uid string,
	transform func(cur chains.Config) (chains.Config, *chains.Chain, error),
	_, _ string,
) (retErr error) {
	defer func() {
		if retErr != nil {
			a.notify("error", "保存链式代理失败", logger.Sanitize(retErr.Error()), "")
		}
	}()
	dir := a.DataDir()
	if dir == "" {
		return errNoDataDir
	}
	a.kernelMu.Lock()
	defer a.kernelMu.Unlock()
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	cur, err := chains.Load(chains.Path(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取链式代理配置", err)
	}
	next, changed, err := transform(cur)
	if err != nil {
		return err
	}
	rulesCfg, err := rules.Load(rules.Path(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取自定义规则", err)
	}
	path := chains.Path(dir)
	edit := globalOverlayEdit{rules: rulesCfg, chains: next, changedChain: changed, preserveSelections: true}
	save := func() error { return chains.Save(path, next) }
	if err := a.saveGlobalOverlay(dir, uid, edit, path, save); err != nil {
		return err
	}
	a.RefreshRules()
	a.TriggerAutoBackupOnChange()
	return nil
}

// buildChainRows 将持久化模型转为管理弹窗视图，并标注在当前配置中缺失的跳点。
func buildChainRows(
	list []chains.Chain, proxies, groups []chains.ProxyCandidate,
) []ChainRow {
	proxySet := make(map[string]bool, len(proxies))
	references := make(map[string][]string, len(proxies)+len(groups)+len(list))
	for _, p := range proxies {
		proxySet[p.Name] = true
		references[p.Name] = p.References
	}
	groupSet := make(map[string]bool, len(groups))
	for _, g := range groups {
		groupSet[g.Name] = true
		references[g.Name] = slices.Clone(g.References)
	}
	rows := make([]ChainRow, 0, len(list))
	for _, ch := range list {
		var missing []string
		for i, hop := range ch.Hops {
			if i == 0 {
				if !proxySet[hop] && !groupSet[hop] {
					missing = append(missing, hop)
				}
			} else if !proxySet[hop] {
				missing = append(missing, hop)
			}
		}
		conflict := ""
		if len(ch.Hops) > 0 && len(ch.Groups) > 0 {
			reachable := chains.ReachableFrom(ch.Hops[0], func(name string) []string { return references[name] })
			for _, group := range ch.Groups {
				if reachable[group] {
					conflict = group
					break
				}
			}
		}
		nameConflict := proxySet[ch.Name] || groupSet[ch.Name]
		rows = append(rows, ChainRow{
			Name:          ch.Name,
			Enabled:       ch.Enabled,
			Hops:          slices.Clone(ch.Hops),
			Groups:        slices.Clone(ch.Groups),
			MissingHops:   missing,
			ConflictGroup: conflict,
			NameConflict:  nameConflict,
		})
		if ch.Enabled && len(missing) == 0 && conflict == "" && !nameConflict && chains.ValidateChain(ch) == nil {
			proxySet[ch.Name] = true
			references[ch.Name] = []string{ch.Hops[0]}
			for _, group := range ch.Groups {
				if groupSet[group] {
					references[group] = append(references[group], ch.Name)
				}
			}
		}
	}
	return rows
}
