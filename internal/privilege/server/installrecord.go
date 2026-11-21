// Package server 实现提权服务端：监听、对端身份校验、操作分发与内核监督。
//
// 它只接受安装用户与 root/SYSTEM 的调用，只提供 contracts 里的 8 个操作，
// 所有文件路径都必须落在安装记录声明的数据目录内。
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// FileName 是安装记录的文件名。
const FileName = "install.json"

// InstallRecord 是安装助手写下、服务启动时读取的安装记录（data-model §8）。
//
// 它是所有路径白名单的唯一真相来源：服务只信任这里记录的路径与身份，
// 不信任请求体自述。
type InstallRecord struct {
	// Version 是 helper 构建版本。
	Version string `json:"version"`
	// Proto 是协议版本。
	Proto uint16 `json:"proto"`
	// AppPath 是应用二进制路径，服务模式下用它启动内核。
	AppPath string `json:"app_path"`
	// DataDir 是应用数据目录，配置、socket 与日志都必须位于其下。
	DataDir string `json:"data_dir"`
	// UID 与 GID 是允许调用服务的安装用户身份（unix）。
	UID uint32 `json:"uid"`
	// GID 是安装用户主组（unix），用于 socket 组权限。
	GID uint32 `json:"gid"`
	// SID 是允许调用服务的安装用户 SID（Windows）。
	SID string `json:"sid,omitempty"`
	// InstalledAt 是安装时间（RFC 3339）。
	InstalledAt string `json:"installed_at"`
}

// LoadRecord 读取安装记录并归一化路径。
func LoadRecord(path string) (InstallRecord, error) {
	var rec InstallRecord
	if err := store.ReadJSON(path, &rec); err != nil {
		return InstallRecord{}, err
	}
	return rec.normalize(), nil
}

// SaveRecord 原子写入安装记录（0644，owner root）。
func SaveRecord(path string, rec InstallRecord) error {
	if err := rec.Validate(); err != nil {
		return err
	}
	rec = rec.normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // 安装目录需可遍历
		return fmt.Errorf("创建安装目录: %w", err)
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("编码安装记录: %w", err)
	}
	return store.WriteFileAtomic(path, append(data, '\n'), 0o644)
}

// normalize 清掉路径里的多余层级并统一分隔符。
func (r InstallRecord) normalize() InstallRecord {
	out := r
	if out.AppPath != "" {
		out.AppPath = filepath.Clean(out.AppPath)
	}
	if out.DataDir != "" {
		out.DataDir = filepath.Clean(out.DataDir)
	}
	return out
}

// Validate 校验安装记录的完整性；服务启动时拒绝损坏的记录。
func (r InstallRecord) Validate() error {
	if r.Version == "" {
		return errors.New("安装记录缺少版本")
	}
	if r.Proto == 0 {
		return errors.New("安装记录缺少协议版本")
	}
	if err := proto.ValidatePath("app_path", r.AppPath); err != nil {
		return err
	}
	if err := proto.ValidatePath("data_dir", r.DataDir); err != nil {
		return err
	}
	if RequiresSID() && r.SID == "" {
		return errors.New("安装记录缺少用户身份")
	}
	return nil
}

// AllowsApp 报告 appPath 是否与安装记录完全一致。
func (r InstallRecord) AllowsApp(appPath string) bool {
	return filepath.Clean(appPath) == filepath.Clean(r.AppPath)
}

// AllowsPath 报告 p 是否位于数据目录之下（解析符号链接后前缀校验）。
func (r InstallRecord) AllowsPath(p string) bool {
	if p == "" {
		return false
	}
	resolvedData, err := resolveExisting(filepath.Clean(r.DataDir))
	if err != nil {
		return false
	}
	resolved, err := resolveExisting(filepath.Clean(p))
	if err != nil {
		return false
	}
	return isWithin(resolved, resolvedData)
}

// AllowsConfigPath 报告 p 是否既是数据目录下的文件，又符合 clash-verge*.yaml。
func (r InstallRecord) AllowsConfigPath(p string) bool {
	if !r.AllowsPath(p) {
		return false
	}
	base := filepath.Base(p)
	return strings.HasPrefix(base, "clash-verge") && strings.HasSuffix(base, ".yaml")
}

// isWithin 判断 child 是否等于 parent 或位于其下。
func isWithin(child, parent string) bool {
	if child == parent {
		return true
	}
	return strings.HasPrefix(child, parent+string(os.PathSeparator))
}

// resolveExisting 解析 p 中已存在的最长前缀的符号链接，拼接其余部分。
//
// 日志文件与 socket 在首次启动时可能还不存在，因此不能直接 EvalSymlinks。
func resolveExisting(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	current := abs
	suffix := ""
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			if suffix == "" {
				return resolved, nil
			}
			return filepath.Clean(resolved + string(os.PathSeparator) + suffix), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs, nil
		}
		suffix = filepath.Join(filepath.Base(current), suffix)
		current = parent
	}
}
