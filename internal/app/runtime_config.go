package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/errs"
)

// runtimeConfigFile 是最终下发给内核、并供「运行时配置」查看的文件名。
const runtimeConfigFile = "clash-verge.yaml"

// prepareRuntimeConfig 读出覆写并执行配置管道。
//
// 全局覆写文件存在即启用；配置级覆写还要看 item 的 option。读取失败不会
// 静默忽略：它意味着用户以为自己启用了覆写，实际却没有。
func (a *App) prepareRuntimeConfig(ctx context.Context, body []byte, port int, item profiles.Item) (enhance.Output, error) {
	dir := a.DataDir()
	in := enhance.Input{
		ProfileName: item.Name,
		Body:        body,
		MixedPort:   port,
		HomeDir:     dir,
	}
	if dir != "" {
		var err error
		if in.GlobalMerge, err = readOptional(profiles.GlobalMergePath(dir)); err != nil {
			return enhance.Output{}, errs.Wrap(errs.KindInvalidConfig, "读取全局 Merge", err)
		}
		if in.GlobalScript, err = readOptional(profiles.GlobalScriptPath(dir)); err != nil {
			return enhance.Output{}, errs.Wrap(errs.KindInvalidConfig, "读取全局 Script", err)
		}
		if item.UID != "" && item.Option.MergeEnabled() {
			if in.ProfileMerge, err = readOptional(profiles.MergePath(dir, item.UID)); err != nil {
				return enhance.Output{}, errs.Wrap(errs.KindInvalidConfig, "读取配置级 Merge", err)
			}
		}
		if item.UID != "" && item.Option.ScriptEnabled() {
			if in.ProfileScript, err = readOptional(profiles.ScriptPath(dir, item.UID)); err != nil {
				return enhance.Output{}, errs.Wrap(errs.KindInvalidConfig, "读取配置级 Script", err)
			}
		}
	}
	return enhance.Run(ctx, in)
}

// writeRuntimeConfig 把同一份运行配置原子落盘，供查看与排障。
func (a *App) writeRuntimeConfig(data []byte) error {
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	return store.WriteFileAtomic(filepath.Join(dir, runtimeConfigFile), data, 0o600)
}

// publishRuntime 把已成功应用的运行配置写入快照。
func (a *App) publishRuntime(out enhance.Output) {
	sum := sha256.Sum256(out.YAML)
	a.publish(func(s *Snapshot) {
		s.Runtime = RuntimeVM{
			Available:   true,
			Text:        string(out.YAML),
			Hash:        hex.EncodeToString(sum[:]),
			GeneratedAt: time.Now().Unix(),
			Discarded:   out.Discarded,
		}
	})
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
