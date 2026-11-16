package icons

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"
)

func TestIcons_AreSixteenDips(t *testing.T) {
	all := map[string]*mygoui.SVG{
		"Home": Home, "Proxies": Proxies, "Profiles": Profiles,
		"Connections": Connections, "Rules": Rules, "Logs": Logs,
		"Unlock": Unlock, "Settings": Settings, "Bolt": Bolt,
		"Search": Search, "Refresh": Refresh, "Check": Check,
		"Chevron": Chevron, "Plus": Plus, "Power": Power,
		"Download": Download, "Upload": Upload, "Link": Link,
		"File": File, "Globe": Globe, "Sliders": Sliders,
		"Shield": Shield, "Sparkle": Sparkle, "Trash": Trash,
		"Clipboard": Clipboard, "More": More, "Info": Info, "Warning": Warning,
		"Pause": Pause, "Play": Play, "Columns": Columns, "Folder": Folder,
		"ArrowUp": ArrowUp, "ArrowDown": ArrowDown, "Close": Close,
		"ArrowLeft": ArrowLeft, "ArrowRight": ArrowRight,
	}
	for name, svg := range all {
		if svg == nil {
			t.Fatalf("%s 未解析", name)
		}
		w, h := svg.Size()
		if w != 16 || h != 16 {
			t.Errorf("%s 尺寸 = %v×%v, want 16×16", name, w, h)
		}
	}
}

func TestIcons_Render(t *testing.T) {
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Row(c).Gap(4).Children(func() {
			for _, svg := range []*mygoui.SVG{Home, Proxies, Profiles, Settings, Warning} {
				mygoui.Icon(c, svg).FontSize(16)
			}
		})
	}, 200, 60)
	if tt.FramePending() {
		tt.Frame()
	}
}
