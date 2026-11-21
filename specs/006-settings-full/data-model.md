# Data Model: M5 设置全量（006-settings-full）

**Feature**: [spec.md](./spec.md) | **Date**: 2026-11-21

---

## 1. `verge.Config` 扩展字段（`verge.yaml`）

全部新增字段均兼容 Clash Verge `verge.yaml` 键名，写入走 `store.MergeYAMLKeepingUnknown` 保留未知键与注释。

| 分组 | Go 字段 | YAML 键 | 类型 / 默认值 | 校验与归一化 |
|---|---|---|---|---|
| 系统启动 | `EnableAutoLaunch` | `enable_auto_launch` | `bool` / `false` | 写系统登录项失败时回滚 |
| 系统启动 | `EnableSilentStart` | `enable_silent_start` | `bool` / `false` | 仅登录项拉起时生效 |
| 代理细节 | `ProxyHost` | `proxy_host` | `string` / `"127.0.0.1"` | 合法 IP 或主机名，空回落 `127.0.0.1` |
| 代理细节 | `EnableSystemProxyPAC` | `proxy_auto_config` | `bool` / `false` | 开关 PAC 模式 |
| 代理细节 | `PACContent` | `pac_file_content` | `string` / 内置默认 PAC | 非空检查；含 `%mixed-port%` 占位符 |
| 代理细节 | `SystemProxyBypass` | `system_proxy_bypass` | `string` / 平台默认 | 按逗号/分号/换行拆分并校验每项非非法字符 |
| 内核开关 | `AllowLAN` | `allow_lan` | `bool` / `false` | — |
| 内核开关 | `BindAddress` | `bind_address` | `string` / `"*"` | 空回落 `"*"` 或合法 IP |
| 内核开关 | `IPv6` | `ipv6` | `bool` / `false` | — |
| 内核开关 | `UnifiedDelay` | `unified_delay` | `*bool` / `nil`（等价 `true`） | — |
| 内核开关 | `ClashLogLevel` | `clash_log_level` | `string` / `"info"` | 仅允许 `debug/info/warning/error/silent` |
| 端口 | `MixedPort` | `verge_mixed_port` | `int` / `7897` | `1024..65535`，支持 `EnableRandomPort` |
| 端口 | `SocksPort` | `verge_socks_port` | `int` / `0`（禁用） | `0` 或 `1024..65535` |
| 端口 | `HTTPPort` | `verge_port` | `int` / `0`（禁用） | `0` 或 `1024..65535` |
| 端口 | `RedirPort` | `verge_redir_port` | `int` / `0`（禁用） | `0` 或 `1024..65535`（Linux/macOS） |
| 端口 | `TProxyPort` | `verge_tproxy_port` | `int` / `0`（禁用） | `0` 或 `1024..65535`（Linux） |
| 端口 | `EnableRandomPort` | `enable_random_port` | `bool` / `false` | — |
| 外部控制 | `EnableExternalController` | `enable_external_controller` | `bool` / `false` | 默认关闭 |
| 外部控制 | `ExternalController` | `external_controller` | `string` / `"127.0.0.1:9097"` | `host:port` 格式校验 |
| 外部控制 | `ExternalSecret` | `secret` | `string` / 首次启用生成 | 日志强制脱敏 |
| 外部控制 | `ExternalCORS` | `external_controller_cors` | `CORSConfig` | `allow-origins[]`、`allow-private-network` |
| Web UI | `WebUIList` | `web_ui_list` | `[]string` / 内置默认模板 | 仅允许 `http://`/`https://` |
| 隧道 | `Tunnels` | `tunnels` | `[]TunnelRule` | `network/address/target/proxy` 校验 |
| 外观主题 | `ThemeSetting` | `theme_setting` | `ThemeSetting` | 预设名、hex 色值校验、圆角/密度枚举 |
| 布局 | `Layout` | `layout` | `LayoutSetting` | 流量图/内存/组图标/通知位/托盘风格/失焦暂停 |
| 基础 | `StartupScript` | `startup_script` | `string` / `""` | 路径存在性提示，失败不阻塞 |
| 热键 | `EnableGlobalHotkey` | `enable_global_hotkey` | `bool` / `false` | 总开关 |
| 热键 | `Hotkeys` | `hotkeys` | `[]string`（`"action,accel"`） | 动作白名单 + 快捷键去重 |
| 杂项 | `AppLogLevel` / `AppLogMaxSizeMB` / `AppLogMaxFiles` / `AutoLogCleanDays` | `app_log_*` / `auto_log_clean` | `info` / `10` / `5` / `7` | 清理周期 `0/1/7/30/90` |
| 杂项 | `AutoCheckUpdate` | `auto_check_update` | `*bool` / `nil`（等价 `true`） | 供 M6 读取 |
| 杂项 | `ProxyLayoutColumn` | `proxy_layout_column` | `int` / `0`（自动） | `0..4` |
| 杂项 | `DefaultLatencyTest` / `DefaultLatencyTimeout` | `default_latency_*` | URL / `5000` ms | 超时 `1000..30000` |
| 杂项 | `EnableAutoDelayDetection` / `AutoDelayDetectionInterval` | `enable_auto_delay_detection` / `*_interval` | `bool` / `5` min | `1..1440` |
| 杂项 | `EnableBuiltinEnhanced` | `enable_builtin_enhanced` | `*bool` / `nil`（等价 `true`） | `ST-29a` |
| 高级 | `EnableAutoLightWeightMode` / `AutoLightWeightMinutes` | `enable_auto_light_weight_mode` / `*_minutes` | `bool` / `10` | `1..1440` |
| 高级 | `EnvType` | `env_type` | `string` / 平台默认 | `bash/cmd/powershell/nushell/fish` |

---

## 2. `dns_config.yaml` 模型（`internal/config/dns`）

```go
// Config 描述可独立覆写内核 dns 节的配置（ST-19）。
type Config struct {
    Enable               bool              `yaml:"enable"`
    Listen               string            `yaml:"listen,omitempty"`
    IPv6                 bool              `yaml:"ipv6,omitempty"`
    EnhancedMode         string            `yaml:"enhanced-mode,omitempty"` // fake-ip | redir-host
    FakeIPRange          string            `yaml:"fake-ip-range,omitempty"`
    FakeIPFilter         []string          `yaml:"fake-ip-filter,omitempty"`
    PreferH3             bool              `yaml:"prefer-h3,omitempty"`
    RespectRules         bool              `yaml:"respect-rules,omitempty"`
    UseHosts             bool              `yaml:"use-hosts,omitempty"`
    UseSystemHosts       bool              `yaml:"use-system-hosts,omitempty"`
    Nameserver           []string          `yaml:"nameserver,omitempty"`
    Fallback             []string          `yaml:"fallback,omitempty"`
    ProxyServerNameserver []string         `yaml:"proxy-server-nameserver,omitempty"`
    DirectNameserver     []string          `yaml:"direct-nameserver,omitempty"`
    NameserverPolicy     map[string]string `yaml:"nameserver-policy,omitempty"`
    Hosts                map[string]string `yaml:"hosts,omitempty"`
    FallbackFilterGeoIP  bool              `yaml:"-"` // 映射 fallback-filter.geoip
}
```

- 存储路径：`<dataDir>/dns_config.yaml`，权限 `0600`，通过 `store.WriteFileAtomic` 写入。
- 按配置独立启用：`profiles.Item.Option` 新增 `UseDNSOverride *bool`（缺省跟随全局开关或 `false`）。

---

## 3. `uistate.UIState` 扩展

- `LastPage string`：记住上次访问的路由（供 `ST-25` 启动页为「记住上次」时恢复）。
- `SettingsGroup string`：上次打开的设置分组 ID（可选记忆，默认 `system`）。

---

## 4. `app.Snapshot.Settings` 视图契约

```go
// SettingsView 聚合设置页展示所需的只读状态。
type SettingsView struct {
    Config          verge.Config
    AutoLaunch      bool
    EffectiveHost   string
    EffectivePort   int
    PACRunning      bool
    PACURL          string
    SysproxyDetail  SysproxyDetailView // Enabled/Host/Port/PACURL/BypassSummary
    DNSEnabled      bool
    GeoUpdating     bool
    GeoLastError    string
    HotkeyErrors    map[string]string  // action -> 注册失败原因
    AppVersion      string
    CoreVersion     string
    RuntimeMode     string
    IsAdmin         bool
}
```

- 所有写入动作通过 `App` 用例方法异步/原子提交并通过 `publish` 刷新快照，视图层保持纯函数只读。
