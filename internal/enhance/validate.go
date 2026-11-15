package enhance

import (
	"context"
	"fmt"
	"sync"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
)

// validateMu 串行化「设置内核工作目录 + 解析」：mihomo 的工作目录是包级全局，
// 并发校验不同数据目录的配置会互相覆盖。
var validateMu sync.Mutex

// WithValidateLock 在 mihomo 全局工作目录与解析器锁保护下执行回调。
func WithValidateLock(fn func() error) error {
	validateMu.Lock()
	defer validateMu.Unlock()
	return fn()
}

// stageValidate 用内核解析器做最终校验，确保非法配置不会下发给内核。
func stageValidate(ctx context.Context, in *Input) error {
	// GEOIP/GEOSITE 规则在解析期就会加载地理数据；必须先指向应用数据目录，
	// 否则 mihomo 会去默认目录找 MMDB，甚至在路径为空时尝试下载。
	validateMu.Lock()
	defer validateMu.Unlock()
	if in.HomeDir != "" {
		constant.SetHomeDir(in.HomeDir)
	}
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
