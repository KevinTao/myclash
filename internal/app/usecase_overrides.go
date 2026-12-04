package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

// OverrideLayer 是一层覆写（全局或配置级）的内容与启用状态。
type OverrideLayer struct {
	// Merge 与 Script 是覆写文本；空表示没有内容。
	Merge, Script string
	// MergeEnabled 与 ScriptEnabled 是启用状态。
	MergeEnabled, ScriptEnabled bool
}

// OverridesEdit 是覆写对话框读取与保存的完整数据。
type OverridesEdit struct {
	// UID 与 ProfileName 是配置级覆写的目标；空表示只编辑全局层。
	UID, ProfileName string
	// Global 与 Profile 是两层的值。
	Global, Profile OverrideLayer
}

// LoadOverrides 读取全局与指定配置的覆写内容及启用状态。
func (a *App) LoadOverrides(uid string) (OverridesEdit, error) {
	dir := a.DataDir()
	if dir == "" {
		return OverridesEdit{}, errNoDataDir
	}
	edit := OverridesEdit{UID: uid}
	if item, err := a.profileItem(uid); err == nil {
		edit.ProfileName = item.Name
		edit.Profile.MergeEnabled = item.Option.MergeEnabled()
		edit.Profile.ScriptEnabled = item.Option.ScriptEnabled()
	} else if uid != "" {
		return OverridesEdit{}, err
	}

	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return OverridesEdit{}, errs.Wrap(errs.KindInvalidConfig, "读取应用设置", err)
	}
	edit.Global.MergeEnabled = cfg.GlobalMergeEnabled()
	edit.Global.ScriptEnabled = cfg.GlobalScriptEnabled()

	if edit.Global.Merge, err = readOptionalString(profiles.GlobalMergePath(dir)); err != nil {
		return OverridesEdit{}, errs.Wrap(errs.KindInvalidConfig, "读取全局 Merge", err)
	}
	if edit.Global.Script, err = readOptionalString(profiles.GlobalScriptPath(dir)); err != nil {
		return OverridesEdit{}, errs.Wrap(errs.KindInvalidConfig, "读取全局 Script", err)
	}
	if uid == "" {
		return edit, nil
	}
	if edit.Profile.Merge, err = readOptionalString(profiles.MergePath(dir, uid)); err != nil {
		return OverridesEdit{}, errs.Wrap(errs.KindInvalidConfig, "读取配置级 Merge", err)
	}
	if edit.Profile.Script, err = readOptionalString(profiles.ScriptPath(dir, uid)); err != nil {
		return OverridesEdit{}, errs.Wrap(errs.KindInvalidConfig, "读取配置级 Script", err)
	}
	return edit, nil
}

// SaveOverrides 校验并保存两层覆写；当前配置会立即按新规则重新生效。
//
// 顺序与保存正文一致：管道校验 → 内核应用 → 写覆写文件 → 写启用状态。
// 任一步失败都不落盘，避免内核加载半成品或开关与文件内容不一致。
func (a *App) SaveOverrides(edit OverridesEdit) (retErr error) {
	defer func() {
		if retErr != nil {
			a.notify("error", "保存覆写失败", logger.Sanitize(retErr.Error()), "")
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

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	hasProfile := edit.UID != ""
	item, at := idx.Find(edit.UID)
	if hasProfile && at < 0 {
		return errs.Wrap(errs.KindInvalidConfig, "保存覆写", errors.New("找不到目标配置"))
	}

	target, inputs, err := a.overrideTarget(edit, idx, item, hasProfile)
	if err != nil {
		return err
	}
	if err := a.applyOverridesToRuntime(target, idx, inputs); err != nil {
		return err
	}
	if err := persistOverrideFiles(dir, edit, hasProfile); err != nil {
		return err
	}
	if hasProfile {
		item.Option.EnableMerge = profiles.Bool(edit.Profile.MergeEnabled)
		item.Option.EnableScript = profiles.Bool(edit.Profile.ScriptEnabled)
		idx.Items[at] = item
		if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
			return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
		}
	}
	if err := persistGlobalFlags(dir, edit.Global); err != nil {
		return err
	}

	a.RefreshProfiles()
	a.WakeScheduler()
	return nil
}

// overrideTarget 选出本次校验使用的配置，并合并表单里的两层覆写。
func (a *App) overrideTarget(
	edit OverridesEdit, idx profiles.Index, item profiles.Item, hasProfile bool,
) (profiles.Item, overrideInputs, error) {
	inputs := overrideInputs{}
	target := item
	if !hasProfile {
		current, ok := idx.CurrentItem()
		if !ok {
			return target, inputs, nil
		}
		target = current
		base, err := a.loadOverrideInputs(current)
		if err != nil {
			return profiles.Item{}, overrideInputs{}, err
		}
		inputs.profileMerge = base.profileMerge
		inputs.profileScript = base.profileScript
	}
	return target, applyOverrideEdit(inputs, edit, hasProfile), nil
}

// applyOverrideEdit 用表单内容覆盖已启用的层。
func applyOverrideEdit(in overrideInputs, edit OverridesEdit, hasProfile bool) overrideInputs {
	if edit.Global.MergeEnabled {
		in.globalMerge = overrideBytes(edit.Global.Merge)
	}
	if edit.Global.ScriptEnabled {
		in.globalScript = overrideBytes(edit.Global.Script)
	}
	if hasProfile && edit.Profile.MergeEnabled {
		in.profileMerge = overrideBytes(edit.Profile.Merge)
	}
	if hasProfile && edit.Profile.ScriptEnabled {
		in.profileScript = overrideBytes(edit.Profile.Script)
	}
	return in
}

// applyOverridesToRuntime 用新覆写重新生成当前配置并下发给内核。
func (a *App) applyOverridesToRuntime(
	target profiles.Item, idx profiles.Index, inputs overrideInputs,
) error {
	if target.UID == "" {
		return nil
	}
	dir := a.DataDir()
	body, err := profiles.ReadItemBody(dir, target)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()
	out, runErr := a.runPipeline(ctx, body, a.preferredPort(), target, inputs)
	if runErr != nil {
		return runErr
	}
	isCurrent := target.UID == idx.Current
	return a.applyEditedBody(ctx, target, isCurrent, out)
}

// persistOverrideFiles 写入四份覆写内容；空白内容删除对应文件。
func persistOverrideFiles(dir string, edit OverridesEdit, hasProfile bool) error {
	files := []overrideFile{
		{path: profiles.GlobalMergePath(dir), content: edit.Global.Merge},
		{path: profiles.GlobalScriptPath(dir), content: edit.Global.Script},
	}
	if hasProfile {
		files = append(files,
			overrideFile{path: profiles.MergePath(dir, edit.UID), content: edit.Profile.Merge},
			overrideFile{path: profiles.ScriptPath(dir, edit.UID), content: edit.Profile.Script},
		)
	}
	for _, f := range files {
		if err := writeOrDelete(f.path, f.content); err != nil {
			return errs.Wrap(errs.KindUnknown, "写入覆写文件", err)
		}
	}
	return nil
}

// overrideFile 是一个待写入的覆写文件。
type overrideFile struct {
	path    string
	content string
}

// persistGlobalFlags 把全局启用状态写回 verge.yaml，保留其他键。
func persistGlobalFlags(dir string, layer OverrideLayer) error {
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取应用设置", err)
	}
	cfg.EnableGlobalMerge = verge.Bool(layer.MergeEnabled)
	cfg.EnableGlobalScript = verge.Bool(layer.ScriptEnabled)
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存应用设置", err)
	}
	return nil
}

// writeOrDelete 原子写文件；内容只有空白时删除它。
func writeOrDelete(path, content string) error {
	if strings.TrimSpace(content) == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return store.WriteFileAtomic(path, []byte(content), 0o600)
}

// overrideBytes 把覆写文本转成管道输入；空白内容视为未提供。
func overrideBytes(content string) []byte {
	if strings.TrimSpace(content) == "" {
		return nil
	}
	return []byte(content)
}

// readOptionalString 读取可选文本；不存在时返回空串。
func readOptionalString(path string) (string, error) {
	data, err := readOptional(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
