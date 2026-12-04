package chainprobe

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	C "github.com/metacubex/mihomo/constant"
)

// providerCache identifies a cached source and its private working copy.
type providerCache struct {
	source string
	dest   string
	safe   bool
}

// planCachedProviders redirects file and HTTP providers to private copies loaded on demand.
func planCachedProviders(home, work string, providers map[string]map[string]any) map[string]providerCache {
	C.SetHomeDir(home)
	caches := make(map[string]providerCache)
	index := 0
	for name, provider := range providers {
		provider["interval"] = 0
		provider["health-check"] = map[string]any{"enable": false}
		kind, _ := provider["type"].(string)
		if kind != "file" && kind != "http" {
			continue
		}
		path, _ := provider["path"].(string)
		source := C.Path.Resolve(path)
		if kind == "http" && path == "" {
			url, _ := provider["url"].(string)
			source = C.Path.GetPathByHash("proxies", url)
		}
		index++
		dest := filepath.Join(work, fmt.Sprintf("provider-%d.yaml", index))
		provider["type"] = "file"
		provider["path"] = dest
		caches[name] = providerCache{source: source, dest: dest, safe: C.Path.IsSafePath(source)}
	}
	return caches
}

// copy uses only regular provider files and bounds temporary disk use.
func (cache providerCache) copy() error {
	if !cache.safe {
		return errors.New("缓存路径不在订阅的允许范围内")
	}
	const maxCacheSize = 64 << 20
	info, err := os.Stat(cache.source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxCacheSize {
		return errors.New("缓存文件无法用于测速")
	}
	in, err := os.Open(cache.source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(cache.dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	count, err := io.Copy(out, io.LimitReader(in, maxCacheSize+1))
	if count > maxCacheSize {
		err = errors.New("缓存文件过大")
	}
	return errors.Join(err, out.Close())
}
