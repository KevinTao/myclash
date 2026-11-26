package app

import (
	"context"
	"fmt"
	"net/http"

	"github.com/myclash/myclash/internal/unlock"
)

// SetUnlockHTTPClient 注入自定义 HTTP 客户端供解锁检测单元测试使用。
func (a *App) SetUnlockHTTPClient(cli *http.Client) {
	a.m6.unlockMu.Lock()
	a.m6.unlockClient = cli
	a.m6.unlockMu.Unlock()
}

// StartUnlockAll 启动全部 12 项流媒体与 AI 服务的并发解锁检测，并流式推送结果（UL-01、UL-02）。
func (a *App) StartUnlockAll() {
	a.CancelUnlock()
	ctx, cancel := context.WithCancel(context.Background())
	a.m6.unlockMu.Lock()
	a.m6.unlockCancel = cancel
	cli := a.m6.unlockClient
	a.m6.unlockMu.Unlock()

	initItems := unlock.DefaultItems()
	for i := range initItems {
		initItems[i].Status = unlock.StatusChecking
	}
	a.publish(func(s *Snapshot) {
		s.Unlock = UnlockView{
			Items:   initItems,
			Running: true,
			Done:    0,
			Total:   len(initItems),
		}
	})

	chk := a.newUnlockChecker(cli)
	go func() {
		defer cancel()
		chk.CheckAll(ctx, func(res unlock.ItemResult) {
			a.publishUnlockItem(res, true)
		})
		a.publish(func(s *Snapshot) {
			s.Unlock.Running = false
			s.Unlock.LastCheckedAt = a.now().Unix()
		})
	}()
}

// StartUnlockItem 仅对指定 ID 的单个服务执行解锁检测，保留其余项已有结果（UL-02）。
func (a *App) StartUnlockItem(id string) {
	ctx, cancel := context.WithCancel(context.Background())
	a.m6.unlockMu.Lock()
	cli := a.m6.unlockClient
	a.m6.unlockMu.Unlock()

	a.publish(func(s *Snapshot) {
		items := append([]unlock.ItemResult(nil), s.Unlock.Items...)
		for i := range items {
			if items[i].ID == id {
				items[i].Status = unlock.StatusChecking
				items[i].Detail = ""
				break
			}
		}
		s.Unlock.Items = items
	})

	chk := a.newUnlockChecker(cli)
	go func() {
		defer cancel()
		res := chk.CheckOne(ctx, id)
		a.publishUnlockItem(res, false)
	}()
}

// CancelUnlock 中止当前在途的解锁检测并复位运行态。
func (a *App) CancelUnlock() {
	a.m6.unlockMu.Lock()
	cancel := a.m6.unlockCancel
	a.m6.unlockCancel = nil
	a.m6.unlockMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.publish(func(s *Snapshot) {
		s.Unlock.Running = false
	})
}

// CopyUnlockReport 将当前解锁检测结果格式化为可读纯文本并复制到剪贴板（UL-03）。
func (a *App) CopyUnlockReport() (string, error) {
	snap := a.Snapshot()
	report := unlock.FormatReport(snap.Unlock.Items, snap.Run.Mode, a.now())
	if err := a.copyText(report, "复制解锁报告"); err != nil {
		return "", err
	}
	return report, nil
}

// newUnlockChecker 按当前生效混合端口构造解锁检测器，确保探测走本机代理。
func (a *App) newUnlockChecker(cli *http.Client) *unlock.Checker {
	host, port := a.effectiveProxyEndpoint(a.loadCurrentVerge())
	return unlock.NewChecker(unlock.Options{
		ProxyURL: fmt.Sprintf("http://%s:%d", host, port),
		Client:   cli,
	})
}

// publishUnlockItem 在快照中更新单项结果；countDone 为 true 时推进已完成计数。
func (a *App) publishUnlockItem(res unlock.ItemResult, countDone bool) {
	a.publish(func(s *Snapshot) {
		items := append([]unlock.ItemResult(nil), s.Unlock.Items...)
		for i := range items {
			if items[i].ID == res.ID {
				items[i] = res
				break
			}
		}
		s.Unlock.Items = items
		if countDone {
			s.Unlock.Done++
		}
	})
}
