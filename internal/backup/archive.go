package backup

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/config/store"
)

// 备份清单格式版本、来源标识与自动备份默认保留上限。
const (
	CurrentSchemaVersion  = 2
	ManifestFileName      = "backup-manifest.json"
	SourceLocal           = "local"
	SourceWebDAV          = "webdav"
	DefaultMaxAutoBackups = 10
	maxZipFileBytes       = 32 << 20
)

// globalOverlayFiles 是恢复备份时需要一并还原到当时状态的全局覆写。
var globalOverlayFiles = []string{"rules_config.yaml", "chains_config.yaml"}

// fixedBackupFiles 与恢复时的路径校验共用，订阅正文另按 profiles 目录收集。
var fixedBackupFiles = append([]string{
	"clash-verge.yaml", "verge.yaml", "dns_config.yaml", "profiles.yaml",
}, globalOverlayFiles...)

// Manifest 随 ZIP 写入 backup-manifest.json，用于版本兼容与 SHA-256 校验（ST-32）。
type Manifest struct {
	// SchemaVersion 是备份包结构版本号，用于跨版本恢复兼容检查。
	SchemaVersion int `json:"schema_version"`
	// AppVersion 是创建备份时的应用版本号。
	AppVersion string `json:"app_version"`
	// Platform 是创建备份时的操作系统标识（darwin/linux/windows）。
	Platform string `json:"platform"`
	// CreatedAt 是备份创建的 UTC 时间戳。
	CreatedAt time.Time `json:"created_at"`
	// Auto 标记该备份是否由自动备份调度生成。
	Auto bool `json:"auto,omitempty"`
	// Files 记录打包内每个相对路径对应的 hex(SHA-256) 摘要。
	Files map[string]string `json:"files"`
}

// Entry 描述本地或 WebDAV 历史列表中的单条备份记录（ST-35）。
type Entry struct {
	// Name 是备份 ZIP 文件名。
	Name string
	// Source 取 SourceLocal 或 SourceWebDAV。
	Source string
	// Platform 是从文件名或清单解析出的平台标记。
	Platform string
	// Auto 标记是否为自动备份。
	Auto bool
	// Size 是文件字节大小。
	Size int64
	// CreatedAt 是备份创建时间。
	CreatedAt time.Time
}

// CreateOptions 配置创建本地备份的元信息与自动备份保留策略。
type CreateOptions struct {
	// AppVersion 是写入清单的应用版本号。
	AppVersion string
	// Auto 标记是否为自动备份；为 true 时自动按 MaxAuto 滚动清理。
	Auto bool
	// MaxAuto 是保留的最新自动备份数量；<= 0 时使用 DefaultMaxAutoBackups。
	MaxAuto int
	// Now 用于测试注入确定时间；nil 时使用 time.Now().UTC()。
	Now func() time.Time
}

// BackupsDir 返回数据目录下的本地备份目录路径。
func BackupsDir(dataDir string) string { return filepath.Join(dataDir, "backups") }

// Create 将数据目录中的配置文件打包为带清单与校验和的 ZIP（ST-32）。
func Create(dataDir string, opts CreateOptions) (Entry, error) {
	if strings.TrimSpace(dataDir) == "" {
		return Entry{}, errors.New("数据目录为空")
	}
	bDir := BackupsDir(dataDir)
	if err := os.MkdirAll(bDir, 0o700); err != nil {
		return Entry{}, fmt.Errorf("创建备份目录: %w", err)
	}
	now := time.Now().UTC()
	if opts.Now != nil {
		now = opts.Now().UTC()
	}

	relFiles, err := collectBackupFiles(dataDir)
	if err != nil {
		return Entry{}, err
	}
	name := formatBackupFileName(now, runtime.GOOS, opts.Auto)
	destPath := filepath.Join(bDir, name)
	size, err := writeBackupZip(dataDir, destPath, relFiles, Manifest{
		SchemaVersion: CurrentSchemaVersion,
		AppVersion:    opts.AppVersion,
		Platform:      runtime.GOOS,
		CreatedAt:     now,
		Auto:          opts.Auto,
		Files:         make(map[string]string, len(relFiles)),
	})
	if err != nil {
		return Entry{}, err
	}
	if opts.Auto {
		maxAuto := opts.MaxAuto
		if maxAuto <= 0 {
			maxAuto = DefaultMaxAutoBackups
		}
		_ = pruneAutoBackups(bDir, maxAuto)
	}
	return Entry{
		Name:      name,
		Source:    SourceLocal,
		Platform:  runtime.GOOS,
		Auto:      opts.Auto,
		Size:      size,
		CreatedAt: now,
	}, nil
}

// ListLocal 列出本地备份目录中的全部 ZIP 文件并按创建时间倒序排列（ST-35）。
func ListLocal(dataDir string) ([]Entry, error) {
	bDir := BackupsDir(dataDir)
	items, err := os.ReadDir(bDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取备份目录: %w", err)
	}
	out := make([]Entry, 0, len(items))
	for _, it := range items {
		if it.IsDir() || !strings.HasSuffix(strings.ToLower(it.Name()), ".zip") {
			continue
		}
		info, infoErr := it.Info()
		if infoErr != nil {
			continue
		}
		out = append(out, entryFromMeta(it.Name(), SourceLocal, info.Size(), info.ModTime().UTC()))
	}
	sortEntriesDesc(out)
	return out, nil
}

// DeleteLocal 删除本地备份目录中指定名称的备份文件。
func DeleteLocal(dataDir, name string) error {
	clean, err := safeBackupFileName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(BackupsDir(dataDir), clean))
}

// ExportLocal 将指定本地备份复制到用户选择的目标路径。
func ExportLocal(dataDir, name, destPath string) error {
	clean, err := safeBackupFileName(name)
	if err != nil {
		return err
	}
	src := filepath.Join(BackupsDir(dataDir), clean)
	// #nosec G304 -- clean 已由 safeBackupFileName 严格校验不含路径分隔符。
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("读取备份文件: %w", err)
	}
	return store.WriteFileAtomic(destPath, data, 0o600)
}

// ImportLocal 先校验外部 ZIP 合法性，再复制到本地备份目录并返回条目。
func ImportLocal(dataDir, srcPath string) (Entry, error) {
	m, err := ValidateZip(srcPath)
	if err != nil {
		return Entry{}, err
	}
	bDir := BackupsDir(dataDir)
	if err := os.MkdirAll(bDir, 0o700); err != nil {
		return Entry{}, fmt.Errorf("创建备份目录: %w", err)
	}
	base := filepath.Base(srcPath)
	if !strings.HasSuffix(strings.ToLower(base), ".zip") {
		base = formatBackupFileName(time.Now().UTC(), m.Platform, false)
	}
	dest := filepath.Join(bDir, base)
	// #nosec G304 -- srcPath 由用户文件选择器指定且已通过 ValidateZip 校验。
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return Entry{}, fmt.Errorf("读取外部备份: %w", err)
	}
	if err := store.WriteFileAtomic(dest, data, 0o600); err != nil {
		return Entry{}, fmt.Errorf("保存导入备份: %w", err)
	}
	return Entry{
		Name:      base,
		Source:    SourceLocal,
		Platform:  m.Platform,
		Auto:      m.Auto,
		Size:      int64(len(data)),
		CreatedAt: m.CreatedAt,
	}, nil
}

// collectBackupFiles 按备份清单收集数据目录下存在的文件相对路径（POSIX 斜杠）。
func collectBackupFiles(dataDir string) ([]string, error) {
	var out []string
	for _, rel := range fixedBackupFiles {
		info, err := os.Stat(filepath.Join(dataDir, rel))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("读取待备份文件 %s: %w", rel, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("待备份配置 %s 不是普通文件", rel)
		}
		out = append(out, rel)
	}
	pDir := filepath.Join(dataDir, "profiles")
	entries, err := os.ReadDir(pDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("读取订阅目录: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lower := strings.ToLower(e.Name())
		if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
			out = append(out, "profiles/"+e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// writeBackupZip 先写临时 ZIP 再原子改名为目标文件，返回字节大小。
func writeBackupZip(
	dataDir, destPath string, relFiles []string, m Manifest,
) (int64, error) {
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".myclash-bak-*.tmp")
	if err != nil {
		return 0, fmt.Errorf("创建临时备份文件: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	zw := zip.NewWriter(tmp)
	if err := writeBackupEntries(zw, dataDir, relFiles, &m); err != nil {
		cleanup()
		return 0, err
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return 0, fmt.Errorf("关闭压缩包: %w", err)
	}
	info, err := tmp.Stat()
	if err != nil {
		cleanup()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return 0, err
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		_ = os.Remove(tmpName)
		return 0, fmt.Errorf("落盘备份文件: %w", err)
	}
	return info.Size(), nil
}

// writeBackupEntries 逐个打包数据文件并写入带 SHA-256 摘要的清单文件。
func writeBackupEntries(zw *zip.Writer, dataDir string, relFiles []string, m *Manifest) error {
	for _, rel := range relFiles {
		// #nosec G304 -- rel 来自 collectBackupFiles 的固定白名单路径。
		data, err := os.ReadFile(filepath.Join(dataDir, filepath.FromSlash(rel)))
		if err != nil {
			return fmt.Errorf("读取待备份文件 %s: %w", rel, err)
		}
		sum := sha256.Sum256(data)
		m.Files[rel] = hex.EncodeToString(sum[:])
		if err := writeZipEntry(zw, rel, data); err != nil {
			return err
		}
	}
	mBytes, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化备份清单: %w", err)
	}
	return writeZipEntry(zw, ManifestFileName, mBytes)
}

// writeZipEntry 将单份字节内容写入 zip.Writer。
func writeZipEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("写入压缩条目 %s: %w", name, err)
	}
	_, err = w.Write(data)
	return err
}

// pruneAutoBackups 仅清理超出保留上限的最旧自动备份（手动备份永不删除）。
func pruneAutoBackups(bDir string, maxKeep int) error {
	entries, err := os.ReadDir(bDir)
	if err != nil {
		return err
	}
	var autos []Entry
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "-auto.zip") {
			continue
		}
		if info, infoErr := e.Info(); infoErr == nil {
			autos = append(autos, entryFromMeta(e.Name(), SourceLocal, info.Size(), info.ModTime().UTC()))
		}
	}
	sortEntriesDesc(autos)
	for i := maxKeep; i < len(autos); i++ {
		_ = os.Remove(filepath.Join(bDir, autos[i].Name))
	}
	return nil
}

// formatBackupFileName 生成带 UTC 时间戳、平台与自动标记的标准备份文件名。
func formatBackupFileName(t time.Time, platform string, auto bool) string {
	if platform == "" {
		platform = runtime.GOOS
	}
	suffix := ".zip"
	if auto {
		suffix = "-auto.zip"
	}
	return fmt.Sprintf("myclash-backup-%s-%s%s", t.UTC().Format("20060102-150405"), platform, suffix)
}

// entryFromMeta 根据文件名规则解析平台、自动标记与时间。
func entryFromMeta(name, source string, size int64, mod time.Time) Entry {
	auto := strings.HasSuffix(strings.ToLower(name), "-auto.zip")
	platform := parsePlatformFromName(name)
	return Entry{
		Name:      name,
		Source:    source,
		Platform:  platform,
		Auto:      auto,
		Size:      size,
		CreatedAt: mod,
	}
}

// parsePlatformFromName 从标准备份文件名中提取平台标记。
func parsePlatformFromName(name string) string {
	lower := strings.ToLower(name)
	for _, p := range []string{"darwin", "windows", "linux"} {
		if strings.Contains(lower, "-"+p) {
			return p
		}
	}
	return "unknown"
}

// sortEntriesDesc 按创建时间降序（同时间按文件名降序）排序备份列表。
func sortEntriesDesc(list []Entry) {
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].Name > list[j].Name
	})
}

// safeBackupFileName 拒绝包含路径分隔符或 .. 的文件名。
func safeBackupFileName(name string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(name))
	if clean == "" || clean == "." || clean == ".." || clean != name ||
		strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("非法备份文件名: %q", name)
	}
	return clean, nil
}
