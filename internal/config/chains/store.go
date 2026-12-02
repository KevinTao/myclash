package chains

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/myclash/myclash/internal/config/store"
)

// Path 返回数据目录下的 chains_config.yaml 路径。
func Path(dir string) string { return filepath.Join(dir, "chains_config.yaml") }

// Load 读取 path 的链式代理配置；文件不存在时返回空配置且不报错。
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

// Save 归一化并原子写入 chains_config.yaml。
func Save(path string, c Config) error {
	return store.WriteYAML(path, c.Normalize())
}
