# Phase 0 Research：项目创建与初始化的技术决策

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-11

本文件解决 `plan.md` 中「阶段 A」的全部技术未知项。每条给出**决策 / 理由 / 备选方案**，后续环节不得再"凭感觉"选择。

---

## D1. 模块路径与仓库形态

**决策**：单模块 `github.com/myclash/myclash`，仓库根即模块根，`main.go` 在根目录。

**理由**：
- mygo 的原生 UI 模板把 `main.go` 放在根（`cmd/mygo/template/native/main.go.tmpl`），CLI 的 `build`/`dev` 默认从根找 `main` 包（`mygo.json` 的 `main` 字段默认 `.`）。
- 单模块避免多 `go.mod` 带来的依赖版本漂移，尤其是内核依赖必须全局唯一。

**备选**：
- *根目录 + `cmd/myclash/` 子目录*：更符合传统 Go 布局，但需要给 `mygo.json` 显式配 `main`，且与模板默认不一致，收益仅为"将来可能多命令"——YAGNI。
- *多模块（app / core / ui 各一个 module）*：现阶段无独立发布需求，反而增加版本同步成本。

> 阶段 F 引入提权 helper 时，会有**第二个二进制** `cmd/myclash-helper`，但仍是同一个模块（Go 支持同模块多 main 包）。

---

## D2. 工具链版本与 `tool` 指令

**决策**：`go.mod` 写 `go 1.27.3`，并加 `tool github.com/egoist/mygo/cmd/mygo`（由 `go get -tool` 维护），使 `go tool mygo dev|build|generate` 可用。

**理由**：
- mygo 的 `go.mod` 要求 1.27.3；低于此版本无法编译。
- `tool` 指令把 CLI 版本钉在 `go.sum` 里，团队与 CI 拿到完全一致的 CLI 行为（对比 `go run ...@latest` 会漂移）。
- 原生 UI 项目不需要 Bun/Node，构建链只有 `go`。

**备选**：
- *全局安装 mygo CLI*：版本不受控，CI 与本地可能不一致。
- *用 `go run github.com/egoist/mygo/cmd/mygo@v0.8.3`*：每次解析模块、速度慢，且无法参与 `go.sum` 校验。

**已知环境差异**：本机当前为 Go 1.26.1，需先安装 1.27.3；CI 用 `actions/setup-go` 固定版本。若临时需要高版本工具链，可用 `GOTOOLCHAIN=auto` 自动拉取（但不得写入仓库配置，避免隐式依赖网络）。

---

## D3. 目录布局

**决策**：采用 `docs/02` §4 与 `docs/04` §2.5 已定的布局，阶段 A 只创建**已被使用**的目录：

```
main.go, mygo.json, go.mod
internal/{app,ui,ui/theme,errs,config/store}
tools/checkdoc
locales/
resources/
```

**理由**：空包（只有 `doc.go`）会立刻违反 `checkdoc` 之外的 E-2 规则（每个子包要有测试），也会让"目录职责表"退化成摆设。等实际需要时再建包，并由 ADR/文档同步。

**备选**：*一次性建全 15 个包*——看似"结构清晰"，实际制造大量无行为代码，评审无法判断设计是否成立。

---

## D4. 状态模型与刷新策略

**决策**：`App` 持有 `Snapshot`（只读展示数据），后台写入一律经 `publish` 合并后 `Invalidate`；跨 goroutine 用 `mygo.RunOnMain` 比较后再决定是否重绘。

**理由**：
- mygo 的视图在主线程每帧重建，视图内禁止 I/O 与重计算（`docs/04` §8.1）。
- 直接每帧读内核/REST 会造成 N× 请求；合并推送把 UI 更新与数据源解耦。
- `RunOnMain` + 比较避免"值没变也重绘"（`docs/ui/views.md:200-215` 的官方建议）。

**备选**：
- *事件总线（channel 广播）*：需要额外同步与背压，且容易在视图里误用。
- *每帧轮询*：简单但违背性能预算（SC-004）。

**阶段 A 的落地边界**：只实现 `publish` 的骨架（合并队列 + 16ms 窗口），数据源为占位；阶段 C 接入真实遥测。

---

## D5. 错误分类出口

**决策**：`internal/errs` 提供 `Kind`（unknown / noPrivilege / portInUse / coreNotReady / serviceAbsent / invalidConfig / network / timeout / unsupported）+ `Wrap` / `KindOf`，UI 侧仅一处映射到 i18n 文案。

**理由**：`docs/04` §4.2 已定义；提前落地可避免后续各模块自定义错误字符串（最难重构的债务之一）。

**备选**：*各包自定义 error 类型*——调用方无法统一处理；*只用 error 字符串*——UI 无法稳定映射文案。

---

## D6. 配置存储

**决策**：`internal/config/store` 统一提供 `ReadYAML` / `WriteYAML` / `WriteJSON`，写入走「临时文件 → fsync → rename → `.bak`」；读取用 `yaml.Node` 保留注释与未知键（阶段 B 接入真实配置时生效）。

**理由**：原则 IV（数据不可损坏）+ 需求 DM-01/DM-05。阶段 A 只需 `ui_state.json`，但接口必须先立住，否则后续各模块会各自 `os.WriteFile`。

**备选**：*直接 `os.WriteFile`*——崩溃即损坏；*引入第三方配置库*——增加依赖且难保证注释保留。

---

## D7. 国际化

**决策**：ARB/ICU 目录（`locales/en.json`、`locales/zh-Hans.json`），扁平键，`go tool mygo generate` 生成类型化 Go 函数；UI 只调用生成函数。

**理由**：`docs/i18n.md:25-90` 规定格式；生成函数让"漏翻译/参数错"在编译期暴露；扁平键利于跨模块共存。

**备选**：*自建 map 字典*——丢复数与格式化，且运行期才报错；*嵌套 JSON*——与 mygo 目录格式不符，需额外适配层。

**迁移成本提示**：Clash Verge 的 14 种语言是 i18next 嵌套 JSON，后续迁移需一次性脚本（拍平键名、`{{var}}` → `{var}`、`_one/_other` → ICU `plural`），属阶段 M4 任务，不在本阶段。

---

## D8. 主题

**决策**：`internal/ui/theme` 一处构造 `ui.Theme`（跟随系统亮暗 + 可选用户色板），页面与控件不得自行 `SetTheme`，也不得出现颜色字面量。

**理由**：`docs/04` §8.5；mygo 的 `Theme` 已包含色板、圆角、间距、字体、滚动条（`ui/theme.go:10-80`）。

**备选**：*每页自定颜色*——深色模式必然错乱；*不做主题*——需求 ST-21 无法满足。

---

## D9. 注释检查器

**决策**：`tools/checkdoc`（`go/ast` 实现，约 120 行）纳入 CI 与 pre-commit；规则见 `docs/04` §13.1/§13.6。

**理由**：`revive` 只查导出符号，无法满足"未导出函数也要注释"的团队要求；自研成本低、无外部依赖、可扩展（如将来检查 TODO 归属）。

**备选**：*只依赖 golangci-lint*——覆盖不到未导出声明；*引入 godoclint 等第三方*——能力不完全匹配且增加依赖。

**风险**：自研工具本身需要测试与维护（已在 A5 要求 `main_test.go`）。

---

## D10. 静态检查组合

**决策**：`golangci-lint`（v2 配置，启用 errcheck/govet/staticcheck/revive/gosec/funlen/gocyclo/lll 等）+ 4 条自定义 grep 扫描（硬编码文案、颜色字面量、直接写文件、`sh -c`）。

**理由**：前者覆盖语言层问题，后者覆盖项目特有的架构约束（这些规则 lint 表达不了）。

**备选**：*只用 `go vet`*——太弱；*自研全套 linter*——成本远超收益。

**注意**：`golangci-lint` 版本需在 CI 固定，避免"本地过、CI 挂"；配置首次落地后如遇误报，需在 PR 中说明并做精确排除（`docs/04` §15）。

---

## D11. CI 平台与缓存

**决策**：GitHub Actions，矩阵 `ubuntu-latest` / `macos-latest` / `windows-latest`；job 拆分见 `docs/03` §7.1；缓存 Go modules 与 build cache；工具链 1.27.3。

**理由**：三平台交叉编译必须真实验证（无 cgo 只是前提，平台 API 差异仍会编译失败）；缓存把单次流水线压到 5 分钟内。

**备选**：*只跑 Linux 矩阵*——Windows 的平台文件（`_windows.go`）与 Linux/macOS 差异最大，跳过等于没验证。

**成本**：macOS runner 计费较高，但 GUI 相关构建无法在 Linux 上等价验证。

---

## D12. 内核引入时机

**决策**：阶段 A **只锁版本、不写调用代码**；`go.mod` 引入 `github.com/metacubex/mihomo v1.19.33`，但直到阶段 C 才 import。

**理由**：
- 已验证可嵌入（`CGO_ENABLED=0`、49MB、`executor.ParseWithBytes` + `route.ReCreateServer` 实测可用），技术风险已消除。
- 但阶段 A 引入会让"首个骨架"体积从 ~3MB 跳到 ~49MB，掩盖真实增长，也让 `size-budget` 基线失去意义。

**备选**：*阶段 A 就引入*——骨架 PR 变大、评审困难；*完全不写进 go.mod*——依赖版本无法提前锁定，阶段 C 可能遇到版本冲突。

**风险**：上游仓库地址异常（`docs/02` R1），需锁 `go.sum` 并准备镜像；升级需单独 PR。

---

## D13. 测试策略

**决策**：单元测试 + `ui.NewTester` 视图测试为主；禁止依赖墙钟时间与真实网络；快照测试用差异比例阈值。

**理由**：`docs/04` §11；`ui.Tester` 能在无窗口环境渲染并模拟输入（`docs/ui/testing.md:1-30`），使 UI 逻辑可以像普通单元测试一样跑。

**备选**：*只做手工测试*——回归成本随页面数线性上升；*引入外部 UI 测试框架*——mygo 已内置更贴近的测试器。

---

## D14. 命名与包注释

**决策**：每个 `internal/*` 包必须有包注释（写明职责、边界、不变量）；文件名按 `docs/04` §2.4 与 §2.5 的决策表；禁止 `utils.go` / `common.go`。

**理由**：包注释是"目录结构清晰"的可检查形式——评审无法靠肉眼保证，但 `checkdoc` 可以。

**备选**：*只在 README 描述结构*——代码搬动后必然过期。

---

## 未决项（不阻塞阶段 A）

| 编号 | 问题 | 影响 | 建议时机 |
|---|---|---|---|
| Q1 | 模块路径是否最终定为 `github.com/myclash/myclash` | 改名成本随代码量上升 | 首次发布前 |
| Q2 | `identifier` 用 `io.github.myclash.myclash` 还是自有域名 | 数据目录与深链注册 | 阶段 A 内定 |
| Q3 | 是否在 CI 中加入 macOS GUI 冒烟（需要桌面会话） | 覆盖率 vs 成本 | 阶段 E |
| Q4 | `golangci-lint` 具体版本 | 规则行为差异 | 阶段 A 落地时固定 |
