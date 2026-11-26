package ui

import (
	"fmt"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/internal/unlock"
	"github.com/myclash/myclash/locales"
)

// unlockPage 绘制 `/unlock` 流媒体与 AI 服务解锁检测页（UL-01～UL-03）。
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

// unlockToolbarActions 绘制「检测全部/取消检测」与「复制报告」按钮。
func (s *Shell) unlockToolbarActions(c *mygoui.Context, uv app.UnlockView, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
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
			logUIFailure("复制解锁报告失败", err)
		}
	})
}

// unlockBody 绘制说明与响应宽窄屏的 12 服务检测卡片网格。
func (s *Shell) unlockBody(c *mygoui.Context, uv app.UnlockView, p theme.Palette) {
	w, _ := c.Size()
	cols := 3
	if w < 860 {
		cols = 1
	} else if w < 1120 {
		cols = 2
	}
	mygoui.Scroll(c).
		Grow(1).
		Padding(theme.PagePaddingY, theme.PagePaddingX, theme.PagePaddingBottom, theme.PagePaddingX).
		Gap(theme.SpaceM).
		Children(func() {
			mygoui.Text(c, locales.UnlockBody()).
				FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
			for i := 0; i < len(uv.Items); i += cols {
				end := min(i+cols, len(uv.Items))
				mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
					for _, it := range uv.Items[i:end] {
						s.unlockServiceCard(c, it, p)
					}
					for pad := end - i; pad < cols; pad++ {
						mygoui.Spacer(c)
					}
				})
			}
		})
}

// unlockServiceCard 绘制单个服务的解锁状态卡片与单项重测按钮。
func (s *Shell) unlockServiceCard(c *mygoui.Context, it unlock.ItemResult, p theme.Palette) {
	catLabel := locales.UnlockCatMedia()
	if it.Category == unlock.CategoryAI {
		catLabel = locales.UnlockCatAI()
	}
	badgeText, fg, bg := unlockBadge(it, p)

	widget.Card(c, p).Grow(1).Padding(theme.SpaceM).Gap(theme.SpaceS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Column(c).Grow(1).Gap(2).Children(func() {
				mygoui.Text(c, it.Name).FontSize(theme.TextRow).FontWeight(600).
					TextColor(p.Text).SingleLine()
				mygoui.Text(c, catLabel).FontSize(theme.TextMicro).
					TextColor(p.TextMuted).SingleLine()
			})
			widget.Pill(c, p, badgeText, fg, bg, mygoui.Transparent)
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
