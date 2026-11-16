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
	cli := a.kernelClientOrNil()
	nodes := a.groupNodes(group)
	if cli == nil || len(nodes) == 0 {
		return
	}

	a.markGroupTesting(group)
	go a.runDelays(cli, group, nodes)
}

// kernelClientOrNil 取回内核客户端，未注入时为 nil。
func (a *App) kernelClientOrNil() kernelClient {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.kernelClient
}

// markGroupTesting 把整组标记为测速中。
func (a *App) markGroupTesting(group string) {
	a.publish(func(s *Snapshot) {
		for _, g := range a.allGroups {
			if g.Name != group {
				continue
			}
			for _, n := range g.Nodes {
				a.testingRows[testingKey(group, n.Name)] = true
			}
		}
		a.rebuildProxies(s)
	})
}

// runDelays 以固定并发上限测试整组节点，每完成一个就更新一行。
func (a *App) runDelays(cli kernelClient, group string, nodes []string) {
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
			a.recordDelay(group, node, delay, err == nil && delay > 0)
		}(name)
	}
	wg.Wait()
}

// recordDelay 把一次测速结果写回策略组并重建快照。
//
// 任务 T034 会把结果扇出到所有包含该名字的组；当前保持按组写回。
func (a *App) recordDelay(group, node string, delay int, ok bool) {
	a.publish(func(s *Snapshot) {
		delete(a.testingRows, testingKey(group, node))
		for gi := range a.allGroups {
			if a.allGroups[gi].Name != group {
				continue
			}
			for ni := range a.allGroups[gi].Nodes {
				n := &a.allGroups[gi].Nodes[ni]
				if n.Name != node {
					continue
				}
				n.Delay = delay
				n.Available = ok
				a.rebuildProxies(s)
				return
			}
		}
	})
}

// TestNode 对单个节点测速。
func (a *App) TestNode(group, node string) {
	cli := a.kernelClientOrNil()
	if cli == nil {
		return
	}

	a.markTesting(group, node)
	go func() {
		delay, err := cli.Delay(context.Background(), node, defaultTestURL, delayTimeoutMS)
		a.recordDelay(group, node, delay, err == nil && delay > 0)
	}()
}

// groupNodes 返回策略组的全部成员名（不受当前搜索/筛选影响）。
func (a *App) groupNodes(group string) []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, g := range a.allGroups {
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

// markTesting 更新单个节点的测速标记。
func (a *App) markTesting(group, node string) {
	a.publish(func(s *Snapshot) {
		a.testingRows[testingKey(group, node)] = true
		a.rebuildProxies(s)
	})
}

// 保证 errs 包在本文件被引用（失败分类由 client 负责包装）。
var _ = errs.KindUnknown

// TestAll 对当前全部策略组测速。
func (a *App) TestAll() {
	a.mu.RLock()
	names := make([]string, 0, len(a.allGroups))
	for _, g := range a.allGroups {
		names = append(names, g.Name)
	}
	a.mu.RUnlock()
	for _, name := range names {
		a.TestGroup(name)
	}
}
