package dialog

import (
	"fmt"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// RuntimeConfig 是运行时配置查看对话框的界面状态。
type RuntimeConfig struct {
	// Open 控制对话框显示。
	Open bool
	// Text 与 Hash 是当前运行配置与其摘要。
	Text, Hash string
	// GeneratedAt 是生成时间（Unix 秒）。
	GeneratedAt int64
	// Discarded 是被界面字段覆盖的键。
	Discarded []string
	// State 是只读编辑器状态。
	State *editor.State
	// Copied 表示最近一次复制成功。
	Copied bool
	// Error 是复制等操作失败的原因。
	Error string
}

// RuntimeConfigActions 是运行时配置对话框触发的动作。
type RuntimeConfigActions struct {
	// Copy 把完整配置写入剪贴板。
	Copy func(text string) error
	// Close 请求关闭。
	Close func()
}

// RuntimeConfigDialog 渲染只读的运行时配置与冲突提示。
func RuntimeConfigDialog(
	c *mygoui.Context, st *RuntimeConfig, vm app.RuntimeVM, act RuntimeConfigActions,
) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	open := st.Open
	mygoui.Modal(c, &open, func() {
		mygoui.Column(c).Width(940).Height(640).Gap(10).Children(func() {
			if vm.Available {
				runtimeSync(st, vm)
			}
			runtimeHeader(c, p, st, vm)
			if !vm.Available {
				mygoui.Text(c, locales.RuntimeEmpty()).
					FontSize(11.5).TextColor(p.TextMuted).Lines(0, 3)
				runtimeButtons(c, p, st, act, false)
				return
			}
			runtimeMeta(c, p, st)
			if len(st.Discarded) > 0 {
				runtimeDiscarded(c, p, st)
			}
			editor.View(c, st.State).FillWidth().Grow(1)
			runtimeError(c, p, st)
			mygoui.Box(c).Height(1).Background(p.Separator)
			runtimeButtons(c, p, st, act, true)
		})
	})
	if st.Open && !open {
		closeRuntime(st, act)
	}
}

// runtimeHeader 绘制标题与生成时间。
func runtimeHeader(c *mygoui.Context, p theme.Palette, st *RuntimeConfig, vm app.RuntimeVM) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 36, 10, p.Accent, p.Purple, p.AccentText, icons.File, 18)
		mygoui.Column(c).Grow(1).Gap(2).Children(func() {
			mygoui.Text(c, locales.RuntimeTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			if vm.Available {
				mygoui.Text(c, locales.RuntimeGeneratedAt(runtimeTime(st.GeneratedAt))).
					FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			} else {
				mygoui.Text(c, locales.RuntimeEmptyHint()).
					FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			}
		})
	})
}

// runtimeSync 在快照内容变化时重建只读缓冲，并同步元数据。
func runtimeSync(st *RuntimeConfig, vm app.RuntimeVM) {
	changed := st.Text != vm.Text
	st.Text = vm.Text
	st.Hash = vm.Hash
	st.GeneratedAt = vm.GeneratedAt
	st.Discarded = vm.Discarded
	if st.State != nil && !changed {
		return
	}
	state := &editor.State{
		Buffer: editor.NewBuffer(vm.Text), LineNumbers: editor.LineNumbersOn, ReadOnly: true,
	}
	state.Buffer.SetLanguage(editor.LanguageFor("config.yaml"))
	st.State = state
}

// runtimeMeta 绘制 hash 摘要。
func runtimeMeta(c *mygoui.Context, p theme.Palette, st *RuntimeConfig) {
	if st.Hash == "" {
		return
	}
	short := st.Hash
	if len(short) > 12 {
		short = short[:12]
	}
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, locales.RuntimeHash()).
			FontSize(theme.TextMicro).
			FontWeight(600).
			TextColor(p.TextMuted)
		mygoui.Text(c, short).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
	})
}

// runtimeDiscarded 绘制被界面字段覆盖的键。
func runtimeDiscarded(c *mygoui.Context, p theme.Palette, st *RuntimeConfig) {
	mygoui.Column(c).Gap(3).Padding(8, 10).Radius(8).Background(p.OrangeSoft).Children(func() {
		mygoui.Text(c, locales.RuntimeDiscarded()).
			FontSize(theme.TextMicro).
			FontWeight(600).
			TextColor(p.OrangeText)
		for _, path := range st.Discarded {
			mygoui.Text(c, fmt.Sprintf("· %s", path)).
				FontSize(theme.TextMicro).
				TextColor(p.OrangeText).
				SingleLine()
		}
	})
}

// runtimeError 绘制复制失败等错误。
func runtimeError(c *mygoui.Context, p theme.Palette, st *RuntimeConfig) {
	switch {
	case st.Error != "":
		mygoui.Text(c, st.Error).FontSize(theme.TextBody).TextColor(p.RedText).Lines(0, 3)
	case st.Copied:
		mygoui.Text(c, locales.RuntimeCopied()).FontSize(theme.TextBody).TextColor(p.GreenText)
	}
}

// runtimeButtons 绘制复制与关闭。
func runtimeButtons(
	c *mygoui.Context, p theme.Palette, st *RuntimeConfig,
	act RuntimeConfigActions, canCopy bool,
) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		mygoui.Spacer(c)
		if canCopy {
			copyBtn := widget.SmallButton(c, p, icons.File, locales.RuntimeCopy(), false)
			if copyBtn.Clicked() {
				copyRuntime(st, act)
			}
		}
		if widget.SmallButton(c, p, nil, locales.RuntimeClose(), false).Clicked() {
			closeRuntime(st, act)
		}
	})
}

// copyRuntime 把完整配置交给调用方写入剪贴板。
func copyRuntime(st *RuntimeConfig, act RuntimeConfigActions) {
	st.Error = ""
	st.Copied = false
	if act.Copy == nil {
		return
	}
	if err := act.Copy(st.Text); err != nil {
		st.Error = err.Error()
		return
	}
	st.Copied = true
}

// runtimeTime 把 Unix 秒格式化为展示时间；0 表示未知。
func runtimeTime(at int64) string {
	if at <= 0 {
		return "—"
	}
	return time.Unix(at, 0).Format("2006-01-02 15:04:05")
}

// closeRuntime 把关闭交给调用方；没有回调时直接关闭。
func closeRuntime(st *RuntimeConfig, act RuntimeConfigActions) {
	if act.Close != nil {
		act.Close()
		return
	}
	st.Open = false
}
