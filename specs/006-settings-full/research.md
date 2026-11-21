# Research: M5 设置全量（006-settings-full）

**Feature**: [spec.md](./spec.md) | **Date**: 2026-11-21

本文件记录 M5 设置全量在实现前的关键技术调研与决策结论，消除架构与跨平台歧义。

---

## R1. 设置页数据驱动与搜索索引（ADR-013）

- **结论**：在 `internal/ui/settings_schema.go` 定义声明式 `settingItem` / `settingGroup` 元数据表，统一维护分组 ID、字段 ID、本地化标题/副标题键、中英文检索关键词、平台可见条件与定位锚点；页面渲染与 `Cmd/Ctrl+K` 搜索共用同一数据源。
- **理由**：设置页横跨 7 个分组、40+ 字段与 12 个对话框；若渲染和搜索各自维护一套列表，极易遗漏或文案漂移。单一 schema 表同时保证 `page_settings*.go` 单文件严格 `≤ 500` 行，也便于编写表驱动 UI 覆盖测试。
- **搜索实现**：纯内存子串/分词匹配（不区分大小写，同时匹配当前语言文案与内置中英文关键词），耗时 `< 0.1ms`；点击结果后切换 `activeGroup`、设置 2 秒高亮 `highlightID` 并调用滚动定位。

## R2. 开机自启与静默启动（`ST-03`、`ST-04`）

- **结论**：直接使用 `mygo@v0.8.3` 内置的 `mygo.App.OpenAtLogin()`、`mygo.App.SetOpenAtLogin(bool)`、`mygo.App.WasOpenedAtLogin()`，在 `internal/app` 中抽象为 `autostartManager` seam 接口以便无窗口单元测试。
- **静默启动流程**：`main.go` 在 `WhenReady` 读取 `verge.EnableSilentStart` 与 `mygo.App.WasOpenedAtLogin()`；两者同时为真时跳过 `setupWindow` 的首次 `win.Show()`（或直接进入轻量模式只启托盘与内核），用户点击托盘时重建/显示主窗口。
- **理由**：`mygo` 已封装 macOS 13+ Login Item、Windows 启动项与 Linux `.desktop`，零新增第三方依赖（满足 C-1）。

## R3. 内置 PAC HTTP 服务（`ST-30`、`ST-31`）

- **结论**：新增 `internal/net/pac` 包，实现仅监听 `127.0.0.1` 的轻量 HTTP 服务（默认端口可配置，默认 `0` 随机或固定端口冲突自动回退，暴露 `URL()` 如 `http://127.0.0.1:<port>/commands/pac`）。
- **行为**：
  - PAC 开启时返回 `200 OK`，`Content-Type: application/x-ns-proxy-autoconfig`，实时将脚本中的 `%mixed-port%` 替换为当前内核实际生效混合端口。
  - PAC 关闭时同一路由返回 `503 Service Unavailable`（对齐 `docs/01` ST-31）。
  - 系统代理层 `sysproxy.Manager` 扩展 `EnablePAC(ctx, pacURL)` / `Status.PACURL`（macOS `networksetup -setautoproxyurl` / Windows `AutoConfigURL` / Linux GNOME `mode=auto` + `autoconfig-url`），并在 `privilege/proto` 既有 `SetProxyRequest.PAC` 字段透传。

## R4. DNS 覆写与 13 阶段增强管道（`ST-19`）

- **结论**：
  - 在 `internal/config/dns`（或 `internal/config/verge/dns.go`）定义 `DNSConfig` 与 `dns_config.yaml` 原子读写，支持保留未知键。
  - 在 `internal/enhance/stage_dns.go` 落地真实的 DNS 覆写阶段：仅当 `Input.DNSEnabled` 为真时将 `Input.DNS` 合并到运行时配置 `dns` 节；关闭时不覆盖订阅自带 DNS。
  - `verge.Config` 保留全局默认开关，同时支持按配置 UID 在 `profiles.Item` / `uistate` 或 `verge` 记录启用态（与 Clash Verge 兼容）。

## R5. Clash 内核配置项与端口回退（`ST-06`～`ST-10`、`ST-12`、`ST-13`、`ST-17`、`ST-29a`）

- **结论**：
  - `allow-lan`、`bind-address`、`ipv6`、`unified-delay`、`log-level`、端口组（`mixed-port`/`socks-port`/`port`/`redir-port`/`tproxy-port`）、`external-controller`、`secret`、`external-controller-cors`、`tunnels` 统一由 `enhance` 管道注入运行时配置，并在修改后通过 `App.ReloadRuntime` 重载内核。
  - **外部控制器安全**：`EnableExternalController` 默认 `false`；首次启用且 secret 为空时使用 `crypto/rand` 生成 32 字节十六进制随机密钥；`logger.Sanitize` 已脱敏 Bearer/secret，新增外部控制器地址监听非回环地址时的 UI 风险提示。
  - **内置增强开关（`ST-29a`）**：`verge.EnableBuiltinEnhanced`（`*bool`，`nil` 等价 `true`）透传给 `enhance.Input.BuiltinEnhanced`，关闭时跳过 hysteria `alpn` 归一化与键名小写转换。

## R6. 全局热键管理（`ST-28`）

- **结论**：使用 `mygo.GlobalShortcut`（`Register`/`Unregister`/`UnregisterAll`），在 `internal/app` 中通过 `hotkeyRegistrar` 接口抽象，方便在单测中模拟冲突与注册失败。
- **动作映射**：固定 6 类动作 ID（`toggle_window`、`toggle_sysproxy`、`toggle_tun`、`mode_rule`/`mode_global`/`mode_direct` 或 `cycle_mode`、`lightweight_mode`、`update_all_profiles`）。应用 `Shutdown` 时调用 `UnregisterAll()` 确定性释放。

## R7. 主题定制与布局联动（`ST-20`～`ST-23`）

- **结论**：
  - `internal/ui/theme` 新增 `CustomTokens`（主色、辅色、语义色、圆角缩放、间距密度）与 3+ 套内置预设（默认玻璃蓝、极光青、暖琥珀、石墨灰），通过 `theme.ApplyCustom(p, custom)` 在不破坏亮/暗对比度前提下覆盖令牌。
  - 布局开关写入 `verge.Layout` 子结构；其中「失焦暂停流量渲染」通过 `win.OnBlur`/`win.OnFocus` 控制 `App` 的流量采样渲染标志，释放空闲 CPU。

## R8. 轻量模式窗口生命周期（`ST-38`）

- **结论**：按 `docs/02` §5.10 约定，轻量模式通过**销毁主窗口 + 保留 `App`/内核/托盘**实现，而不是仅仅 `win.Hide()`。窗口关闭时若开启自动轻量模式，启动可取消的 `time.AfterFunc` 计时器；期间若用户重新点托盘打开窗口，取消计时器；计时到期后销毁窗口并将 `App.Attach(nil)` 解绑，托盘点击时调用窗口工厂重建窗口并恢复当前路由。

## R9. 代理环境变量与诊断信息（`ST-27`、`ST-40`）

- **结论**：
  - 纯函数 `app.FormatProxyEnv(shell, host, port)` 生成 bash / cmd / powershell / nushell / fish 五种格式，使用 `a.EffectiveMixedPort()` 与 `a.EffectiveProxyHost()`；默认格式按 `runtime.GOOS`（Windows 为 `powershell`，其他为 `bash`）。
  - 纯函数 `app.FormatDiagnostics(info)` 输出 Markdown 友好的系统/内核/运行模式/权限摘要，全程经过 `logger.Sanitize` 双重兜底，确保绝不输出订阅 URL、secret 或路径中的用户名敏感片段。

## R10. 日志自动清理与轮转配置联动（`ST-29`）

- **结论**：`internal/core/logger` 扩展动态更新配置方法（级别、单文件大小上限、保留文件数）及 `CleanOldLogs(dir, retentionDays, now)`，严格按文件修改时间与日期比较，**永不删除当日日志文件**；应用启动后及每日定时执行一次清理。
