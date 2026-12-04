package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
)

func TestNoticeToast_StacksWithoutOverlapAndAutoDismisses(t *testing.T) {
	a := app.NewWithState(app.Snapshot{
		Notices: []app.Notice{
			{ID: "notice-1", Kind: "error", Title: "复制失败", Body: "剪贴板不可用"},
			{ID: "notice-2", Kind: "error", Title: "保存配置失败", Body: "YAML 语法错误"},
		},
	})
	shell := &Shell{app: a}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		shell.noticeToast(c, a.Snapshot())
	}, 960, 640)

	tt.Frame()

	first, ok1 := tt.Find("复制失败")
	second, ok2 := tt.Find("保存配置失败")
	if !ok1 || !ok2 {
		t.Fatalf("两条 Toast 都应同时渲染，texts=%q", tt.Texts())
	}
	// 早到的 Toast 应位于新 Toast 上方且不重叠。
	if first.Y+first.H > second.Y {
		t.Fatalf("两条 Toast 不应重叠且早到的应在上方：first=%+v second=%+v", first, second)
	}

	// 超过自动消失时长后，两条 Toast 应自动清除。
	tt.Advance(toastAlertDuration + 200*time.Millisecond)
	tt.Frame()
	if tt.HasText("复制失败") || tt.HasText("保存配置失败") {
		t.Fatalf("超时后 Toast 应自动消失，texts=%q", tt.Texts())
	}
}
