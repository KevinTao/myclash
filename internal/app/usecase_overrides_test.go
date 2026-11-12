package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
)

// overrideTestBody 是一份可被管道与内核接受的最小配置。
const overrideTestBody = "mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"

// newOverridesTestApp 建一个带可记录内核与可推进时钟的应用，并写入一份当前配置。
func newOverridesTestApp(t *testing.T) (*App, string, *testClock, *recordingEngine, profiles.Item) {
	t.Helper()
	a, dir, clock := newUpdateTestApp(t)
	eng := &recordingEngine{}
	a.SetKernel(eng, &fakeKernelClient{proxies: sampleProxies()}, 7897)
	a.pickPort = func(preferred int) (int, error) { return preferred, nil }
	item := seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "Local", Type: profiles.SourceLocal, URL: "local",
		Status: profiles.StatusActive,
	}, overrideTestBody)
	return a, dir, clock, eng, item
}

func TestLoadOverrides_ReadsContentAndEnabledState(t *testing.T) {
	a, dir, _, _, item := newOverridesTestApp(t)
	writeTestFile(t, profiles.GlobalMergePath(dir), []byte("dns:\n  enable: true\n"))
	writeTestFile(t, profiles.GlobalScriptPath(dir), []byte("function main(c) { return c }\n"))
	writeTestFile(t, profiles.MergePath(dir, item.UID), []byte("dns:\n  nameserver: [8.8.8.8]\n"))
	if err := verge.Save(verge.Path(dir), verge.Config{
		EnableGlobalMerge: profiles.Bool(false),
	}); err != nil {
		t.Fatalf("写入 verge.yaml: %v", err)
	}

	edit, err := a.LoadOverrides(item.UID)
	if err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	if edit.UID != item.UID || edit.ProfileName != item.Name {
		t.Fatalf("目标 = %q/%q", edit.UID, edit.ProfileName)
	}
	if edit.Global.Merge != "dns:\n  enable: true\n" {
		t.Fatalf("全局 Merge = %q", edit.Global.Merge)
	}
	if !strings.Contains(edit.Global.Script, "function main") {
		t.Fatalf("全局 Script = %q", edit.Global.Script)
	}
	if !strings.Contains(edit.Profile.Merge, "8.8.8.8") {
		t.Fatalf("配置级 Merge = %q", edit.Profile.Merge)
	}
	// 未写入的开关按「文件存在即启用」解释；显式关闭才停用。
	if edit.Global.MergeEnabled {
		t.Fatal("全局 Merge 应读取到显式关闭")
	}
	if !edit.Global.ScriptEnabled {
		t.Fatal("全局 Script 未显式关闭时应启用")
	}
	if !edit.Profile.MergeEnabled || !edit.Profile.ScriptEnabled {
		t.Fatalf("配置级开关默认应启用：%+v", edit.Profile)
	}
}

func TestSaveOverrides_WritesFilesFlagsAndApplies(t *testing.T) {
	a, dir, _, eng, item := newOverridesTestApp(t)
	// 预先放入旧内容，验证「清空后删除文件」。
	writeTestFile(t, profiles.GlobalScriptPath(dir), []byte("function main(c) { c.old = true; return c }\n"))
	writeTestFile(t, profiles.MergePath(dir, item.UID), []byte("dns:\n  enable: true\n"))

	edit := OverridesEdit{
		UID: item.UID, ProfileName: item.Name,
		Global: OverrideLayer{
			Merge:        "dns:\n  nameserver: [1.1.1.1]\n",
			Script:       "",
			MergeEnabled: true, ScriptEnabled: false,
		},
		Profile: OverrideLayer{
			Merge:        "",
			Script:       "function main(c) { c.ipv6 = true; return c }\n",
			MergeEnabled: false, ScriptEnabled: true,
		},
	}
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("SaveOverrides: %v", err)
	}
	a.flush()

	globalMerge, err := os.ReadFile(profiles.GlobalMergePath(dir))
	if err != nil || !strings.Contains(string(globalMerge), "1.1.1.1") {
		t.Fatalf("全局 Merge 未写入：%q (%v)", globalMerge, err)
	}
	if _, err := os.Stat(profiles.GlobalScriptPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("清空全局 Script 后文件仍存在：%v", err)
	}
	if _, err := os.Stat(profiles.MergePath(dir, item.UID)); !os.IsNotExist(err) {
		t.Fatalf("清空配置级 Merge 后文件仍存在：%v", err)
	}
	profileScript, err := os.ReadFile(profiles.ScriptPath(dir, item.UID))
	if err != nil || !strings.Contains(string(profileScript), "ipv6") {
		t.Fatalf("配置级 Script 未写入：%q (%v)", profileScript, err)
	}

	var cfg verge.Config
	if err := store.ReadYAML(verge.Path(dir), &cfg); err != nil {
		t.Fatalf("读取 verge.yaml: %v", err)
	}
	if !cfg.GlobalMergeEnabled() || cfg.GlobalScriptEnabled() {
		t.Fatalf("全局开关 = %+v，want Merge 开、Script 关", cfg)
	}
	idx := loadTestIndex(t, dir)
	saved, _ := idx.Find(item.UID)
	if saved.Option.MergeEnabled() || !saved.Option.ScriptEnabled() {
		t.Fatalf("配置级开关 = %+v", saved.Option)
	}

	last := string(eng.last())
	if !strings.Contains(last, "1.1.1.1") || !strings.Contains(last, "ipv6: true") {
		t.Fatalf("内核未收到覆写后的配置：\n%s", last)
	}
	runtimeBytes, err := os.ReadFile(filepath.Join(dir, runtimeConfigFile))
	if err != nil {
		t.Fatalf("读取运行时配置: %v", err)
	}
	if string(runtimeBytes) != last {
		t.Fatal("运行时配置与内核 bytes 不一致")
	}
	a.flush()
	if got := a.Snapshot().Runtime.Text; got != last {
		t.Fatalf("Snapshot.Runtime.Text 与内核不一致")
	}
}

func TestSaveOverrides_ProfileLayerAppliesAfterGlobal(t *testing.T) {
	a, _, _, eng, item := newOverridesTestApp(t)
	edit := OverridesEdit{
		UID: item.UID, ProfileName: item.Name,
		Global: OverrideLayer{
			Merge:        "dns:\n  nameserver: [1.1.1.1]\n",
			MergeEnabled: true, ScriptEnabled: true,
		},
		Profile: OverrideLayer{
			Merge:        "dns:\n  nameserver: [9.9.9.9]\n",
			MergeEnabled: true, ScriptEnabled: true,
		},
	}
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("SaveOverrides: %v", err)
	}
	last := string(eng.last())
	if !strings.Contains(last, "9.9.9.9") || strings.Contains(last, "1.1.1.1") {
		t.Fatalf("顺序应为全局先、配置级覆盖：\n%s", last)
	}
}

func TestSaveOverrides_DisableFallsBackToUnmodifiedValue(t *testing.T) {
	a, _, _, eng, item := newOverridesTestApp(t)
	edit := OverridesEdit{
		UID: item.UID, ProfileName: item.Name,
		Global: OverrideLayer{
			Merge:        "dns:\n  nameserver: [1.1.1.1]\n",
			MergeEnabled: true, ScriptEnabled: true,
		},
		Profile: OverrideLayer{MergeEnabled: true, ScriptEnabled: true},
	}
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("启用全局 Merge: %v", err)
	}
	if !strings.Contains(string(eng.last()), "1.1.1.1") {
		t.Fatalf("启用后未生效：\n%s", eng.last())
	}

	edit.Global.MergeEnabled = false
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("停用全局 Merge: %v", err)
	}
	if strings.Contains(string(eng.last()), "1.1.1.1") {
		t.Fatalf("停用后仍生效：\n%s", eng.last())
	}
	if _, err := os.Stat(profiles.GlobalMergePath(a.DataDir())); err != nil {
		t.Fatalf("停用不应删除内容：%v", err)
	}

	edit.Global.MergeEnabled = true
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("重新启用: %v", err)
	}
	if !strings.Contains(string(eng.last()), "1.1.1.1") {
		t.Fatalf("重新启用后未生效：\n%s", eng.last())
	}
}

func TestSaveOverrides_InvalidMergeKeepsDiskAndRuntime(t *testing.T) {
	a, dir, _, eng, item := newOverridesTestApp(t)
	good := OverridesEdit{
		UID: item.UID, ProfileName: item.Name,
		Global:  OverrideLayer{Merge: "dns:\n  nameserver: [1.1.1.1]\n", MergeEnabled: true},
		Profile: OverrideLayer{MergeEnabled: true, ScriptEnabled: true},
	}
	if err := a.SaveOverrides(good); err != nil {
		t.Fatalf("准备运行时配置: %v", err)
	}
	a.flush()
	started := eng.started()
	runtimePath := filepath.Join(dir, runtimeConfigFile)
	oldRuntime, err := os.ReadFile(runtimePath)
	if err != nil {
		t.Fatal(err)
	}

	bad := good
	bad.Global.Merge = "dns: [\n"
	err = a.SaveOverrides(bad)
	if err == nil {
		t.Fatal("非法 Merge 应拒绝保存")
	}
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("错误类别 = %q, want %q（%v）", got, errs.KindInvalidConfig, err)
	}
	if got, _ := os.ReadFile(profiles.GlobalMergePath(dir)); string(got) != good.Global.Merge {
		t.Fatalf("失败后 Merge 被改写 = %q", got)
	}
	if got, _ := os.ReadFile(runtimePath); string(got) != string(oldRuntime) {
		t.Fatal("失败后运行时配置被改写")
	}
	if eng.started() != started {
		t.Fatalf("失败后又向内核下发了 %d 次配置", eng.started()-started)
	}
}

func TestSaveOverrides_ScriptErrorKeepsPreviousRuntime(t *testing.T) {
	a, dir, _, eng, item := newOverridesTestApp(t)
	good := OverridesEdit{
		UID: item.UID, ProfileName: item.Name,
		Global:  OverrideLayer{MergeEnabled: true, ScriptEnabled: true},
		Profile: OverrideLayer{Script: "function main(c) { c.ipv6 = true; return c }\n", MergeEnabled: true, ScriptEnabled: true},
	}
	if err := a.SaveOverrides(good); err != nil {
		t.Fatalf("准备运行时配置: %v", err)
	}
	a.flush()
	started := eng.started()
	oldRuntime, err := os.ReadFile(filepath.Join(dir, runtimeConfigFile))
	if err != nil {
		t.Fatal(err)
	}

	bad := good
	bad.Profile.Script = "function main( {\n"
	err = a.SaveOverrides(bad)
	if err == nil {
		t.Fatal("脚本语法错误应拒绝保存")
	}
	if got := errs.KindOf(err); got != errs.KindScript {
		t.Fatalf("错误类别 = %q, want %q（%v）", got, errs.KindScript, err)
	}
	if !strings.Contains(err.Error(), "profile-script") {
		t.Fatalf("错误应带阶段：%v", err)
	}
	if got, _ := os.ReadFile(profiles.ScriptPath(dir, item.UID)); !strings.Contains(string(got), "ipv6") {
		t.Fatalf("失败后 Script 被改写 = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, runtimeConfigFile)); string(got) != string(oldRuntime) {
		t.Fatal("失败后运行时配置被改写")
	}
	if eng.started() != started {
		t.Fatalf("失败后又向内核下发了 %d 次配置", eng.started()-started)
	}
}

func TestSaveOverrides_DiscardNoticeOncePerPathPerDay(t *testing.T) {
	a, _, clock, _, item := newOverridesTestApp(t)
	edit := OverridesEdit{
		UID: item.UID, ProfileName: item.Name,
		Global: OverrideLayer{
			Merge:        "mixed-port: 9999\n",
			MergeEnabled: true, ScriptEnabled: true,
		},
		Profile: OverrideLayer{MergeEnabled: true, ScriptEnabled: true},
	}
	saves := 0
	discardNotices := func() int {
		a.flush()
		n := 0
		for _, notice := range a.Snapshot().Notices {
			if notice.Action == "open-runtime" {
				n++
			}
		}
		return n
	}

	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("第 %d 次保存: %v", saves+1, err)
	}
	saves++
	if got := discardNotices(); got != 1 {
		t.Fatalf("首次冲突通知数 = %d, want 1（%+v）", got, a.Snapshot().Notices)
	}
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("第 %d 次保存: %v", saves+1, err)
	}
	saves++
	if got := discardNotices(); got != 1 {
		t.Fatalf("同一路径 24 小时内重复通知：%d", got)
	}

	// 时钟推进一天后，同一冲突可以再次提醒。
	clock.Advance(24*time.Hour + time.Second)
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("第 %d 次保存: %v", saves+1, err)
	}
	saves++
	if got := discardNotices(); got != 2 {
		t.Fatalf("24 小时后的通知数 = %d, want 2", got)
	}
}

func TestSaveOverrides_NoCurrentProfileOnlySavesContent(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	edit := OverridesEdit{
		Global: OverrideLayer{Merge: "dns:\n  enable: true\n", MergeEnabled: true, ScriptEnabled: true},
	}
	if err := a.SaveOverrides(edit); err != nil {
		t.Fatalf("没有当前配置时也应能保存全局覆写: %v", err)
	}
	if _, err := os.Stat(profiles.GlobalMergePath(dir)); err != nil {
		t.Fatalf("全局 Merge 未写入: %v", err)
	}
}
