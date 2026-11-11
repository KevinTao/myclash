package ui

import (
	"testing"

	"github.com/myclash/myclash/internal/app"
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
