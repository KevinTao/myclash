package app

import (
	"context"
	"slices"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/locales"
)

// proxyRuntimeState 标识当前内核配置；同一个控制接口可服务多份配置。
type proxyRuntimeState struct {
	uid, followSelector string
	generation          uint64
}

// FollowProxyView 是规则编辑器看到的当前代理实际去向。
type FollowProxyView struct {
	// ProfileUID 是该绑定所属的配置。
	ProfileUID string
	// Group 是用户最后确认切换的策略组。
	Group string
	// Node 是最后确认切换的成员；空表示等待绑定。
	Node string
	// Terminal 是嵌套组当前解析到的终端节点。
	Terminal string
}

// waitingFollowProxy 返回尚未绑定到有效成员的视图。
func waitingFollowProxy(rt proxyRuntimeState) FollowProxyView {
	return FollowProxyView{ProfileUID: rt.uid}
}

// currentProxyRuntime 返回已应用的配置标识。
func (a *App) currentProxyRuntime() proxyRuntimeState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.proxyRuntime
}

// followChoice 只接受用户选中的代理或子组，排除内置动作和可能循环的 GLOBAL。
func followChoice(group, node string) profiles.ProxySelection {
	if group == "" || node == "" || node == "GLOBAL" || builtinOutbound(node) || rules.IsFollowSelector(node) {
		return profiles.ProxySelection{}
	}
	return profiles.ProxySelection{Group: group, Node: node}
}

// bindingView 展开已绑定成员的嵌套去向，避免循环组导致递归。
func bindingView(rt proxyRuntimeState, choice profiles.ProxySelection, proxies map[string]client.Proxy) FollowProxyView {
	view := FollowProxyView{ProfileUID: rt.uid, Group: choice.Group, Node: choice.Node}
	node := choice.Node
	seen := map[string]bool{choice.Group: true}
	for node != "" && !seen[node] {
		seen[node] = true
		p, ok := proxies[node]
		if !ok || !groupTypes[toLower(p.Type)] {
			if node != choice.Node {
				view.Terminal = node
			}
			break
		}
		node = p.Now
	}
	return view
}

// bindFollowProxy 仅绑定可用的已确认成员，无法绑定时保持规则拒绝匹配流量。
func bindFollowProxy(ctx context.Context, cli kernelClient, rt proxyRuntimeState,
	choice profiles.ProxySelection, proxies map[string]client.Proxy,
) FollowProxyView {
	choice = followChoice(choice.Group, choice.Node)
	if rt.followSelector == "" {
		return bindingView(rt, choice, proxies)
	}
	selector := proxies[rt.followSelector]
	// 同名的 provider 节点可能代表不同出口，不能把另一个 provider 的节点绑定进来。
	if choice.Node != "" && countFollowMembers(selector.All, choice.Node) == 1 {
		if err := cli.Select(ctx, rt.followSelector, choice.Node); err == nil {
			return bindingView(rt, choice, proxies)
		} else {
			logWarn("更新跟随当前代理失败", err)
		}
	}
	if selector.Now != "REJECT" {
		logWarn("停用未绑定的跟随策略失败", cli.Select(ctx, rt.followSelector, "REJECT"))
	}
	return waitingFollowProxy(rt)
}

// countFollowMembers 统计可选列表中同名的成员。
func countFollowMembers(members []string, name string) int {
	count := 0
	for _, member := range members {
		if member == name {
			count++
		}
	}
	return count
}

// restoreFollowProxy 只还原属于当前订阅且成员仍在原组中的记录。
func restoreFollowProxy(ctx context.Context, cli kernelClient, rt proxyRuntimeState,
	choice profiles.ProxySelection, proxies map[string]client.Proxy,
) FollowProxyView {
	if group, ok := proxies[choice.Group]; !ok || !slices.Contains(group.All, choice.Node) {
		choice = profiles.ProxySelection{}
	}
	return bindFollowProxy(ctx, cli, rt, choice, proxies)
}

// notifyUnboundFollowProxy 在订阅就绪后提示还需要选择一个有效的代理。
func (a *App) notifyUnboundFollowProxy(rt proxyRuntimeState, view FollowProxyView) {
	if rt.followSelector != "" && view.Node == "" {
		a.notify("warning", locales.RulesFollowWaiting(), locales.RulesFollowWaitingHint(), "")
	}
}
