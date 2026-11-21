package app

import (
	"errors"
	"os"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

// 失败项保留上限。core/service 类额外各留 5 条，避免被大量网络噪声挤掉。
const (
	// maxPendingFailures 是失败项总上限（与持久化上限一致）。
	maxPendingFailures = uistate.MaxFailureRecords
	// maxCoreFailures 是 core 类失败项的上限。
	maxCoreFailures = 5
	// maxServiceFailures 是 service 类失败项的上限。
	maxServiceFailures = 5
)

// AddFailure 记录或更新一条待处理失败项。
//
// 同一个 ID 未解决时不新增，只刷新时间、原因与细节；细节在入库前脱敏。
func (a *App) AddFailure(f PendingFailure) {
	if f.ID == "" || f.Kind == "" {
		return
	}
	if f.At == 0 {
		f.At = a.nowTime().Unix()
	}
	if f.Detail != "" {
		f.Detail = logger.Sanitize(f.Detail)
	}
	a.mutateFailures(func(list []PendingFailure) []PendingFailure {
		return upsertFailure(list, f)
	})
}

// ResolveFailure 标记失败项已解决；界面只展示未解决项。
func (a *App) ResolveFailure(id string) {
	if id == "" {
		return
	}
	a.mutateFailures(func(list []PendingFailure) []PendingFailure {
		for i := range list {
			if list[i].ID == id {
				list[i].Resolved = true
			}
		}
		return list
	})
}

// Failures 返回未解决的失败项快照。
func (a *App) Failures() []PendingFailure {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]PendingFailure, 0, len(a.failures))
	for _, f := range a.failures {
		if f.Resolved {
			continue
		}
		out = append(out, f)
	}
	return out
}

// LoadFailures 用持久化记录初始化失败项（启动时调用）。
func (a *App) LoadFailures(records []uistate.FailureRecord) {
	list := make([]PendingFailure, 0, len(records))
	for _, rec := range records {
		if rec.Resolved || rec.ID == "" || rec.Kind == "" {
			continue
		}
		list = append(list, PendingFailure{
			ID: rec.ID, Kind: rec.Kind, Message: rec.Message, Detail: rec.Detail,
			At: rec.At.Unix(), Action: rec.Action,
		})
	}
	a.mu.Lock()
	a.failures = capFailures(list)
	a.mu.Unlock()
	snapshot := append([]PendingFailure(nil), a.failures...)
	a.publish(func(s *Snapshot) {
		s.System.Failures = append([]PendingFailure(nil), snapshot...)
	})
}

// mutateFailures 以函数式方式更新失败项，并同步快照与持久化。
func (a *App) mutateFailures(fn func([]PendingFailure) []PendingFailure) {
	a.mu.Lock()
	next := capFailures(fn(append([]PendingFailure(nil), a.failures...)))
	a.failures = next
	a.mu.Unlock()

	snapshot := make([]PendingFailure, 0, len(next))
	for _, f := range next {
		if f.Resolved {
			continue
		}
		snapshot = append(snapshot, f)
	}
	a.publish(func(s *Snapshot) {
		s.System.Failures = snapshot
	})
	a.persistFailures()
}

// upsertFailure 按 ID 去重：已存在则刷新，否则追加到末尾。
func upsertFailure(list []PendingFailure, f PendingFailure) []PendingFailure {
	for i := range list {
		if list[i].ID != f.ID {
			continue
		}
		list[i].Kind = f.Kind
		list[i].Message = f.Message
		list[i].Detail = f.Detail
		list[i].At = f.At
		list[i].Action = f.Action
		list[i].Resolved = false
		return list
	}
	return append(list, f)
}

// capFailures 执行总量与分类上限：先淘汰最旧的 core/service 超额项，
// 再按时间淘汰最旧的其它项。
func capFailures(list []PendingFailure) []PendingFailure {
	out := trimKind(list, uistate.FailureKindCore, maxCoreFailures)
	out = trimKind(out, uistate.FailureKindService, maxServiceFailures)
	if len(out) <= maxPendingFailures {
		return out
	}
	// 超出总量：从最旧的开始丢，但优先保留 core/service。
	drop := len(out) - maxPendingFailures
	kept := make([]PendingFailure, 0, maxPendingFailures)
	for i := range out {
		keepKind := out[i].Kind == uistate.FailureKindCore ||
			out[i].Kind == uistate.FailureKindService
		if drop > 0 && !keepKind {
			drop--
			continue
		}
		kept = append(kept, out[i])
	}
	if len(kept) > maxPendingFailures {
		kept = kept[len(kept)-maxPendingFailures:]
	}
	return kept
}

// trimKind 把某一类别的条目裁剪到 limit 条，优先保留最新的。
func trimKind(list []PendingFailure, kind string, limit int) []PendingFailure {
	count := 0
	for _, f := range list {
		if f.Kind == kind {
			count++
		}
	}
	if count <= limit {
		return list
	}
	drop := count - limit
	out := make([]PendingFailure, 0, len(list))
	for i := range list {
		if list[i].Kind == kind && drop > 0 {
			drop--
			continue
		}
		out = append(out, list[i])
	}
	return out
}

// persistFailures 把失败项写入 ui_state.json 的 system.failures。
//
// 数据目录已被清理（退出或测试收尾）时不再写入，避免重建目录。
func (a *App) persistFailures() {
	if dir := a.DataDir(); dir != "" {
		if _, err := os.Stat(dir); err != nil {
			return
		}
	}
	a.mu.RLock()
	list := append([]PendingFailure(nil), a.failures...)
	a.mu.RUnlock()
	records := make([]uistate.FailureRecord, 0, len(list))
	for _, f := range list {
		records = append(records, uistate.FailureRecord{
			ID: f.ID, Kind: f.Kind, Message: f.Message, Detail: f.Detail,
			At: time.Unix(f.At, 0), Action: f.Action, Resolved: f.Resolved,
		})
	}
	a.updateSystemState(func(st *uistate.SystemState) {
		st.Failures = records
	})
}

// RetryFailure 按失败项建议的动作重试一次。
//
// 重试本身不改变失败项；对应动作成功后会由各自的成功路径移除它。
func (a *App) RetryFailure(id string) error {
	a.mu.RLock()
	var target PendingFailure
	found := false
	for _, f := range a.failures {
		if f.ID == id && !f.Resolved {
			target = f
			found = true
			break
		}
	}
	a.mu.RUnlock()
	if !found {
		return errs.Wrap(errs.KindUnknown, "重试失败项", errors.New("失败项不存在"))
	}
	switch target.Action {
	case uistate.FailureActionRetryService:
		a.RepairService()
		return nil
	case uistate.FailureActionRetryTun:
		a.EnableTun()
		return nil
	case uistate.FailureActionRestartCore:
		a.RestartKernel()
		return nil
	case uistate.FailureActionReenableGuard:
		return a.ReenableProxyGuard()
	default:
		return errs.Wrap(errs.KindUnsupported, "重试失败项",
			errors.New("该失败项没有可执行动作"))
	}
}
