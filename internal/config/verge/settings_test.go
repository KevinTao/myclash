package verge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
)

func TestM5Settings_DefaultsAndPointerAccessors(t *testing.T) {
	t.Parallel()

	cfg := verge.Default()
	if cfg.ProxyHost != verge.DefaultProxyHost || cfg.MixedPort != verge.DefaultMixedPort {
		t.Fatalf("默认代理/端口异常：%+v", cfg)
	}
	if !cfg.UnifiedDelayEnabled() || !cfg.AutoCheckUpdateEnabled() || !cfg.BuiltinEnhancedEnabled() {
		t.Fatal("nil 三态布尔默认应返回 true")
	}
	if !cfg.Layout.ShowTrafficGraph() || !cfg.Layout.ShowMemoryUsage() ||
		!cfg.Layout.ShowProxyGroupIcon() || !cfg.Layout.ShouldPauseTrafficOnBlur() {
		t.Fatal("布局默认开关应返回 true")
	}
	if cfg.EnableExternalController {
		t.Fatal("外部控制器默认必须关闭")
	}
	if len(cfg.WebUIList) == 0 || !strings.Contains(cfg.PACContent, "%mixed-port%") {
		t.Fatalf("WebUI 或 PAC 默认值缺失：web=%d", len(cfg.WebUIList))
	}

	cfg.UnifiedDelay = verge.Bool(false)
	cfg.AutoCheckUpdate = verge.Bool(false)
	cfg.EnableBuiltinEnhanced = verge.Bool(false)
	cfg.Layout.TrafficGraph = verge.Bool(false)
	if cfg.UnifiedDelayEnabled() || cfg.AutoCheckUpdateEnabled() ||
		cfg.BuiltinEnhancedEnabled() || cfg.Layout.ShowTrafficGraph() {
		t.Fatal("显式置 false 后访问器仍返回 true")
	}
}

func TestM5Settings_NormalizeFallsBackInvalidValues(t *testing.T) {
	t.Parallel()

	cfg := verge.Config{
		ProxyHost:                  " ",
		BindAddress:                "",
		ClashLogLevel:              "verbose",
		MixedPort:                  80,
		SocksPort:                  99999,
		HTTPPort:                   -1,
		ExternalController:         "not-a-host-port",
		AppLogLevel:                "trace",
		AppLogMaxSizeMB:            999,
		AppLogMaxFiles:             0,
		AutoLogCleanDays:           15,
		ProxyLayoutColumn:          9,
		DefaultLatencyTimeout:      500,
		AutoDelayDetectionInterval: 9999,
		AutoLightWeightMinutes:     0,
		EnvType:                    "zsh-invalid",
		ThemeSetting: verge.ThemeSetting{
			PrimaryColor: "blue",
			ErrorColor:   "#ff3366",
			RadiusScale:  "huge",
			Density:      "ultra",
		},
		Layout: verge.LayoutSetting{
			NotificationPosition: "center",
			TrayIconStyle:        "neon",
		},
	}

	got := cfg.Normalize()
	if got.ProxyHost != verge.DefaultProxyHost || got.BindAddress != verge.DefaultBindAddress {
		t.Fatalf("主机/绑定地址未回落：%+v", got)
	}
	if got.ClashLogLevel != verge.DefaultLogLevel || got.AppLogLevel != verge.DefaultLogLevel {
		t.Fatalf("日志级别未回落：%q / %q", got.ClashLogLevel, got.AppLogLevel)
	}
	if got.MixedPort != verge.DefaultMixedPort || got.SocksPort != 0 || got.HTTPPort != 0 {
		t.Fatalf("端口未归一化：mixed=%d socks=%d http=%d", got.MixedPort, got.SocksPort, got.HTTPPort)
	}
	if got.ExternalController != verge.DefaultExternalController {
		t.Fatalf("外部控制器未回落：%q", got.ExternalController)
	}
	if got.AppLogMaxSizeMB != 100 || got.AppLogMaxFiles != verge.DefaultAppLogMaxFiles ||
		got.AutoLogCleanDays != verge.DefaultAutoLogCleanDays {
		t.Fatalf("日志杂项未归一化：size=%d files=%d clean=%d",
			got.AppLogMaxSizeMB, got.AppLogMaxFiles, got.AutoLogCleanDays)
	}
	if got.ProxyLayoutColumn != 0 || got.DefaultLatencyTimeout != 1000 ||
		got.AutoDelayDetectionInterval != 1440 || got.AutoLightWeightMinutes != verge.DefaultAutoLightWeightMinutes {
		t.Fatalf("杂项数值未钳制：col=%d timeout=%d delay=%d lw=%d",
			got.ProxyLayoutColumn, got.DefaultLatencyTimeout,
			got.AutoDelayDetectionInterval, got.AutoLightWeightMinutes)
	}
	if !verge.ValidEnvType(got.EnvType) {
		t.Fatalf("EnvType 非法：%q", got.EnvType)
	}
	if got.ThemeSetting.PrimaryColor != "" || got.ThemeSetting.ErrorColor != "#ff3366" ||
		got.ThemeSetting.RadiusScale != verge.ScaleDefault || got.ThemeSetting.Density != verge.ScaleDefault {
		t.Fatalf("ThemeSetting 未归一化：%+v", got.ThemeSetting)
	}
	if got.Layout.NotificationPosition != verge.NotifyTopRight ||
		got.Layout.TrayIconStyle != verge.TrayStyleMonochrome {
		t.Fatalf("Layout 未归一化：%+v", got.Layout)
	}
}

func TestM5Settings_SaveAndLoadPreservesUnknownKeys(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	if err := os.WriteFile(path, []byte("future_custom_flag: keep-me\n"), 0o600); err != nil {
		t.Fatalf("预置文件失败: %v", err)
	}

	cfg := verge.Default()
	cfg.EnableAutoLaunch = true
	cfg.EnableSilentStart = true
	cfg.EnableSystemProxyPAC = true
	cfg.AllowLAN = true
	cfg.IPv6 = true
	cfg.MixedPort = 7899
	cfg.SocksPort = 7898
	cfg.EnableExternalController = true
	cfg.ExternalSecret = "secret-value"
	cfg.Tunnels = []verge.TunnelRule{{
		Network: "tcp/udp", Address: "127.0.0.1:6553", Target: "1.1.1.1:53", Proxy: "DIRECT",
	}}
	cfg.EnableGlobalHotkey = true
	cfg.Hotkeys = []string{"toggle_sysproxy,CmdOrCtrl+Shift+P"}
	cfg.EnableBuiltinEnhanced = verge.Bool(false)

	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.EnableAutoLaunch || !got.EnableSilentStart || !got.EnableSystemProxyPAC ||
		got.MixedPort != 7899 || got.SocksPort != 7898 || !got.EnableExternalController ||
		len(got.Tunnels) != 1 || len(got.Hotkeys) != 1 || got.BuiltinEnhancedEnabled() {
		t.Fatalf("往返读取不一致：%+v", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读回原始文件: %v", err)
	}
	if !strings.Contains(string(raw), "future_custom_flag: keep-me") {
		t.Fatalf("未知键被丢失：\n%s", raw)
	}
}

func TestM6Settings_BackupAndUpdaterRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	cfg := verge.Default()
	cfg.EnableAutoBackupSchedule = true
	cfg.AutoBackupIntervalHours = 9999 // 应钳制到 MaxAutoBackupHours (720)
	cfg.EnableAutoBackupOnChange = true
	cfg.WebDAVURL = "  https://dav.example.com/myclash  "
	cfg.WebDAVUsername = " alice "
	cfg.WebDAVPassword = "enc:v1:ciphertext"
	cfg.UpdaterPrerelease = true

	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.EnableAutoBackupSchedule || got.AutoBackupIntervalHours != verge.MaxAutoBackupHours ||
		!got.EnableAutoBackupOnChange || got.WebDAVURL != "https://dav.example.com/myclash" ||
		got.WebDAVUsername != "alice" || got.WebDAVPassword != "enc:v1:ciphertext" ||
		!got.UpdaterPrerelease {
		t.Fatalf("M6 字段往返不一致：%+v", got)
	}

	// 关闭布尔开关应能正确落盘覆盖。
	got.EnableAutoBackupSchedule = false
	got.EnableAutoBackupOnChange = false
	got.UpdaterPrerelease = false
	if err := verge.Save(path, got); err != nil {
		t.Fatalf("Save disable: %v", err)
	}
	got2, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load disable: %v", err)
	}
	if got2.EnableAutoBackupSchedule || got2.EnableAutoBackupOnChange || got2.UpdaterPrerelease {
		t.Fatalf("关闭开关未持久化：%+v", got2)
	}
}
