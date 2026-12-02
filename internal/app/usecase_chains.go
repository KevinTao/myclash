package app

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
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
	proxies, groups := chains.ExtractCandidatesFromYAML(body)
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
	return a.mutateChains(in.ProfileUID, func(cur chains.Config, profileBody []byte) (chains.Config, *chains.Chain, error) {
		if len(profileBody) > 0 {
			extra := enabledChainNamesExcluding(cur, in.OldName)
			if err := chains.ValidateChainForYAML(profileBody, ch, extra); err != nil {
				return cur, nil, errs.Wrap(errs.KindInvalidConfig, "校验链式节点", err)
			}
		}
		next, err := cur.Upsert(in.OldName, ch)
		if err != nil {
			return cur, nil, errs.Wrap(errs.KindInvalidConfig, "保存链式节点", err)
		}
		var activate *chains.Chain
		if ch.Enabled && len(ch.Groups) > 0 {
			cp := ch
			activate = &cp
		}
		return next, activate, nil
	}, title, bodyMsg)
}

// ToggleChain 切换指定链式代理的启用/停用状态并热重载内核。
func (a *App) ToggleChain(uid, name string, enabled bool) error {
	title := "链式节点已停用"
	bodyMsg := "已停用链式代理并重新加载生效。"
	if enabled {
		title = "链式节点已启用"
		bodyMsg = "已启用链式代理并重新加载生效。"
	}
	return a.mutateChains(uid, func(cur chains.Config, profileBody []byte) (chains.Config, *chains.Chain, error) {
		idx := cur.Find(name)
		if idx < 0 {
			return cur, nil, errs.Wrap(errs.KindInvalidConfig, "切换链式节点", errors.New("找不到目标链式节点"))
		}
		if enabled && len(profileBody) > 0 {
			extra := enabledChainNamesExcluding(cur, name)
			if err := chains.ValidateChainForYAML(profileBody, cur.Chains[idx], extra); err != nil {
				return cur, nil, errs.Wrap(errs.KindInvalidConfig, "启用链式节点", err)
			}
		}
		next, _ := cur.SetEnabled(name, enabled)
		var activate *chains.Chain
		if enabled && len(next.Chains[idx].Groups) > 0 {
			cp := next.Chains[idx]
			activate = &cp
		}
		return next, activate, nil
	}, title, bodyMsg)
}

// DeleteChain 删除指定链式代理并热重载内核。
func (a *App) DeleteChain(uid, name string) error {
	return a.mutateChains(uid, func(cur chains.Config, _ []byte) (chains.Config, *chains.Chain, error) {
		next, ok := cur.Delete(name)
		if !ok {
			return cur, nil, errs.Wrap(errs.KindInvalidConfig, "删除链式节点", errors.New("找不到目标链式节点"))
		}
		return next, nil, nil
	}, "链式节点已删除", "已移除链式代理并重新加载生效。")
}

// mutateChains 在锁保护下更新链式代理配置：先校验与跑管道，再热重载内核，最后原子落盘。
func (a *App) mutateChains(
	uid string,
	transform func(cur chains.Config, profileBody []byte) (chains.Config, *chains.Chain, error),
	title, bodyMsg string,
) error {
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
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, hasProfile := resolveRuleProfile(idx, uid)
	if uid != "" && !hasProfile {
		return errs.Wrap(errs.KindInvalidConfig, "修改链式节点", errors.New("找不到目标配置"))
	}
	var body []byte
	if hasProfile {
		body, err = profiles.ReadItemBody(dir, item)
		if err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
		}
	}
	next, activate, err := transform(cur, body)
	if err != nil {
		return err
	}
	if hasProfile {
		inputs, iErr := a.loadOverrideInputs(item)
		if iErr != nil {
			return iErr
		}
		ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
		defer cancel()
		out, pErr := a.runPipelineWithChains(ctx, body, a.preferredPort(), item, inputs, next)
		if pErr != nil {
			return pErr
		}
		if err := chains.Save(chains.Path(dir), next); err != nil {
			return errs.Wrap(errs.KindUnknown, "保存链式代理配置", err)
		}
		selected := maps.Clone(item.Selected)
		selectedChanged := false
		if activate != nil && activate.Enabled && len(activate.Groups) > 0 {
			if selected == nil {
				selected = make(map[string]string, len(activate.Groups))
			}
			for _, g := range activate.Groups {
				if selected[g] != activate.Name {
					selected[g] = activate.Name
					selectedChanged = true
				}
			}
		}
		isCurrent := item.UID == idx.Current
		if rErr := a.applyEditedBody(ctx, item.UID, isCurrent, selected, out); rErr != nil {
			_ = chains.Save(chains.Path(dir), cur) // 热重载失败时回滚磁盘配置。
			return rErr
		}
		if selectedChanged {
			if _, at := idx.Find(item.UID); at >= 0 {
				idx.Items[at].Selected = selected
				_ = profiles.SaveIndex(profiles.IndexPath(dir), idx)
			}
		}
	} else {
		if err := chains.Save(chains.Path(dir), next); err != nil {
			return errs.Wrap(errs.KindUnknown, "保存链式代理配置", err)
		}
	}
	a.notify("success", title, bodyMsg, "")
	return nil
}

// buildChainRows 将持久化模型转为管理弹窗视图，并标注在当前配置中缺失的跳点。
func buildChainRows(
	list []chains.Chain, proxies, groups []chains.ProxyCandidate,
) []ChainRow {
	proxySet := make(map[string]bool, len(proxies))
	for _, p := range proxies {
		proxySet[p.Name] = true
	}
	groupSet := make(map[string]bool, len(groups))
	for _, g := range groups {
		groupSet[g.Name] = true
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
		rows = append(rows, ChainRow{
			Name:        ch.Name,
			Enabled:     ch.Enabled,
			Hops:        slices.Clone(ch.Hops),
			Groups:      slices.Clone(ch.Groups),
			MissingHops: missing,
		})
		if ch.Enabled && len(missing) == 0 {
			proxySet[ch.Name] = true
		}
	}
	return rows
}

// enabledChainNamesExcluding 返回除 exclude 外所有已启用链式节点的名称列表。
func enabledChainNamesExcluding(cfg chains.Config, exclude string) []string {
	var out []string
	for _, ch := range cfg.Chains {
		if ch.Enabled && ch.Name != exclude {
			out = append(out, ch.Name)
		}
	}
	return out
}
