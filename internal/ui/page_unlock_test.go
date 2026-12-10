package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/unlock"
	"github.com/myclash/myclash/locales"
)

func TestUnlockPage_RendersTwelveServicesAndStreamingState(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Unlock.Items[0].Status = unlock.StatusUnlocked
	snap.Unlock.Items[0].Region = "US"
	snap.Unlock.Items[0].Elapsed = 120 * time.Millisecond
	snap.Unlock.Done = 1

	s := New(app.NewWithState(snap))
	s.Navigate("/unlock")

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	for _, want := range []string{"Netflix", "Disney+", "ChatGPT", "Claude", "Gemini", "Muse", "1 / 12"} {
		if !tt.HasText(want) {
			t.Fatalf("解锁页缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if !tt.HasText(locales.UnlockStatusUnlocked() + " · US") {
		t.Fatalf("缺少 Netflix 状态地区徽章；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.UnlockAddSite()) {
		t.Fatalf("缺少添加站点按钮 %q；文本 %q", locales.UnlockAddSite(), tt.Texts())
	}
}

func TestUnlockPage_AddCustomSiteDialogAndPinToggle(t *testing.T) {
	a := app.New()
	s := New(a)
	s.Navigate("/unlock")

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	// 点击「添加站点」打开弹窗。
	if err := tt.Click(locales.UnlockAddSite()); err != nil {
		t.Fatalf("点击添加站点: %v", err)
	}
	if !tt.HasText(locales.UnlockAddDialogTitle()) {
		t.Fatalf("未打开添加自定义站点弹窗；文本 %q", tt.Texts())
	}
	s.customSiteDlg.Open = false
	tt.Frame()

	// 点击 ChatGPT 的 Pin 按钮，验证其被固定到首页站点检测。
	pinBtn, ok := tt.AccessByRole(mygoui.RoleButton, locales.UnlockPin()+" ChatGPT")
	if !ok {
		t.Fatalf("缺少 ChatGPT 固定按钮")
	}
	tt.ClickAt(pinBtn.Bounds.X+pinBtn.Bounds.W/2, pinBtn.Bounds.Y+pinBtn.Bounds.H/2)
	a.FlushForTest()
	tt.Frame()

	if !a.Snapshot().Unlock.IsPinned("chatgpt") {
		t.Fatalf("点击 Pin 后 ChatGPT 应已固定")
	}
	unpinBtn, ok := tt.AccessByRole(mygoui.RoleButton, locales.UnlockUnpin()+" ChatGPT")
	if !ok {
		t.Fatalf("固定后按钮文案应切换为取消固定")
	}
	tt.ClickAt(unpinBtn.Bounds.X+unpinBtn.Bounds.W/2, unpinBtn.Bounds.Y+unpinBtn.Bounds.H/2)
	a.FlushForTest()
	tt.Frame()

	if a.Snapshot().Unlock.IsPinned("chatgpt") {
		t.Fatalf("再次点击后 ChatGPT 应已取消固定")
	}
}

func TestUnlockPage_CustomSiteCardMatchesBuiltinWidth(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Unlock.Items = append(snap.Unlock.Items, unlock.ItemResult{
		ID:       "custom-1",
		Name:     "MySite",
		URL:      "https://very-long-custom-domain.example.com/health/check/endpoint",
		Category: unlock.CategoryCustom,
		Custom:   true,
	})
	snap.Unlock.Total = len(snap.Unlock.Items)

	s := New(app.NewWithState(snap))
	s.Navigate("/unlock")

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	builtinBtn, ok := tt.AccessByRole(mygoui.RoleButton, locales.UnlockCheckOne()+" Netflix")
	if !ok {
		t.Fatalf("缺少 Netflix 检测按钮")
	}
	customBtn, ok := tt.AccessByRole(mygoui.RoleButton, locales.UnlockCheckOne()+" MySite")
	if !ok {
		t.Fatalf("缺少自定义站点检测按钮")
	}
	builtinRight := builtinBtn.Bounds.X + builtinBtn.Bounds.W
	customRight := customBtn.Bounds.X + customBtn.Bounds.W
	if diff := builtinRight - customRight; diff < -1 || diff > 1 {
		t.Fatalf("自定义站点卡片右缘 %.1f 与内置站点 %.1f 未对齐（差 %.1f）", customRight, builtinRight, diff)
	}
}
