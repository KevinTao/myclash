package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/errs"
)

// runtimeConfigFile 是最终下发给内核、并供「运行时配置」查看的文件名。
const runtimeConfigFile = "clash-verge.yaml"

// overrideInputs 是一层覆写在本次管道执行中的实际内容；nil 表示未启用。
type overrideInputs struct {
	globalMerge   []byte
	globalScript  []byte
	profileMerge  []byte
	profileScript []byte
}

// prepareRuntimeConfig 读出覆写并执行配置管道。
//
// 全局覆写是否生效看 verge.yaml 的开关，配置级看 item 的 option；文件存在
// 但显式停用时不得读取。读取失败不会静默忽略：它意味着用户以为自己启用
// 了覆写，实际却没有。
func (a *App) prepareRuntimeConfig(
	ctx context.Context, body []byte, port int, item profiles.Item,
) (enhance.Output, error) {
	inputs, err := a.loadOverrideInputs(item)
	if err != nil {
		return enhance.Output{}, err
	}
	return a.runPipeline(ctx, body, port, item, inputs)
}

// runPipeline 用给定覆写内容执行一次管道，供保存覆写前预校验。
func (a *App) runPipeline(
	ctx context.Context, body []byte, port int, item profiles.Item, in overrideInputs,
) (enhance.Output, error) {
	dir := a.DataDir()
	return enhance.Run(ctx, enhance.Input{
		ProfileName:   item.Name,
		Body:          body,
		MixedPort:     port,
		HomeDir:       dir,
		GlobalMerge:   in.globalMerge,
		GlobalScript:  in.globalScript,
		ProfileMerge:  in.profileMerge,
		ProfileScript: in.profileScript,
	})
}

// loadOverrideInputs 按启用状态读取磁盘上的四份覆写。
func (a *App) loadOverrideInputs(item profiles.Item) (overrideInputs, error) {
	dir := a.DataDir()
	if dir == "" {
		return overrideInputs{}, nil
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return overrideInputs{}, errs.Wrap(errs.KindInvalidConfig, "读取应用设置", err)
	}

	var in overrideInputs
	if cfg.GlobalMergeEnabled() {
		if in.globalMerge, err = readOptional(profiles.GlobalMergePath(dir)); err != nil {
			return overrideInputs{}, errs.Wrap(errs.KindInvalidConfig, "读取全局 Merge", err)
		}
	}
	if cfg.GlobalScriptEnabled() {
		if in.globalScript, err = readOptional(profiles.GlobalScriptPath(dir)); err != nil {
			return overrideInputs{}, errs.Wrap(errs.KindInvalidConfig, "读取全局 Script", err)
		}
	}
	if item.UID != "" && item.Option.MergeEnabled() {
		if in.profileMerge, err = readOptional(profiles.MergePath(dir, item.UID)); err != nil {
			return overrideInputs{}, errs.Wrap(errs.KindInvalidConfig, "读取配置级 Merge", err)
		}
	}
	if item.UID != "" && item.Option.ScriptEnabled() {
		if in.profileScript, err = readOptional(profiles.ScriptPath(dir, item.UID)); err != nil {
			return overrideInputs{}, errs.Wrap(errs.KindInvalidConfig, "读取配置级 Script", err)
		}
	}
	return in, nil
}

// writeRuntimeConfig 把同一份运行配置原子落盘，供查看与排障。
func (a *App) writeRuntimeConfig(data []byte) error {
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	return store.WriteFileAtomic(filepath.Join(dir, runtimeConfigFile), data, 0o600)
}

// publishRuntime 把已成功应用的运行配置写入快照，并对新出现的冲突提醒一次。
func (a *App) publishRuntime(uid string, out enhance.Output) {
	sum := sha256.Sum256(out.YAML)
	now := a.nowTime()
	a.publish(func(s *Snapshot) {
		s.Runtime = RuntimeVM{
			Available:   true,
			Text:        string(out.YAML),
			Hash:        hex.EncodeToString(sum[:]),
			GeneratedAt: now.Unix(),
			Discarded:   out.Discarded,
		}
	})
	a.notifyDiscarded(uid, out.Discarded, now)
}

// readOptional 读取可选文件；不存在时返回 nil 而不是错误。
func readOptional(path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用拼接，限定在数据目录
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}
