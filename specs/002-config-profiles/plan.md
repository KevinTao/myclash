# Implementation Plan: 配置与订阅管理（配置页 + 编辑 + 覆写 + 更新）

**Branch**: `main`（主干开发） | **Date**: 2026-11-12 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/002-config-profiles/spec.md`

**范围约定**：本计划把 spec 的 43 条功能需求全部规划到可执行粒度（不同于 001 只细化阶段 A）。交付后配置页从占位变为可用，并完成 001 未落地的「配置管道 → 运行时配置」链路。可视化规则/代理/策略组编辑器（PF-08～10）与二维码（PF-11）明确不在本计划内。

## Summary

在 001 的「单配置 + 内核 + 系统代理 + 托盘」之上，补齐 Clash Verge 的核心维护能力：多配置列表与切换、订阅字段与定时更新、YAML 编辑、全局/配置级 Merge 与 Script 覆写、运行时配置查看与结果通知。

技术路线：沿用 `docs/02` v0.2——`yaml.Node` 全链路保真、13 阶段配置管道、goja 脚本沙箱、`ui/editor` 原生编辑器、状态即视图。新增 `internal/enhance` 包承载管道（该包已在 `docs/02` §4 规划），把 001 中临时的 `PrepareRuntimeConfig` 迁移进来；脚本在**短生命周期子进程**中执行，以满足 3 秒超时与 128MB 内存上限（goja 无进程内内存配额 API，见 [research.md](./research.md) R2）。

## Technical Context

**Language/Version**: Go 1.27.3（`go.mod` 固定；纯 Go，`CGO_ENABLED=0`）

**Primary Dependencies**:
- `github.com/egoist/mygo` v0.8.3（UI；含 `ui/editor` 代码编辑器、`ui.Toast`、`ui.Switch`、`ui.Select`）
- `github.com/metacubex/mihomo` v1.19.33（内核；`executor.ParseWithBytes` 做配置校验）
- `gopkg.in/yaml.v3` v3.0.1（`yaml.Node` 保真）
- `github.com/dop251/goja`（新增；脚本执行，MIT）
- 标准库 `net/http`、`crypto/tls`、`os/exec`、`image`（图标解码）

**Storage**: 本地文件，沿用 Clash Verge 布局：
- `profiles.yaml`：`current` + `items[]`（扩展 `desc`/`option`/`extra`/`home`/`icon`/`editable`/`last_failed_at`）
- `profiles/<uid>.yaml`、`profiles/<uid>-merge.yaml`、`profiles/<uid>.js`
- `merge.yaml`、`script.js`（全局覆写）
- `clash-verge.yaml`（本切片起真正落盘，供运行时查看与内核启动）
- `icons/<uid>.<ext>`（图标缓存）
- 全部经 `internal/config/store` 原子写（临时文件 → fsync → rename → `.bak`）

**Testing**: 标准库 `testing` + `ui.NewTester`；`httptest` 假订阅服务；`t.TempDir()` 数据目录；可注入时钟与调度器（禁止真实 sleep）；goja 沙箱用 `os.Args[0]` 子进程助手；`go test -race`；YAML 管道用 golden 文件。

**Target Platform**: macOS 12+、Windows 10 1809+、Linux x64/arm64（GTK3）；无 WebView、无 cgo。

**Project Type**: 桌面应用（单二进制、单进程；脚本沙箱为同一二进制的隐藏子命令）

**Performance Goals**:
- 配置页在 50 份配置、单份 3000 行时滚动 ≥ 55fps（SC-003）
- 切换生效 ≤ 1s，界面反馈 ≤ 200ms（SC-002）
- 3000 行文件打开 ≤ 1s、保存/格式化 ≤ 2s（SC-003）
- 管道单次执行（无脚本）≤ 150ms，含脚本 ≤ 3.5s（脚本上限 3s）
- 自动更新到期后 1 小时内触发率 ≥ 95%（SC-005）

**Constraints**:
- 无 cgo；不引入 Web 前端构建链；Go 1.27.3
- 数据布局与 `profiles.yaml`/`merge.yaml`/`script.js` 兼容；未知字段保留
- 单实例；退出清理；系统代理不因配置页操作中断
- 脚本无文件/网络/进程能力；3s 超时、128MB 内存上限
- 整体 GPL-3.0；新增依赖登记 `THIRD_PARTY_NOTICES.md`

**Scale/Scope**: 43 FR / 11 SC / 6 用户故事；典型 3～20 份配置、单份 500～3000 行、策略组 30 个；不含 TUN、连接/规则/日志页。

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 判定 | 依据 / 落实方式 |
|---|---|---|
| I. 单进程、纯 Go、无 WebView | ✅ PASS | UI 全部用 `mygo/ui`（含 `ui/editor`）；脚本子进程仍是同一 Go 二进制的隐藏子命令，不是浏览器/JS UI；`CGO_ENABLED=0` 三平台构建 |
| II. 状态即真相，界面是状态的函数 | ✅ PASS | 配置列表、更新状态、运行时配置、通知全部进 `Snapshot`；编辑器缓冲属于「未提交的用户输入」，由 `Shell` 持有，保存/校验/格式化经 app 用例；视图不做 I/O |
| III. 错误必须分类、可恢复、可解释 | ✅ PASS | 新增 `errs.KindScript`/`KindConflict`；管道错误带阶段与行号；更新失败保留旧正文；所有失败有重试入口 |
| IV. 用户数据不可损坏，兼容不可破坏 | ✅ PASS | 全部落盘经 `store` 原子写；先写正文后改索引；`profiles.yaml` 字段只增不改；`yaml.Node` 保留注释与未知键；升级时对 001 数据做默认值归一 |
| V. 安全默认、隐私默认 | ✅ PASS | 脚本子进程无文件/网络 API，内存/时间硬限；图标仅接受 png/jpeg/webp 并做路径穿越校验；订阅 URL 仅 http(s)；日志不打印 URL 凭据 |
| VI. 可测量的质量门禁 | ✅ PASS | SC-002/003/005 有基准测试与可注入时钟；管道 golden 测试；编辑器 3000 行基准；三平台构建与 lint/checkdoc 不变 |

**结论**：无原则违规。两处需要 `Complexity Tracking` 声明的设计取舍：脚本子进程沙箱、新增 `internal/enhance` 包（`docs/02` §4 已规划，补 ADR-0002）。

## Project Structure

### Documentation (this feature)

```text
specs/002-config-profiles/
├── plan.md              # 本文件
├── research.md          # Phase 0：12 项技术决策与备选
├── data-model.md        # Phase 1：字段、状态机、文件布局
├── quickstart.md        # Phase 1：可执行的验收指南
├── checklists/
│   └── requirements.md  # 规格质量检查表（已通过）
├── contracts/           # 不适用：无外部 API/CLI 契约（见下）
└── tasks.md             # Phase 2 输出（/speckit-tasks 生成）
```

> **contracts/ 说明**：本 feature 是桌面应用内部能力，不暴露 HTTP/CLI/库 API。对外「契约」是磁盘文件格式与 UI 行为，已写入 `data-model.md`；因此不生成 `contracts/`。

### Source Code (repository root)

```text
myclash/
├── main.go                          # 增加脚本沙箱子命令、退出前未保存拦截、调度器启停
├── go.mod / go.sum                  # 新增 goja
├── locales/{en,zh-Hans}.json        # 新增配置页/对话框文案（生成 catalog_gen.go）
├── internal/
│   ├── app/
│   │   ├── snapshot.go              # 扩展 Profiles/Editor/Overrides/Runtime/Notices
│   │   ├── snapshot_profiles.go     # 新增：ProfilesVM、ProfileRow、EditorVM、Notice
│   │   ├── usecase_profiles.go      # 新增：列表/切换/排序/删除/新建/重命名
│   │   ├── usecase_profile_edit.go  # 新增：字段保存、正文保存、格式化、解锁
│   │   ├── usecase_profile_update.go# 新增：单条/全部更新、调度入口
│   │   ├── usecase_overrides.go     # 新增：全局/配置级 merge+script 读写
│   │   ├── usecase_runtime.go       # 新增：运行时配置生成与查看
│   │   ├── scheduler.go             # 新增：自动更新 ticker、single-flight、启动补更新
│   │   ├── importer.go              # 重构：多配置、重复 URL、仅添加
│   │   ├── engine.go                # PrepareRuntimeConfig 迁往 enhance；应用运行配置
│   │   └── lifecycle.go             # 停止调度器、等待在途写入
│   ├── config/profiles/
│   │   ├── model.go                 # Item/Index 扩展、Normalize、Move/RemoveMany
│   │   ├── option.go                # 新增：订阅字段与校验
│   │   ├── files.go                 # 新增：正文/merge/script/图标路径
│   │   └── migrate.go               # 新增：001 数据归一
│   ├── profile/
│   │   ├── fetch.go                 # 扩展：UA/超时/代理/证书/条件请求
│   │   ├── meta.go                  # 新增：subscription-userinfo、主页解析
│   │   ├── update.go                # 新增：拉取→校验→原子替换→索引更新
│   │   └── icon.go                  # 新增：本地/远程图标缓存与安全校验
│   ├── enhance/
│   │   ├── pipeline.go              # 新增：阶段编排、Input/Output、错误定位
│   │   ├── stage_defaults.go        # 新增：端口/控制器/geox/TUN 关闭等默认
│   │   ├── stage_override.go        # 新增：merge 与 authoritative 回填
│   │   ├── stage_normalize.go       # 新增：bind-address、空组清理、排序
│   │   ├── script.go                # 新增：父进程脚本调用与错误映射
│   │   ├── sandbox.go               # 新增：子进程入口、goja、内存/超时
│   │   ├── validate.go              # 新增：executor.ParseWithBytes 预校验
│   │   └── discard.go               # 新增：权威字段差异与丢弃键
│   └── ui/
│       ├── router.go                # /profiles 去掉 Planned
│       ├── shell.go                 # 挂载页面、对话框、Toast、关闭拦截
│       ├── page_profiles.go         # 新增：配置页
│       ├── dialog/profile_form.go   # 新增：订阅字段编辑
│       ├── dialog/profile_editor.go # 新增：YAML 编辑器（ui/editor）
│       ├── dialog/overrides.go      # 新增：Merge/Script 编辑
│       ├── dialog/runtime_config.go # 新增：运行时配置只读查看
│       ├── dialog/confirm.go        # 新增：通用确认框
│       └── widget/profile_card.go   # 新增：配置卡
├── docs/
│   ├── adr/0002-config-pipeline-and-script-sandbox.md  # 新增
│   └── 02-technical-architecture.md                     # 同步包结构与数据流
└── THIRD_PARTY_NOTICES.md           # 新增（当前缺失）：登记 goja 与现有依赖
```

**Structure Decision**: 单模块单二进制。配置管道放 `internal/enhance`（`docs/02` §4 已登记，符合 `docs/04` §2.5 的“配置管道的一个阶段 → internal/enhance/stage_<name>.go”）。订阅获取/更新/元数据放 `internal/profile`，索引与文件路径放 `internal/config/profiles`，用例与调度放 `internal/app`，页面与对话框放 `internal/ui`。不新增顶层目录，不引入 `utils.go`/`common.go`。

## 数据流

```text
profiles.yaml + profiles/<uid>.yaml
        │
        ├─ 全局 merge.yaml / script.js
        ├─ 配置级 <uid>-merge.yaml / <uid>.js
        ▼
internal/enhance.Pipeline
  1 parse(yaml.Node) → 2 defaults → 3 tun(off) → 4 dns(off)
  → 5 capture authoritative → 6 global merge → 7 global script
  → 8 profile merge → 9 profile script → 10 enforce authoritative
  → 11 normalize → 12 cleanup → 13 validate (mihomo executor.ParseWithBytes)
        ▼
clash-verge.yaml（原子写）──► kernel.Apply（同一份 bytes）
        ▼
Snapshot.Runtime（YAML 文本、丢弃键、阶段错误）
```

失败时：不写 `clash-verge.yaml`、不调用内核，保留上一版；错误含 `stage`、`line`、`kind`。

## 阶段与任务轮廓

> 详细任务由 `/speckit-tasks` 生成；这里给出依赖顺序与完成判据。

### Phase A：数据与文件层（基础，阻塞其余）

- `profiles.Item` 扩展：`Desc`、`Home`、`Icon`、`Option`（interval/UA/timeout/withProxy/selfProxy/ignoreCert/allowAutoUpdate）、`Extra`（userinfo/home）、`Editable`、`LastFailedAt`；`Index` 增加 `Move`、`RemoveMany`、`Normalize`。
- 索引写入采用 **`yaml.Node` 补丁**：按 uid 更新已知键、保留未知键与注释；不做结构体整体序列化。正文/覆写文件同样保留注释。
- 文件路径 API：`BodyPath`、`MergePath`、`ScriptPath`、`GlobalMergePath`、`GlobalScriptPath`、`IconPath`。
- 001 数据迁移：缺失字段填默认值，不重写文件；`current` 指向不存在项时清空。
- 校验：interval ≥ 1440 分钟、timeout 5～120s、URL http(s)。

**完成判据**：模型单测覆盖往返、未知字段与注释保留、顺序/删除/当前项不变量；用 001 格式样本迁移后无数据丢失。

### Phase B：配置管道与脚本沙箱（核心）

- 新建 `internal/enhance`：`Input{ProfileBody, ProfileName, GlobalMerge/Script, ProfileMerge/Script, Ports, TUNOff}`、`Output{YAML, Discarded, Stage}`。
- 13 阶段按固定顺序；`yaml.Node` 保真；merge 深合并（映射递归、序列替换）；authoritative 列表（`mixed-port`、`socks-port`、`external-controller*`、`secret`、`allow-lan`、`tun.enable`、`mode`、`log-level`、`geox-url`）在覆写后回填。
- 丢弃键：比较覆写前后 authoritative 路径，输出 `[]string`（如 `mixed-port`、`tun.enable`），去重。
- 脚本：`main(config, profileName)`；父进程经隐藏子命令 `myclash --script-sandbox` 执行；子进程 `debug.SetMemoryLimit(112<<20)`、`GOMAXPROCS(1)`、无文件/网络 API；父进程 3s `context` 超时后 `Kill`，并以 50ms 间隔读取 RSS，超过 128MiB 立即终止（三平台 `sandbox_mem_<goos>.go`，`other` 兜底退化为仅超时）。
- 校验：`executor.ParseWithBytes` 在 3s 超时内执行；失败映射 `KindInvalidConfig` 与行号。
- 迁移 `PrepareRuntimeConfig` 的默认值逻辑（端口、控制器、geox、TUN 关闭、allow-lan）到 `stage_defaults.go`；`engine.go` 改为调用 `enhance`。
- 成功后原子写 `clash-verge.yaml`，并把同一 `[]byte` 传给引擎。

**完成判据**：管道 golden 测试覆盖「无覆写 / 全局 merge / 全局 script / 配置 merge / 配置 script / 顺序 / 权威回填 / 丢弃键 / 脚本超时 / 脚本 OOM / YAML 语法错误 / 内核拒绝」；单次无脚本 ≤150ms（基准）。

### Phase C：订阅获取、更新与调度

- `profile.Fetcher` 增加 `Options{URL, UA, Timeout, UseSystemProxy, UseKernelProxy, IgnoreCert, ETag, LastModified}`，返回 `Result{Body, NotModified, Meta, ETag, LastModified}`。
- 代理出口：系统代理读 `sysproxy.Current`，内核代理固定 `http://127.0.0.1:<mixedPort>`；两者都失败时明确报错。
- `subscription-userinfo` 解析：`upload/download/total/expire` → `Extra`；`profile-web-page-url` → `Home`；缺失不报错。
- `profile.Update`：拉取 → `enhance` 校验 → 写正文 → 更新 `Updated/ETag/Extra`；失败只写 `LastError/LastFailedAt`，正文不动。
- `app.Scheduler`：30s ticker + `wake` channel；到期项按 `Updated + interval` 计算；same-UID single-flight；手动更新成功重置下次；启动 5s 后补一次过期项；`Editable` 项跳过并标状态。
- 暂停/恢复：解锁编辑置 `Editable=true`；保存或重新锁定置 false 并恢复计划。

**完成判据**：用 httptest + 假时钟验证到期触发、失败重试一次、手动重置、全部更新汇总、暂停期间不发请求、启动补更新；所有网络测试不依赖墙钟。

### Phase D：应用用例与快照

- `Snapshot.Profiles`：列表行（名称/来源/状态/更新时间/下次更新/错误/用量/图标/是否当前）、当前项、筛选/选择、忙碌集合。
- `EditorVM`：打开项、只读、可解锁、诊断、保存结果；`OverridesVM`：全局/配置级启用状态与内容摘要；`RuntimeVM`：是否可查看、字节数、生成时间；`Notices`：成功/失败/丢弃键。
- 用例：`Activate`、`Delete`、`DeleteMany`、`Reorder`、`UpdateOption`、`SaveBody`、`Format`、`SetEditable`、`SaveOverride`、`ViewRuntime`、`OpenHome`。
- 所有写操作经 `writeMu` 串行；删除当前项后自动切相邻项；列表空时停内核/系统代理状态复位。
- 导入重构：URL/剪贴板/文件；重复 URL 提示；「仅添加」；名称默认规则。

**完成判据**：app 层单测覆盖切换失败保留、删除当前项回退、并发保存/更新串行、空列表状态；`ui.Tester` 可读到完整 ProfilesVM。

### Phase E：配置页 UI

- `page_profiles.go`：顶部动作（导入/新建/全部更新/刷新）、`ui.List` + `ListState.Selection`/`Reorder`、配置卡（图标、名称、来源、状态徽标、更新时间、下次更新、用量/到期、错误行）。
- 右键 `ContextMenu`：切换、编辑字段、编辑 YAML、Merge/Script、更新、打开主页、设图标、删除。
- 空态：无配置 / 全部失败 / 内核未就绪三种文案与动作；删除确认框（含当前项影响）；批量删除。
- 导入对话框扩展：URL、从剪贴板粘贴、本地文件、「仅添加」；重复 URL 二选一。
- 字段编辑对话框：名称/描述/URL/UA/超时/间隔/两个代理开关/忽略证书/自动更新/图标。
- i18n 中英文案；深浅色走现有 palette。

**完成判据**：视图测试覆盖空态、列表、切换、右键动作、删除确认、字段校验、导入重复；键盘可达（Tab/Enter/Esc）。

### Phase F：编辑器、覆写与运行时查看

- `dialog/profile_editor.go`：`ui/editor.State` + `Buffer`；语法高亮（YAML）、行号、诊断（`SetDiagnostics`）、保存/格式化/解锁/关闭；工具栏显示只读原因与暂停更新提示。
- 未保存拦截：切换配置/离开页面/关闭窗口/退出应用时 `AlertDialog` 保存/放弃/取消；取消保持编辑状态。
- 格式化：`yaml.Node` 解码再编码，保留注释、键序、未知字段；失败保留原文。
- `dialog/overrides.go`：Tabs（全局/当前配置）× Merge/Script 两个编辑器 + 启用开关 + 保存；错误显示阶段与行。
- `dialog/runtime_config.go`：只读 `ui/editor`，复制按钮；内容来自 `Snapshot.Runtime`。
- 保存正文：校验 → 管道 → 内核 → 原子写；失败不落盘。

**完成判据**：3000 行文件打开 ≤1s、输入 55fps（基准）；未保存拦截四路径；语法错误定位行；远程只读/解锁；运行时内容与内核实际 bytes 哈希一致。

### Phase G：图标、用量与主页

- `profile/icon.go`：本地复制或远程下载（经代理选项），限制 1MB，sniff `image/png|jpeg|webp`，文件名 `<uid>.<ext>`，拒绝 `..`/绝对路径/非图片；替换时删除旧文件。
- UI：列表图标（`ui.Image` 缓存）、加载失败回默认图标。
- 用量：`used = upload+download`、`total`、`expire` 格式化；缺失显示「—」；到期前 3 天提示一次（本切片只展示，不弹窗）。
- 打开主页：`mygo` 系统浏览器 API；无主页时隐藏入口。

**完成判据**：本地/远程图标、替换清理、路径穿越拒绝、缺失降级；下载失败不影响列表。

### Phase H：门禁、文档与验收

- `THIRD_PARTY_NOTICES.md` 登记 goja（MIT）与现有依赖；`docs/adr/0002-...` 记录管道与沙箱决策。
- 同步 `docs/02` §4/§5.4 与 README 的「下一步」。
- 全量门禁：`gofmt -l .`、`go vet`、`golangci-lint`、`checkdoc`、`go test ./...`、`go test -race ./internal/...`、三平台 `CGO_ENABLED=0` 构建、`go tool mygo generate && git diff --exit-code locales/`。
- 人工验收按 `quickstart.md` 执行，结果回写 `acceptance-us1.md` 同级的新文件 `acceptance-config.md`。

**完成判据**：quickstart 全部场景通过；性能基准记录在 plan 的验收表。发布体积实测 macOS 63.1MiB、Linux 68.5MiB，超过 60MiB，已作为既有偏差单独跟踪。

## 测试策略

| 层 | 范围 | 方式 |
|---|---|---|
| 单元 | profiles 模型、option 校验、路径、迁移 | `t.TempDir()`、表驱动 |
| 单元 | 管道每阶段、丢弃键、错误定位 | golden YAML、`yaml.Node` 断言 |
| 单元 | 脚本沙箱 | 子进程助手（`TestHelperProcess`），超时/内存/语法错误 |
| 单元 | 更新与调度 | `httptest`、可注入 `now`/`tick`，无真实等待 |
| 集成 | 切换→管道→内核 bytes→快照 | 假 engine 记录收到的 bytes |
| 视图 | 配置页、对话框、编辑器拦截 | `ui.NewTester` + 假 App |
| 基准 | 3000 行编辑、50 份列表、管道吞吐 | `testing.B`，门槛写入 plan |

## 关键接口（内部）

```go
// internal/enhance
type Input struct {
    ProfileName string
    Body        []byte
    GlobalMerge, GlobalScript   []byte
    ProfileMerge, ProfileScript []byte
    MixedPort int
    TUNEnabled bool
}
type Output struct {
    YAML      []byte
    Discarded []string
    Stage     string
    Line      int
}
func Run(ctx context.Context, in Input) (Output, error)

// internal/profile
type UpdateResult struct {
    Changed bool
    ETag, LastModified string
    Meta map[string]string
    Body []byte
}
func (f *Fetcher) FetchWith(ctx context.Context, opt Options) (UpdateResult, error)

// internal/app（供 UI 调用）
func (a *App) ActivateProfile(uid string) error
func (a *App) DeleteProfiles(uids []string) error
func (a *App) ReorderProfiles(from, to int) error
func (a *App) SaveProfileOption(uid string, opt profiles.Option) error
func (a *App) SaveProfileBody(uid, text string) error
func (a *App) SetProfileEditable(uid string, editable bool) error
func (a *App) UpdateProfile(uid string) error
func (a *App) UpdateAllProfiles()
func (a *App) RuntimeConfig() []byte
```

## 验收门禁

- [x] `gofmt -l .` 无输出
- [x] `go vet ./...` 与 `go vet -tags mygo_noinspector ./...` 通过
- [x] `golangci-lint run ./...` 0 issues
- [x] `go run ./tools/checkdoc -root .` 退出码 0
- [x] `go test ./...` 与 `go test -race ./internal/...` 通过
- [x] `CGO_ENABLED=0 GOOS=linux|windows go build ./...` 通过
- [x] `go tool mygo generate && git diff --exit-code locales/` 通过
- [ ] 发布体积 ≤ 60MB（实测 macOS 63.1MiB、Linux 68.5MiB；基线 `ca27bc8` 同参数构建 63.0MiB，属既有偏差）
- [x] quickstart 场景 1～8 全通过（见 [acceptance-config.md](./acceptance-config.md)；含 3000 行编辑与并发用例）
- [x] 001 数据目录直接启动后配置、节点选择、设置不丢（由迁移/未知字段用例覆盖）
- [x] 运行时配置与内核实际 bytes 哈希一致（由 `TestStartKernel_PublishesGroupsAndRows` 与保存正文用例断言）

### 2026-11-12 实测

| 项 | 目标 | 实测 | 结论 |
|---|---|---|---|
| 无脚本管道 | ≤150ms | 0.36ms/次 | ✅ |
| 3000 行编辑器打开 | ≤1s | 5.9ms | ✅ |
| 3000 行输入 | ≥55fps | 2.4ms/帧 | ✅ |
| 50 份列表 | ≥55fps | 2.9ms/帧 | ✅ |
| 发布体积（macOS arm64） | ≤60MiB | 63.1MiB | ❌ 既有偏差 |
| 发布体积（Linux amd64） | ≤60MiB | 68.5MiB | ❌ 既有偏差 |

> 发布参数：`-trimpath -tags mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1"`。

## 风险与缓解

| 风险 | 影响 | 缓解 |
|---|---|---|
| goja 未缓存、代理不可达（当前 `proxy.golang.org` 超时） | 阻塞编译 | 先 `GOPROXY=https://goproxy.cn,direct go mod download github.com/dop251/goja`，锁定 `go.sum`；CI 缓存 |
| 脚本子进程在 Windows 被杀软拦截 | 覆写不可用 | 子命令由本进程拉起、无网络、无文件；失败降级为「脚本未执行」并给出可读提示；保留 in-process 回退开关（仅测试） |
| `yaml.Node` 合并破坏注释/锚点 | 数据损坏 | 只修改目标键节点；golden + fuzz；格式化前后语义 diff |
| 管道 + 校验耗时超预算 | 切换卡顿 | 后台执行；300ms 防抖；无脚本路径基准 ≤150ms；校验超时 3s |
| 3000 行编辑器卡顿 | 体验不达标 | `ui/editor` 只布局可见行；基准 + 200ms 输入预算；关闭折行默认 |
| 自动更新与手动更新竞态 | 重复请求/覆盖 | same-UID single-flight + `writeMu`；手动成功重置计划；测试注入并发 |
| 001 旧 `profiles.yaml` 字段缺失 | 启动崩溃 | `Normalize` 默认值；迁移测试样本 |
| 图标远程下载 SSRF/大文件 | 安全/内存 | 仅 http(s)、1MB 上限、超时 10s、私网地址拒绝、内容 sniff |
| goja 语义与上游脚本差异 | 覆写结果不一致 | 兼容 `main(config, profileName)`；用上游示例脚本做 golden；文档列明限制 |

## Complexity Tracking

| 取舍 | 为什么非它不可 | 更简单的替代为何不够 |
|---|---|---|
| 新增 `internal/enhance` 包 | 管道 13 阶段、脚本、权威字段是独立领域；`docs/02` §4 已规划 | 放进 `app` 会让 `app` 超过 500 行且无法单测各阶段 |
| 脚本在短生命周期子进程执行 | goja 无线程内内存配额；spec 要求 128MB 硬上限与 3s 超时 | 纯 in-process 只能超时中断，无法阻止大对象分配；`debug.SetMemoryLimit` 是进程级软限，会影响 UI/内核 |
| 新增 goja 依赖 | docs/02 与上游 Clash Verge 脚本语义要求 JS；无纯 Go 标准库替代 | 自研 JS 解释器成本远高于引入 MIT 依赖 |

## Phase 0 / Phase 1 产出

- [research.md](./research.md)：12 项决策（管道、脚本沙箱、存储、调度、编辑器、图标、测试等）
- [data-model.md](./data-model.md)：字段表、状态机、文件布局、迁移规则
- [quickstart.md](./quickstart.md)：环境准备、自动化命令、8 个验收场景

**下一步**：`/speckit-tasks` 按 Phase A～H 生成可执行任务（单人约 3.5 周净开发量）。
