# Implementation Plan: M5 设置全量（006-settings-full）

**Branch**: `006-settings-full` | **Date**: 2026-11-21 | **Spec**: [spec.md](./spec.md)  
**Input**: Feature specification from `/specs/006-settings-full/spec.md`

---

## Summary

在 M4 已建成的「系统与权限」设置骨架之上，按 ADR-013 实现**声明式设置目录 + 即时搜索（`Cmd/Ctrl+K`）**，补齐其余 6 个设置分组（系统代理细节/PAC、Clash 内核与 DNS 覆写、外观主题与布局、基础交互与热键、备份占位、高级与关于）及 12 个配套对话框，打通 `verge.yaml`/`dns_config.yaml` 兼容持久化、增强管道联动、内置 PAC HTTP 服务、全局热键、轻量模式与脱敏诊断导出。

---

## Technical Context

- **Language/Version**: Go 1.27.3+（纯 Go，`CGO_ENABLED=0`）
- **Primary Dependencies**: `github.com/egoist/mygo@v0.8.3`（原生 UI、LoginItem、GlobalShortcut、Tray、Relaunch、Clipboard）、`github.com/metacubex/mihomo@v1.19.33`、`gopkg.in/yaml.v3`（**零新增外部依赖**）
- **Storage**: `<dataDir>/verge.yaml`（`MergeYAMLKeepingUnknown` 原子写回）、`<dataDir>/dns_config.yaml`（`0600` 原子写回）、`<dataDir>/ui_state.json`
- **Testing**: `go test` / `-race`、`mygo/ui.NewTester` 视图测试、`httptest`（PAC/mihomo REST 假服务）、`tools/preview` 双主题截图
- **Target Platform**: macOS (arm64/amd64)、Windows (amd64)、Linux (amd64/arm64)
- **Project Type**: 跨平台原生桌面应用（单仓库 Go module）
- **Performance Goals**: 设置页单帧渲染与搜索过滤 `≤ 4ms`（远低于 16ms 帧预算）；PAC 端点响应 `< 5ms`
- **Constraints**: 无 cgo（C-1）、原生 UI（C-3）、Clash Verge 配置兼容（C-6）、不采集遥测（C-7）、单文件 `≤ 500` 行（F-3）、函数 `≤ 50` 行、`gocyclo ≤ 12`、`checkdoc` 0 遗漏
- **Scale/Scope**: 7 个设置分组、40+ 字段、12 个设置对话框、1 个新子包 `internal/net/pac`、1 个新配置包 `internal/config/dns`

---

## Constitution Check

| 约束 | 核对结论 | 说明 |
|---|---|---|
| C-1 纯 Go 无 cgo | ✅ 通过 | `pac`、`dns`、热键、登录项均基于 Go 标准库与 `mygo` |
| C-3 原生 UI | ✅ 通过 | Web UI 仅走系统浏览器打开，不引入 WebView |
| C-4 内核锁版本 | ✅ 通过 | 不变更 mihomo 版本 |
| C-6 Clash Verge 兼容 | ✅ 通过 | `verge.yaml` 键名与 `dns_config.yaml` 保持兼容，保留未知键 |
| C-7 不采集遥测 | ✅ 通过 | 诊断信息仅用户主动复制到剪贴板，零网络上报 |
| F-3 单文件 ≤ 500 行 | ✅ 通过 | 按分组拆分 `page_settings_<group>.go`，12 个弹窗各占独立文件 |
| F-5 新增包登记 | ⚠️ 需在 Phase 1 登记 | 在 `docs/02` §4 与 `docs/04` §2.5 登记 `internal/net/pac` 与 `internal/config/dns` |

---

## Project Structure

### Documentation (this feature)

```text
specs/006-settings-full/
├── spec.md              # 需求规格（5 个 User Story、31 条 FR、7 条 SC）
├── plan.md              # 本文件
├── research.md          # 10 项关键技术决策（R1–R10）
├── data-model.md        # verge/dns/uistate/SettingsView 数据模型
├── contracts/
│   └── settings-ui.md   # 7 分组、Cmd+K 搜索、12 对话框契约
├── quickstart.md        # 门禁命令与 S1–S10 端到端验收清单
├── tasks.md             # 阶段化可执行任务清单
└── progress.md          # 实施进度与会话交接
```

### Source Code (repository root)

```text
internal/
├── config/
│   ├── verge/
│   │   ├── model.go                  # 扩展全量设置字段与归一化
│   │   ├── settings_defaults.go      # 新增字段默认值与校验助手
│   │   └── settings_test.go          # 往返、未知键保留、非法值回落测试
│   ├── dns/
│   │   ├── model.go                  # dns_config.yaml 模型与校验
│   │   ├── store.go                  # 原子读写（0600，保留未知键）
│   │   └── dns_test.go
│   └── uistate/
│       └── model.go                  # 增加 LastPage / SettingsGroup
├── core/
│   └── logger/
│       ├── cleanup.go                # 按天数清理历史日志（不删当日）
│       └── cleanup_test.go
├── enhance/
│   ├── stage_dns.go                  # DNS 覆写阶段实现
│   ├── stage_defaults.go             # 注入 allow-lan/ipv6/ports/controller/tunnels/builtin_enhanced
│   └── stage_dns_test.go
├── net/
│   ├── pac/
│   │   ├── server.go                 # 本地 127.0.0.1 PAC HTTP 服务（%mixed-port% / 503）
│   │   └── server_test.go
│   └── sysproxy/
│       └── sysproxy*.go              # 扩展 EnablePAC 与 Status.PACURL/Bypass
├── app/
│   ├── snapshot_settings.go          # SettingsView 与快照聚合
│   ├── usecase_settings.go           # 通用 verge 读写与重载分发
│   ├── usecase_autostart.go          # 开机自启 / 静默启动 / 启动脚本
│   ├── usecase_pac.go                # PAC 服务与代理细节
│   ├── usecase_clash_settings.go     # 端口冲突检测、外部控制器、Geo 更新、DNS、隧道、网卡
│   ├── usecase_hotkeys.go            # 全局热键注册、冲突检测与动作分发
│   ├── usecase_lightweight.go        # 自动/手动轻量模式窗口销毁与恢复
│   ├── usecase_diagnostics.go        # 5 种 shell 代理环境变量 + 脱敏诊断摘要
│   └── usecase_settings*_test.go
└── ui/
    ├── theme/
    │   ├── custom.go                 # 主题预设与自定义色板/圆角/密度应用
    │   └── custom_test.go
    ├── settings_schema.go            # 声明式设置目录与搜索索引（ADR-013）
    ├── page_settings.go              # 7 分组左栏 + 顶部搜索 + 高亮定位
    ├── page_settings_system.go       # 系统与代理分组（含自启/静默/当前只读状态）
    ├── page_settings_clash.go        # Clash 内核分组
    ├── page_settings_appearance.go   # 外观与布局分组
    ├── page_settings_general.go      # 基础与热键分组
    ├── page_settings_advanced.go     # 高级、备份占位与关于分组
    ├── page_settings*_test.go
    └── dialog/
        ├── sysproxy_detail.go        # 1. 系统代理细节 & PAC
        ├── ports.go                  # 2. 端口设置
        ├── controller.go             # 3. 外部控制器 & CORS
        ├── webui.go                  # 4. Web UI 列表
        ├── tunnels.go                # 5. 隧道配置
        ├── interfaces.go             # 6. 网络接口查看
        ├── dns.go                    # 7. DNS 覆写
        ├── theme_custom.go           # 8. 主题定制
        ├── layout.go                 # 9. 布局细节
        ├── hotkeys.go                # 10. 热键设置
        ├── misc.go                   # 11. 杂项设置
        └── lightweight.go            # 12. 轻量模式设置
```

**Structure Decision**: 延续既有 `config -> enhance / net -> app -> ui` 单向依赖；新增的 `internal/net/pac` 与 `internal/config/dns` 为纯底层叶包，不依赖 `app` 或 `mygo`，可在无窗口单测中独立达到 ≥ 85% 覆盖率。

---

## Incremental PR / Commit Slices

为满足 `docs/03` §6.1（单批 ≤ 400 行逻辑代码 / ≤ 3 包），建议按以下 9 个垂直批次推进并提交：

1. **Slice 1（Setup & Config）**：文档登记 + `verge.Config` 全量字段扩展 + `internal/config/dns` + `uistate` 扩展
2. **Slice 2（Foundational Engine & PAC）**：`internal/net/pac` + `sysproxy` PAC 支持 + `enhance`（DNS/内核项/内置增强开关）+ `logger` 自动清理
3. **Slice 3（US1 — 设置骨架、搜索与系统代理细节）**：`settings_schema.go` + 7 分组导航 + `Cmd/Ctrl+K` 搜索 + 开机自启/静默启动 + `dialog/sysproxy_detail.go`
4. **Slice 4（US2a — Clash 基础、端口、外部控制器与 Web UI）**：`page_settings_clash.go` + `dialog/{ports,controller,webui}.go` + `usecase_clash_settings.go`
5. **Slice 5（US2b — DNS 覆写、隧道、网络接口与 Geo 更新）**：`dialog/{dns,tunnels,interfaces}.go` + Geo 更新与管道接线
6. **Slice 6（US3 — 外观、主题定制与布局）**：`theme/custom.go` + `page_settings_appearance.go` + `dialog/{theme_custom,layout}.go` + 失焦暂停流量渲染
7. **Slice 7（US4 — 基础交互、全局热键与杂项）**：`usecase_hotkeys.go` + `page_settings_general.go` + `dialog/{hotkeys,misc}.go` + `ST-29a` 接线
8. **Slice 8（US5 — 高级、轻量模式、环境复制与关于）**：`usecase_{lightweight,diagnostics}.go` + `page_settings_advanced.go` + `dialog/lightweight.go` + `main.go` 静默/轻量接线
9. **Slice 9（Polish）**：双主题预览截图、全量门禁与性能基准、`docs/02` §12 同步与验收归档

---

## Complexity Tracking

无违反宪章项；`internal/net/pac` 与 `internal/config/dns` 属于职责清晰的底层叶包，将在 Phase 1 同步登记到 `docs/02` §4 与 `docs/04` §2.5。
