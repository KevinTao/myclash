package enhance

import (
	"context"

	"github.com/myclash/myclash/internal/config/rules"
)

// stageRules 将独立自定义规则覆写层（rules_config.yaml）应用到文档的 rules 节点。
//
// 执行时机位于全部 Merge/Script 之后、最终校验之前，确保前置/后置规则、
// 原位替换与屏蔽记录既能覆盖订阅自带规则，也能覆盖脚本生成的规则。
func stageRules(_ context.Context, in *Input) error {
	if in.Rules.Empty() {
		return nil
	}
	rules.ApplyConfigToDoc(in.doc, in.Rules)
	return nil
}
