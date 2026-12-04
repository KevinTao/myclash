package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"time"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/errs"
)

// globalOverlayEdit 持有本次校验与热重载共用的两层覆写。
type globalOverlayEdit struct {
	// rules 和 chains 是同一次保存要应用的两层候选配置。
	rules  rules.Config
	chains chains.Config
	// changedChain 是需要严格校验的新建、编辑或启用的链。
	changedChain *chains.Chain
	// preserveSelections 回放链路调整前内核中的默认选择。
	preserveSelections bool
}

// saveGlobalOverlay 在调用方持有 kernelMu、writeMu 时校验两份订阅，只向内核下发当前订阅。
func (a *App) saveGlobalOverlay(
	dir, uid string, edit globalOverlayEdit, path string, save func() error,
) (err error) {
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()
	out, err := a.validateOverlayEdit(ctx, dir, uid, idx, edit)
	if err != nil {
		return err
	}

	var writes overlayWrites
	defer func() {
		if err != nil {
			err = errors.Join(err, writes.rollback())
		}
	}()
	if _, err := writes.save(path, save); err != nil {
		return err
	}
	current, hasCurrent := idx.CurrentItem()
	if !hasCurrent {
		return nil
	}
	if edit.preserveSelections {
		current.Selected = a.overlaySelections(ctx, current)
	}
	saveRuntime := func() error { return a.writeRuntimeConfig(out.YAML) }
	before, err := writes.save(RuntimeConfigPath(dir), saveRuntime)
	if err != nil {
		return err
	}
	return a.reloadOverlayRuntime(ctx, current, out, before)
}

// reloadOverlayRuntime 只发布已成功应用的配置，失败时尝试还原运行中的内核及其选择。
func (a *App) reloadOverlayRuntime(ctx context.Context, current profiles.Item, out enhance.Output,
	before []byte,
) error {
	eng, cli := a.kernelDeps()
	if eng == nil {
		a.publishRuntime(current.UID, out)
		return nil
	}
	if err := eng.Start(ctx, out.YAML); err != nil {
		// 服务模式可能在应用配置后读状态失败，此时重新下发上一份已运行的配置。
		if a.Snapshot().Run.Phase == PhaseReady && len(before) > 0 {
			retryCtx, stop := context.WithTimeout(context.Background(), kernelStartTimeout)
			defer stop()
			if restoreErr := eng.Start(retryCtx, before); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("恢复原内核配置: %w", restoreErr))
			}
			if cli != nil {
				replaySelectedMap(cli, current.Selected)
				if proxies, err := cli.Proxies(retryCtx); err == nil {
					runtime := a.currentProxyRuntime()
					follow := restoreFollowProxy(retryCtx, cli, runtime, current.FollowProxy, proxies)
					a.publish(func(s *Snapshot) { s.FollowProxy = follow })
				}
			}
		}
		return err
	}
	a.publishAppliedRuntime(ctx, eng, cli, current, out)
	return nil
}

// validateOverlayEdit 校验编辑目标，并返回应下发给当前内核的配置。
func (a *App) validateOverlayEdit(ctx context.Context, dir, uid string, idx profiles.Index,
	edit globalOverlayEdit,
) (enhance.Output, error) {
	if uid == "" {
		uid = idx.Current
	}
	target, at := idx.Find(uid)
	if uid != "" && at < 0 {
		err := errs.Wrap(errs.KindInvalidConfig, "保存全局覆写", errors.New("找不到目标配置"))
		return enhance.Output{}, err
	}
	current, hasCurrent := idx.CurrentItem()
	if idx.Current != "" && !hasCurrent {
		err := fmt.Errorf("找不到当前配置 %s", idx.Current)
		return enhance.Output{}, errs.Wrap(errs.KindInvalidConfig, "保存全局覆写", err)
	}
	port := a.Snapshot().Run.MixedPort
	if port <= 0 {
		port = a.preferredPort()
	}
	if at >= 0 && uid != idx.Current {
		if _, err := a.validateOverlayProfile(ctx, dir, target, port, edit, true); err != nil {
			return enhance.Output{}, err
		}
	}
	if !hasCurrent {
		return enhance.Output{}, nil
	}
	return a.validateOverlayProfile(ctx, dir, current, port, edit, current.UID == uid)
}

// validateOverlayProfile 使用订阅自己的正文、Merge 和 Script 校验候选覆写。
func (a *App) validateOverlayProfile(ctx context.Context, dir string, item profiles.Item, port int,
	edit globalOverlayEdit, target bool,
) (enhance.Output, error) {
	label := fmt.Sprintf("校验配置 %s (%s)", item.Name, item.UID)
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return enhance.Output{}, errs.Wrap(errs.KindInvalidConfig, label, err)
	}
	if ch := edit.changedChain; !target && ch != nil && !ch.Enabled {
		edit.changedChain = nil
	}
	inputs, err := a.loadOverrideInputs(item)
	if err != nil {
		return enhance.Output{}, fmt.Errorf("%s: %w", label, err)
	}
	out, err := a.runPipelineWithOverlays(ctx, body, port, item, inputs, edit)
	if err != nil {
		return enhance.Output{}, fmt.Errorf("%s: %w", label, err)
	}
	return out, nil
}

// overlaySelections 保留当前内核的选择，包括尚未手动选择过的策略组。
func (a *App) overlaySelections(ctx context.Context, item profiles.Item) map[string]string {
	if a.currentProxyRuntime().uid != item.UID {
		return item.Selected
	}
	selected := maps.Clone(item.Selected)
	if selected == nil {
		selected = make(map[string]string)
	}
	if cli := a.kernelClientOrNil(); cli != nil {
		readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if proxies, err := cli.Proxies(readCtx); err == nil {
			for name, proxy := range proxies {
				if !rules.IsFollowSelector(name) && selectableGroupType(proxy.Type) && proxy.Now != "" {
					selected[name] = proxy.Now
				}
			}
			return selected
		}
	}
	for _, group := range a.Snapshot().Proxies.AllGroups {
		if group.Selectable && group.Now != "" && selected[group.Name] == "" {
			selected[group.Name] = group.Now
		}
	}
	return selected
}

// overlayWrites 记录本次已完成的原子替换，以便后续写入或热重载失败时逆序撤销。
type overlayWrites []fileBackup

// save 返回替换前的字节，nil 表示原文件不存在。仅成功的写入参与回滚。
func (w *overlayWrites) save(path string, apply func() error) ([]byte, error) {
	before, err := readOptional(path)
	if err != nil {
		return nil, err
	}
	if err := apply(); err != nil {
		return nil, err
	}
	*w = append(*w, fileBackup{path: path, data: before})
	return before, nil
}

// rollback 还原所有已写入的文件，并报告任何未能完成的恢复。
func (w overlayWrites) rollback() error {
	var failures error
	for i := len(w) - 1; i >= 0; i-- {
		b := w[i]
		var err error
		if b.data == nil {
			err = os.Remove(b.path)
			if os.IsNotExist(err) {
				continue
			}
		} else {
			err = store.WriteFileAtomic(b.path, b.data, 0o600)
		}
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("回滚 %s: %w", b.path, err))
		}
	}
	return failures
}
