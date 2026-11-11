# Quickstart：创建、运行与验收项目骨架

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Data model**: [data-model.md](./data-model.md)

本指南覆盖**阶段 A（项目创建与初始化）**：从空仓库到「能跑、能测、能被 CI 卡住」的骨架。它同时是阶段 A 的验收脚本——按顺序执行即可判断阶段是否完成。

---

## 0. 前置条件

| 项 | 要求 | 检查命令 |
|---|---|---|
| Go | **1.27.3**（低于此版本无法编译 mygo） | `go version` |
| 操作系统 | macOS 12+ / Windows 10 1809+ / Linux（GTK3，托盘需 `libayatana-appindicator3`） | `uname -s` |
| Git | 任意近期版本，且已启用仓库钩子 | `git config core.hooksPath` |
| 网络 | 首次拉取依赖与工具链需要 | — |
| Node/Bun | **不需要**（原生 UI 无前端构建链） | — |

> **本机 Go 版本必须 ≥ 1.27.3**，否则 `go.mod` 直接报错无法继续。

### 安装 Go 1.27.3（三选一）

**方式 1（推荐）：mise 按项目固定版本**

仓库根已有 `.mise.toml`（`go = "1.27.3"`）。若已安装并激活 mise：

```bash
mise install      # 首次安装 1.27.3
mise current      # 应显示 go 1.27.3
go version        # 应显示 go1.27.3 darwin/arm64
```

未激活 mise 时，可用 `mise exec -- go version` 或把 `eval "$(mise activate zsh)"` 加入 shell 配置。
好处：版本随仓库走，切换项目不互相污染。

**方式 2（零安装）：依赖 Go 的工具链自动切换**

`go.mod` 写 `go 1.27.3` 后，Go ≥1.21 会自动下载并使用 go1.27.3（`GOTOOLCHAIN=auto`，默认开启）：

```bash
cd myclash
go env GOVERSION        # 首次会触发下载，之后应显示 go1.27.3
```

代价：首次构建需联网下载约 70MB，且版本记录在模块缓存中而非系统里。

**方式 3：官方版本化 SDK（不影响全局）**

```bash
go install golang.org/dl/go1.27.3@latest
go1.27.3 download       # 安装到 ~/sdk/go1.27.3
~/sdk/go1.27.3/bin/go version
```

需要显式用 `go1.27.3` 命令，或把 `~/sdk/go1.27.3/bin` 放到 `PATH` 前面。

### 不推荐：Homebrew / 官方 pkg

- `brew upgrade go` 装的是公式当前版本，不保证恰好 1.27.3；且 `/opt/homebrew/bin/go` 可能遮住 mise 的版本，导致「装了却仍用旧版」。
- 官方 `.pkg` 安装到 `/usr/local/go`，在 Apple Silicon 上通常排在 Homebrew 之后，同样会被遮住。

若已用 Homebrew 安装，先确认：

```bash
which -a go              # 看实际解析到哪一个
go env GOVERSION
```

### 校验清单

```bash
go version                      # ≥ go1.27.3
go env GOVERSION                # 在模块目录内应为目标版本
CGO_ENABLED=0 go build ./...    # 无 cgo 也能构建
```

> 若出现 `go.mod requires go >= 1.27.3 (running go 1.26.1)`，说明上述三种方式都没有生效，回到本节重新选择。

可选工具（版本由 `.mise.toml` 固定，与 CI 一致）：

```bash
mise install                    # 按 .mise.toml 装 go 1.27.3 与 golangci-lint 2.15.0
golangci-lint version           # 应显示 2.15.0
```

不用 mise 时，自行安装同版本 `golangci-lint`；**版本不一致会导致本地与 CI
的 lint 结果不同**。

---

## 1. 获取代码并启用钩子

```bash
git clone <repo> myclash && cd myclash
git config core.hooksPath .githooks
git config commit.template .gitmessage
go mod download
```

**期望**：`go mod download` 成功；`git config core.hooksPath` 输出 `.githooks`。

---

## 2. 启动应用（开发模式）

```bash
go tool mygo dev
```

**期望**：
- 打开一个窗口，标题为应用名；
- 左侧导航有 8 项：首页、代理、配置、连接、规则、日志、解锁、设置；
- 点击每一项，右侧标题随之变化；
- 未实现页面显示「尚未提供」占位，并说明预计可用版本；
- 改一行 Go 代码后保存，应用自动重建并刷新（`mygo dev` 的热重载）。

**失败排查**：

| 现象 | 原因 | 处理 |
|---|---|---|
| 导入后没有节点，代理页说「内核尚未运行」 | 内核启动失败（最常见：GeoIP 数据下载超时） | 页面会显示具体原因；确认 `geox-url` 走镜像后重试 |
| `bind: address already in use`（socket） | 上次运行被强杀，`kernel.sock` 残留 | 已自动清理；若仍出现，删掉数据目录下的 `kernel.sock` |
| 混合端口 7897 被占用 | 机器上还有另一个客户端（如 Clash Verge）在跑 | 先退出那个客户端，或在设置里改端口 |
| `go.mod requires go >= 1.27.3` | 工具链过低 | 安装 1.27.3 |
| `go: downloading go1.27.3` 卡住 | 网络或代理 | 配置 `GOPROXY`，或预先安装工具链 |
| 窗口不出现（Linux） | 无显示服务 / 缺 GTK3 | 在有桌面会话的环境运行；`sudo apt install libgtk-3-0` |
| 托盘图标缺失（Linux） | 缺 AppIndicator | `sudo apt install libayatana-appindicator3-1` |
| `mygo: command not found` | 缺 `tool` 指令 | 确认 `go.mod` 含 `tool github.com/egoist/mygo/cmd/mygo` |

---

## 3. 运行测试

```bash
go test ./...                       # 单元 + 视图
go test -race ./internal/...        # 竞态
go test ./internal/ui/... -v        # 看视图测试细节
```

**期望**：
- 全部通过；
- 视图测试**无需窗口**即可运行（`ui.NewTester` 在内存里渲染）；
- 连续运行 20 次无 flake（允许的失败只有断言失败，不能是超时）。

---

## 4. 门禁检查（与 CI 一致）

```bash
gofmt -l . | (! grep .)                        # 无输出
go vet ./...
go vet -tags mygo_noinspector ./...            # 发布形态
golangci-lint run ./...
go run ./tools/checkdoc -root ./internal
go run ./tools/checkdoc -root ./cmd
go tool mygo generate && git diff --exit-code locales/

CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 GOOS=linux   go build ./...
CGO_ENABLED=0 GOOS=windows go build ./...
```

**期望**：全部退出码 0。

**验证门禁确实有效**（各做一次，确认会红）：

1. 在任意 `internal/` 包中新增一个无注释函数 → `checkdoc` 退出码 1 并给出行号；
2. 把某个界面文案改成硬编码中文 → 自定义扫描命中；
3. 提交一条 `fix: 测试` → 钩子拒绝（退出码 1）。

---

## 5. 构建发布产物

```bash
go tool mygo build
ls -lh build/
```

**期望**：产出当前平台的安装包（macOS `.app`/`.dmg`，Windows 安装器，Linux 包）；记录二进制体积作为 `size-budget` 基线（阶段 A 目标 ≤ 60MB，骨架期预期仅 3～5MB）。

---

## 6. 验收场景（对应 spec 的需求与成功标准）

> 阶段 A 只验收「骨架可用」；带 * 的场景依赖后续阶段，这里只要求**界面能正确表达**（占位/空态），不要求功能真实可用。

| # | 场景 | 步骤 | 期望 | 对应需求 |
|---|---|---|---|---|
| V1 | 冷启动 | `go tool mygo dev` | ≤ 3 秒出现可操作窗口 | SC-002 |
| V2 | 导航完整 | 依次点击 8 个导航项 | 每项都能切换，标题正确，无崩溃 | FR-001 |
| V3 | 占位明确 | 打开「连接」页 | 显示「尚未提供」+ 预计版本，非空白 | FR-004 |
| V4 | 主题跟随 | 切换系统深/浅色 | 界面立即跟随（阶段 A 无手动切换入口） | FR-002 |
| V5 | 语言生效 | 把 `ui_state.json` 的 `language` 改为 `en` 后重启 | 界面文案变英文 | FR-003 |
| V6 | 窗口记忆 | 移动窗口后关闭再启动 | 位置尺寸恢复 | 实现细节（`StateKey`） |
| V7 | 状态持久化 | 修改设置后重启 | 设置项保持 | 1.1 AppSettings |
| V8* | 导入订阅 | 打开首页 | 显示导入引导（不要求真的能导入） | FR-005 |
| V9* | 代理页空态 | 打开代理页 | 显示「没有可用配置」+「去导入」动作 | FR-017 |
| V10* | 托盘 | 关闭主窗口 | 窗口隐藏（阶段 A 托盘菜单可为最小集） | FR-022/023 |

---

## 7. 15 分钟上手核对（新人视角）

- [ ] 装好 Go 1.27.3
- [ ] `git clone` + 钩子配置（2 分钟）
- [ ] `go mod download`（3 分钟，视网络）
- [ ] `go tool mygo dev` 看到窗口并能点导航（2 分钟）
- [ ] `go test ./...` 通过（3 分钟）
- [ ] 跑一遍 §4 的门禁命令（5 分钟）
- [ ] 读 `docs/04` §2.5 与 §8，知道「新文件放哪、视图里不能做什么」

若任一步超过预计时间 2 倍以上，视为上手体验问题，需要修文档或工具链。

---

## 8. 阶段 A 完成的判定

同时满足以下全部条件：

1. §2～§5 全部命令成功；
2. §6 的 V1～V7 通过，V8～V10 的界面表达正确；
3. §4 中「验证门禁确实有效」的三项都实测会红；
4. CI 的 10 个必需检查在 PR 上全绿；
5. `README.md` 的「15 分钟上手」被第二人（或自我复核）验证通过；
6. 新增 ADR-0001（模块路径、工具链、内核引入时机）已合并。

满足后进入阶段 B（配置与订阅）。

---

## 9. 实测基线（2026-11-11，macOS arm64 / Apple Silicon）

| 指标 | 实测 | 预算 | 结论 |
|---|---|---|---|
| 发布二进制 | 56 MB | ≤ 60 MB（NFR-03） | 通过，余量 4MB |
| 依赖模块 | 186 | — | 主要是内核 |
| 单元与视图测试 | 17 个包全部通过 | — | — |
| 竞态检测 | 14 个包全部通过 | — | — |
| 静态检查 | golangci-lint 2.15.0：0 issues | 0 | 通过 |
| 注释检查 | checkdoc：0 处 | 0 | 通过 |
| 300 节点/30 组帧耗时 | 0.32 ms/帧 | ≤ 16.7 ms（60fps） | 通过 |
| 内核启动（真实订阅，185 节点） | 5.6 s（首次含地理数据下载） | ≤ 90 s | 通过 |
| 代理页渲染 | 见 docs/design-preview/ | — | — |

仍未自动化、需人工执行的项：托盘与关窗行为（T062）、系统代理真实开关与
浏览器验证（T043）。步骤见 [acceptance-us1.md](./acceptance-us1.md)。
