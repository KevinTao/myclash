package dialog

import (
	"errors"
	"net"
	"runtime"
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// TunStackOptions 是协议栈下拉的合法取值。
var TunStackOptions = []string{"mips", "gvisor", "system", "mixed"}

// TunSettings 是 TUN 设置对话框的界面状态（草稿只在这里持有）。
type TunSettings struct {
	// Open 控制是否显示。
	Open bool
	// Stack 是协议栈。
	Stack string
	// MTU 是文本输入值；空表示内核默认。
	MTU string
	// AutoRoute 是自动路由开关。
	AutoRoute bool
	// StrictRoute 是严格路由开关。
	StrictRoute bool
	// AutoDetectInterface 是自动检测接口开关。
	AutoDetectInterface bool
	// DNSHijack 是 DNS 劫持多行文本，每行一项。
	DNSHijack string
	// RouteExclude 是排除路由多行文本（CIDR），每行一项。
	RouteExclude string
	// AutoRedirect 仅在 Linux 可见。
	AutoRedirect bool
	// Errors 是字段级错误（按字段键索引）。
	Errors map[string]string
	// Error 是保存失败的整体原因。
	Error string
	// Busy 表示保存进行中。
	Busy bool
}

// TunSettingsValues 是校验通过后的保存值。
type TunSettingsValues struct {
	// Stack 是协议栈。
	Stack string
	// MTU 是 0 或 576–9000。
	MTU int
	// AutoRoute 是自动路由。
	AutoRoute bool
	// StrictRoute 是严格路由。
	StrictRoute bool
	// AutoDetectInterface 是自动检测接口。
	AutoDetectInterface bool
	// AutoRedirect 仅 Linux 生效。
	AutoRedirect bool
	// DNSHijack 是逐行解析后的 DNS 劫持列表。
	DNSHijack []string
	// RouteExclude 是逐行解析后的排除路由列表。
	RouteExclude []string
}

// TunSettingsActions 是对话框的保存回调。
type TunSettingsActions struct {
	// Save 保存设置；返回错误时保留对话框并展示原因。
	Save func(TunSettingsValues) error
}

// NewTunSettings 用快照值初始化对话框草稿。
func NewTunSettings(view app.TunSettingsView) TunSettings {
	mtu := ""
	if view.MTU > 0 {
		mtu = strconv.Itoa(view.MTU)
	}
	return TunSettings{
		Open:                true,
		Stack:               view.Stack,
		MTU:                 mtu,
		AutoRoute:           view.AutoRoute,
		StrictRoute:         view.StrictRoute,
		AutoDetectInterface: view.AutoDetectInterface,
		DNSHijack:           strings.Join(view.DNSHijack, "\n"),
		RouteExclude:        strings.Join(view.RouteExcludeAddress, "\n"),
		AutoRedirect:        view.AutoRedirect,
		Errors:              map[string]string{},
	}
}

// Validate 校验草稿并填充 Errors；返回是否可以保存。
func (st *TunSettings) Validate() bool {
	st.Errors = map[string]string{}
	if !validStack(st.Stack) {
		st.Errors["stack"] = locales.TunErrorStack()
	}
	if _, err := parseMTU(st.MTU); err != nil {
		st.Errors["mtu"] = locales.TunErrorMTU()
	}
	if _, err := parseDNS(st.DNSHijack); err != nil {
		st.Errors["dns"] = locales.TunErrorDNS()
	}
	if _, err := parseCIDRList(st.RouteExclude); err != nil {
		st.Errors["cidr"] = locales.TunErrorCIDR()
	}
	return len(st.Errors) == 0
}

// Values 返回解析后的保存值（调用前应先用 Validate 通过）。
func (st TunSettings) Values() TunSettingsValues {
	mtu, _ := parseMTU(st.MTU)
	dns, _ := parseDNS(st.DNSHijack)
	cidrs, _ := parseCIDRList(st.RouteExclude)
	return TunSettingsValues{
		Stack:               st.Stack,
		MTU:                 mtu,
		AutoRoute:           st.AutoRoute,
		StrictRoute:         st.StrictRoute,
		AutoDetectInterface: st.AutoDetectInterface,
		AutoRedirect:        st.AutoRedirect,
		DNSHijack:           dns,
		RouteExclude:        cidrs,
	}
}

// validStack 报告协议栈是否合法。
func validStack(stack string) bool {
	for _, option := range TunStackOptions {
		if stack == option {
			return true
		}
	}
	return false
}

// parseMTU 解析 MTU：空或 0 视为内核默认，其余必须落在 576–9000。
func parseMTU(raw string) (int, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, err
	}
	if value == 0 {
		return 0, nil
	}
	if value < 576 || value > 9000 {
		return 0, strconv.ErrRange
	}
	return value, nil
}

// parseDNS 解析 DNS 劫持列表：每项形如 any:53 或 tcp://any:53。
func parseDNS(raw string) ([]string, error) {
	items := splitLines(raw)
	for _, item := range items {
		target := item
		target = strings.TrimPrefix(target, "tcp://")
		target = strings.TrimPrefix(target, "udp://")
		host, port, err := net.SplitHostPort(target)
		if err != nil || host == "" {
			return nil, errBadTunValue
		}
		if n, convErr := strconv.Atoi(port); convErr != nil || n <= 0 || n > 65535 {
			return nil, errBadTunValue
		}
	}
	return items, nil
}

// parseCIDRList 解析 CIDR 列表。
func parseCIDRList(raw string) ([]string, error) {
	items := splitLines(raw)
	for _, item := range items {
		if _, _, err := net.ParseCIDR(item); err != nil {
			return nil, errBadTunValue
		}
	}
	return items, nil
}

// splitLines 按行拆分并去掉空白行。
func splitLines(raw string) []string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		out = append(out, text)
	}
	return out
}

// errBadTunValue 表示 TUN 字段值不合法。
var errBadTunValue = errors.New("invalid tun value")

// TunSettingsDialog 渲染 TUN 设置对话框。
func TunSettingsDialog(c *mygoui.Context, st *TunSettings, act TunSettingsActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	valid := st.Validate()

	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(460).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.TunSettingsTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			tunFormStack(c, p, st)
			tunFormMTU(c, p, st)
			tunFormSwitches(c, st)
			tunFormLists(c, p, st)
			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(theme.TextSmall).TextColor(p.RedText)
			}
			mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
					st.Open = false
				}
				save := widget.SmallButton(c, p, nil, locales.TunSave(), true)
				save.Disabled(!valid || st.Busy)
				save.Label(locales.TunSave())
				if save.Clicked() && valid && !st.Busy {
					st.Error = ""
					if err := act.Save(st.Values()); err != nil {
						st.Error = err.Error()
						return
					}
					st.Open = false
				}
			})
		})
	})
}

// tunFormStack 绘制协议栈下拉。
func tunFormStack(c *mygoui.Context, p theme.Palette, st *TunSettings) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.TunStack()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.Select(c, &st.Stack, TunStackOptions).Label(locales.TunStack())
		if msg := st.Errors["stack"]; msg != "" {
			mygoui.Text(c, msg).FontSize(theme.TextMicro).TextColor(p.RedText)
		}
	})
}

// tunFormMTU 绘制 MTU 输入。
func tunFormMTU(c *mygoui.Context, p theme.Palette, st *TunSettings) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.TunMTU()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.TextInput(c, &st.MTU).FillWidth().Label(locales.TunMTU())
		if msg := st.Errors["mtu"]; msg != "" {
			mygoui.Text(c, msg).FontSize(theme.TextMicro).TextColor(p.RedText)
		}
	})
}

// tunFormSwitches 绘制开关组。
func tunFormSwitches(c *mygoui.Context, st *TunSettings) {
	mygoui.Column(c).Gap(6).Children(func() {
		mygoui.Checkbox(c, &st.AutoRoute, locales.TunAutoRoute())
		mygoui.Checkbox(c, &st.StrictRoute, locales.TunStrictRoute())
		mygoui.Checkbox(c, &st.AutoDetectInterface, locales.TunAutoDetectInterface())
		if runtime.GOOS == "linux" {
			mygoui.Checkbox(c, &st.AutoRedirect, locales.TunAutoRedirect())
		}
	})
}

// tunFormLists 绘制 DNS 劫持与排除路由两个多行输入。
func tunFormLists(c *mygoui.Context, p theme.Palette, st *TunSettings) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.TunDNSHijack()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.TextArea(c, &st.DNSHijack).Height(56).Label(locales.TunDNSHijack())
		if msg := st.Errors["dns"]; msg != "" {
			mygoui.Text(c, msg).FontSize(theme.TextMicro).TextColor(p.RedText)
		}
	})
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.TunRouteExclude()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.TextArea(c, &st.RouteExclude).Height(56).Label(locales.TunRouteExclude())
		if msg := st.Errors["cidr"]; msg != "" {
			mygoui.Text(c, msg).FontSize(theme.TextMicro).TextColor(p.RedText)
		}
	})
}
