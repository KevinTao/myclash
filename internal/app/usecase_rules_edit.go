package app

import (
	"context"
	"errors"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/errs"
)

// RuleSaveTarget 指定规则增删改的持久化目标。
type RuleSaveTarget string

// 支持的规则保存目标。
const (
	// RuleSaveTargetCustom 保存到独立自定义规则覆写层（rules_config.yaml），订阅更新不丢失。
	RuleSaveTargetCustom RuleSaveTarget = "custom"
	// RuleSaveTargetProfile 直接写入目标配置文件 YAML 的 rules 列表。
	RuleSaveTargetProfile RuleSaveTarget = "profile"
)

// RuleEditInput 是新增或编辑单条代理规则的提交参数。
type RuleEditInput struct {
	// ProfileUID 是目标配置 UID；为空时使用当前生效配置。
	ProfileUID string
	// Target 指定保存到自定义规则层还是直接写入配置 YAML。
	Target RuleSaveTarget
	// OldRaw 是编辑前原规则文本；新增时为空。
	OldRaw string
	// Rule 是目标结构化规则。
	Rule rules.Rule
	// Position 是新增时的插入位置（prepend/append）。
	Position rules.Position
}

// RuleDeleteInput 是删除单条代理规则的提交参数。
type RuleDeleteInput struct {
	// ProfileUID 是目标配置 UID；为空时使用当前生效配置。
	ProfileUID string
	// Target 指定通过自定义规则层屏蔽/移除，还是直接从配置 YAML 删除。
	Target RuleSaveTarget
	// Raw 是待删除的规则文本。
	Raw string
}

// ProfileRuleRow 是可视化规则管理弹窗中的单条规则视图。
type ProfileRuleRow struct {
	// Index 是 1-based 规则顺序号。
	Index int
	// Type 是规范化规则类型。
	Type string
	// Payload 是匹配参数。
	Payload string
	// Proxy 是目标策略名。
	Proxy string
	// NoResolve 表示是否带有 no-resolve 标志。
	NoResolve bool
	// Raw 是完整规范化规则文本。
	Raw string
	// Custom 表示该条规则来自自定义规则覆写层。
	Custom bool
}

// ProfileRulesView 是配置页「编辑规则」弹窗加载的数据视图。
type ProfileRulesView struct {
	// UID 是配置唯一标识。
	UID string
	// Name 是配置展示名。
	Name string
	// Remote 表示该配置是否为远程订阅。
	Remote bool
	// IsCurrent 表示该配置是否为当前生效配置。
	IsCurrent bool
	// Rules 是叠加自定义规则层后的生效规则列表。
	Rules []ProfileRuleRow
	// Policies 是可选目标策略列表（内置策略 + 策略组）。
	Policies []string
}

// RulePolicyOptions 返回可用于规则目标策略下拉框的策略列表。
func (a *App) RulePolicyOptions(uid string) []string {
	var extra []string
	if dir := a.DataDir(); dir != "" {
		if idx, err := profiles.LoadIndex(profiles.IndexPath(dir)); err == nil {
			if item, ok := resolveRuleProfile(idx, uid); ok {
				if body, rErr := profiles.ReadItemBody(dir, item); rErr == nil {
					extra = append(extra, rules.ExtractPoliciesFromYAML(body)...)
				}
			}
		}
	}
	for _, ch := range a.chainsPipelineInput().Chains {
		if ch.Enabled {
			extra = append(extra, ch.Name)
		}
	}
	a.mu.RLock()
	for _, g := range a.snapshotGroupsLocked() {
		extra = append(extra, g.Name)
	}
	a.mu.RUnlock()
	return mergePolicyOptions(extra)
}

// LoadProfileRules 读取指定配置（空串表示当前配置）叠加自定义规则层后的规则列表与可选策略。
func (a *App) LoadProfileRules(uid string) (ProfileRulesView, error) {
	dir := a.DataDir()
	if dir == "" {
		return ProfileRulesView{}, errNoDataDir
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return ProfileRulesView{}, errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, ok := resolveRuleProfile(idx, uid)
	if !ok {
		return ProfileRulesView{}, errs.Wrap(errs.KindInvalidConfig, "加载规则", errors.New("找不到目标配置"))
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return ProfileRulesView{}, errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
	}
	customCfg, err := rules.Load(rules.Path(dir))
	if err != nil {
		return ProfileRulesView{}, errs.Wrap(errs.KindInvalidConfig, "读取自定义规则", err)
	}
	effective, err := previewEffectiveRules(body, customCfg)
	if err != nil {
		return ProfileRulesView{}, errs.Wrap(errs.KindInvalidConfig, "解析配置规则", err)
	}
	return ProfileRulesView{
		UID:       item.UID,
		Name:      item.Name,
		Remote:    item.Type == profiles.SourceRemote,
		IsCurrent: item.UID == idx.Current,
		Rules:     buildProfileRuleRows(effective, customCfg),
		Policies:  a.RulePolicyOptions(item.UID),
	}, nil
}

// AddRule 新增一条代理规则；经 mihomo 管道校验通过后再落盘并热重载内核。
func (a *App) AddRule(in RuleEditInput) error {
	if err := rules.ValidateRule(in.Rule); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "校验规则", err)
	}
	if in.Target == RuleSaveTargetProfile {
		return a.mutateProfileRulesYAML(in.ProfileUID, func(body []byte) ([]byte, error) {
			return rules.AddToYAML(body, in.Rule, in.Position)
		}, "规则已新增", "已写入配置文件并重新加载生效。")
	}
	return a.mutateCustomRules(in.ProfileUID, func(cfg rules.Config) rules.Config {
		return cfg.Add(in.Rule, in.Position)
	}, "规则已新增", "已保存到自定义规则层并重新加载生效。")
}

// UpdateRule 修改指定代理规则；经 mihomo 管道校验通过后再落盘并热重载内核。
func (a *App) UpdateRule(in RuleEditInput) error {
	if err := rules.ValidateRule(in.Rule); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "校验规则", err)
	}
	if in.OldRaw == "" {
		return errs.Wrap(errs.KindInvalidConfig, "更新规则", errors.New("缺少原规则标识"))
	}
	if in.Target == RuleSaveTargetProfile {
		return a.mutateProfileRulesYAML(in.ProfileUID, func(body []byte) ([]byte, error) {
			return rules.UpdateInYAML(body, in.OldRaw, in.Rule)
		}, "规则已更新", "已更新配置文件并重新加载生效。")
	}
	return a.mutateCustomRules(in.ProfileUID, func(cfg rules.Config) rules.Config {
		return cfg.Update(in.OldRaw, in.Rule)
	}, "规则已更新", "已更新自定义规则层并重新加载生效。")
}

// DeleteRule 删除指定代理规则；经 mihomo 管道校验通过后再落盘并热重载内核。
func (a *App) DeleteRule(in RuleDeleteInput) error {
	if in.Raw == "" {
		return errs.Wrap(errs.KindInvalidConfig, "删除规则", errors.New("缺少待删除规则"))
	}
	if in.Target == RuleSaveTargetProfile {
		return a.mutateProfileRulesYAML(in.ProfileUID, func(body []byte) ([]byte, error) {
			return rules.DeleteFromYAML(body, in.Raw)
		}, "规则已删除", "已从配置文件移除并重新加载生效。")
	}
	return a.mutateCustomRules(in.ProfileUID, func(cfg rules.Config) rules.Config {
		return cfg.Delete(in.Raw)
	}, "规则已删除", "已通过自定义规则层移除并重新加载生效。")
}

// mutateCustomRules 在锁保护下修改自定义规则层：先用管道预校验，再重载内核，最后落盘。
func (a *App) mutateCustomRules(
	uid string, transform func(rules.Config) rules.Config, title, bodyMsg string,
) error {
	dir := a.DataDir()
	if dir == "" {
		return errNoDataDir
	}
	a.kernelMu.Lock()
	defer a.kernelMu.Unlock()
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	cur, err := rules.Load(rules.Path(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取自定义规则", err)
	}
	next := transform(cur)

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	if err := a.applyCustomRulesToTarget(dir, idx, uid, next); err != nil {
		return err
	}
	if err := rules.Save(rules.Path(dir), next); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存自定义规则", err)
	}
	a.RefreshRules()
	a.notify("success", title, bodyMsg, "")
	return nil
}

// applyCustomRulesToTarget 用新的自定义规则层验证并应用到目标配置（若是当前配置则热重载内核）。
func (a *App) applyCustomRulesToTarget(
	dir string, idx profiles.Index, uid string, next rules.Config,
) error {
	item, ok := resolveRuleProfile(idx, uid)
	if !ok {
		if uid != "" {
			return errs.Wrap(errs.KindInvalidConfig, "修改自定义规则", errors.New("找不到目标配置"))
		}
		return nil
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
	}
	inputs, err := a.loadOverrideInputs(item)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()
	out, err := a.runPipelineWithRules(ctx, body, a.preferredPort(), item, inputs, next)
	if err != nil {
		return err
	}
	isCurrent := item.UID == idx.Current
	return a.applyEditedBody(ctx, item.UID, isCurrent, item.Selected, out)
}

// mutateProfileRulesYAML 在锁保护下直接修改目标配置 YAML：先管道预校验，再重载内核，最后落盘。
func (a *App) mutateProfileRulesYAML(
	uid string, transform func([]byte) ([]byte, error), title, bodyMsg string,
) error {
	dir := a.DataDir()
	if dir == "" {
		return errNoDataDir
	}
	a.kernelMu.Lock()
	defer a.kernelMu.Unlock()
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	if uid == "" {
		uid = idx.Current
	}
	item, at := idx.Find(uid)
	if at < 0 {
		return errs.Wrap(errs.KindInvalidConfig, "修改配置规则", errors.New("找不到目标配置"))
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
	}
	nextBody, err := transform(body)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "修改配置规则", err)
	}
	if err := a.saveProfileBodyLocked(dir, idx, at, nextBody); err != nil {
		return err
	}
	a.RefreshRules()
	if item.Type == profiles.SourceRemote {
		bodyMsg = savedBodyNotice(item)
	}
	a.notify("success", title, bodyMsg, "")
	return nil
}

// resolveRuleProfile 按 uid 查找目标配置；uid 为空时退回当前生效配置。
func resolveRuleProfile(idx profiles.Index, uid string) (profiles.Item, bool) {
	if uid != "" {
		it, at := idx.Find(uid)
		return it, at >= 0
	}
	return idx.CurrentItem()
}

// previewEffectiveRules 在内存中模拟将自定义规则层叠加到配置 YAML，返回合并后的规则列表。
func previewEffectiveRules(body []byte, custom rules.Config) ([]string, error) {
	if custom.Empty() {
		return rules.ExtractRulesFromYAML(body)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		rules.ApplyConfigToDoc(root.Content[0], custom)
	}
	out, err := yaml.Marshal(&root)
	if err != nil {
		return nil, err
	}
	return rules.ExtractRulesFromYAML(out)
}

// buildProfileRuleRows 将原始规则字符串切片转换为带序号与自定义标记的视图行。
func buildProfileRuleRows(rawList []string, custom rules.Config) []ProfileRuleRow {
	rows := make([]ProfileRuleRow, 0, len(rawList))
	for i, raw := range rawList {
		parsed, err := rules.ParseRule(raw)
		row := ProfileRuleRow{
			Index:  i + 1,
			Raw:    rules.NormalizeRaw(raw),
			Custom: custom.IsCustomRule(raw),
		}
		if err == nil {
			row.Type = parsed.Type
			row.Payload = parsed.Payload
			row.Proxy = parsed.Proxy
			row.NoResolve = parsed.NoResolve
		} else {
			row.Payload = raw
		}
		rows = append(rows, row)
	}
	return rows
}

// mergePolicyOptions 合并内置策略与自定义策略组名，保持顺序并去重。
func mergePolicyOptions(extra []string) []string {
	out := make([]string, 0, len(rules.BuiltinPolicies)+len(extra))
	out = append(out, rules.BuiltinPolicies...)
	for _, name := range extra {
		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
