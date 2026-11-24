package dialog

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// MiscSettings 保存杂项与日志设置弹窗的编辑态。
type MiscSettings struct {
	// Open 控制弹窗是否可见。
	Open bool
	// AppLogLevel 是应用日志级别草稿。
	AppLogLevel string
	// AppLogMaxSizeMB 是单份日志轮转上限（MiB）文本草稿。
	AppLogMaxSizeMB string
	// AppLogMaxFiles 是日志保留份数文本草稿。
	AppLogMaxFiles string
	// AutoLogCleanDays 是历史日志自动清理天数文本草稿。
	AutoLogCleanDays string
	// AutoCloseConnection 控制切换节点或模式时是否自动关闭活动连接。
	AutoCloseConnection bool
	// AutoCheckUpdate 控制是否自动检查应用更新。
	AutoCheckUpdate bool
	// ProxyLayoutColumn 是代理页列数文本草稿（0 表示自动）。
	ProxyLayoutColumn string
	// DefaultLatencyTest 是默认测速 URL 草稿。
	DefaultLatencyTest string
	// DefaultLatencyTO 是默认测速超时（毫秒）文本草稿。
	DefaultLatencyTO string
	// EnableAutoDelay 控制是否启用定时自动测速。
	EnableAutoDelay bool
	// AutoDelayIntervalMin 是自动测速间隔（分钟）文本草稿。
	AutoDelayIntervalMin string
	// BuiltinEnhanced 控制是否启用内置配置增强（ST-29a）。
	BuiltinEnhanced bool
	// Err 保存字段校验或保存失败时的错误文案。
	Err string
}

// MiscSettingsActions 是杂项设置弹窗的保存回调。
type MiscSettingsActions struct {
	// Save 保存杂项配置并应用日志轮转、清理与内置增强开关。
	Save func(in app.MiscSettingsInput) error
}

// OpenFrom 从 verge.Config 填充杂项弹窗并打开。
func (d *MiscSettings) OpenFrom(cfg verge.Config) {
	d.Open = true
	d.AppLogLevel = cfg.AppLogLevel
	d.AppLogMaxSizeMB = strconv.Itoa(cfg.AppLogMaxSizeMB)
	d.AppLogMaxFiles = strconv.Itoa(cfg.AppLogMaxFiles)
	d.AutoLogCleanDays = strconv.Itoa(cfg.AutoLogCleanDays)
	d.AutoCloseConnection = cfg.ShouldAutoCloseConnection()
	d.AutoCheckUpdate = cfg.AutoCheckUpdateEnabled()
	d.ProxyLayoutColumn = strconv.Itoa(cfg.ProxyLayoutColumn)
	d.DefaultLatencyTest = cfg.DefaultLatencyTest
	d.DefaultLatencyTO = strconv.Itoa(cfg.DefaultLatencyTimeout)
	d.EnableAutoDelay = cfg.EnableAutoDelayDetection
	d.AutoDelayIntervalMin = strconv.Itoa(cfg.AutoDelayDetectionInterval)
	d.BuiltinEnhanced = cfg.BuiltinEnhancedEnabled()
	d.Err = ""
}

// MiscSettingsDialog 绘制杂项与日志设置弹窗。
func MiscSettingsDialog(c *mygoui.Context, d *MiscSettings, act MiscSettingsActions) {
	renderSettingsModal(c, &d.Open, 540, locales.MiscTitle(), d.Err,
		func(_ theme.Palette) {
			miscLogFields(c, d)
			miscBehaviorFields(c, d)
			miscLatencyFields(c, d)
		},
		func(p theme.Palette) {
			miscFooter(c, p, d, act)
		},
	)
}

// miscLogFields 绘制应用日志级别、单份上限、保留份数与自动清理周期。
func miscLogFields(c *mygoui.Context, d *MiscSettings) {
	levelOpts := []string{"debug", "info", "warning", "error"}
	cleanOpts := []string{"0", "1", "7", "30", "90"}
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Select(c, &d.AppLogLevel, levelOpts).Label(locales.MiscLogLevel())
		mygoui.Select(c, &d.AutoLogCleanDays, cleanOpts).Label(locales.MiscLogCleanDays())
	})
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		mygoui.TextInput(c, &d.AppLogMaxSizeMB).FillWidth().Label(locales.MiscLogMaxSize())
		mygoui.TextInput(c, &d.AppLogMaxFiles).FillWidth().Label(locales.MiscLogMaxFiles())
	})
}

// miscBehaviorFields 绘制自动关连接、自动检查更新、策略组列数与内置增强开关。
func miscBehaviorFields(c *mygoui.Context, d *MiscSettings) {
	colOpts := []string{"0", "1", "2", "3", "4"}
	mygoui.Checkbox(c, &d.AutoCloseConnection, locales.MiscAutoCloseConn())
	mygoui.Checkbox(c, &d.AutoCheckUpdate, locales.MiscAutoCheckUpdate())
	mygoui.Checkbox(c, &d.BuiltinEnhanced, locales.MiscBuiltinEnhanced())
	mygoui.Select(c, &d.ProxyLayoutColumn, colOpts).Label(locales.MiscProxyColumn())
}

// miscLatencyFields 绘制默认测速 URL、超时与定时自动测速选项。
func miscLatencyFields(c *mygoui.Context, d *MiscSettings) {
	mygoui.TextInput(c, &d.DefaultLatencyTest).FillWidth().Label(locales.MiscLatencyURL())
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		mygoui.TextInput(c, &d.DefaultLatencyTO).FillWidth().Label(locales.MiscLatencyTimeout())
		mygoui.TextInput(c, &d.AutoDelayIntervalMin).FillWidth().
			Label(locales.MiscAutoDelayInterval())
	})
	mygoui.Checkbox(c, &d.EnableAutoDelay, locales.MiscAutoDelay())
}

// miscFooter 绘制杂项弹窗底部取消与保存按钮。
func miscFooter(c *mygoui.Context, p theme.Palette, d *MiscSettings, act MiscSettingsActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.MiscSave(), true).Clicked() {
			submitMisc(d, act)
		}
	})
}

// submitMisc 解析数值输入并提交给应用层保存。
func submitMisc(d *MiscSettings, act MiscSettingsActions) {
	in, err := parseMiscInput(d)
	if err != nil {
		d.Err = err.Error()
		return
	}
	if act.Save != nil {
		if err := act.Save(in); err != nil {
			d.Err = err.Error()
			return
		}
	}
	d.Err = ""
	d.Open = false
}

// parseMiscInput 校验杂项弹窗的数字字段并构造 MiscSettingsInput。
func parseMiscInput(d *MiscSettings) (app.MiscSettingsInput, error) {
	maxSize, err := parsePositiveInt(d.AppLogMaxSizeMB, "单份日志上限格式非法")
	if err != nil {
		return app.MiscSettingsInput{}, err
	}
	maxFiles, err := parsePositiveInt(d.AppLogMaxFiles, "日志保留份数格式非法")
	if err != nil {
		return app.MiscSettingsInput{}, err
	}
	cleanDays, err := strconv.Atoi(strings.TrimSpace(d.AutoLogCleanDays))
	if err != nil {
		return app.MiscSettingsInput{}, err
	}
	cols, err := strconv.Atoi(strings.TrimSpace(d.ProxyLayoutColumn))
	if err != nil {
		return app.MiscSettingsInput{}, err
	}
	timeout, err := parsePositiveInt(d.DefaultLatencyTO, "测速超时格式非法")
	if err != nil {
		return app.MiscSettingsInput{}, err
	}
	interval, err := parsePositiveInt(d.AutoDelayIntervalMin, "自动测速间隔格式非法")
	if err != nil {
		return app.MiscSettingsInput{}, err
	}
	return app.MiscSettingsInput{
		AppLogLevel:                d.AppLogLevel,
		AppLogMaxSizeMB:            maxSize,
		AppLogMaxFiles:             maxFiles,
		AutoLogCleanDays:           cleanDays,
		AutoCloseConnection:        d.AutoCloseConnection,
		AutoCheckUpdate:            d.AutoCheckUpdate,
		ProxyLayoutColumn:          cols,
		DefaultLatencyTest:         d.DefaultLatencyTest,
		DefaultLatencyTimeout:      timeout,
		EnableAutoDelayDetection:   d.EnableAutoDelay,
		AutoDelayDetectionInterval: interval,
		EnableBuiltinEnhanced:      d.BuiltinEnhanced,
	}, nil
}

// parsePositiveInt 解析大于 0 的整数，失败时返回带说明的错误。
func parsePositiveInt(raw, msg string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return 0, &parseFieldError{msg: msg}
	}
	return v, nil
}

// parseFieldError 表示弹窗字段的简单校验错误。
type parseFieldError struct{ msg string }

// Error 返回错误文案。
func (e *parseFieldError) Error() string { return e.msg }
