package backup

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/myclash/myclash/internal/config/store"
)

// ValidateZip 校验备份包路径安全性、清单版本兼容性与每文件 SHA-256 摘要。
func ValidateZip(zipPath string) (Manifest, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("打开备份压缩包: %w", err)
	}
	defer func() { _ = r.Close() }()
	return validateBackup(&r.Reader)
}

// validateBackup 在此次打开的 ZIP 上校验清单及文件内容，供导入和恢复共用。
func validateBackup(r *zip.Reader) (Manifest, error) {
	files := make(map[string]*zip.File, len(r.File))
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !isSafeZipEntry(f.Name) {
			return Manifest{}, fmt.Errorf("备份包含非法路径: %s", f.Name)
		}
		if _, exists := files[f.Name]; exists {
			return Manifest{}, fmt.Errorf("备份包含重复文件: %s", f.Name)
		}
		files[f.Name] = f
	}
	mf, ok := files[ManifestFileName]
	if !ok {
		return Manifest{}, errors.New("备份包缺少清单文件 backup-manifest.json")
	}
	raw, err := readZipFileLimited(mf)
	if err != nil {
		return Manifest{}, fmt.Errorf("读取备份清单: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("解析备份清单: %w", err)
	}
	if m.SchemaVersion != CurrentSchemaVersion {
		return Manifest{}, fmt.Errorf("不支持的备份版本: %d", m.SchemaVersion)
	}
	if err := verifyManifestHashes(m, files); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Restore 校验后恢复备份到 dataDir；恢复前自动拍摄回滚快照，任意一步失败自动回滚（ST-32）。
func Restore(dataDir, zipPath string) (Manifest, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("打开备份压缩包: %w", err)
	}
	defer func() { _ = r.Close() }()
	m, err := validateBackup(&r.Reader)
	if err != nil {
		return Manifest{}, err
	}

	rollbackDir, err := os.MkdirTemp("", "myclash-restore-rollback-*")
	if err != nil {
		return Manifest{}, fmt.Errorf("创建回滚临时目录: %w", err)
	}
	defer func() { _ = os.RemoveAll(rollbackDir) }()

	var absent []string
	for _, name := range globalOverlayFiles {
		if _, ok := m.Files[name]; !ok {
			absent = append(absent, name)
		}
	}
	targets := append(slices.Collect(maps.Keys(m.Files)), absent...)
	existed, err := snapshotExistingTargets(dataDir, rollbackDir, targets)
	if err != nil {
		return Manifest{}, err
	}
	if err = extractBackupFiles(dataDir, r.File, m.Files); err == nil {
		for _, name := range absent {
			removeErr := os.Remove(filepath.Join(dataDir, name))
			if removeErr != nil && !os.IsNotExist(removeErr) {
				err = fmt.Errorf("移除备份中不存在的覆写 %s: %w", name, removeErr)
				break
			}
		}
	}
	if err != nil {
		rollbackTargets(dataDir, rollbackDir, existed, targets)
		return Manifest{}, err
	}
	return m, nil
}

// isSafeZipEntry 仅放行清单与允许备份的相对路径。
func isSafeZipEntry(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	clean := path.Clean(name)
	if clean != name || strings.HasPrefix(clean, "..") {
		return false
	}
	if clean == ManifestFileName || slices.Contains(fixedBackupFiles, clean) {
		return true
	}
	if strings.HasPrefix(clean, "profiles/") && strings.Count(clean, "/") == 1 {
		base := strings.TrimPrefix(clean, "profiles/")
		return base != "" && base != "." && base != ".."
	}
	return false
}

// readZipFileLimited 以单文件上限读取 ZIP 条目，防止压缩炸弹。
func readZipFileLimited(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxZipFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxZipFileBytes {
		return nil, fmt.Errorf("备份文件 %s 超出大小上限", f.Name)
	}
	return data, nil
}

// verifyManifestHashes 逐项核对清单中每个文件的存在性与 SHA-256 摘要。
func verifyManifestHashes(m Manifest, files map[string]*zip.File) error {
	if m.Files == nil || len(m.Files) != len(files)-1 {
		return errors.New("备份文件与清单不一致")
	}
	for rel, wantHash := range m.Files {
		if !isSafeZipEntry(rel) || rel == ManifestFileName {
			return fmt.Errorf("清单包含非法条目: %s", rel)
		}
		zf, ok := files[rel]
		if !ok {
			return fmt.Errorf("备份包缺少清单声明的文件: %s", rel)
		}
		data, err := readZipFileLimited(zf)
		if err != nil {
			return fmt.Errorf("读取备份文件 %s: %w", rel, err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != wantHash {
			return fmt.Errorf("文件 %s 校验和不匹配", rel)
		}
	}
	return nil
}

// snapshotExistingTargets 将即将被覆盖的现有文件复制到回滚目录。
func snapshotExistingTargets(
	dataDir, rollbackDir string, files []string,
) (map[string]bool, error) {
	existed := make(map[string]bool, len(files))
	for _, rel := range files {
		src := filepath.Join(dataDir, filepath.FromSlash(rel))
		// #nosec G304 -- rel 已由 ValidateZip 白名单校验。
		data, err := os.ReadFile(src)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("拍摄回滚快照 %s: %w", rel, err)
		}
		dst := filepath.Join(rollbackDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return nil, err
		}
		// #nosec G703 -- rel 已由 ValidateZip 的 isSafeZipEntry 校验，rollbackDir 为本地临时目录。
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return nil, err
		}
		existed[rel] = true
	}
	return existed, nil
}

// extractBackupFiles 将清单声明的全部文件原子写入 dataDir。
func extractBackupFiles(dataDir string, zfiles []*zip.File, allowed map[string]string) error {
	for _, zf := range zfiles {
		if _, ok := allowed[zf.Name]; !ok {
			continue
		}
		data, err := readZipFileLimited(zf)
		if err != nil {
			return err
		}
		target := filepath.Join(dataDir, filepath.FromSlash(zf.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := store.WriteFileAtomic(target, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// rollbackTargets 在恢复中途出错时将目标目录还原到恢复前状态。
func rollbackTargets(
	dataDir, rollbackDir string, existed map[string]bool, files []string,
) {
	for _, rel := range files {
		target := filepath.Join(dataDir, filepath.FromSlash(rel))
		if !existed[rel] {
			_ = os.Remove(target)
			continue
		}
		src := filepath.Join(rollbackDir, filepath.FromSlash(rel))
		// #nosec G304 -- rel 已由 ValidateZip 白名单校验，rollbackDir 为本函数创建的临时目录。
		if data, err := os.ReadFile(src); err == nil {
			_ = store.WriteFileAtomic(target, data, 0o600)
		}
	}
}
