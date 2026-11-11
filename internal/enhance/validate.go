package enhance

import (
	"context"
	"fmt"

	"github.com/metacubex/mihomo/hub/executor"
	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
)

// stageValidate 用内核解析器做最终校验，确保非法配置不会下发给内核。
func stageValidate(ctx context.Context, in *Input) error {
	if err := ctx.Err(); err != nil {
		return errs.Wrap(errs.KindTimeout, "校验运行配置", err)
	}
	data, err := yaml.Marshal(in.doc)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "序列化运行配置", err)
	}
	if _, err := executor.ParseWithBytes(data); err != nil {
		return errs.Wrap(errs.KindInvalidConfig,
			fmt.Sprintf("内核拒绝配置: %v", err), err)
	}
	return nil
}
