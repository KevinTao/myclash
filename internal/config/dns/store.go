package dns

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/myclash/myclash/internal/config/store"
)

// Path 返回数据目录下的 dns_config.yaml 路径。
func Path(dir string) string { return filepath.Join(dir, "dns_config.yaml") }

// Load 读取 path 的 DNS 覆写配置；文件不存在时返回默认值且不报错。
func Load(path string) (Config, error) {
	var c Config
	if err := store.ReadYAML(path, &c); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	return c.Normalize(), nil
}

// Save 归一化并原子写入 dns_config.yaml，保留文件中的未知键。
func Save(path string, c Config) error {
	return store.MergeYAMLKeepingUnknown(path, c.Normalize())
}
