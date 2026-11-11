# Phase 0 Research：配置与订阅管理

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-12

本文件记录本切片的关键技术决策、依据与被否决的替代方案。结论直接约束 `tasks.md` 的拆解。

---

## R1. 配置管道的表示与阶段

**Decision**: 新建 `internal/enhance`，以 `yaml.Node` 为全链路载体，固定 12 个阶段：

```text
parse → defaults → tun(off) → dns(off) → capture-authoritative
→ global-merge → global-script → profile-merge → profile-script
→ enforce-authoritative → normalize → cleanup/sort
```

`Input` 持有 profile 正文、全局/配置级 merge 与 script、端口与 TUN 开关；`Output` 返回运行 YAML、丢弃键、失败阶段与行号。阶段函数签名统一为：

```go
type Stage struct {
    Name string
    Run  func(context.Context, *Input) (*yaml.Node, error)
}
```

**Rationale**: `docs/01` DM-09 与 `docs/02` §5.4 已规定顺序与 `yaml.Node` 保真；按阶段拆分可单测、可定位错误，也符合 `docs/04` §2.5 的 `stage_<name>.go` 文件归属。

**Alternatives**:
- `map[string]any`：丢失键序、注释与锚点，不满足 FR-041 的「未知字段与注释保留」。
- 一次性函数：无法给出阶段与行号，测试只能端到端，定位成本高。
- 直接复用上游 Rust 管道：跨语言不可行。

**Resolution**: 采用 `yaml.Node`；merge 用递归映射合并（映射递归、序列整体替换、标量覆盖），修改时只替换目标键节点，避免重建整棵树。

---

## R2. 脚本执行与沙箱

**Decision**: 使用 `github.com/dop251/goja`，脚本约定 `main(config, profileName)`。脚本**不在应用进程内直接执行**，而是由同一二进制的隐藏子命令执行：

> goja 本身是采纳的方案；被否决的是「在主进程内直接执行 goja」这一运行方式，详见 `docs/adr/0002-config-pipeline-and-script-sandbox.md`。

```text
myclash --script-sandbox
  stdin : JSON {script, config, profileName}
  stdout: JSON {config, error}
```

子进程设置：
- `debug.SetMemoryLimit(112 << 20)` 作为 GC 目标（辅助）
- 父进程每 50ms 读取子进程 RSS（Linux `/proc/<pid>/statm`、macOS `task_info`、Windows `GetProcessMemoryInfo`），超过 128MiB 立即 `Kill`
- `runtime.GOMAXPROCS(1)`
- 只注入 `main` 调用与纯 JSON 对象，不注入 `require`/文件/网络/进程 API
- 父进程 `context.WithTimeout(3s)`，超时 `Kill`；非零退出或 stderr 归为 `KindScript`

**Rationale**: goja 目前没有内存配额 API（仅有 `Interrupt`/`SetMaxCallStackSize`），进程内无法硬性满足 spec FR-031 的 128MB 上限；`debug.SetMemoryLimit` 是进程级软限，若设在主进程会影响 UI 与内核。子进程隔离 + RSS 看门狗同时解决死循环、超大分配与逃逸 API 三个问题，且不需要额外二进制；RSS 看门狗在 50ms 粒度上可保证脚本不会长期占用超过预算（短时峰值由子进程隔离，不影响主进程）。

**Alternatives**:
- 纯进程内执行 goja + `Interrupt`：只能限制时间，不能限制内存；大数组分配可能拖垮主进程。
- 引入 QuickJS/WASM 运行时：新增 cgo 或 WASM 依赖，违背纯 Go/无 cgo 约束。
- 不做脚本（只做 Merge）：不满足 PF-07 与 Clash Verge 迁移预期。
- 每次脚本都启动新进程：本方案就是如此；单次开销约 20～50ms，只在保存/生效时发生，可接受。

**Risks**: Windows 杀软可能拦截自身二进制启动；缓解：无网络、无文件、参数固定，失败降级为「脚本未执行」并保留上一版；测试用 `TestHelperProcess` 模式，不依赖真实可执行文件路径。

---

## R3. 权威字段与丢弃键

**Decision**: 维护一份 authoritative 路径表，GUI 拥有最终决定权：

```text
mixed-port, socks-port, port, redir-port, tproxy-port,
external-controller, external-controller-unix, external-controller-pipe,
external-ui, external-ui-url, secret, allow-lan,
mode, log-level, tun.enable, geox-url
```

流程：defaults 阶段写入这些值并记录快照 → merge/script 允许修改 → enforce 阶段回填快照值 → 对比回填前后的值，变化路径写入 `Discarded`（去重、排序）。

**Rationale**: 与上游 DM-10 一致；用户改端口/开关后不应被订阅或脚本悄悄改回，同时必须告知「你写的为什么没生效」。

**Alternatives**:
- 禁止脚本修改权威字段（直接报错）：上游允许修改但会被覆盖，报错会破坏兼容脚本。
- 完全以 YAML 为准：GUI 开关会失效，用户无法排障。

**Resolution**: 回填 + 提示；同一配置的同一路径 24 小时内只提示一次（内存记录，重启清空）。

---

## R4. `profiles.yaml` 扩展与 001 兼容

**Decision**: 在现有 `Item` 上只增字段，不改既有字段名与语义：

| 新字段 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `desc` | string | 空 | 描述 |
| `home` | string | 空 | 订阅主页 |
| `icon` | string | 空 | 图标 URL 或本地缓存名 |
| `option` | object | 默认值 | 订阅字段（见 data-model） |
| `extra` | map[string]string | 空 | `subscription-userinfo` 解析结果 |
| `editable` | bool | false | 远程配置是否解锁编辑 |
| `last_failed_at` | int64 | 0 | 最近失败时间 |

加载时 `Normalize`：缺失字段填默认值；`current` 指向不存在的 uid 时清空；`option.update_interval < 1440` 时钳到 1440；未知字段与注释通过 **`yaml.Node` 级索引补丁**保留：读取时保留原始 document node，保存时只按 uid 更新已知键节点、追加/删除 `items` 节点，其余节点（含注释与未知键）原样写回。正文与覆写文件同样用 `yaml.Node` 保留注释。

**Rationale**: FR-042 与 NFR-13 要求从 001 与 Clash Verge 迁移后不丢数据；`PrfItem` 字段名对齐上游。直接 `yaml.Marshal(Index)` 会丢掉条目上的未知键与注释，因此必须做节点级补丁，而不是结构体整体序列化。

**Alternatives**:
- 新文件 `profiles-v2.yaml`：破坏兼容且需要双向同步。
- 立即重写全部条目：一旦新版本回退旧版本会丢字段。
- `map[string]any` 整体重排：键序与注释不可控，且难以稳定 diff。

**Resolution**: 惰性迁移——读时补默认值，写时保留未知键；首次保存某条目才写新字段。

---

## R5. 覆写文件布局

**Decision**:
- 全局：`<data>/merge.yaml`、`<data>/script.js`
- 配置级：`<data>/profiles/<uid>-merge.yaml`、`<data>/profiles/<uid>.js`
- 每层各一份，顺序固定，只支持启用/停用（Clarification Q1）
- 启用状态存 `verge.yaml` 的 `enable_global_merge`、`enable_global_script` 与 `profiles.yaml` item 的 `option.enable_merge`、`option.enable_script`（只增字段，缺省为「文件存在即启用」以兼容手动放入的文件）

**Rationale**: 与 `docs/01` DM-03、§2.4 兼容目标一致；固定顺序让「运行时配置」可复现。

**Alternatives**:
- 每层多文件夹/多份有序规则：需要新格式，迁移复杂（已在 clarify 否决）。
- 把覆写内容存进 `profiles.yaml`：大文本进索引，写入放大且易损坏。

---

## R6. 自动更新调度

**Decision**: 应用内单 goroutine 调度器：
- 每 30s tick 一次，另有 `wake` channel 在保存字段/手动更新/配置变化时唤醒
- 到期判定：`now >= updated + interval`，且 `option.allow_auto_update`、`type == remote`、`!editable`
- same-UID `singleflight`（`map[uid]chan struct{}`），全局串行写
- 手动更新成功后 `updated = now`（下次 = now + interval）；失败不改 `updated`，只写 `last_failed_at`
- 失败重试：首次失败后 10 分钟重试一次；仍失败则等下一个周期
- 启动后 5s 补一次过期项（不阻塞窗口）
- 应用退出时 `context.Cancel` 并等待在途更新（最多 2s）

**Rationale**: 不引入 cron/系统服务（M4 才有守护进程）；时间可注入，测试不 sleep；满足 BG-01 与 SC-005。

**Alternatives**:
- 每个订阅一个 timer：数量多时定时器管理复杂，重复触发难合并。
- 依赖系统计划任务：应用未运行时也会跑，超出本切片且涉及权限。

---

## R7. 订阅 HTTP 获取

**Decision**: 扩展 `profile.Fetcher` 为 `FetchWith(ctx, Options)`：

```go
type Options struct {
    URL            string
    UserAgent      string        // 空则默认 MyClash/...
    Timeout        time.Duration // 5～120s
    UseSystemProxy bool
    UseKernelProxy bool
    IgnoreCert     bool
    ETag           string
    LastModified   string
}
```

- `http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: ignoreCert}}`（仅该项为真）
- 条件请求：`If-None-Match` / `If-Modified-Since`；304 视为成功但内容不变
- 上限 8MiB（沿用）；非 2xx 分类：401/403 → `KindNoPrivilege`? 不，认证失败用 `KindNetwork` + 文案「需要认证」；404 → `KindInvalidConfig`
- 返回 `ETag`、`Last-Modified`、`Meta`（userinfo）与 `Changed`

**Rationale**: PF-02/PF-05 的字段要真正生效；304 减少流量；与现有 `errs` 分类对齐。

**Alternatives**:
- 继续用默认 UA/30s：无法满足字段编辑与慢速机场。
- 用内核的 provider 拉取：耦合内核状态，失败原因不透明。

---

## R8. 「走系统代理 / 走内核代理」的出口

**Decision**:
- `UseKernelProxy=true`：请求经 `http://127.0.0.1:<mixedPort>`（内核必须 ready；否则返回 `KindCoreNotReady` 文案）
- `UseSystemProxy=true`：读取 `sysproxy.Current(ctx)` 的 host/port，构造 `http.ProxyURL`；系统代理未启用时视为直连并在结果中提示
- 两者同时为真：内核代理优先（更可控），并在日志记录选择

**Rationale**: 两个字段来自上游语义；本应用同时管理两者，必须明确优先级，避免「设置了却没走」。

**Alternatives**:
- 只用环境变量：桌面应用读不到 macOS 系统代理。
- 直接复用系统代理开关状态：用户可能只开其中一个，语义不符。

---

## R9. YAML 编辑器集成

**Decision**: 使用 `github.com/egoist/mygo/ui/editor`：
- `editor.State{Buffer: editor.NewBuffer(text), ReadOnly: ..., LineNumbers: On, Theme: DefaultTheme}`
- YAML 语言：`editor.LanguageFor("config.yaml")`（若内置无 YAML，退化为纯文本 + 自建 tokenizer；research 阶段确认，见任务 T0）
- 诊断：`st.SetDiagnostics(st.Buffer.Version(), []editor.Diagnostic{{Start, End, Severity, Message}})`
- 文本读取：`st.Buffer.Text()`；版本：`st.Buffer.Version()`
- 格式化：`yaml.Node` 解码 → `yaml.Encoder`（2 空格缩进）→ 保留注释；失败不替换
- 未保存：`Shell` 持有 `editorDirty`，`main` 的 `OnClose` 与路由切换前调用 `shell.ConfirmDiscard()`；`AlertDialog` 保存/放弃/取消

**Rationale**: 官方文档明确支持语法高亮、行号、折叠、诊断、只读、百万行虚拟化；无需自研编辑器。`ui/editor` 只布局可见行，满足 SC-003。

**Alternatives**:
- `ui.TextInput` 多行：无行号/诊断/折叠，3000 行会卡。
- `ui.CodeEditor`（若存在）：功能更弱，仍是同一包族；以 `editor` 为准。

**Open point**: YAML 高亮语言是否内置。若 `LanguageFor("yaml")` 返回 nil，则用 `editor.NewLanguage` 注册一个基于 `gopkg.in/yaml.v3` 词法的最小 tokenizer；该工作计入 Phase F，不阻塞其他阶段。

---

## R10. 图标缓存与安全

**Decision**:
- 支持本地文件与 http(s) URL；下载经订阅的代理选项，10s 超时，1MiB 上限
- 内容 sniff：`image.DecodeConfig` 仅接受 png/jpeg/webp；不接受 SVG（避免 XML 外部实体与渲染差异）
- 文件名固定 `<uid>.<ext>`；写入前 `filepath.Clean` 并校验前缀在 `icons/` 下；拒绝 `..`、绝对路径、空名
- 替换时先写新文件再删旧扩展名文件；失败保留旧图标
- UI 用 `ui.DecodeImage(bytes)` 解码，`Shell` 按 `uid+hash` 缓存；加载失败回退内置图标

**Rationale**: PF-15 要求缓存与路径穿越校验；限制位图格式降低攻击面；解码一次避免每帧开销。

**Alternatives**:
- 允许 SVG：需完整 XML 解析与脚本禁用，收益低。
- 每次从磁盘读：视图 I/O，违反原则 II。

---

## R11. 写入顺序、并发与崩溃恢复

**Decision**:
- `App.writeMu sync.Mutex` 保护 profiles.yaml / 正文 / merge/script / runtime 的全部写序列
- 更新正文：写临时正文 → 校验 → rename 正文 → 更新索引（`Updated`/`ETag`/`LastError`）
- 保存编辑：校验 → 管道 → 内核 apply 成功 → 写正文 → 若当前项则写 runtime；失败不落盘
- 切换：读正文 → 管道 → 校验 → 内核 apply → 写 `current` → 写 runtime
- 启动：读索引 → 校验 current 正文存在 → 管道/内核；`current` 指向缺失正文时清空并提示
- 所有路径经 `store.WriteFileAtomic`

**Rationale**: 原则 IV 与 FR-040/041；先正文后索引保证索引永不指向半截文件；内核成功后才写 current 保证「显示生效 = 实际生效」。

**Alternatives**:
- 先写索引再启动内核：失败时索引指向不可用配置。
- 每步独立锁：并发更新/切换可能交叉。

---

## R12. 运行时配置产物

**Decision**: 管道成功后把**同一份 bytes**：
1. 原子写 `<data>/clash-verge.yaml`
2. 传给 `kernel.Apply/Start`
3. 存入 `Snapshot.Runtime{Text, GeneratedAt, Hash, Discarded}`

查看对话框显示 `Text`；复制按钮复制全文。`clash-verge-check.yaml` 本切片不生成（无独立校验进程）。

**Rationale**: FR-033 要求「与内核实际收到的一致」，用同一 bytes + sha256 可测试；也便于排障与迁移。

**Alternatives**:
- 内核启动时重新生成：无法保证一致。
- 查看时现算：可能因后续编辑/切换而变化，且视图做重计算。

---

## R13. 测试与可注入点

**Decision**:
- 时钟：`App.now func() time.Time`，调度器 `tick <-chan time.Time` 由测试注入
- 网络：`profile.Fetcher.Client` 可注入 `httptest.Server`；所有测试禁止真实外网
- 内核：`kernelEngine`/`kernelClient` 已是接口；测试用记录 bytes 的 fake
- 脚本：行为测试用 in-process goja；沙箱边界用 `TestHelperProcess` 启动子进程
- 编辑器：`ui.NewTester` + 直接构造 `editor.State`；大文件基准用 `testing.B`
- 管道：golden 文件放 `internal/enhance/testdata/`，`-update` flag 生成

**Rationale**: 001 已建立同样的可注入模式；避免 flake 与真实网络依赖。

---

## R14. 依赖、工具链与许可

**Decision**:
- 新增 `github.com/dop251/goja`（MIT），版本在 `go.mod` 固定；`go.sum` 提交
- 当前环境 `proxy.golang.org` 超时，先执行 `GOPROXY=https://goproxy.cn,direct go mod download github.com/dop251/goja@latest`，记录实际版本；CI 使用同一 `GOPROXY` 或预热缓存
- 新建 `THIRD_PARTY_NOTICES.md`（仓库当前缺失）：登记 mygo（MIT）、mihomo（GPL-3.0）、yaml.v3（Apache-2.0/MIT）、goja（MIT）及传递依赖
- 新增 ADR `docs/adr/0002-config-pipeline-and-script-sandbox.md`：记录管道归属与子进程沙箱
- `docs/02` §4 的 `internal/enhance` 已规划，不需新顶层目录；`docs/02` §5.4 补充「脚本子进程」说明

**Rationale**: 原则「依赖许可证必须兼容」「新增依赖必须登记」；当前仓库缺 notices，顺带补齐。

**Alternatives**:
- 不加 goja、把 Script 延后：不满足 PF-07，且 M2 明确包含覆写。
- 用 cgo 的 QuickJS：违背无 cgo。

---

## 未决项（不阻塞计划）

| 项 | 处理 |
|---|---|
| `ui/editor` 是否内置 YAML 高亮 | Phase F 首任务验证；无则注册最小 YAML tokenizer |
| Windows 子进程内存限制行为 | 用 `debug.SetMemoryLimit` + 结果大小上限双保险；CI 只跑行为测试，真机验收在 quickstart |
| 上游脚本边界语义（`config` 为对象还是字符串） | 以上游示例脚本为准做 golden；在 ADR 记录兼容范围 |
| 订阅 `expire` 单位（秒 vs 毫秒） | 按 `subscription-userinfo` 规范为 Unix 秒；异常值忽略并降级 |

以上均有明确默认处理，不需要新增待澄清项。
