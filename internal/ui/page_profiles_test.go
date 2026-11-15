package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/locales"
)

func TestProfilesPage_Empty_ShowsBothActions(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	for _, want := range []string{
		locales.ProfilesEmptyTitle(), locales.ProfilesEmptyBody(),
		locales.HomeImportAction(), locales.ProfilesNew(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProfilesPage_RowsShowCurrentAndActions(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Current: "a",
		Rows: []app.ProfileRow{
			{UID: "a", Name: "机场 A", Type: "remote", Status: "active", IsCurrent: true, UpdatedAt: "2026-11-12 10:00"},
			{UID: "b", Name: "机场 B", Type: "local", Status: "active"},
		},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	for _, want := range []string{"机场 A", "机场 B", locales.ProfilesCurrent(),
		locales.ProfilesSwitch(), locales.ProfilesMoreActions()} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProfilesPage_Delete_OpensConfirm(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{Rows: []app.ProfileRow{{UID: "a", Name: "机场 A", Type: "remote"}}}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	if err := tt.RightClick("机场 A"); err != nil {
		t.Fatalf("右键订阅: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ProfilesDelete()); err != nil {
		t.Fatalf("选择删除: %v", err)
	}
	if !tt.HasText(locales.ProfilesDeleteTitle()) {
		t.Fatalf("未打开确认框；文本 %q", tt.Texts())
	}
}

func TestProfilesPage_ShowsUpdateAllForRemote(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Current: "a",
		Rows: []app.ProfileRow{
			{UID: "a", Name: "机场 A", Type: "remote", Status: "active", IsCurrent: true},
		},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	for _, want := range []string{
		locales.ProfilesUpdateAll(), locales.ProfilesMore(), locales.ProfilesUpdate(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	// 刷新列表收在「更多」里：打开菜单后应能看到它。
	if err := tt.Click(locales.ProfilesMore()); err != nil {
		t.Fatalf("打开更多菜单: %v", err)
	}
	if !slices.Contains(tt.Menu(), locales.ProfilesRefresh()) {
		t.Fatalf("更多菜单缺少 %q：%q", locales.ProfilesRefresh(), tt.Menu())
	}
	tt.CloseMenu()
}

func TestProfilesPage_LocalOnly_HidesUpdateAll(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Current: "b",
		Rows: []app.ProfileRow{
			{UID: "b", Name: "本地", Type: "local", Status: "active", IsCurrent: true},
		},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	if tt.HasText(locales.ProfilesUpdateAll()) {
		t.Fatalf("全为本地配置时不应显示「全部更新」；文本 %q", tt.Texts())
	}
}

func TestProfilesPage_PausedAndUpdatingBadges(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Rows: []app.ProfileRow{
			{UID: "a", Name: "暂停项", Type: "remote", AutoUpdatePaused: true},
			{UID: "b", Name: "更新项", Type: "remote", Updating: true},
		},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	for _, want := range []string{locales.ProfilesPaused(), locales.ProfilesUpdating()} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProfilesPage_ContextMenu_OffersUpdateAndEdit(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Rows: []app.ProfileRow{{UID: "a", Name: "机场 A", Type: "remote", Status: "active"}},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	if err := tt.RightClick("机场 A"); err != nil {
		t.Fatalf("右键配置卡: %v", err)
	}
	menu := tt.Menu()
	for _, want := range []string{locales.ProfilesUpdate(), locales.ProfilesEditFields(), locales.ProfilesDelete()} {
		var found bool
		for _, item := range menu {
			if item == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("菜单缺少 %q；菜单 %q", want, menu)
		}
	}
}

// newProfilesView 构造配置页测试环境：临时数据目录、给定行与快照。
func newProfilesView(t *testing.T, current string, rows []app.ProfileRow) (*Shell, *mygoui.Tester, string) {
	t.Helper()
	dir := t.TempDir()
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{Current: current, Rows: rows}
	a := app.NewWithState(snap)
	a.SetDataDir(dir)
	a.SetKernel(nil, nil, 0)
	shell := New(a)
	shell.router.Push("/profiles")
	return shell, mygoui.NewTester(shell.View, 1180, 760), dir
}

// seedProfilesView 按 uids 写入正文与索引，供排序/删除用例使用。
func seedProfilesView(t *testing.T, dir, current string, uids ...string) {
	t.Helper()
	idx := profiles.Index{Current: current}
	for _, uid := range uids {
		if err := profiles.WriteBody(dir, uid, []byte("proxies: []\n")); err != nil {
			t.Fatalf("WriteBody(%s): %v", uid, err)
		}
		idx.Items = append(idx.Items, profiles.Item{
			UID: uid, Name: uid, Type: profiles.SourceLocal, URL: uid,
			File: uid + ".yaml", Status: profiles.StatusActive,
		})
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
}

func profileRows(uids ...string) []app.ProfileRow {
	rows := make([]app.ProfileRow, 0, len(uids))
	for _, uid := range uids {
		rows = append(rows, app.ProfileRow{UID: uid, Name: uid, Type: "local", Status: "active"})
	}
	return rows
}

func viewIndex(t *testing.T, dir string) profiles.Index {
	t.Helper()
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	return idx
}

func TestProfilesPage_Selection_ShowsBatchActions(t *testing.T) {
	rows := profileRows("机场 A", "机场 B", "机场 C")
	rows[0].IsCurrent = true
	shell, tt, _ := newProfilesView(t, "机场 A", rows)

	if err := tt.Click("机场 B"); err != nil {
		t.Fatalf("点击配置 B: %v", err)
	}
	if err := tt.ClickWith(mygoui.Cmd, "机场 C"); err != nil {
		t.Fatalf("Cmd 点击配置 C: %v", err)
	}
	if got := shell.profileSel.Len(); got != 2 {
		t.Fatalf("选中项数 = %d, want 2", got)
	}
	for _, want := range []string{
		locales.ProfilesSelected(2), locales.ProfilesDeleteMany(), locales.ProfilesClearSelection(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	if err := tt.Click(locales.ProfilesClearSelection()); err != nil {
		t.Fatalf("清除选择: %v", err)
	}
	if got := shell.profileSel.Len(); got != 0 {
		t.Fatalf("清除后仍有 %d 项被选中", got)
	}
}

func TestProfilesPage_BatchDelete_IncludesCurrent_ConfirmsAndDeletes(t *testing.T) {
	rows := profileRows("a", "b", "c")
	rows[0].IsCurrent = true
	shell, tt, dir := newProfilesView(t, "a", rows)
	seedProfilesView(t, dir, "a", "a", "b", "c")

	if err := tt.Click("a"); err != nil {
		t.Fatalf("点击配置 a: %v", err)
	}
	if err := tt.ClickWith(mygoui.Cmd, "b"); err != nil {
		t.Fatalf("Cmd 点击配置 b: %v", err)
	}
	if err := tt.Click(locales.ProfilesDeleteMany()); err != nil {
		t.Fatalf("点击批量删除: %v", err)
	}
	for _, want := range []string{
		locales.ProfilesDeleteManyTitle(2), locales.ProfilesDeleteManyCurrentBody(2),
	} {
		if !tt.HasText(want) {
			t.Fatalf("确认框缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	if err := tt.Click(locales.ProfilesDeleteConfirm()); err != nil {
		t.Fatalf("确认删除: %v", err)
	}
	idx := viewIndex(t, dir)
	if idx.Current != "c" || len(idx.Items) != 1 || idx.Items[0].UID != "c" {
		t.Fatalf("删除后索引 = %+v", idx)
	}
	if got := shell.profileSel.Len(); got != 0 {
		t.Fatalf("删除成功后选中项未清空：%d", got)
	}
}

func TestProfilesPage_BatchDelete_WithoutCurrent_OmitsTrafficWarning(t *testing.T) {
	rows := profileRows("a", "b", "c")
	rows[0].IsCurrent = true
	_, tt, dir := newProfilesView(t, "a", rows)
	seedProfilesView(t, dir, "a", "a", "b", "c")

	if err := tt.Click("b"); err != nil {
		t.Fatalf("点击配置 b: %v", err)
	}
	if err := tt.ClickWith(mygoui.Cmd, "c"); err != nil {
		t.Fatalf("Cmd 点击配置 c: %v", err)
	}
	if err := tt.Click(locales.ProfilesDeleteMany()); err != nil {
		t.Fatalf("点击批量删除: %v", err)
	}
	if !tt.HasText(locales.ProfilesDeleteManyBody(2)) {
		t.Fatalf("确认框缺少通用说明；文本 %q", tt.Texts())
	}
	if tt.HasText(locales.ProfilesDeleteManyCurrentBody(2)) {
		t.Fatalf("不含当前项却提示了「停止转发」；文本 %q", tt.Texts())
	}
}

func TestProfilesPage_DeleteCurrent_ConfirmSaysTrafficStops(t *testing.T) {
	rows := profileRows("机场 A", "机场 B")
	rows[0].IsCurrent = true
	_, tt, _ := newProfilesView(t, "机场 A", rows)

	if err := tt.RightClick("机场 A"); err != nil {
		t.Fatalf("右键配置 A: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ProfilesDelete()); err != nil {
		t.Fatalf("选择删除: %v", err)
	}
	if !tt.HasText(locales.ProfilesDeleteCurrentBody("机场 A")) {
		t.Fatalf("删除当前项未提示停止转发；文本 %q", tt.Texts())
	}
}

func TestProfilesPage_Reorder_DragPersists(t *testing.T) {
	rows := profileRows("机场 A", "机场 B", "机场 C")
	rows[0].IsCurrent = true
	_, tt, dir := newProfilesView(t, "机场 A", rows)
	seedProfilesView(t, dir, "机场 A", "机场 A", "机场 B", "机场 C")

	from, ok := tt.Find("机场 A")
	if !ok {
		t.Fatalf("找不到配置 A；文本 %q", tt.Texts())
	}
	to, ok := tt.Find("机场 C")
	if !ok {
		t.Fatalf("找不到配置 C；文本 %q", tt.Texts())
	}
	// 把 A 拖到 C 的下半区：落到列表末尾。列表行的可视高度大于文字，
	// 因此以文字底边再下移一段，确保落在 C 的中线以下。
	startY := from.Y + from.H/2
	endY := to.Y + to.H + 28
	tt.Press(from.X, startY)
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.Move(from.X, startY+(endY-startY)*f)
	}
	tt.Release(to.X, endY)

	idx := viewIndex(t, dir)
	got := []string{idx.Items[0].UID, idx.Items[1].UID, idx.Items[2].UID}
	want := []string{"机场 B", "机场 C", "机场 A"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("拖拽后顺序 = %v, want %v", got, want)
		}
	}
}

func TestProfilesPage_ContextMenu_EditYAMLOpensEditor(t *testing.T) {
	dir := t.TempDir()
	body := []byte("mixed-port: 7897\nmode: rule\nproxies: []\n")
	if err := profiles.WriteBody(dir, "a", body); err != nil {
		t.Fatal(err)
	}
	idx := profiles.Index{
		Current: "a",
		Items: []profiles.Item{{
			UID: "a", Name: "机场 A", Type: profiles.SourceLocal, URL: "local",
			File: "a.yaml", Status: profiles.StatusActive,
		}},
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatal(err)
	}

	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Current: "a",
		Rows:    []app.ProfileRow{{UID: "a", Name: "机场 A", Type: "local", Status: "active", IsCurrent: true}},
	}
	a := app.NewWithState(snap)
	a.SetDataDir(dir)
	shell := New(a)
	shell.router.Push("/profiles")
	tt := mygoui.NewTester(shell.View, 1180, 760)

	if err := tt.RightClick("机场 A"); err != nil {
		t.Fatalf("右键配置卡: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ProfilesEditYaml()); err != nil {
		t.Fatalf("选择编辑 YAML: %v", err)
	}
	tt.Frame()
	if !shell.editor.Open || shell.editor.UID != "a" {
		t.Fatalf("编辑器未打开：%+v", shell.editor)
	}
	if !tt.HasText(locales.ProfileEditorTitle()) {
		t.Fatalf("未渲染编辑器；文本 %q", tt.Texts())
	}
	if got := shell.editor.State.Buffer.String(); got != string(body) {
		t.Fatalf("编辑器缓冲 = %q, want %q", got, body)
	}
}

func TestProfilesPage_RuntimeEntry_ShowsRuntimeDialog(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Runtime = app.RuntimeVM{
		Available: true, Text: "mixed-port: 7897\n",
		Hash: "abcdef0123456789", Discarded: []string{"mixed-port"},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	if err := tt.Click(locales.ProfilesMore()); err != nil {
		t.Fatalf("打开更多菜单: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.ProfilesRuntime()); err != nil {
		t.Fatalf("选择运行时配置: %v", err)
	}
	for _, want := range []string{
		locales.RuntimeTitle(), locales.RuntimeCopy(), locales.RuntimeDiscarded(),
		"mixed-port",
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProfilesPage_ConflictBanner_ListsOverriddenFields(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Current: "a",
		Rows:    []app.ProfileRow{{UID: "a", Name: "机场 A", Type: "local", IsCurrent: true}},
	}
	snap.Runtime = app.RuntimeVM{Available: true, Text: "mixed-port: 7897\n", Discarded: []string{"mixed-port", "log-level"}}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	want := locales.ProfilesConflictHint("mixed-port, log-level")
	if !tt.HasText(want) {
		t.Fatalf("缺少冲突提示 %q；文本 %q", want, tt.Texts())
	}
}

// TestProfilesPage_50Rows_FrameBudget 是 SC-003 的量化检查：
// 50 份配置时每帧耗时远低于 55fps 的 18ms 预算。
func TestProfilesPage_50Rows_FrameBudget(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("竞态检测会放大帧耗时，性能预算不适用于 -race")
	}
	rows := make([]app.ProfileRow, 50)
	for i := range rows {
		rows[i] = app.ProfileRow{
			UID: fmt.Sprintf("uid%02d", i), Name: fmt.Sprintf("机场 %02d", i),
			Type: "remote", Status: "active", IsCurrent: i == 0,
			UpdatedAt: "2026-11-12 10:00", NextUpdate: "2026-11-13 10:00",
			Usage: app.ProfileUsage{Used: "1.2 GB", Total: "10 GB", Expire: "2026-12-01", Has: true},
		}
	}
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{Current: "uid00", Rows: rows}

	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}

	const frames = 20
	start := time.Now()
	for i := range frames {
		tt.SetSize(1180+i%2, 760)
	}
	perFrame := time.Since(start) / frames

	// Liquid Glass 面板在无 GPU 的测试渲染器上要为整块面板做背景模糊，
	// 比纯色卡片多约 4ms；应用实际走 Metal/HLSL/GLSL 着色器。预算放宽到
	// 16ms（60fps 的一帧是 16.7ms），仍能抓住忘记虚拟化的数量级回退。
	if perFrame > 16*time.Millisecond {
		t.Fatalf("50 份配置每帧 %v，超过 16ms 预算", perFrame)
	}
	t.Logf("50 份配置每帧耗时 %v", perFrame)
}
