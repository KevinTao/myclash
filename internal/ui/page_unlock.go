package ui

import (
	"fmt"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/internal/unlock"
	"github.com/myclash/myclash/locales"
)

// unlockPage 绘制 `/unlock` 站点连通检测页（UL-01～UL-03）。
func (s *Shell) unlockPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	uv := snap.Unlock
	s.pageShell(c, p, locales.UnlockTitle(),
		func() {
			progress := fmt.Sprintf("%d / %d", uv.Done, uv.Total)
			widget.Pill(c, p, progress, p.AccentInk, p.AccentSoft, mygoui.Transparent)
		},
		func() {
			s.unlockToolbarActions(c, uv, p)
		},
		func() {
			s.unlockBody(c, uv, p)
		},
	)
}

// unlockToolbarActions 绘制「添加站点」「检测全部/取消检测」与「复制报告」按钮。
func (s *Shell) unlockToolbarActions(c *mygoui.Context, uv app.UnlockView, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		if widget.SmallButton(c, p, icons.Plus, locales.UnlockAddSite(), false).Clicked() {
			s.customSiteDlg.Reset()
		}
		if uv.Running {
			if widget.SmallButton(c, p, nil, locales.UnlockCancel(), false).Clicked() {
				s.app.CancelUnlock()
			}
		} else {
			if widget.SmallButton(c, p, icons.Refresh, locales.UnlockCheckAll(), true).Clicked() {
				s.app.StartUnlockAll()
			}
		}
		if widget.SmallButton(c, p, nil, locales.UnlockCopyReport(), false).Clicked() {
			_, err := s.app.CopyUnlockReport()
			logUIFailure("复制检测报告失败", err)
		}
	})
}

// unlockBody 绘制说明与响应宽窄屏的站点检测卡片网格。
func (s *Shell) unlockBody(c *mygoui.Context, uv app.UnlockView, p theme.Palette) {
	w, _ := c.Size()
	cols := 3
	if w < 860 {
		cols = 1
	} else if w < 1120 {
		cols = 2
	}
	offset := s.pageMotion.side(c)
	mygoui.Scroll(c).
		Grow(1).
		Padding(theme.PagePaddingY, theme.PagePaddingX, theme.PagePaddingBottom, theme.PagePaddingX).
		Gap(theme.SpaceM).
		Children(func() {
			mygoui.Text(c, locales.UnlockBody()).
				FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
			for i := 0; i < len(uv.Items); i += cols {
				end := min(i+cols, len(uv.Items))
				mygoui.Row(c).FillWidth().Gap(theme.SpaceM).Children(func() {
					for col, it := range uv.Items[i:end] {
						x := offset
						switch {
						case cols > 1 && col == 0:
							x = -offset
						case col < cols-1:
							x = 0
						}
						mygoui.Box(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
							s.unlockServiceCard(c, uv, it, p, x)
						})
					}
					for pad := end - i; pad < cols; pad++ {
						mygoui.Box(c).Grow(1).Basis(0).MinWidth(0)
					}
				})
			}
		})
}

// unlockServiceCard 绘制单个站点的连通状态卡片、固定到首页按钮与单项重测按钮。
func (s *Shell) unlockServiceCard(c *mygoui.Context, uv app.UnlockView, it unlock.ItemResult, p theme.Palette, offset float32) {
	catLabel := locales.UnlockCatMedia()
	switch it.Category {
	case unlock.CategoryAI:
		catLabel = locales.UnlockCatAI()
	case unlock.CategoryCustom:
		catLabel = locales.UnlockCatCustom()
	}
	badgeText, fg, bg := unlockBadge(it, p)
	pinned := uv.IsPinned(it.ID)
	pinIcon := icons.Pin
	pinLabel := locales.UnlockPin()
	pinVariant := ggbutton.Ghost
	if pinned {
		pinIcon = icons.PinFill
		pinLabel = locales.UnlockUnpin()
		pinVariant = ggbutton.Secondary
	}

	widget.Card(c, p).FillWidth().Padding(theme.SpaceM).Gap(theme.SpaceS).Translate(offset, 0).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				mygoui.Text(c, it.Name).FontSize(theme.TextRow).FontWeight(600).
					TextColor(p.Text).SingleLine().Tooltip(it.URL)
				sub := catLabel
				if it.Custom && it.URL != "" {
					sub = it.URL
				}
				mygoui.Text(c, sub).FontSize(theme.TextMicro).
					TextColor(p.TextMuted).SingleLine().Tooltip(sub)
			})
			widget.Pill(c, p, badgeText, fg, bg, mygoui.Transparent)
			if widget.CapsuleButton(c, "", pinVariant, ggbutton.IconXS,
				buttonSkin(p),
				ggbutton.Leading(pinIcon),
				ggbutton.Name(pinLabel+" "+it.Name),
				ggbutton.Tooltip(pinLabel),
			).Clicked() {
				_, err := s.app.ToggleUnlockPin(it.ID)
				logUIFailure("切换站点首页固定失败", err)
			}
			if it.Custom {
				if widget.CapsuleButton(c, "", ggbutton.Ghost, ggbutton.IconXS,
					buttonSkin(p),
					ggbutton.Leading(icons.Trash),
					ggbutton.Name(locales.UnlockDeleteSite()+" "+it.Name),
					ggbutton.Tooltip(locales.UnlockDeleteSite()),
				).Clicked() {
					logUIFailure("删除自定义站点失败", s.app.RemoveCustomUnlockSite(it.ID))
				}
			}
		})
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			meta := unlockCardMeta(it)
			mygoui.Text(c, meta).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
			mygoui.Spacer(c)
			btnLabel := locales.UnlockCheckOne() + " " + it.Name
			if widget.SmallButton(c, p, nil, btnLabel, false).Clicked() {
				s.app.StartUnlockItem(it.ID)
			}
		})
	})
}

// unlockBadge 按检测状态返回徽章文案与前/背景色。
func unlockBadge(it unlock.ItemResult, p theme.Palette) (string, mygoui.Color, mygoui.Color) {
	suffix := ""
	if it.Region != "" {
		suffix = " · " + it.Region
	}
	switch it.Status {
	case unlock.StatusUnlocked:
		return locales.UnlockStatusUnlocked() + suffix, p.GreenText, p.GreenSoft
	case unlock.StatusOriginals:
		return locales.UnlockStatusOriginals() + suffix, p.OrangeText, p.OrangeSoft
	case unlock.StatusRestricted:
		return locales.UnlockStatusRestricted() + suffix, p.RedText, p.RedSoft
	case unlock.StatusFailed:
		return locales.UnlockStatusFailed(), p.RedText, p.RedSoft
	case unlock.StatusChecking:
		return locales.UnlockStatusChecking(), p.AccentInk, p.AccentSoft
	default:
		return locales.UnlockStatusIdle(), p.TextMuted, p.Fill
	}
}

// unlockCardMeta 格式化单项卡片的耗时或错误摘要。
func unlockCardMeta(it unlock.ItemResult) string {
	if it.Detail != "" {
		return it.Detail
	}
	if it.Elapsed > 0 {
		return fmt.Sprintf("%d ms", it.Elapsed.Milliseconds())
	}
	return "—"
}
