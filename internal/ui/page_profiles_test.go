package ui

import (
	"testing"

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
		locales.HomeImportUrl(), locales.ProfilesNew(),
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
	for _, want := range []string{"机场 A", "机场 B", locales.ProfilesCurrent(), locales.ProfilesSwitch(), locales.ProfilesDelete()} {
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
	if err := tt.Click(locales.ProfilesDelete()); err != nil {
		t.Fatalf("点击删除: %v", err)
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
	for _, want := range []string{locales.ProfilesUpdateAll(), locales.ProfilesRefresh(), locales.ProfilesUpdate()} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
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
