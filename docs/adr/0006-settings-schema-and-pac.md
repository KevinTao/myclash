# ADR-0006：M5 设置目录 Schema、本地 PAC 服务与 DNS 覆写边界

| 项 | 内容 |
|---|---|
| 状态 | 已采纳 |
| 日期 | 2026-11-22 |
| 对应特性 | `specs/006-settings-full`（M5 设置全量） |
| 关联决策 | ADR-013（设置页数据驱动）、ADR-0002（配置管道） |

---

## 1. 背景

M5 设置全量需在设置页落地 7 个分组、40+ 设置项、12 个配套对话框以及即时设置搜索（`Cmd/Ctrl+K`），并新增本地 PAC 服务、按配置独立的 DNS 覆写、全局热键与轻量模式。若沿用手工堆叠表单与散落状态，将导致单文件超 500 行、搜索索引与实际表单漂移、配置读写破坏 Clash Verge 兼容性。

## 2. 决策

1. **单一声明式设置目录（`internal/ui/settings_schema.go`）**
   - 所有设置分组与条目的 ID、标题键、说明键、中英文关键词、平台可见性及跳转锚点统一维护在一张元数据表中。
   - 设置搜索（`Cmd/Ctrl+K`）与分组导航直接消费同一张表，点击结果切换分组并触发 2 秒高亮定位。
2. **本地 PAC HTTP 服务独立叶包（`internal/net/pac`）**
   - 仅监听 `127.0.0.1`（随机或配置端口），零外部依赖。
   - 开启 PAC 时返回 `200 OK` 与 `application/x-ns-proxy-autoconfig`，实时替换 `%mixed-port%` 为内核当前生效混合端口；关闭 PAC 时同一端点返回 `503 Service Unavailable`。
3. **独立 DNS 覆写包（`internal/config/dns`）与增强管道解耦**
   - `dns_config.yaml` 单独存储，经 `store.MergeYAMLKeepingUnknown` 保留未知键；`internal/enhance` 通过同构的 `DNSSettings` 输入字段在 `stage_dns` 合并 `dns` 节，不引入 `enhance -> config` 依赖。
4. **原生桌面能力通过 `app` seam 封装**
   - 开机自启/静默启动（`mygo.App.SetOpenAtLogin`/`WasOpenedAtLogin`）、应用重启（`mygo.App.Relaunch`）、全局热键（`mygo.GlobalShortcut`）与轻量模式窗口工厂均通过接口注入 `App`，保证无窗口单测与 `-race` 100% 确定性覆盖。

## 3. 影响与约束

- `internal/net/pac` 与 `internal/config/dns` 已在 `docs/02` §4 与 `docs/04` §2.5 登记。
- 外部控制器默认关闭；首次启用时通过 `crypto/rand` 生成随机密钥，日志与诊断信息强制经 `logger.Sanitize` 脱敏。
- `verge.yaml` 全部扩展字段保持与 Clash Verge 键名一致，写回不丢未知键。
