package enhance

import (
	"context"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/errs"
)

// stageChains 将独立链式代理覆写层（chains_config.yaml）注入文档的 proxies 与 proxy-groups。
//
// 执行时机位于全部 Merge/Script 之后、rules 与最终校验之前，确保链式节点可以引用
// 订阅及脚本生成的节点，也能被自定义规则作为目标策略引用，并经 mihomo 完整校验。
func stageChains(_ context.Context, in *Input) error {
	return errs.Wrap(errs.KindInvalidConfig, "校验链式节点",
		chains.ApplyConfigToDoc(in.doc, in.Chains, in.ValidateChain))
}
