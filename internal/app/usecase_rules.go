package app

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

const rulesSearchDebounce = 80 * time.Millisecond

// rulesSource 抽象分流规则与规则集查询更新能力；生产客户端实现它，旧测试桩无需改动。
type rulesSource interface {
	// Rules 拉取内核当前生效的全部规则列表。
	Rules(ctx context.Context) ([]client.RuleRaw, error)
	// RuleProviders 拉取全部已注册规则集元数据映射。
	RuleProviders(ctx context.Context) (map[string]client.RuleProviderRaw, error)
	// UpdateRuleProvider 触发内核更新指定名称的规则集。
	UpdateRuleProvider(ctx context.Context, name string) error
}

// rulesRuntime 保存规则观测模块の全量规则、规则集缓存及检索防抖器，受 obsMu 保护。
type rulesRuntime struct {
	allRules      []RuleItem
	total         int
	providers     []RuleProviderItem
	query         string
	updatingAll   bool
	updatingNames map[string]bool
	providerErrs  map[string]string
	lastErr       string
	refreshing    bool
	searchTimer   *time.Timer
}

// refreshRulesOnReady 在内核就绪或重载配置完成时异步刷新生效规则与规则集。
func (a *App) refreshRulesOnReady(cli kernelClient) {
	src, ok := cli.(rulesSource)
	if !ok {
		return
	}
	go a.fetchAndApplyRules(src)
}

// RefreshRules 立即向内核请求最新分流规则与规则集列表并同步首页规则数。
func (a *App) RefreshRules() {
	src, ok := a.currentRulesSource()
	if !ok {
		return
	}
	go a.fetchAndApplyRules(src)
}

// SetRulesSearch 以 80ms 防抖设置规则检索关键词并按原 1-based 顺序重算可见规则。
func (a *App) SetRulesSearch(query string) {
	seed := a.Snapshot().Rules
	a.obsMu.Lock()
	rt := a.ensureRulesLocked(seed)
	if rt.searchTimer != nil {
		rt.searchTimer.Stop()
	}
	rt.searchTimer = time.AfterFunc(rulesSearchDebounce, func() {
		a.obsMu.Lock()
		if a.rules != nil {
			a.rules.query = query
			a.publishRulesLocked(a.rules)
		}
		a.obsMu.Unlock()
	})
	a.obsMu.Unlock()
}

// UpdateRuleProvider 更新单个非内联规则集；成功后重新拉取规则与规则集，失败保留错误原因。
func (a *App) UpdateRuleProvider(name string) {
	src, ok := a.currentRulesSource()
	if !ok || name == "" {
		return
	}
	seed := a.Snapshot().Rules
	a.obsMu.Lock()
	rt := a.ensureRulesLocked(seed)
	if !canUpdateProviderLocked(rt, name) || rt.updatingNames[name] {
		a.obsMu.Unlock()
		return
	}
	rt.updatingNames[name] = true
	delete(rt.providerErrs, name)
	a.publishRulesLocked(rt)
	a.obsMu.Unlock()

	go func() {
		reqCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := src.UpdateRuleProvider(reqCtx, name)
		cancel()

		a.obsMu.Lock()
		if a.rules != nil {
			delete(a.rules.updatingNames, name)
			if err != nil {
				a.rules.providerErrs[name] = err.Error()
				a.publishRulesLocked(a.rules)
				a.obsMu.Unlock()
				return
			}
			delete(a.rules.providerErrs, name)
		}
		a.obsMu.Unlock()
		a.fetchAndApplyRules(src)
	}()
}

// UpdateAllRuleProviders 并发更新全部可刷新规则集（跳过 Inline/Compatible），全部完成后统一刷新一次规则。
func (a *App) UpdateAllRuleProviders() {
	src, ok := a.currentRulesSource()
	if !ok {
		return
	}
	seed := a.Snapshot().Rules
	a.obsMu.Lock()
	rt := a.ensureRulesLocked(seed)
	if rt.updatingAll {
		a.obsMu.Unlock()
		return
	}
	targets := updatableProviderNames(rt.providers)
	if len(targets) == 0 {
		a.obsMu.Unlock()
		return
	}
	rt.updatingAll = true
	for _, name := range targets {
		rt.updatingNames[name] = true
		delete(rt.providerErrs, name)
	}
	a.publishRulesLocked(rt)
	a.obsMu.Unlock()

	go a.runUpdateAllProviders(src, targets)
}

// runUpdateAllProviders 并发执行所有可刷新规则集，隔离单条失败并在全部完成后统一拉取一次规则。
func (a *App) runUpdateAllProviders(src rulesSource, targets []string) {
	errs := make(map[string]string)
	var errMu sync.Mutex
	var wg sync.WaitGroup
	for _, name := range targets {
		wg.Add(1)
		go func(prov string) {
			defer wg.Done()
			reqCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			err := src.UpdateRuleProvider(reqCtx, prov)
			cancel()
			errMu.Lock()
			if err != nil {
				errs[prov] = err.Error()
			}
			errMu.Unlock()
		}(name)
	}
	wg.Wait()

	a.obsMu.Lock()
	if a.rules != nil {
		for _, name := range targets {
			delete(a.rules.updatingNames, name)
			if msg, failed := errs[name]; failed {
				a.rules.providerErrs[name] = msg
			} else {
				delete(a.rules.providerErrs, name)
			}
		}
	}
	a.obsMu.Unlock()

	a.fetchAndApplyRulesWithDone(src, true)
}

// LocateProxyGroup 发出跨页策略组定位信号并清零代理搜索过滤；内置策略仅发送提示。
func (a *App) LocateProxyGroup(group string) {
	target := strings.TrimSpace(group)
	if target == "" {
		return
	}
	if isBuiltinPolicy(target) {
		a.notify("info", "内置策略无需定位", target+" 为内核内置策略", "")
		return
	}
	a.publish(func(s *Snapshot) {
		if len(a.allGroups) == 0 && len(s.Proxies.Groups) > 0 {
			a.allGroups = append([]GroupView(nil), s.Proxies.Groups...)
		}
		if len(a.allGroups) > 0 && !hasGroupNamed(a.allGroups, target) {
			a.notify("info", "策略组不在当前列表", target+" 未在策略组中配置", "")
			return
		}
		s.Proxies.Prefs.Query = ""
		// FR-016：目标组可能被当前搜索、地区或状态筛选隐藏，定位时自动放宽
		// 这些条件。放宽只作用于本次会话，不写回 ui_state.json——定位不是
		// 一次筛选偏好变更，用户的筛选选择应在下次启动时恢复。
		s.Proxies.Prefs.Region = ""
		s.Proxies.Prefs.Filter = uistate.ProxyFilterAll
		// 定位即激活目标组：双栏工作台的右栏必须切到目标组才看得到高亮，
		// 放在这里改快照，视图层就只负责滚动与高亮，不在绘制期间写状态。
		s.Proxies.Prefs.ActiveGroup = target
		if len(a.allGroups) > 0 {
			a.rebuildProxies(s)
		}
		s.Proxies.LocatedGroup = target
		s.Proxies.LocateSeq++
	})
}

// fetchAndApplyRules 执行单飞拉取并在失败时保留旧规则列表写入错误提示。
func (a *App) fetchAndApplyRules(src rulesSource) {
	a.fetchAndApplyRulesWithDone(src, false)
}

// fetchAndApplyRulesWithDone 拉取全量规则与规则集，可选在提交时清除 UpdatingAll 标记。
func (a *App) fetchAndApplyRulesWithDone(src rulesSource, clearUpdatingAll bool) {
	seed := a.Snapshot().Rules
	a.obsMu.Lock()
	rt := a.ensureRulesLocked(seed)
	if rt.refreshing && !clearUpdatingAll {
		a.obsMu.Unlock()
		return
	}
	rt.refreshing = true
	a.obsMu.Unlock()

	defer func() {
		a.obsMu.Lock()
		if a.rules != nil {
			a.rules.refreshing = false
		}
		a.obsMu.Unlock()
	}()

	reqCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	rawRules, rErr := src.Rules(reqCtx)
	rawProvs, pErr := src.RuleProviders(reqCtx)
	cancel()

	a.mu.RLock()
	groups := a.snapshotGroupsLocked()
	a.mu.RUnlock()

	a.obsMu.Lock()
	rt = a.ensureRulesLocked(seed)
	if clearUpdatingAll {
		rt.updatingAll = false
	}
	err := firstNonNilErr(rErr, pErr)
	if err != nil {
		rt.lastErr = err.Error()
		a.publishRulesLocked(rt)
		a.obsMu.Unlock()
		return
	}
	customCfg := a.rulesPipelineInput()
	rt.allRules = mapRawRules(rawRules, groups, customCfg)
	rt.total = len(rt.allRules)
	rt.providers = mapRawProviders(rawProvs)
	rt.lastErr = ""
	a.publishRulesLocked(rt)
	a.obsMu.Unlock()
}

// currentRulesSource 在内核就绪时返回可用的规则数据源客户端。
func (a *App) currentRulesSource() (rulesSource, bool) {
	a.mu.RLock()
	cli := a.kernelClient
	ready := a.snap.Run.Phase == PhaseReady
	a.mu.RUnlock()
	if !ready || cli == nil {
		return nil, false
	}
	src, ok := cli.(rulesSource)
	return src, ok
}

// snapshotGroupsLocked 在 mu.RLock 保护下读取当前已知策略组视图。
func (a *App) snapshotGroupsLocked() []GroupView {
	if len(a.allGroups) > 0 {
		return append([]GroupView(nil), a.allGroups...)
	}
	return append([]GroupView(nil), a.snap.Proxies.Groups...)
}

// ensureRulesLocked 惰性初始化规则运行时缓存并从既有快照载入种子数据。
func (a *App) ensureRulesLocked(seed RulesVM) *rulesRuntime {
	if a.rules != nil {
		return a.rules
	}
	rt := &rulesRuntime{
		allRules:      append([]RuleItem(nil), seed.Rules...),
		total:         seed.Total,
		providers:     append([]RuleProviderItem(nil), seed.Providers...),
		query:         seed.Query,
		updatingAll:   seed.UpdatingAll,
		lastErr:       seed.Error,
		updatingNames: make(map[string]bool),
		providerErrs:  make(map[string]string),
	}
	for _, p := range seed.Providers {
		if p.Updating {
			rt.updatingNames[p.Name] = true
		}
		if p.LastError != "" {
			rt.providerErrs[p.Name] = p.LastError
		}
	}
	a.rules = rt
	return rt
}

// publishRulesLocked 基于当前过滤词与规则集实时状态生成 RulesVM，并同步 Home.RulesCount。
func (a *App) publishRulesLocked(rt *rulesRuntime) {
	filtered := filterRulesByQuery(rt.allRules, rt.query)
	provs := make([]RuleProviderItem, len(rt.providers))
	for i, p := range rt.providers {
		p.Updating = rt.updatingNames[p.Name]
		p.LastError = rt.providerErrs[p.Name]
		provs[i] = p
	}
	vm := RulesVM{
		Query:       rt.query,
		Total:       rt.total,
		Rules:       filtered,
		Providers:   provs,
		UpdatingAll: rt.updatingAll,
		Error:       rt.lastErr,
	}
	total := rt.total
	a.publish(func(s *Snapshot) {
		s.Rules = vm
		s.Home.RulesCount = total
	})
}

// mapRawRules 将 mihomo 原始规则切片映射为 1-based 索引与格式化 Size 视图模型。
func mapRawRules(
	raw []client.RuleRaw, groups []GroupView, custom rules.Config,
) []RuleItem {
	out := make([]RuleItem, len(raw))
	prevIdx := 0
	for i, r := range raw {
		if rules.IsFollowSelector(r.Proxy) {
			r.Proxy = rules.FollowCurrentPolicy
		}
		idx := r.Index + 1
		if idx <= prevIdx {
			idx = i + 1
		}
		prevIdx = idx
		sizeText := "—"
		if r.Size >= 0 {
			sizeText = strconv.Itoa(r.Size)
		}
		formatted := rules.FormatRule(rules.Rule{
			Type:    r.Type,
			Payload: r.Payload,
			Proxy:   r.Proxy,
		})
		out[i] = RuleItem{
			Index:     idx,
			Type:      r.Type,
			Payload:   r.Payload,
			Proxy:     r.Proxy,
			Size:      r.Size,
			SizeText:  sizeText,
			CanLocate: canLocatePolicy(r.Proxy, groups),
			Raw:       formatted,
			Custom:    custom.IsCustomRule(formatted),
		}
	}
	return out
}

// mapRawProviders 把规则集映射转换为按 Name 升序排列的只读切片。
func mapRawProviders(raw map[string]client.RuleProviderRaw) []RuleProviderItem {
	names := make([]string, 0, len(raw))
	for k := range raw {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]RuleProviderItem, 0, len(names))
	for _, k := range names {
		v := raw[k]
		name := v.Name
		if name == "" {
			name = k
		}
		vehLower := strings.ToLower(strings.TrimSpace(v.VehicleType))
		canUpdate := vehLower != "inline" && vehLower != "compatible"
		format := v.Format
		if format == "" {
			format = "—"
		}
		updatedAt := "—"
		if !v.UpdatedAt.IsZero() {
			updatedAt = v.UpdatedAt.Local().Format("2006-01-02 15:04:05")
		}
		out = append(out, RuleProviderItem{
			Name:          name,
			Behavior:      v.Behavior,
			VehicleType:   v.VehicleType,
			Format:        format,
			RuleCount:     v.RuleCount,
			UpdatedAtText: updatedAt,
			CanUpdate:     canUpdate,
		})
	}
	return out
}

// filterRulesByQuery 不区分大小写过滤规则列表并严格保留原 1-based Index 顺序。
func filterRulesByQuery(src []RuleItem, query string) []RuleItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return append([]RuleItem(nil), src...)
	}
	out := make([]RuleItem, 0, len(src))
	for _, r := range src {
		if strings.Contains(strings.ToLower(r.Type), q) ||
			strings.Contains(strings.ToLower(r.Payload), q) ||
			strings.Contains(strings.ToLower(r.Proxy), q) {
			out = append(out, r)
		}
	}
	return out
}

// canLocatePolicy 判断目标策略名是否可跨页定位到代理策略组（排除内置固定策略）。
func canLocatePolicy(proxy string, groups []GroupView) bool {
	if proxy == "" || isBuiltinPolicy(proxy) {
		return false
	}
	if len(groups) == 0 {
		return true
	}
	return hasGroupNamed(groups, proxy)
}

// hasGroupNamed 报告已知策略组列表中是否包含指定名称。
func hasGroupNamed(groups []GroupView, name string) bool {
	for _, g := range groups {
		if g.Name == name {
			return true
		}
	}
	return false
}

// canUpdateProviderLocked 报告指定规则集在缓存中是否存在且允许手动刷新。
func canUpdateProviderLocked(rt *rulesRuntime, name string) bool {
	for _, p := range rt.providers {
		if p.Name == name {
			return p.CanUpdate
		}
	}
	return false
}

// updatableProviderNames 提取全部可更新规则集的名称列表（跳过 Inline/Compatible）。
func updatableProviderNames(provs []RuleProviderItem) []string {
	out := make([]string, 0, len(provs))
	for _, p := range provs {
		if p.CanUpdate {
			out = append(out, p.Name)
		}
	}
	return out
}

// firstNonNilErr 返回一组错误中的首个非 nil 错误。
func firstNonNilErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
