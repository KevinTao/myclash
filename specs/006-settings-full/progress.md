# 实施进度与交接（006 M5 设置全量）

**更新**：2026-11-21  
**分支**：`main`（Spec 目录 `specs/006-settings-full`）  
**最近代码提交**：`3c48936 feat(ui/settings): 实现设置页系统分组、TUN/迁移对话框、顶栏分段与预览`  
**任务状态**：`tasks.md` 0/61（规划已完成，待开始 Phase 1）

---

## 1. 已完成（规划产物）

- `spec.md`：5 个用户故事（US1–US5）、31 条 FR（覆盖 `ST-03/04/06–31/36/38/40/42/43`）、7 条 SC、边界条件与 M6/M7 切分边界
- `research.md`：10 项关键技术决策（R1–R10，含 ADR-013 schema 驱动、mygo LoginItem/GlobalShortcut/Relaunch、本地 PAC、DNS 覆写、轻量模式与脱敏诊断）
- `data-model.md`：`verge.Config` 扩展字段表、`dns_config.yaml` 模型、`uistate` 扩展与 `Snapshot.Settings` 契约
- `contracts/settings-ui.md`：7 分组导航、`Cmd/Ctrl+K` 搜索与 12 个设置对话框契约
- `plan.md`：技术上下文、宪章核对、源码布局与 9 个增量提交切片
- `tasks.md`：Phase 1–8 共 61 条可执行任务（T001–T061）
- `quickstart.md`：全量门禁命令、重点测试与 S1–S10 验收表

## 2. 已验证的命令与结果

- `.specify/scripts/bash/create-new-feature.sh --json --short-name 'settings-full' ...`：已创建 `specs/006-settings-full` 并更新 `.specify/feature.json`
- `.specify/scripts/bash/setup-plan.sh --json`：已初始化 `plan.md`
- `go doc github.com/egoist/mygo.Application` / `GlobalShortcutModule`：已确认 `OpenAtLogin`/`SetOpenAtLogin`/`WasOpenedAtLogin`/`Relaunch` 与 `GlobalShortcut` API 可直接复用，零新增外部依赖

## 3. 未完成

- **前置建议**：先分批提交工作区中既有未提交改动（004 Polish、005 M4、代理守卫修复与托盘图标修复），保持 M5 起点干净
- **Phase 1–2（T001–T014）**：文档登记、`verge`/`dns`/`uistate` 模型、`internal/net/pac`、`sysproxy` PAC、`enhance` DNS/内核项、`logger` 清理、`Snapshot.Settings`
- **Phase 3–7（T015–T056）**：US1（MVP：7 分组 + 搜索 + 自启/静默/PAC）→ US2（Clash 内核 + 6 弹窗）→ US3（外观/主题/布局）→ US4（基础/热键/杂项）→ US5（高级/轻量/环境/诊断/关于）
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
