package app

import (
	"context"
	"sort"
	"sync"
)

// 测速参数：全局并发上限、单次超时、默认测速地址。
const (
	delayConcurrency = 8
	delayTimeoutMS   = 5000
	defaultTestURL   = "https://www.gstatic.com/generate_204"
)

// TestGroup 对策略组的全部成员并发测速，过程写进快照。
//
// 它立即返回；每个节点返回后都会把结果写回所有包含该名字的组，界面据此
// 显示进度与结果。整组测速不维护「全部测速」进度。
func (a *App) TestGroup(group string) {
	cli := a.kernelClientOrNil()
	nodes := a.groupNodes(group)
	if cli == nil || len(nodes) == 0 {
		return
	}

	a.markGroupTesting(group)
	go a.runDelays(cli, nodes)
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
		for gi := range a.allGroups {
			g := &a.allGroups[gi]
			if g.Name != group {
				continue
			}
			for ni := range g.Nodes {
				n := &g.Nodes[ni]
				n.Testing = true
				a.testingRows[testingKey(group, n.Name)] = true
			}
		}
		a.rebuildProxies(s)
	})
}

// runDelays 以全局并发上限测试一组节点，每完成一个就写回一行。
func (a *App) runDelays(cli kernelClient, nodes []string) {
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
			a.recordDelay(node, delay, err == nil && delay > 0)
		}(name)
	}
	wg.Wait()
}

// recordDelay 把一个节点的测速结果写回并重建快照。
//
// 结果扇出到所有包含该名字的组，保证同一节点跨组的延时与可用状态一致。
func (a *App) recordDelay(node string, delay int, ok bool) {
	a.publish(func(s *Snapshot) {
		a.applyDelay(node, delay, ok)
		a.rebuildProxies(s)
	})
}

// applyDelay 是主线程上的结果写回：同名节点的所有组成员共用一次结果，
// 并清掉它们各自的测速标记。
func (a *App) applyDelay(node string, delay int, ok bool) {
	for gi := range a.allGroups {
		group := &a.allGroups[gi]
		for ni := range group.Nodes {
			n := &group.Nodes[ni]
			if n.Name != node {
				continue
			}
			n.Delay = delay
			n.Available = ok
			n.Testing = false
			delete(a.testingRows, testingKey(group.Name, node))
		}
	}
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
		a.recordDelay(node, delay, err == nil && delay > 0)
	}()
}

// markTesting 更新单个节点的测速标记；本组之外的同名节点不标记，
// 但结果返回时仍会扇出到它们（FR-012）。
func (a *App) markTesting(group, node string) {
	a.publish(func(s *Snapshot) {
		for gi := range a.allGroups {
			g := &a.allGroups[gi]
			if g.Name != group {
				continue
			}
			for ni := range g.Nodes {
				if n := &g.Nodes[ni]; n.Name == node {
					n.Testing = true
				}
			}
		}
		a.testingRows[testingKey(group, node)] = true
		a.rebuildProxies(s)
	})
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

// TestAll 对全部组按唯一节点去重后测速，并维护 TestProgress。
//
// 同名节点只发起一次延时请求，结果再扇出到所有包含它的组；订阅信息类节点
// 与普通节点同等处理。进行中重复调用直接返回，界面同时会禁用按钮。
func (a *App) TestAll() {
	cli := a.kernelClientOrNil()
	if cli == nil {
		return
	}

	a.mu.Lock()
	if a.testAllActive || a.testProgress.Testing {
		a.mu.Unlock()
		return
	}
	targets := uniqueDelayTargets(a.allGroups)
	if len(targets) == 0 {
		a.mu.Unlock()
		return
	}
	a.testAllActive = true
	a.mu.Unlock()

	a.publish(func(s *Snapshot) {
		a.testProgress = TestProgress{Testing: true, Total: len(targets)}
		a.markAllTesting(targets)
		a.rebuildProxies(s)
	})
	go a.runTestAll(cli, targets)
}

// runTestAll 以全局并发上限测试唯一节点，每完成一个就推进一次进度。
func (a *App) runTestAll(cli kernelClient, targets []string) {
	ctx := context.Background()
	sem := make(chan struct{}, delayConcurrency)
	var wg sync.WaitGroup

	for _, name := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(node string) {
			defer wg.Done()
			defer func() { <-sem }()

			delay, err := cli.Delay(ctx, node, defaultTestURL, delayTimeoutMS)
			a.recordTestAllDelay(node, delay, err == nil && delay > 0)
		}(name)
	}
	wg.Wait()
	a.finishTestAll(targets)
}

// recordTestAllDelay 写回一个唯一节点的结果并推进完成数；失败节点按不可用
// 记录，不中断其余节点。
func (a *App) recordTestAllDelay(node string, delay int, ok bool) {
	a.publish(func(s *Snapshot) {
		a.applyDelay(node, delay, ok)
		if a.testProgress.Done < a.testProgress.Total {
			a.testProgress.Done++
		}
		a.rebuildProxies(s)
	})
}

// markAllTesting 把全部唯一节点标记为测速中；同一节点在所有组里都标记，
// 切组后仍能看到正确的测速状态。
func (a *App) markAllTesting(targets []string) {
	target := make(map[string]bool, len(targets))
	for _, name := range targets {
		target[name] = true
	}
	for gi := range a.allGroups {
		group := &a.allGroups[gi]
		for ni := range group.Nodes {
			n := &group.Nodes[ni]
			if !target[n.Name] {
				continue
			}
			n.Testing = true
			a.testingRows[testingKey(group.Name, n.Name)] = true
		}
	}
}

// finishTestAll 收尾：清掉可能残留的测速标记，记录完成进度，并解除顺序
// 冻结，让下一次重建按新结果重排一次。
func (a *App) finishTestAll(targets []string) {
	target := make(map[string]bool, len(targets))
	for _, name := range targets {
		target[name] = true
	}
	a.publish(func(s *Snapshot) {
		for gi := range a.allGroups {
			group := &a.allGroups[gi]
			for ni := range group.Nodes {
				n := &group.Nodes[ni]
				if !target[n.Name] {
					continue
				}
				n.Testing = false
				delete(a.testingRows, testingKey(group.Name, n.Name))
			}
		}
		a.testProgress = TestProgress{
			Testing: false, Done: len(targets), Total: len(targets),
		}
		a.testAllActive = false
		a.testingOrder = nil
		a.rebuildProxies(s)
	})
}

// uniqueDelayTargets 返回需要测速的唯一节点名：同名节点只保留一次，
// 并排除组名与内置出口。订阅信息类节点与普通节点同等处理。
func uniqueDelayTargets(groups []GroupView) []string {
	groupNames := make(map[string]bool, len(groups))
	for _, g := range groups {
		groupNames[g.Name] = true
	}
	seen := make(map[string]bool)
	for _, g := range groups {
		for _, n := range g.Nodes {
			if n.GroupType != "" || groupNames[n.Name] || builtinOutbound(n.Name) {
				continue
			}
			seen[n.Name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
