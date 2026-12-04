package app

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/mihomo/chainprobe"
)

// ChainTestResult 保存整条链的延迟或第一个未通过的链路段。
type ChainTestResult = chainprobe.Result

// TestChain 编译并测试订阅中的草稿跳点，使用独立进程而不应用配置。
func (a *App) TestChain(ctx context.Context, in ChainEditInput) (ChainTestResult, error) {
	return a.testChain(ctx, in, defaultTestURL)
}

// testChain 使用指定的连通性探测地址编译并执行一次链路测试。
func (a *App) testChain(ctx context.Context, in ChainEditInput, testURL string) (ChainTestResult, error) {
	if err := chains.ValidateProbeHops(in.Chain.Hops); err != nil {
		return ChainTestResult{}, err
	}
	dir := a.DataDir()
	if dir == "" {
		return ChainTestResult{}, errNoDataDir
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return ChainTestResult{}, err
	}
	item, ok := resolveRuleProfile(idx, in.ProfileUID)
	if !ok {
		return ChainTestResult{}, errors.New("找不到链路所属的订阅")
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return ChainTestResult{}, err
	}
	saved, err := chains.Load(chains.Path(dir))
	if err != nil {
		return ChainTestResult{}, err
	}
	inputs, err := a.loadOverrideInputs(item)
	if err != nil {
		return ChainTestResult{}, err
	}
	port := a.Snapshot().Run.MixedPort
	if port <= 0 {
		port = a.preferredPort()
	}
	input := a.runtimePipelineInput(body, port, item, inputs)
	input.Chains = saved
	plan, err := enhance.ChainProbePlan(ctx, input, in.OldName, in.Chain.Hops)
	if err != nil {
		return ChainTestResult{}, err
	}
	return chainprobe.Run(ctx, chainprobe.Request{
		Plan: plan, HomeDir: dir, Selections: a.chainProbeSelections(ctx, item),
		URL: testURL, TimeoutMS: delayTimeoutMS,
	})
}

// chainProbeSelections 获取入口组的实际成员；非运行订阅使用该订阅保存的选择。
func (a *App) chainProbeSelections(ctx context.Context, item profiles.Item) map[string]string {
	runtime := a.currentProxyRuntime()
	cli := a.kernelClientOrNil()
	if cli == nil || runtime.uid != item.UID || a.Snapshot().Run.Phase != PhaseReady {
		return item.Selected
	}
	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	proxies, err := cli.Proxies(readCtx)
	if err != nil || runtime != a.currentProxyRuntime() {
		return item.Selected
	}
	selections := maps.Clone(item.Selected)
	if selections == nil {
		selections = make(map[string]string)
	}
	for name, proxy := range proxies {
		if proxy.Now != "" {
			selections[name] = proxy.Now
		}
	}
	return selections
}
