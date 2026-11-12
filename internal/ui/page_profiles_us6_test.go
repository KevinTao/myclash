package ui

import (
	"testing"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func TestProfilesPage_ContextMenu_OpenHomeOnlyWhenProvided(t *testing.T) {
	t.Run("has home", func(t *testing.T) {
		rows := []app.ProfileRow{{
			UID: "a", Name: "机场 A", Type: "remote", Home: "https://example.com/home",
		}}
		_, tt, _ := newProfilesView(t, "a", rows)
		if err := tt.RightClick("机场 A"); err != nil {
			t.Fatalf("右键配置卡: %v", err)
		}
		var found bool
		for _, item := range tt.Menu() {
			if item == locales.ProfilesOpenHome() {
				found = true
			}
		}
		if !found {
			t.Fatalf("菜单缺少 %q；菜单 %q", locales.ProfilesOpenHome(), tt.Menu())
		}
	})

	t.Run("no home", func(t *testing.T) {
		rows := []app.ProfileRow{{UID: "b", Name: "机场 B", Type: "remote"}}
		_, tt, _ := newProfilesView(t, "b", rows)
		if err := tt.RightClick("机场 B"); err != nil {
			t.Fatalf("右键配置卡: %v", err)
		}
		for _, item := range tt.Menu() {
			if item == locales.ProfilesOpenHome() {
				t.Fatalf("没有主页时不应显示入口；菜单 %q", tt.Menu())
			}
		}
	})
}

func TestProfilesPage_Usage_ShowsPlaceholderAndExpiryWarning(t *testing.T) {
	rows := []app.ProfileRow{
		{
			UID: "a", Name: "机场 A", Type: "remote",
			Usage: app.ProfileUsage{Used: "—", Total: "—", Expire: "—"},
		},
		{
			UID: "b", Name: "机场 B", Type: "remote",
			Usage: app.ProfileUsage{
				Used: "1.5 GiB", Total: "10 GiB", Expire: "2026-11-20",
				Has: true, ExpiringSoon: true, DaysLeft: 2,
			},
		},
	}
	_, tt, _ := newProfilesView(t, "a", rows)
	for _, want := range []string{
		"—/— · —",
		"1.5 GiB/10 GiB · 2026-11-20 · " + locales.ProfilesExpireSoon(2),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProfilesPage_BadIconFallsBackWithoutBlocking(t *testing.T) {
	rows := []app.ProfileRow{{
		UID: "a", Name: "机场 A", Type: "remote", Icon: []byte("not an image"),
	}}
	_, tt, _ := newProfilesView(t, "a", rows)
	if !tt.HasText("机场 A") {
		t.Fatalf("图标解码失败不应影响列表；文本 %q", tt.Texts())
	}
}
