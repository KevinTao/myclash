package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// ServiceMigration 是迁移/修复向导的界面状态。
type ServiceMigration struct {
	// Open 控制是否显示。
	Open bool
	// Trigger 取 versionMismatch、protoMismatch 或 tunWithoutService。
	Trigger string
	// ServiceVersion 是触发时的服务版本；未知为空。
	ServiceVersion string
	// Busy 表示动作进行中。
	Busy bool
	// Error 是动作失败的可读原因。
	Error string
	// DontShow 对应「同一问题不再提示」。
	DontShow bool
	// Dismissed 表示用户点了「稍后处理」；Esc 关闭时保持 false。
	Dismissed bool
}

// ServiceMigrationActions 是向导的两个选择。
type ServiceMigrationActions struct {
	// UseService 切换到服务模式（安装/修复）。
	UseService func()
	// UseEmbedded 继续普通模式（关闭 TUN）。
	UseEmbedded func()
}

// ServiceMigrationDialog 渲染迁移/修复向导。
//
// 关闭（Esc、稍后处理或选择动作）只把 Open 置 false；是否写「不再提示」的
// 指纹由外壳在关闭后按 Dismissed/DontShow 决定，保证 Esc 不会误写指纹。
func ServiceMigrationDialog(c *mygoui.Context, st *ServiceMigration, act ServiceMigrationActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)

	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(480).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.MigrationTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, migrationBody(st)).
				FontSize(theme.TextBody).
				TextColor(p.TextMuted).
				Lines(0, 4)
			migrationStatus(c, p, st)
			mygoui.Checkbox(c, &st.DontShow, locales.MigrationDontShow())
			migrationButtons(c, p, st, act)
		})
	})
}

// migrationStatus 绘制进行中与失败原因。
func migrationStatus(c *mygoui.Context, p theme.Palette, st *ServiceMigration) {
	if st.Busy {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Spinner(c).FontSize(12)
			mygoui.Text(c, locales.MigrationWorking()).
				FontSize(theme.TextSmall).
				TextColor(p.TextMuted)
		})
	}
	if st.Error != "" {
		mygoui.Text(c, locales.MigrationFailed(st.Error)).
			FontSize(theme.TextSmall).
			TextColor(p.RedText).
			Lines(0, 3)
	}
}

// migrationButtons 绘制稍后处理与两个选择。
func migrationButtons(
	c *mygoui.Context, p theme.Palette, st *ServiceMigration, act ServiceMigrationActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.MigrationDismiss(), false).Clicked() {
			st.Open = false
			st.Dismissed = true
		}
		embedded := widget.SmallButton(c, p, nil, locales.MigrationUseEmbedded(), false)
		embedded.Disabled(st.Busy)
		if embedded.Clicked() && !st.Busy && act.UseEmbedded != nil {
			st.Open = false
			act.UseEmbedded()
		}
		primary := widget.SmallButton(c, p, nil, locales.MigrationUseService(), true)
		primary.Disabled(st.Busy)
		if primary.Clicked() && !st.Busy && act.UseService != nil {
			st.Open = false
			act.UseService()
		}
	})
}

// migrationBody 按触发条件生成现状说明。
func migrationBody(st *ServiceMigration) string {
	switch st.Trigger {
	case "versionMismatch":
		return locales.MigrationBodyVersionMismatch(versionOrUnknown(st.ServiceVersion))
	case "protoMismatch":
		return locales.MigrationBodyProtoMismatch()
	case "tunWithoutService":
		return locales.MigrationBodyTunWithoutService()
	default:
		return locales.MigrationBodyVersionMismatch(versionOrUnknown(st.ServiceVersion))
	}
}

// versionOrUnknown 把空版本显示为未知。
func versionOrUnknown(version string) string {
	if version == "" {
		return "?"
	}
	return version
}
