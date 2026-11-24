package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/myclash/myclash/internal/config/dns"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/ports"
)

// geoUpdater 是支持 Geo 数据更新的内核客户端可选扩展接口。
type geoUpdater interface {
	// UpdateGeo 触发内核下载更新 GeoIP/GeoSite/ASN 数据。
	UpdateGeo(ctx context.Context) error
}

// PortsInput 是端口配置对话框的保存参数（ST-10）。
type PortsInput struct {
	// MixedPort 是混合端口（必填，1024–65535）。
	MixedPort int
	// SocksPort 是可选 SOCKS 端口（0 表示禁用）。
	SocksPort int
	// HTTPPort 是可选 HTTP 端口（0 表示禁用）。
	HTTPPort int
	// RedirPort 是可选 Redir 端口（0 表示禁用）。
	RedirPort int
	// TProxyPort 是可选 TProxy 端口（0 表示禁用）。
	TProxyPort int
	// RandomPort 控制启动时是否随机选择混合端口。
	RandomPort bool
}

// PortConflictError 描述保存端口时检测到的占用冲突及推荐可用端口。
type PortConflictError struct {
	// Port 是冲突的端口号。
	Port int
	// Suggested 是探测到的可用替代端口；0 表示未找到。
	Suggested int
}

// Error 实现 error 接口。
func (e *PortConflictError) Error() string {
	if e.Suggested > 0 {
		return fmt.Sprintf("端口 %d 已被占用，建议改用 %d", e.Port, e.Suggested)
	}
	return fmt.Sprintf("端口 %d 已被占用", e.Port)
}

// ControllerInput 是外部控制器与 CORS 对话框的保存参数（ST-12、ST-13）。
type ControllerInput struct {
	// Enable 控制是否启用外部 TCP 控制器。
	Enable bool
	// Addr 是监听地址，形如 127.0.0.1:9097。
	Addr string
	// Secret 是访问密钥；首次启用且为空时自动生成随机高熵值。
	Secret string
	// AllowOrigins 是 CORS 允许来源列表。
	AllowOrigins []string
	// AllowPrivateNetwork 控制是否允许私有网络预检请求。
	AllowPrivateNetwork bool
}

// NetworkInterfaceInfo 是网络接口查看对话框展示的单张网卡信息（ST-18）。
type NetworkInterfaceInfo struct {
	// Name 是操作系统网卡名。
	Name string
	// MAC 是硬件地址。
	MAC string
	// IPv4 是该网卡绑定的 IPv4 地址列表。
	IPv4 []string
	// IPv6 是该网卡绑定的 IPv6 地址列表。
	IPv6 []string
}

// UpdateClashBasic 保存 Clash 内核基础开关并按需触发重载（ST-06～ST-09）。
func (a *App) UpdateClashBasic(
	allowLAN bool, bindAddr string, ipv6, unifiedDelay bool, logLevel string,
) error {
	if !verge.ValidClashLogLevel(logLevel) {
		return errs.Wrap(errs.KindInvalidConfig, "校验日志级别", errors.New("不支持的内核日志级别"))
	}
	bind := strings.TrimSpace(bindAddr)
	if bind == "" {
		bind = verge.DefaultBindAddress
	}
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.AllowLAN = allowLAN
		cfg.BindAddress = bind
		cfg.IPv6 = ipv6
		cfg.UnifiedDelay = verge.Bool(unifiedDelay)
		cfg.ClashLogLevel = logLevel
		return nil
	}); err != nil {
		return err
	}
	a.reloadKernelIfRunning()
	return nil
}

// SavePorts 校验端口合法性与占用冲突，保存后联动 PAC/系统代理并重载内核（ST-10）。
func (a *App) SavePorts(in PortsInput) error {
	if err := validatePortsInput(in); err != nil {
		return err
	}
	if err := a.checkPortsAvailable(in); err != nil {
		return err
	}
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.MixedPort = in.MixedPort
		cfg.SocksPort = in.SocksPort
		cfg.HTTPPort = in.HTTPPort
		cfg.RedirPort = in.RedirPort
		cfg.TProxyPort = in.TProxyPort
		cfg.EnableRandomPort = in.RandomPort
		return nil
	}); err != nil {
		return err
	}
	a.mu.Lock()
	a.mixedPort = in.MixedPort
	a.proxyPort = in.MixedPort
	a.mu.Unlock()
	a.SyncPACPort(in.MixedPort)
	if a.proxyDesired.Load() {
		a.ApplySysproxy(true)
	}
	a.reloadKernelIfRunning()
	return nil
}

// validatePortsInput 校验端口区间与互不重复。
func validatePortsInput(in PortsInput) error {
	if !verge.ValidPort(in.MixedPort) {
		return errs.Wrap(errs.KindInvalidConfig, "校验混合端口", errors.New("混合端口必须在 1024–65535 之间"))
	}
	seen := map[int]bool{in.MixedPort: true}
	for _, p := range []int{in.SocksPort, in.HTTPPort, in.RedirPort, in.TProxyPort} {
		if !verge.ValidOptionalPort(p) {
			return errs.Wrap(errs.KindInvalidConfig, "校验端口", errors.New("端口必须为 0 或 1024–65535"))
		}
		if p == 0 {
			continue
		}
		if seen[p] {
			return errs.Wrap(errs.KindInvalidConfig, "校验端口", fmt.Errorf("端口 %d 重复配置", p))
		}
		seen[p] = true
	}
	return nil
}

// checkPortsAvailable 检测发生变化的非零端口是否可用，冲突时附带推荐端口。
func (a *App) checkPortsAvailable(in PortsInput) error {
	cur := a.Snapshot().Settings.Config
	checkList := []struct {
		next int
		prev int
	}{
		{in.MixedPort, cur.MixedPort},
		{in.SocksPort, cur.SocksPort},
		{in.HTTPPort, cur.HTTPPort},
		{in.RedirPort, cur.RedirPort},
		{in.TProxyPort, cur.TProxyPort},
	}
	for _, item := range checkList {
		if item.next == 0 || item.next == item.prev {
			continue
		}
		picked, err := a.probePort(item.next)
		if err != nil {
			return errs.Wrap(errs.KindPortInUse, "检测端口占用", &PortConflictError{Port: item.next})
		}
		if picked != item.next {
			return errs.Wrap(errs.KindPortInUse, "检测端口占用", &PortConflictError{
				Port: item.next, Suggested: picked,
			})
		}
	}
	return nil
}

// probePort 优先使用注入的 pickPort，否则使用 ports.Pick 探测可用端口。
func (a *App) probePort(preferred int) (int, error) {
	a.mu.RLock()
	pick := a.pickPort
	a.mu.RUnlock()
	if pick != nil {
		return pick(preferred)
	}
	return ports.Pick(DefaultProxyHost, preferred, 20)
}

// GenerateSecret 生成 32 字符高熵十六进制随机密钥（ST-12）。
func GenerateSecret() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// SaveExternalController 校验并保存外部控制器与 CORS 设置，首次开启自动生成 secret。
func (a *App) SaveExternalController(in ControllerInput) error {
	addr := strings.TrimSpace(in.Addr)
	if addr == "" {
		addr = verge.DefaultExternalController
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "校验控制器地址", errors.New("监听地址需为 host:port"))
	}
	secret := strings.TrimSpace(in.Secret)
	if in.Enable && secret == "" {
		gen, err := GenerateSecret()
		if err != nil {
			return errs.Wrap(errs.KindUnknown, "生成控制器密钥", err)
		}
		secret = gen
	}
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableExternalController = in.Enable
		cfg.ExternalController = addr
		cfg.ExternalSecret = secret
		cfg.ExternalCORS = verge.CORSConfig{
			AllowOrigins:        cleanNonEmpty(in.AllowOrigins),
			AllowPrivateNetwork: in.AllowPrivateNetwork,
		}
		return nil
	}); err != nil {
		return err
	}
	a.reloadKernelIfRunning()
	return nil
}

// SaveWebUIList 校验并保存 Web UI 面板地址模板列表（ST-14）。
func (a *App) SaveWebUIList(urls []string) error {
	cleaned := make([]string, 0, len(urls))
	for _, raw := range urls {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return errs.Wrap(errs.KindInvalidConfig, "校验 Web UI 地址", errors.New("仅支持 http/https 链接"))
		}
		cleaned = append(cleaned, s)
	}
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.WebUIList = cleaned
		return nil
	})
}

// RenderWebUIURL 用当前外部控制器主机、端口与密钥替换 Web UI 模板占位符（ST-14）。
func RenderWebUIURL(tmpl, controllerAddr, secret string) (string, error) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(controllerAddr))
	if err != nil {
		return "", errs.Wrap(errs.KindInvalidConfig, "解析控制器地址", err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	out := strings.NewReplacer(
		"%host", url.QueryEscape(host),
		"%port", url.QueryEscape(port),
		"%secret", url.QueryEscape(secret),
	).Replace(strings.TrimSpace(tmpl))
	u, parseErr := url.Parse(out)
	if parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errs.Wrap(errs.KindInvalidConfig, "渲染 Web UI 链接", errors.New("链接格式无效"))
	}
	return out, nil
}

// OpenWebUI 按当前外部控制器配置渲染模板并通过系统浏览器打开（ST-14）。
func (a *App) OpenWebUI(tmpl string) error {
	cfg := a.Snapshot().Settings.Config
	if !cfg.EnableExternalController {
		return errs.Wrap(errs.KindInvalidConfig, "打开 Web UI", errors.New("请先开启外部控制器"))
	}
	target, err := RenderWebUIURL(tmpl, cfg.ExternalController, cfg.ExternalSecret)
	if err != nil {
		return err
	}
	a.mu.RLock()
	open := a.openExternal
	a.mu.RUnlock()
	if open == nil {
		return errs.Wrap(errs.KindUnsupported, "打开 Web UI", errors.New("未注册浏览器打开能力"))
	}
	return open(target)
}

// UpdateGeoData 触发内核更新 GeoIP/GeoSite/ASN 数据并更新状态快照（ST-15）。
func (a *App) UpdateGeoData(ctx context.Context) error {
	a.mu.RLock()
	cli := a.kernelClient
	a.mu.RUnlock()
	updater, ok := cli.(geoUpdater)
	if !ok || updater == nil {
		return errs.Wrap(errs.KindUnsupported, "更新 Geo 数据", errors.New("内核未运行或不支持更新"))
	}
	a.publish(func(s *Snapshot) {
		s.Settings.GeoUpdating = true
		s.Settings.GeoLastError = ""
	})
	err := updater.UpdateGeo(ctx)
	a.publish(func(s *Snapshot) {
		s.Settings.GeoUpdating = false
		if err != nil {
			s.Settings.GeoLastError = logger.Sanitize(err.Error())
		}
	})
	return err
}

// SaveTunnels 校验并保存内核隧道规则（ST-17）。
func (a *App) SaveTunnels(rules []verge.TunnelRule) error {
	cleaned := make([]verge.TunnelRule, 0, len(rules))
	for _, r := range rules {
		addr := strings.TrimSpace(r.Address)
		target := strings.TrimSpace(r.Target)
		if addr == "" && target == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(addr); err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "校验隧道本地地址", errors.New("本地地址需为 host:port"))
		}
		if _, _, err := net.SplitHostPort(target); err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "校验隧道目标地址", errors.New("目标地址需为 host:port"))
		}
		netStr := strings.TrimSpace(r.Network)
		if netStr == "" {
			netStr = "tcp/udp"
		}
		cleaned = append(cleaned, verge.TunnelRule{
			Network: netStr, Address: addr, Target: target, Proxy: strings.TrimSpace(r.Proxy),
		})
	}
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.Tunnels = cleaned
		return nil
	}); err != nil {
		return err
	}
	a.reloadKernelIfRunning()
	return nil
}

// ListNetworkInterfaces 读取本机所有网络接口的名称、MAC 与 IPv4/IPv6 地址（ST-18）。
func (a *App) ListNetworkInterfaces() ([]NetworkInterfaceInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, errs.Wrap(errs.KindUnknown, "读取网络接口", err)
	}
	out := make([]NetworkInterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		info := NetworkInterfaceInfo{
			Name: iface.Name,
			MAC:  iface.HardwareAddr.String(),
		}
		addrs, addrErr := iface.Addrs()
		if addrErr == nil {
			info.IPv4, info.IPv6 = splitInterfaceAddrs(addrs)
		}
		out = append(out, info)
	}
	return out, nil
}

// splitInterfaceAddrs 把网卡地址切片按 IPv4/IPv6 分类。
func splitInterfaceAddrs(addrs []net.Addr) (v4, v6 []string) {
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP == nil {
			continue
		}
		if ip4 := ipNet.IP.To4(); ip4 != nil {
			v4 = append(v4, ip4.String())
		} else {
			v6 = append(v6, ipNet.IP.String())
		}
	}
	return v4, v6
}

// LoadDNSOverride 读取独立 dns_config.yaml 配置与当前启用态（ST-19）。
func (a *App) LoadDNSOverride() (dns.Config, error) {
	dir := a.DataDir()
	if dir == "" {
		return dns.Default(), nil
	}
	return dns.Load(dns.Path(dir))
}

// SaveDNSOverride 校验并原子保存 dns_config.yaml，同步快照并重载内核（ST-19）。
func (a *App) SaveDNSOverride(cfg dns.Config) error {
	if !dns.ValidEnhancedMode(cfg.EnhancedMode) && cfg.EnhancedMode != "" {
		return errs.Wrap(errs.KindInvalidConfig, "校验 DNS 模式", errors.New("仅支持 fake-ip 或 redir-host"))
	}
	if cfg.FakeIPRange != "" {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(cfg.FakeIPRange)); err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "校验 Fake-IP 网段", errors.New("Fake-IP 网段必须为合法 CIDR"))
		}
	}
	norm := cfg.Normalize()
	if dir := a.DataDir(); dir != "" {
		a.writeMu.Lock()
		err := dns.Save(dns.Path(dir), norm)
		a.writeMu.Unlock()
		if err != nil {
			return err
		}
	}
	a.publish(func(s *Snapshot) {
		s.Settings.DNSEnabled = norm.Enable
	})
	a.reloadKernelIfRunning()
	return nil
}

// reloadKernelIfRunning 在内核处于运行态且有当前配置时触发重建并热重载。
func (a *App) reloadKernelIfRunning() {
	if a.Snapshot().Run.Phase != PhaseReady {
		return
	}
	go a.RestartKernel()
}

// cleanNonEmpty 去除空白字符串项。
func cleanNonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// FormatPortNumber 把非零端口格式化为十进制字符串，0 返回空串。
func FormatPortNumber(port int) string {
	if port <= 0 {
		return ""
	}
	return strconv.Itoa(port)
}
