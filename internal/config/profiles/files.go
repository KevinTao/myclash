package profiles

import "path/filepath"

// 数据目录下的固定文件名。
const (
	indexFile    = "profiles.yaml"
	globalMerge  = "merge.yaml"
	globalScript = "script.js"
	profilesDir  = "profiles"
	iconsDir     = "icons"
)

// IndexPath 返回 profiles.yaml 的路径。
func IndexPath(dir string) string { return filepath.Join(dir, indexFile) }

// BodyPath 返回某 uid 的配置正文路径。
func BodyPath(dir, uid string) string {
	return filepath.Join(dir, profilesDir, uid+".yaml")
}

// MergePath 返回某 uid 的配置级 Merge 路径。
func MergePath(dir, uid string) string {
	return filepath.Join(dir, profilesDir, uid+"-merge.yaml")
}

// ScriptPath 返回某 uid 的配置级 Script 路径。
func ScriptPath(dir, uid string) string {
	return filepath.Join(dir, profilesDir, uid+".js")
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
	return filepath.Join(dir, iconsDir, uid+ext)
}

// ProfilesDir 返回配置正文目录。
func ProfilesDir(dir string) string { return filepath.Join(dir, profilesDir) }

// IconsDir 返回图标缓存目录。
func IconsDir(dir string) string { return filepath.Join(dir, iconsDir) }
