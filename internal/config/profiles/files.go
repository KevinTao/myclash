package profiles

import (
	"path/filepath"
	"strings"
)

// 数据目录下的固定文件名。
const (
	indexFile    = "profiles.yaml"
	globalMerge  = "merge.yaml"
	globalScript = "script.js"
	profilesDir  = "profiles"
	iconsDir     = "icons"
	invalidName  = "_invalid_"
)

// cleanSafeName 校验单个文件名不含路径分隔符或上级目录引用，防止路径穿越。
func cleanSafeName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed != name ||
		name == "." || name == ".." ||
		strings.Contains(name, "..") ||
		strings.ContainsAny(name, `/\`) ||
		strings.ContainsRune(name, 0) ||
		filepath.IsAbs(name) ||
		filepath.Base(name) != name {
		return invalidName
	}
	return name
}

// IsSafeName 判断 uid 或相对文件名是否满足安全文件名要求。
func IsSafeName(name string) bool {
	return cleanSafeName(name) == name && name != invalidName
}

// IndexPath 返回 profiles.yaml 的路径。
func IndexPath(dir string) string { return filepath.Join(dir, indexFile) }

// BodyPath 返回某 uid 的配置正文路径。
func BodyPath(dir, uid string) string {
	return filepath.Join(dir, profilesDir, cleanSafeName(uid)+".yaml")
}

// ItemBodyPath 返回配置项对应的正文路径，优先使用受检的 File 字段。
func ItemBodyPath(dir string, it Item) string {
	if IsSafeName(it.File) {
		return filepath.Join(dir, profilesDir, it.File)
	}
	return BodyPath(dir, it.UID)
}

// MergePath 返回某 uid 的配置级 Merge 路径。
func MergePath(dir, uid string) string {
	return filepath.Join(dir, profilesDir, cleanSafeName(uid)+"-merge.yaml")
}

// ScriptPath 返回某 uid 的配置级 Script 路径。
func ScriptPath(dir, uid string) string {
	return filepath.Join(dir, profilesDir, cleanSafeName(uid)+".js")
}

// GlobalMergePath 返回全局 Merge 的路径。
func GlobalMergePath(dir string) string {
	return filepath.Join(dir, globalMerge)
}

// GlobalScriptPath 返回全局 Script 的路径。
func GlobalScriptPath(dir string) string {
	return filepath.Join(dir, globalScript)
}

// IconPath 返回某 uid 的图标路径；ext 含前导点（如 ".png"）。
func IconPath(dir, uid, ext string) string {
	return filepath.Join(dir, iconsDir, cleanSafeName(uid)+ext)
}

// BodyDir 返回配置正文目录。
func BodyDir(dir string) string { return filepath.Join(dir, profilesDir) }

// IconsDir 返回图标缓存目录。
func IconsDir(dir string) string { return filepath.Join(dir, iconsDir) }
