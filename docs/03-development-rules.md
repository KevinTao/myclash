# MyClash 项目开发规则

| 项 | 内容 |
|---|---|
| 文档编号 | MYCLASH-RULE-001 |
| 版本 | v1.1 |
| 适用范围 | 全部代码、配置、文档、发布产物 |
| 上游依据 | `docs/01-product-requirements.md` v0.3、`docs/02-technical-architecture.md` v0.2 |
| 配套文档 | `docs/04-coding-standards.md`（代码规范）、`.specify/memory/constitution.md`（项目宪章） |

> **效力**：本文件是流程与质量门禁的唯一来源。与个人习惯冲突时以本文为准；确需例外时走 §16 的「例外流程」，不允许静默绕过。

---

## 1. 项目形态与不可协商的约束

这些是外部给定或由技术选型决定的硬约束，任何 PR 都不得违反。

| 编号 | 约束 | 说明 |
|---|---|---|
| C-1 | **纯 Go，无 cgo** | 依赖 mygo 的硬规则（`AGENTS.md:14-17`）。`CGO_ENABLED=0` 必须能构建三平台 |
| C-2 | **Go ≥ 1.27.4** | mygo v0.10.0 与 goglass 的 `go.mod` 要求；`go.mod` 固定 `go 1.27.4` |
| C-3 | **UI 必须是 mygo 原生 UI** | 不引入 WebView/HTML/CSS/JS 作为界面（需求 §2.5、OUT-08） |
| C-4 | **内核固定 mihomo，锁版本** | 版本变化视为「依赖变更」（§10），必须单独 PR + 基准数据 |
| C-5 | **整体 GPL-3.0** | 链接 mihomo 即衍生作品（需求 §8.3），不得引入不兼容许可的代码 |
| C-6 | **配置与目录格式与 Clash Verge 兼容** | 需求 DM-01～DM-04；破坏兼容属于 breaking change |
| C-7 | **不采集遥测** | 需求 NFR-10；任何上报类代码默认拒绝 |

---

## 2. 角色与决策

| 角色 | 职责 |
|---|---|
| Maintainer | 合并权、发布权、例外批准（§16） |
| Reviewer | 代码评审、性能与安全把关（§6） |
| Contributor | 提交符合本规则的 PR |

**决策记录**：涉及架构、依赖、协议、数据格式的决策，必须新增一条 ADR（`docs/adr/NNNN-title.md`，模板见 §15），并在 PR 描述中链接。ADR 一旦合并即视为团队决策，推翻需新 ADR。

---

## 3. 分支与版本

### 3.1 分支模型

采用**主干开发**（trunk-based），避免长期分支。

| 分支 | 用途 | 生命周期 |
|---|---|---|
| `main` | 唯一长期分支，始终可构建、可发布 | 永久 |
| `feat/<scope>-<slug>` | 新功能 | ≤ 1 周，建议 ≤ 3 天 |
| `fix/<scope>-<slug>` | 缺陷修复 | ≤ 3 天 |
| `perf/<scope>-<slug>` | 性能优化（必须带前后数据） | ≤ 1 周 |
| `chore/<slug>` | 依赖、构建、CI | ≤ 2 天 |
| `release/<version>` | 仅用于紧急修复的发布分支 | 按需，尽量不用 |

**规则**

1. 分支必须从最新 `main` 拉出，合并前必须 rebase 到最新 `main`（保持线性历史）。
2. 禁止直接向 `main` push（由分支保护强制）。
3. 一个分支只做一件事；跨模块的大改动必须拆成多个 PR（见 §6.1 规模限制）。
4. 分支超过 1 周未合并，必须主动拆分或关闭。

### 3.2 版本号

`MAJOR.MINOR.PATCH`（SemVer），并在产物中附带内核版本。

| 变更类型 | 版本位 | 例子 |
|---|---|---|
| 破坏配置兼容 / 数据目录迁移 | MAJOR | 2.0.0 |
| 新功能、新页面、新设置项 | MINOR | 1.3.0 |
| 修复、性能、文案 | PATCH | 1.3.1 |

- Tag 格式：`v<semver>`（例 `v1.3.0`）。
- 预发布：`v1.4.0-beta.1`，仅用于测试渠道（对应需求 PL-08 的渠道概念）。
- 版本只在发布 PR 中修改，禁止在功能 PR 中顺手改版本号。
- **内核版本与配置格式版本写入构建信息**，`--version` 与「关于」页都要显示。

### 3.3 发布节奏

- 每 2 周一个 MINOR（有内容时），PATCH 随修随发。
- 每次发布必须过 §7.3 的发布门禁。

---

## 4. 提交规范（强制）

> **一句话**：提交信息必须让「半年后的自己」和「从没见过这段代码的评审者」在不看 diff 的情况下，知道**改了什么、为什么改、影响谁、怎么验证**。
> 只写一行标题的提交视为不合格，CI 与本地钩子都会拒绝。

### 4.1 格式

```
<type>(<scope>): <subject>

<正文：为什么 + 怎么做 + 影响面 + 验证方式>

<footer：Refs / Fixes / BREAKING CHANGE>
```

| 部分 | 是否必填 | 要求 |
|---|---|---|
| `type` | ✅ | 见 4.2 |
| `scope` | ✅ | 见 4.3 |
| `subject` | ✅ | 8～72 个**字符**（中文按字计，不按字节），动词开头，不加句号，概括「这版做了什么」 |
| 空行 | ✅ | 标题与正文之间、正文与 footer 之间**各一个空行** |
| 正文 | ✅ 除 `docs`/`chore`/`ci` 外必填 | ≥ 3 行（≥ 80 个字符），见 4.5 |
| `Refs` | ✅ 除 `docs`/`chore`/`ci`/`build` 外必填 | 需求编号或 issue |
| `BREAKING CHANGE` | 视情况 | 破坏兼容时必须写，并给迁移说明 |

### 4.2 type

| type | 用途 | 正文必填 |
|---|---|---|
| `feat` | 新功能、新页面、新设置项 | ✅ |
| `fix` | 缺陷修复 | ✅ |
| `perf` | 性能优化（必须附数据） | ✅ |
| `refactor` | 不改变行为的结构调整 | ✅ |
| `test` | 仅测试 | 建议 |
| `docs` | 仅文档 | ❌（但需一句话说明范围） |
| `build` | 构建、打包、签名 | 建议 |
| `ci` | CI 配置 | ❌ |
| `chore` | 杂务（依赖升级、格式化） | ❌ |
| `revert` | 回滚（正文必须写回滚原因与对应 commit） | ✅ |

### 4.3 允许的 scope

`ui/shell`、`ui/home`、`ui/proxies`、`ui/profiles`、`ui/connections`、`ui/rules`、`ui/logs`、`ui/unlock`、`ui/settings`、`ui/widget`、`ui/dialog`、`core`、`config`、`enhance`、`mihomo`、`sysproxy`、`privilege`、`net`、`profile`、`backup`、`unlock`、`updater`、`i18n`、`tray`、`specs`、`build`、`ci`、`deps`、`docs`、`release`

跨多个 scope 时选**主要**的一个，次要的在正文里说明；不要写 `feat(multiple)`。

### 4.4 示例

**合格（完整提交）**

```
feat(sysproxy): 支持 Linux KDE 桌面下的代理写入

GNOME 的 gsettings 在 KDE 会话中不存在，导致「系统代理」开关点了没反应，
用户只能看到一句无权限错误，无从判断是环境问题还是权限问题（问题背景）。

改为按桌面环境探测并回退：
1. 优先 gsettings（GNOME/Unity）；
2. 其次 kwriteconfig6 + 重载 kioslaverc（KDE Plasma 5/6）；
3. 都不可用时写环境变量文件并提示用户手动 export（兜底）。

影响面：仅 Linux；macOS/Windows 路径不变。系统代理状态读取接口新增
desktopEnvironment 字段，旧配置无需迁移。用户可见变化为 KDE 下开关开始生效，
以及新增一条「已回退到环境变量」的提示文案（i18n 新增 2 个键）。

验证：
- 新增单测覆盖三种环境的命令构造（sysproxy_linux_test.go）；
- 在 Konsole + Plasma 6 下手动验证开关、守卫重设、异常退出清理；
- go test ./internal/net/sysproxy/... 与 go vet 通过。

Refs: ST-30
```

**不合格（会被钩子拒绝）**

```
fix: 修复代理开关                    ← 无 scope、无正文、无 Refs
update                               ← 无 type
feat(sysproxy): 支持 KDE。            ← 无正文、标题带句号
```

### 4.5 正文必须回答的四个问题

正文不是可选项，是**信息契约**。至少覆盖：

| 问题 | 写法 | 常见错误 |
|---|---|---|
| ① 问题/需求是什么 | 现象、触发条件、用户影响 | 「优化了一下」 |
| ② 为什么这样解决 | 方案选择与权衡，为什么不是别的做法 | 只贴 diff |
| ③ 影响面 | 哪些平台/模块/配置/用户会受影响；是否兼容 | 只字不提兼容性 |
| ④ 怎么验证 | 测了什么、怎么测、结果 | 「已测试」 |

格式建议：

```
<现象/需求，1–2 句>

<方案与权衡，可用编号列表>

<影响面：平台 / 模块 / 兼容性 / 用户可见变化>

<验证：自动化测试 + 手动验证 + 数据>
```

### 4.6 footer

| footer | 用法 | 示例 |
|---|---|---|
| `Refs:` | 关联需求编号（可多个） | `Refs: ST-30, BG-02` |
| `Fixes:` | 关闭 issue | `Fixes: #123` |
| `BREAKING CHANGE:` | 破坏兼容，必须写迁移说明 | `BREAKING CHANGE: 数据目录从 A 迁到 B，首次启动自动迁移，回退需手动复制` |

`Refs` 的编号必须存在于 `docs/01-product-requirements.md`；新增需求编号需在同一 PR 中补进需求文档。

### 4.7 模板与钩子（本地强制）

仓库提供：

| 文件 | 作用 |
|---|---|
| `.gitmessage` | 提交信息模板（含四个问题的提示与示例） |
| `.githooks/commit-msg` | 校验 type/scope/subject 长度/正文长度/Refs；不合格直接拒绝提交 |
| `.githooks/pre-commit` | `gofmt -l` 检查暂存的 Go 文件；`go vet` 与 `checkdoc`（存在 `go.mod` 时） |

**启用（每人克隆后执行一次）**

```bash
git config core.hooksPath .githooks
git config commit.template .gitmessage
```

CI 同样会校验（防止 `--no-verify` 绕过）：对 PR 的每个 commit 跑 `.githooks/commit-msg`，并检查正文长度与 `Refs`。

### 4.8 Squash 合并时的最终信息

合并到 `main` 的提交信息由 PR 标题 + 正文生成，规则同样适用：

1. 标题 = PR 标题（必须符合 `<type>(<scope>): <subject>`）。
2. 正文 = PR 描述中的「变更 / 影响面 / 验证」要点，**不要**保留 `* feat: xxx` 这类 commit 列表。
3. 必须保留 `Refs:`。
4. 禁止使用默认的 `Merge pull request #123 from ...` 作为最终提交标题。
5. 一个 PR 多个 commit 时，squash 后的正文要合并各 commit 的关键信息，而不是只取最后一个。

### 4.9 禁止

- ❌ 一行标题的 `feat`/`fix`（无正文）
- ❌ `fix bug`、`update`、`优化`、`杂项`、`wip`
- ❌ 标题里带句号、带 emoji 前缀（`✨ feat:`）
- ❌ 提交生成物、`build/`、临时文件、日志
- ❌ 提交密钥、证书私钥、真实订阅链接、真实节点信息
- ❌ `[skip ci]` 之类的跳过标记（会连带跳过发布与签名流程）
- ❌ 一个提交混入无关格式化（淹没 diff，评审无法进行）
- ❌ 用 `git commit -m "..."` 写多行时用 `\n` 拼接导致格式错乱（用编辑器或多次 `-m`）

---

## 5. 需求 → 设计 → 任务 → 代码 的可追踪链

项目用 speckit 驱动，链条必须闭合：

```
docs/01-product-requirements.md (FR 编号)
        │
        ├── specs/<nnn>-<feature>/spec.md      （speckit specify）
        ├── specs/<nnn>-<feature>/plan.md      （speckit plan）
        ├── specs/<nnn>-<feature>/tasks.md     （speckit tasks）
        └── 代码 + 测试
                │
                └── PR: Refs: <FR 编号>
```

**规则**

1. 任何 `feat/*` PR 必须在描述里引用**至少一个需求编号**（如 `Refs: ST-30, ST-30a`）。
2. 实现与需求不一致时，先改需求（PR 中同时提交需求文档修改），不要「代码即事实」。
3. 新发现的需求缺口，补进需求文档并在 PR 中标注 `Refs: <新编号>`，不允许只存在于代码注释里。
4. 每个里程碑（架构文档 §12）对应一个 `specs/` 目录，禁止创建无 spec 的功能 PR（除 `< 50 行`的修复）。

### 5.1 AI 协作的进度交接（强制）

用 AI 助手、多个会话或多次上下文切换推进同一个 feature 时，必须维护
`specs/<nnn>-<feature>/progress.md`。目的是让下一个会话**不依赖聊天历史**也
能继续，同时降低重复读取全文带来的 token 成本。

**写入时机**：每完成一个阶段/用户故事、每次提交后、每次结束会话或切换上下文
之前。只写一次不够，进度必须随任务勾选同步。

**固定内容**（按此顺序，建议 ≤150 行）：

1. 最近提交（hash + 标题）与当前分支；
2. 已完成：按模块列，标注对应任务号或范围；
3. 已验证的命令与结果（测试、lint、checkdoc、手工场景）；
4. 未完成：下一批任务号（对应 `tasks.md`）与已知阻塞；
5. 关键决策：只写结论与链接（spec/ADR），不复述需求；
6. 环境/工作区注意：需要特殊 `GOCACHE`、未提交的无关文件、依赖网络问题等；
7. 恢复方式：下一个会话先读哪些文件、从哪个任务开始。

**规则**：

- `progress.md` 是状态与证据，不是第二份 spec；不得复制 spec/plan 的正文。
- `tasks.md` 的勾选是**权威进度**；两者不一致时以 `tasks.md` 为准，并立即修正
  `progress.md`。
- 每个 story/阶段结束时，把已完成任务在 `tasks.md` 中勾选，并在同一 PR/提交里
  更新 `progress.md`；提交信息用 `docs(specs)` 或该 feature 的 type + `Refs`。
- 新会话开始实现前，必须先读 `progress.md`、`tasks.md`、`data-model.md`（如存在）；
  不得只凭聊天摘要继续。
- 不得写入密钥、订阅地址、完整日志或大段代码；只引用路径与命令。
- 会话切换不改变验收标准：`spec.md` 的 FR/SC 仍是唯一验收依据。

---

## 6. 代码评审规则

### 6.1 规模限制

| 指标 | 上限 | 超出时 |
|---|---|---|
| 变更行数（不含生成物/测试） | 400 行 | 拆分 |
| 涉及包数 | 3 个 | 拆分，或说明为何不可拆 |
| 单个 PR 的 commit 数 | 8 | 压缩或拆分 |

> 超过上限的 PR 评审质量会显著下降，这是硬性要求。重构类 PR 单独提交，不夹带功能改动。

### 6.2 评审必须检查的项

**通用**

- [ ] 是否符合需求编号描述的验收标准
- [ ] 错误路径是否有处理（不是只有 happy path）
- [ ] 是否有资源的确定性释放（文件、socket、goroutine、子进程、定时器）
- [ ] 是否有敏感信息进入日志/错误信息
- [ ] 新增的包/类型/接口（含接口方法）/函数（含未导出）/导出字段是否都有注释，且注释与行为一致
- [ ] 新文件/新类型是否放到了 `docs/04` §2.5 规定的位置，是否产生 `utils.go` 之类垃圾桶文件
- [ ] 提交信息是否回答了「问题、方案、影响面、验证」并带 `Refs`
- [ ] 是否有对应测试（§8）
- [ ] 是否引入新依赖（需要 §10 流程）
- [ ] 是否影响启动时间/内存/二进制体积（§9）

**UI 相关**

- [ ] 视图函数是否只读状态、无 I/O、无重计算
- [ ] 大列表是否使用虚拟化控件
- [ ] 颜色/字体/间距是否取自主题（没有硬编码色值）
- [ ] 文案是否走 i18n（没有硬编码中文/英文字符串）
- [ ] 图标按钮是否有可读 Label（无障碍）
- [ ] 布局是否用逻辑边（`Start/End`）而非 `Left/Right`
- [ ] 长文本是否处理溢出/换行/截断
- [ ] 空态、加载态、错误态是否齐备

**系统/提权相关**

- [ ] 外部命令是否用参数数组（无 shell 拼接）
- [ ] 提权操作的失败是否可恢复、是否有用户可见提示
- [ ] 协议是否有版本字段与超时
- [ ] 是否验证调用方身份

### 6.3 评审产出

- 必须给出明确的 `Approve` 或 `Request changes`，不接受「看起来还行」。
- 涉及 UI 的 PR 必须附**截图或录屏**（深色 + 浅色各一张；涉及 RTL 的加阿拉伯语截图）。
- 涉及性能的 PR 必须附**前后测量数据**与测量方法。
- 涉及数据格式/协议的 PR 必须附**兼容性说明**（旧数据能否读、旧客户端能否连）。

### 6.4 合并条件

- [ ] 至少 1 名 Reviewer 批准（核心模块 2 名）
- [ ] CI 全绿（§7.1）
- [ ] 无未解决的 `Request changes`
- [ ] 分支已 rebase 到最新 `main`
- [ ] 使用 Squash merge，最终提交信息符合 §4

---

## 7. 质量门禁

### 7.1 CI 必过项（每次 PR）

```bash
# 1) 格式与静态检查
gofmt -l . | (! grep .)                     # 必须无输出
go vet ./...
go vet -tags mygo_noinspector ./...         # 发布形态（关闭 Inspector）
golangci-lint run ./...                     # 配置见代码规范 §15

# 2) 跨平台编译（无 cgo）
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 GOOS=linux   go build ./...
CGO_ENABLED=0 GOOS=windows go build ./...

# 3) 测试
go test ./...                               # 单元 + 视图
go test -race ./internal/...
go test ./internal/ui/... -run Test        # 视图测试（ui.Tester）

# 4) 生成物一致性
go tool mygo generate && git diff --exit-code locales/ resources/

# 5) 注释完整性（包/类型/接口/接口方法/函数/字段/常量）
go run ./tools/checkdoc -root ./internal
go run ./tools/checkdoc -root ./cmd

# 6) 提交信息合规（防 --no-verify 绕过）
git log --format=%H origin/main..HEAD | while read -r c; do
  git log -1 --format=%B "$c" > /tmp/cm.txt
  sh .githooks/commit-msg /tmp/cm.txt || exit 1
done
```

**工具版本一致性**：Go 与 `golangci-lint` 的版本由 `.mise.toml` 固定，CI 从
同一处读取（`GO_VERSION` / `GOLANGCI_LINT_VERSION`）。升级任一方必须同时改
两处，并在 PR 中说明；否则会出现「本地过、CI 挂」或反向的假绿灯。

**额外强制检查**

| 检查 | 目的 |
|---|---|
| `go list -deps` 依赖方向 | 禁止 `ui` 反向 import `app`（见代码规范 §2.3） |
| 二进制体积对比 | 超过基线 3% 需说明（§9） |
| 硬编码文案扫描 | `grep -rn '"[^"]*[\x{4e00}-\x{9fa5}][^"]*"' internal/ui` 不允许（除测试） |
| 硬编码颜色扫描 | `ui.Hex("#` 只允许出现在 `internal/ui/theme` |

### 7.2 每日/每周

| 频率 | 内容 |
|---|---|
| 每日 | `go test -race ./...` 全量；依赖漏洞扫描（`govulncheck ./...`） |
| 每周 | 三平台冒烟（安装 → 导入订阅 → 系统代理 → 托盘 → 退出）；性能基准回归 |
| 每次发布前 | §7.3 |

### 7.3 发布门禁

- [ ] 三平台安装包可安装、可卸载、无残留（PL-13）
- [ ] 从上一版本升级成功（含配置迁移）
- [ ] 系统代理开启/关闭/异常退出清理全部通过
- [ ] TUN 在服务模式可用；服务缺失时自动降级并提示
- [ ] 断网、订阅失败、内核崩溃三种异常场景表现符合需求
- [ ] 14 种语言无截断/溢出（至少抽查 zh-Hant/ar/de）
- [ ] 更新通道签名校验通过
- [ ] CHANGELOG 与版本号正确

---

## 8. 测试规则

### 8.1 分层与要求

| 层 | 工具 | 要求 |
|---|---|---|
| 单元 | `go test` | 覆盖配置读写、管道阶段、协议编解码、sysproxy 命令构造 |
| 视图 | `ui.NewTester` | 每个页面 ≥ 3 条：正常渲染、交互、错误/空态 |
| 快照 | 渲染帧 → PNG 基线 | 主题 × 语言（含 RTL）关键页面 |
| 集成 | 真窗口（`MYGO_E2E=1`） | 托盘、热键、窗口生命周期 |
| 内核 | 起 embed 引擎 | 配置下发、节点选择、REST 状态 |
| 手工 | 三平台 | 提权、TUN、系统代理（自动化代价过高） |

### 8.2 覆盖率

- 核心业务包（`internal/config`、`internal/enhance`、`internal/mihomo`、`internal/privilege/proto`）：**≥ 80%**
- UI 包：**≥ 50%**（以视图测试计）
- 总覆盖率不得下降；下降需在 PR 中说明理由

### 8.3 测试硬规则

1. **禁止依赖墙钟时间**：不用 `time.Sleep` 等待，改为等待条件/通道（mygo 的规范见 `AGENTS.md:171-179`）；UI 用 `ui.Tester` 的时钟推进。
2. **禁止真实网络**：单测用 `httptest` 或注入的 `RoundTripper`；集成测试标记 `testing.Short()` 跳过。
3. **禁止共享可变全局状态**：测试必须可并行（`t.Parallel()` 尽量加）。
4. **禁止测试私有实现细节**：测行为，不测内部字段。
5. **失败可诊断**：断言消息必须包含实际值与期望值。
6. **回归测试必须能复现原 bug**：修复类 PR 先提交失败测试（可在同一 PR 的两个 commit 中）。

### 8.4 测试命名

```go
func TestSystemProxy_Enable_WhenNoPrivilege_ReturnsKind(t *testing.T)
//   Test<Unit>_<Method>_<Scenario>_<Expectation>
```

---

## 9. 性能与资源预算

需求 NFR-01～NFR-05 的量化指标，作为 PR 的硬门禁。

| 指标 | 预算 | 测量方式 |
|---|---|---|
| 冷启动到可交互 | ≤ 800ms | 启动埋点（首帧时间戳）|
| 内核就绪 | ≤ 2s | `Engine.Start` 到首次探测成功 |
| 主窗口空闲内存 | ≤ 60MB | 空闲 60s 后 RSS |
| 轻量模式内存 | ≤ 45MB | 销毁窗口后 RSS |
| 二进制体积 | ≤ 60MB | `ls -lh` 发布形态产物 |
| 一帧（代理页 500 节点可见 20 行） | ≤ 2ms | `ui.Tester` 帧耗时 |
| 连接表 2000 行滚动 | ≥ 55fps | 实测帧耗时 |
| 事件吞吐 | ≤ 60KB/s 稳态 | 日志/流量/连接合并后的字节数 |

**规则**

1. 触及以上任一路径的 PR 必须附测量数据（前后对比、测量命令）。
2. 二进制体积增长 > 3% 必须解释原因。
3. 禁止在视图函数里分配大对象、排序、格式化；这些在 Publisher 中预计算（架构 §5.1.3）。
4. 禁止在 `init()` 里做重活（拉网络、读大文件、建大量对象）。

---

## 10. 依赖管理

### 10.1 引入新依赖的判断顺序

1. 标准库能否满足？→ 用标准库
2. mygo 是否已提供？→ 用 mygo
3. 是否 < 500 行可自写且无维护负担？→ 自写
4. 否则才引入第三方，且必须满足：
   - 许可证与 GPL-3.0 兼容（MIT/BSD/Apache-2.0 可以； Proprietary、SSPL、部分 Apache 例外需评估）
   - 近 12 个月有维护
   - 引入后二进制增长有测量
   - 无 cgo、无 `init` 副作用、无网络默认行为
   - 在 PR 中说明「为何不自己写」

### 10.2 内核（mihomo）

- 版本在 `go.mod` 中**精确锁定**（不用 `latest`），并同时更新 `go.sum`。
- 升级内核必须单独 PR，附：
  - 版本差异说明（上游 changelog 摘要）
  - 配置兼容性验证（既有 `clash-verge.yaml` 能否加载）
  - 三平台启动冒烟结果
  - 二进制体积变化
- 禁止在运行时下载内核（除用户显式触发的内核升级流程，且必须校验摘要）。

### 10.3 网络不可达的依赖与数据

- Go 模块代理不可达时可用镜像（`GOPROXY=https://goproxy.cn,direct`），但**不得写进仓库配置**，只作为个人环境变量。
- 运行期需要下载的数据（地理数据、内核二进制）必须有镜像回退，并允许用户覆盖；不得把单一境外源写死为唯一来源（本次 GeoIP 事故即为此类）。
- 首次运行需要下载数据时，界面必须显示「正在准备」，失败时要显示原因与重试入口——不允许静默失败。

### 10.4 许可证与合规

- 仓库根 `LICENSE` 为 GPL-3.0，不得更改。
- 新增依赖必须在 `THIRD_PARTY_NOTICES.md` 登记：名称、版本、许可证、用途。
- 禁止复制来源不明或许可证不兼容的代码片段（包括从网络论坛粘贴的实现）。
- 修改上游（mihomo/Clash Verge）代码时，保留原始版权头并在文件顶部注明修改。

---

## 11. 安全与隐私规则

| 规则 | 要求 |
|---|---|
| S-1 外部命令 | 只用 `exec.CommandContext` + 参数数组；**禁止** `sh -c` 拼接用户输入 |
| S-2 路径 | 任何来自用户/订阅/配置的路径必须 `filepath.Clean` + 校验是否在允许目录内（防穿越） |
| S-3 提权 | 提权操作必须显式触发、有明确文案、失败可回退；helper 只接受白名单操作 |
| S-4 密钥 | 订阅 URL、WebDAV 密码、控制器 secret 不得进入日志、错误信息、诊断信息 |
| S-5 监听 | 只监听 `127.0.0.1`；需要局域网时由用户显式开启并提示风险 |
| S-6 脚本 | goja 沙箱：禁文件/网络/`require`，必须有超时与内存上限 |
| S-7 更新 | 必须验签；验签失败直接拒绝，不提供「仍然安装」 |
| S-8 遥测 | 无。诊断信息只在本机生成，由用户手动复制 |
| S-9 权限 | 最小权限；不需要 root 的功能不得要求 root |
| S-10 漏洞响应 | `govulncheck` 高危漏洞 7 天内修复或给出缓解说明 |

---

## 12. 发布与分发

1. **构建**：先构建提权服务二进制，再打包应用（顺序不能反，`mygo build` 会在构建时把 `resources/<goos>-<goarch>/` 合并进 App Bundle）：
   ```bash
   go run ./tools/buildhelper -all    # 5 个发布目标 → resources/<goos>-<goarch>/bin/
   go tool mygo build                 # 合并资源、签名、生成安装包
   ```
   发布形态使用 `-trimpath -tags mygo_noinspector -ldflags "-s -w"`。helper 由 CI 的 `helper-crossbuild` 作业验证；最终用户**不需要**运行 buildhelper，也不会手动启动 helper —— 安装服务后由 launchd/systemd/SCM 按 `RunAtLoad`/`enable --now`/`start=auto` 自动启动并保活。
2. **签名**：macOS 签名 + 公证；Windows 代码签名；Linux 提供 deb/rpm/安装脚本。
3. **更新清单**：由 mygo updater 生成，签名后上传；保留最近 3 个版本的增量包。
4. **CHANGELOG**：按 Keep a Changelog 格式，面向用户（不写「重构了 xxx」这种内部改动）。
5. **回滚**：任一门禁失败 → 撤回 tag、yank 更新清单、发布 PATCH 修复版。
6. **发布后**：24 小时内观察崩溃报告与首启成功率（仅本地日志统计，不采集用户数据）。

---

## 13. 文档规则

| 变更 | 必须同步 |
|---|---|
| 新增/修改功能行为 | `docs/01-product-requirements.md` 对应条目 |
| 修改包结构/协议/数据格式 | `docs/02-technical-architecture.md` + 新 ADR |
| 新增开发流程/门禁 | 本文件 |
| 阶段/会话交接 | `specs/<nnn>-<feature>/progress.md`（见 §5.1） |
| 新增代码约定 | `docs/04-coding-standards.md` |
| 用户可见变化 | `CHANGELOG.md` |
| 新增依赖 | `THIRD_PARTY_NOTICES.md` |

文档 PR 与代码 PR 可以合并提交（同一 PR 内），但**不允许只改代码不改文档**。

---

## 14. 自动化与分支保护

### 14.1 必需状态检查

`main` 分支保护要求以下检查全部通过：

```
format / vet / lint / checkdoc / commit-msg / build-macos / build-windows / build-linux /
test / test-race / view-tests / size-budget / i18n-generated
```

### 14.2 CODEOWNERS（建议）

```
/internal/privilege/  @maintainer
/internal/mihomo/     @maintainer
/internal/net/        @maintainer
/internal/enhance/    @maintainer
/docs/                @maintainer
```

---

## 15. ADR 模板

```markdown
# ADR-NNNN: <决策标题>

- 状态：提议 / 已接受 / 已废弃（被 ADR-XXXX 取代）
- 日期：YYYY-MM-DD
- 决策者：
- 关联需求：<FR 编号>

## 背景
（要解决什么问题，约束是什么）

## 决策
（做什么，一句话说清）

## 备选方案
| 方案 | 优点 | 缺点 | 为何不选 |

## 后果
（正面/负面，以及需要承担的维护成本）

## 验证方式
（怎么证明这个决策是对的）
```

---

## 16. 例外流程

任何违反本规则的做法（例如超大 PR、引入新依赖、改变数据格式）必须：

1. 在 PR 描述中单列「**例外说明**」：违反了哪条、为什么必须、影响范围、后续如何偿还；
2. 获得 Maintainer 明确批准（评论 `LGTM (exception)`）；
3. 若涉及架构/依赖/协议，同时补 ADR；
4. 例外不得累积：同类例外出现 3 次，必须修改规则本身。

---

## 17. 提交前自检清单（贴进 PR 模板）

```markdown
## 变更
- 需求编号：Refs:
- 影响模块：
- 是否涉及配置/协议/数据格式：是/否
- 是否引入新依赖：是/否（是则附许可与体积数据）

## 自检
- [ ] gofmt / go vet / golangci-lint 通过
- [ ] 三平台 CGO_ENABLED=0 构建通过
- [ ] 单元测试与视图测试通过，覆盖率未下降
- [ ] 无硬编码文案、无硬编码颜色
- [ ] 错误路径已处理，资源已释放
- [ ] 日志不含敏感信息
- [ ] 新增的包/类型/接口/函数/导出字段都有注释（`checkdoc` 通过）
- [ ] 新文件放在规范规定的位置，没有产生「垃圾桶文件」
- [ ] 提交信息含完整正文（问题/方案/影响面/验证）与 `Refs`
- [ ] 文档/CHANGELOG 已同步
- [ ] 阶段结束时已更新 `specs/<feature>/progress.md`（见 §5.1）
- [ ] UI 变更附深色/浅色截图
- [ ] 性能敏感变更附前后数据

## 风险
- 回滚方式：
- 兼容性影响：
```

---

## 18. 常见反模式的「不允许」清单

| 不允许 | 原因 | 正确做法 |
|---|---|---|
| 在视图函数里读文件/发请求 | 每帧执行，会卡死 UI | 在 Publisher/用例中做，结果放进 Snapshot |
| 在视图里 `sync.Mutex` | 视图在主线程，锁会阻塞渲染 | 状态变更走 `Window.Update` |
| goroutine 里直接改 UI 状态 | 数据竞争 | `Window.Update` / `mygo.RunOnMain` |
| 用 `time.Sleep` 等异步结果 | 慢、不稳定 | 通道/条件变量/`ui.Tester` 时钟 |
| 把用户输入拼进 shell 命令 | 命令注入 | 参数数组 + 校验 |
| 在 `main` 里写业务逻辑 | 无法测试 | 组装与逻辑分离（`main.go` 只组装） |
| 全局可变单例 | 测试互相污染 | 依赖注入，测试构造独立实例 |
| 捕获错误后只 `log` 不返回 | 静默失败 | 返回包装错误，由调用方决定 |
| 用 `panic` 处理可预期错误 | 崩溃 | 返回 `error` |
| 硬编码中文 | 无法翻译 | i18n 目录 |
| 硬编码颜色 | 主题/深色模式失效 | `c.Theme()` |
| 大 PR 夹带重构 | 评审失效 | 拆 PR |

---

*本文档由第 3 步产出；代码层面的具体写法见 `docs/04-coding-standards.md`。*
