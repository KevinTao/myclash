package app

import (
	"context"
	"sync"

	"github.com/myclash/myclash/internal/errs"
)

// 测速参数：并发上限、单次超时、默认测速地址。
const (
	delayConcurrency = 4
	delayTimeoutMS   = 5000
	defaultTestURL   = "https://www.gstatic.com/generate_204"
)

// TestGroup 对策略组的全部成员并发测速，过程写进快照。
//
// 它立即返回；每个节点返回后都会更新对应行，界面据此显示进度与结果。
func (a *App) TestGroup(group string) {
	a.mu.RLock()
	cli := a.kernelClient
	a.mu.RUnlock()

	if cli == nil {
		return
	}

	nodes := a.groupNodes(group)
	if len(nodes) == 0 {
		return
	}

	a.publish(func(s *Snapshot) {
		for i := range s.Proxies.Rows {
			row := &s.Proxies.Rows[i]
			if row.Kind == RowNode && row.Group == group {
				row.Testing = true
			}
		}
	})

	go func() {
		ctx := context.Background()
		sem := make(chan struct{}, delayConcurrency)
		var wg sync.WaitGroup

		for _, name := range nodes {
			wg.Add(1)
			sem <- struct{}{}
			go func(node string) {
				defer wg.Done()
				defer func() { <-sem }()

				delay, err := cli.Delay(ctx, node, defaultTestURL, delayTimeoutMS)
				ok := err == nil && delay > 0
				a.publish(func(s *Snapshot) {
					for i := range s.Proxies.Rows {
						row := &s.Proxies.Rows[i]
						if row.Kind == RowNode && row.Group == group && row.Name == node {
							row.Testing = false
							row.Delay = delay
							row.Available = ok
							return
						}
					}
				})
			}(name)
		}
		wg.Wait()
	}()
}

// TestNode 对单个节点测速。
func (a *App) TestNode(group, node string) {
	a.mu.RLock()
	cli := a.kernelClient
	a.mu.RUnlock()

	if cli == nil {
		return
	}

	a.markTesting(group, node, true)
	go func() {
		delay, err := cli.Delay(context.Background(), node, defaultTestURL, delayTimeoutMS)
		ok := err == nil && delay > 0
		a.publish(func(s *Snapshot) {
			for i := range s.Proxies.Rows {
				row := &s.Proxies.Rows[i]
				if row.Kind == RowNode && row.Group == group && row.Name == node {
					row.Testing = false
					row.Delay = delay
					row.Available = ok
					return
				}
			}
		})
	}()
}

// groupNodes 返回策略组的成员名。
func (a *App) groupNodes(group string) []string {
	snap := a.Snapshot()
	for _, g := range snap.Proxies.Groups {
		if g.Name != group {
			continue
		}
		names := make([]string, 0, len(g.Nodes))
		for _, n := range g.Nodes {
			names = append(names, n.Name)
		}
		return names
	}
	return nil
}

// markTesting 更新单行的测速标记。
func (a *App) markTesting(group, node string, testing bool) {
	a.publish(func(s *Snapshot) {
		for i := range s.Proxies.Rows {
			row := &s.Proxies.Rows[i]
			if row.Kind == RowNode && row.Group == group && row.Name == node {
				row.Testing = testing
				return
			}
		}
	})
}

// 保证 errs 包在本文件被引用（失败分类由 client 负责包装）。
var _ = errs.KindUnknown
