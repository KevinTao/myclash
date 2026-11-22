# 实施进度与交接（006 M5 设置全量）

**更新**：2026-11-22  
**分支**：`main`（Spec 目录 `specs/006-settings-full`）  
**最近代码提交**：`46e2270 feat(ui/settings): 实现 M5 US1 七分组设置页、Cmd+K 搜索与 PAC 弹窗`  
**任务状态**：`tasks.md` 23/61（Phase 1 + Phase 2 + Phase 3 US1 MVP 完成，下一步 Phase 4 US2）

---

## 1. 已完成

- **规划产物**：`spec.md`、`research.md`、`data-model.md`、`contracts/settings-ui.md`、`plan.md`、`tasks.md`、`quickstart.md`
- **Phase 1 Setup（T001–T003）**：`docs/02` §4 与 `docs/04` §2.5 登记 `internal/net/pac` 与 `internal/config/dns`；新增 `docs/adr/0006-settings-schema-and-pac.md`
- **Phase 2 Foundational（T004–T014）**：`verge`/`dns`/`uistate`/`profiles` 扩展、`internal/net/pac`、`sysproxy` 三平台 PAC、`enhance` DNS/内核项/`ST-29a`、`logger/cleanup.go`、`Snapshot.Settings`
- **Phase 3 US1 MVP（T015–T023）**：
  - `internal/app/usecase_autostart.go` & `usecase_pac.go` + 竞态单测（同时修正 `verge.Config` 可切换 `bool` 字段去除 `omitempty`）
  - `internal/ui/settings_schema.go`（7 分组声明式目录与中英文即时检索索引）
  - `internal/ui/page_settings.go`（7 分组左栏、窄窗横向折叠、`Cmd/Ctrl+K` 搜索、搜索空态、2 秒高亮定位）
  - `internal/ui/page_settings_system*.go` & `dialog/sysproxy_detail.go`（开机自启、静默启动、只读系统代理详情、PAC/绕过编辑弹窗）
  - `main.go` 接入 `mygo.App` 登录项/静默启动与 PAC 服务；`locales/*.json` 补齐词条并重生成 `catalog_gen.go`

## 2. 已验证的命令与结果

- `go test -race -count=1 ./internal/config/... ./internal/net/pac/... ./internal/net/sysproxy/... ./internal/core/logger/... ./internal/enhance/...`：全部 PASS
- `go test -race -count=1 ./internal/app -run 'AutoLaunch|ShouldStartSilently|SaveSysproxyDetail|Settings|Sysproxy|Guard'`：全部 PASS
- `go test -v -count=1 ./internal/ui -run 'Settings'` & `go test -count=1 ./internal/ui/dialog/...`：全部 PASS
- `gofmt`、`checkdoc -root ./internal`、`golangci-lint`（`0 issues`）、`go build .`：全部通过

## 3. 未完成

- **Phase 4 US2（T024–T034）**：Clash 内核分组 + 6 个弹窗（端口、外部控制器、Web UI、隧道、网络接口、DNS 覆写）+ Geo 更新
- **Phase 5–7（T035–T056）**：US3（外观/主题/布局）→ US4（基础/热键/杂项）→ US5（高级/轻量/环境/诊断/关于）
- **Phase 8（T057–T061）**：预览截图、性能基准、全量门禁与文档同步

## 4. 关键决策

- 设置页由单一声明式 `settings_schema.go` 驱动渲染与 `Cmd/Ctrl+K` 搜索（ADR-013，R1）
- 开机自启/静默启动/应用重启/全局热键全部复用 `mygo@v0.8.3` 原生 API 并抽象 app seam（R2、R6）
- 本地 PAC 服务仅监听 `127.0.0.1`，开启返回 200 并动态替换 `%mixed-port%`，关闭返回 503（R3）
- 外部控制器默认关闭，首次启用随机生成 secret 且全链路脱敏（R5、R9）
- 备份与同步（`ST-32`～`ST-35`）、内核/应用自动更新（`ST-11`/`ST-37`）留归 M6，设置页提供占位分组

## 5. 环境 / 工作区注意

- 沙箱内 `GOCACHE` 默认路径不可写，统一传 `GOCACHE=/tmp/myclash-go-cache` 与 `GOLANGCI_LINT_CACHE=/tmp/golangci-cache`
- 含 `httptest`/Unix socket 的测试与 `-race` 在沙箱外执行，建议带 `-p 1` 规避 `internal/net/ports` 偶发端口竞用
- `.specify/feature.json` 已指向 `specs/006-settings-full`（本地忽略文件，不提交）

## 6. 恢复方式

1. 新会话先读本文件、`tasks.md` 与 `data-model.md`
2. 确认工作区是否已先提交 004/005 既有改动；随后从 `T001` 开始按 Phase 1 → Phase 2 → US1（MVP）推进
3. 每完成一个 User Story，勾选 `tasks.md`、更新本文件并运行对应包测试与 `golangci-lint`
