package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// recordingEngine 记录内核实际收到的配置字节。
type recordingEngine struct {
	mu      sync.Mutex
	configs [][]byte
	err     error
	mode    string
}

// Start 记录配置并返回预设错误。
func (e *recordingEngine) Start(_ context.Context, cfg []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return e.err
	}
	e.configs = append(e.configs, append([]byte(nil), cfg...))
	return nil
}

// Stop 实现内核能力。
func (e *recordingEngine) Stop(context.Context) error { return nil }

// SetMode 实现内核能力。
func (e *recordingEngine) SetMode(mode string) error {
	e.mode = mode
	return nil
}

// Mode 实现内核能力。
func (e *recordingEngine) Mode() string { return e.mode }

// started 返回内核收到的配置数量。
func (e *recordingEngine) started() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.configs)
}

// last 返回内核最近收到的配置。
func (e *recordingEngine) last() []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.configs) == 0 {
		return nil
	}
	return append([]byte(nil), e.configs[len(e.configs)-1]...)
}

// newEditorTestApp 建一个带可记录内核的应用，避免测试依赖真实端口与网络。
func newEditorTestApp(t *testing.T) (*App, string, *recordingEngine) {
	t.Helper()
	a, dir, _ := newUpdateTestApp(t)
	eng := &recordingEngine{}
	a.SetKernel(eng, &fakeKernelClient{proxies: sampleProxies()}, 7897)
	a.pickPort = func(preferred int) (int, error) { return preferred, nil }
	return a, dir, eng
}

func TestSaveProfileBody_AppliesAndWritesRuntime(t *testing.T) {
	a, dir, eng := newEditorTestApp(t)
	const uid = "u1"
	seedItem(t, dir, profiles.Item{
		UID: uid, Name: "Local", Type: profiles.SourceLocal, URL: "local",
		Status: profiles.StatusActive,
	}, "mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n")

	text := "mixed-port: 7899\nmode: global\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
	if err := a.SaveProfileBody(uid, text); err != nil {
		t.Fatalf("SaveProfileBody: %v", err)
	}
	a.flush()

	body, err := profiles.ReadBody(dir, uid)
	if err != nil {
		t.Fatalf("ReadBody: %v", err)
	}
	if string(body) != text {
		t.Fatalf("正文 = %q, want %q", body, text)
	}
	if eng.started() != 1 {
		t.Fatalf("内核收到配置次数 = %d, want 1", eng.started())
	}

	runtimeBytes, err := os.ReadFile(filepath.Join(dir, runtimeConfigFile))
	if err != nil {
		t.Fatalf("读取运行时配置: %v", err)
	}
	if string(runtimeBytes) != string(eng.last()) {
		t.Fatalf("运行时配置与内核 bytes 不一致")
	}
	sum := sha256.Sum256(eng.last())
	wantHash := hex.EncodeToString(sum[:])
	snap := a.Snapshot()
	if snap.Runtime.Hash != wantHash {
		t.Fatalf("Runtime.Hash = %q, want %q", snap.Runtime.Hash, wantHash)
	}
	if snap.Run.Phase != PhaseReady {
		t.Fatalf("Run.Phase = %q, want %q（%s）", snap.Run.Phase, PhaseReady, snap.Run.FailureDetail)
	}
}

func TestSaveProfileBody_SyntaxError_LeavesDiskAndKernelUntouched(t *testing.T) {
	a, dir, eng := newEditorTestApp(t)
	const uid = "u1"
	seedItem(t, dir, profiles.Item{
		UID: uid, Name: "Local", Type: profiles.SourceLocal, URL: "local",
		Status: profiles.StatusActive,
	}, "mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n")
	good := "mixed-port: 7899\nmode: global\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
	if err := a.SaveProfileBody(uid, good); err != nil {
		t.Fatalf("准备运行时配置: %v", err)
	}
	a.flush()
	oldRuntime, err := os.ReadFile(filepath.Join(dir, runtimeConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	started := eng.started()

	bad := "mixed-port: 7899\nmode: [\n"
	err = a.SaveProfileBody(uid, bad)
	if err == nil {
		t.Fatal("语法错误应拒绝保存")
	}
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("错误类别 = %q, want %q（%v）", got, errs.KindInvalidConfig, err)
	}
	body, readErr := profiles.ReadBody(dir, uid)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(body) != good {
		t.Fatalf("失败后正文被改写 = %q", body)
	}
	runtimeBytes, readErr := os.ReadFile(filepath.Join(dir, runtimeConfigFile))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(runtimeBytes) != string(oldRuntime) {
		t.Fatal("失败后运行时配置被改写")
	}
	if eng.started() != started {
		t.Fatalf("失败后又向内核下发了 %d 次配置", eng.started()-started)
	}

	diags := a.ValidateProfileBody(uid, bad)
	if len(diags) == 0 {
		t.Fatal("缺少诊断")
	}
	if diags[0].Line != 2 {
		t.Fatalf("诊断行号 = %d, want 2（%+v）", diags[0].Line, diags)
	}
}

func TestFormatProfileBody_PreservesCommentsAndOrder(t *testing.T) {
	a, _, _ := newEditorTestApp(t)
	src := "# 顶部注释\nmixed-port: 7897 # 端口说明\nmode: rule\n# 策略组\nproxy-groups:\n  - name: P\n    type: select\n    proxies: [a, b]\n"
	got, err := a.FormatProfileBody(src)
	if err != nil {
		t.Fatalf("FormatProfileBody: %v", err)
	}
	for _, want := range []string{"# 顶部注释", "# 端口说明", "# 策略组"} {
		if !strings.Contains(got, want) {
			t.Fatalf("格式化丢了注释 %q：\n%s", want, got)
		}
	}
	if strings.Index(got, "mixed-port") > strings.Index(got, "proxy-groups") {
		t.Fatalf("格式化改变了键序：\n%s", got)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Fatalf("格式化结果缺少结尾换行：%q", got)
	}
}

func TestFormatProfileBody_InvalidYAML_ReturnsError(t *testing.T) {
	a, _, _ := newEditorTestApp(t)
	if _, err := a.FormatProfileBody("mode: [\n"); err == nil {
		t.Fatal("非法 YAML 应返回错误")
	}
}

func TestSetProfileEditable_PausesSchedulerAndSaveRestores(t *testing.T) {
	a, dir, _ := newEditorTestApp(t)
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	a.now = clock.Now
	const uid = "r1"
	item := seedItem(t, dir, profiles.Item{
		UID: uid, Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
		Updated: clock.Now().Unix(),
	}, "mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n")
	if item.Editable {
		t.Fatal("远程项默认不应解锁")
	}

	if err := a.SetProfileEditable(uid, true); err != nil {
		t.Fatalf("解锁编辑: %v", err)
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	unlocked, _ := idx.Find(uid)
	if !unlocked.Editable {
		t.Fatal("解锁后 editable 应为 true")
	}
	if due, _ := updateDue(unlocked, clock.Now()); due {
		t.Fatal("解锁编辑期间不应触发自动更新")
	}
	a.RefreshProfiles()
	a.flush()
	row := findRow(t, a.Snapshot().Profiles.Rows, uid)
	if !row.AutoUpdatePaused {
		t.Fatalf("列表未标出暂停原因：%+v", row)
	}

	text := "mixed-port: 7900\nmode: global\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
	if err := a.SaveProfileBody(uid, text); err != nil {
		t.Fatalf("保存解锁的远程配置: %v", err)
	}
	idx, err = profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := idx.Find(uid)
	if saved.Editable {
		t.Fatal("保存成功后应恢复自动更新（editable=false）")
	}
	a.RefreshProfiles()
	a.flush()
	if row := findRow(t, a.Snapshot().Profiles.Rows, uid); row.AutoUpdatePaused {
		t.Fatalf("保存后仍显示暂停：%+v", row)
	}
	if body, _ := profiles.ReadBody(dir, uid); string(body) != text {
		t.Fatalf("正文 = %q, want %q", body, text)
	}

	if err := a.SetProfileEditable(uid, true); err != nil {
		t.Fatal(err)
	}
	if err := a.SetProfileEditable(uid, false); err != nil {
		t.Fatal(err)
	}
	idx, _ = profiles.LoadIndex(profiles.IndexPath(dir))
	relocked, _ := idx.Find(uid)
	if relocked.Editable {
		t.Fatal("重新锁定后 editable 应为 false")
	}
}

func TestSaveProfileBody_ReadOnlyRemoteRejected(t *testing.T) {
	a, dir, eng := newEditorTestApp(t)
	const uid = "r1"
	const old = "mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
	seedItem(t, dir, profiles.Item{
		UID: uid, Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
		Updated: time.Now().Unix(),
	}, old)

	err := a.SaveProfileBody(uid, "mixed-port: 7900\nmode: global\n")
	if err == nil {
		t.Fatal("只读远程配置应拒绝保存")
	}
	if got := errs.KindOf(err); got != errs.KindConflict {
		t.Fatalf("错误类别 = %q, want %q（%v）", got, errs.KindConflict, err)
	}
	if body, _ := profiles.ReadBody(dir, uid); string(body) != old {
		t.Fatalf("只读拒绝后正文被改写 = %q", body)
	}
	if eng.started() != 0 {
		t.Fatal("只读拒绝后不应向内核下发配置")
	}
}

func TestLoadProfileEditor_RemoteIsReadOnlyUntilUnlocked(t *testing.T) {
	a, dir, _ := newEditorTestApp(t)
	remoteBody := "mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
	seedItem(t, dir, profiles.Item{
		UID: "r1", Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
	}, remoteBody)

	vm, err := a.LoadProfileEditor("r1")
	if err != nil {
		t.Fatalf("LoadProfileEditor: %v", err)
	}
	if !vm.Open || vm.UID != "r1" || vm.Title != "Remote" {
		t.Fatalf("EditorVM = %+v", vm)
	}
	if vm.Text != remoteBody {
		t.Fatalf("Text = %q", vm.Text)
	}
	if !vm.ReadOnly || vm.Editable {
		t.Fatalf("远程项应只读未解锁：%+v", vm)
	}

	if err := a.SetProfileEditable("r1", true); err != nil {
		t.Fatal(err)
	}
	vm, err = a.LoadProfileEditor("r1")
	if err != nil {
		t.Fatal(err)
	}
	if vm.ReadOnly || !vm.Editable {
		t.Fatalf("解锁后应可编辑：%+v", vm)
	}
}

func TestSetProfileEditable_LocalRejected(t *testing.T) {
	a, dir, _ := newEditorTestApp(t)
	seedItem(t, dir, profiles.Item{
		UID: "l1", Name: "Local", Type: profiles.SourceLocal, URL: "local",
		Status: profiles.StatusActive,
	}, "proxies: []\n")
	if err := a.SetProfileEditable("l1", true); err == nil {
		t.Fatal("本地配置不适用 editable 字段")
	}
}

// findRow 返回 uid 对应的列表行。
func findRow(t *testing.T, rows []ProfileRow, uid string) ProfileRow {
	t.Helper()
	for _, row := range rows {
		if row.UID == uid {
			return row
		}
	}
	t.Fatalf("列表缺少 %q：%+v", uid, rows)
	return ProfileRow{}
}
