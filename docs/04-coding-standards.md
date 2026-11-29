# MyClash 代码规范

| 项 | 内容 |
|---|---|
| 文档编号 | MYCLASH-STD-001 |
| 版本 | v1.0 |
| 适用语言 | Go 1.27.3（应用全部代码）、YAML/JSON/ARB（配置与资源） |
| 不适用 | 无前端代码（UI 为 mygo 原生 UI，见 §8） |
| 配套 | `docs/03-development-rules.md`（流程与门禁） |

> 本文件规定「怎么写」。与流程相关的（分支、评审、发布）见开发规则。冲突时：安全 > 正确 > 可读 > 风格偏好。

---

## 1. 总则

1. **显式优于隐式**：不依赖包级副作用、不依赖 `init()` 顺序、不依赖零值恰好可用（除非刻意设计）。
2. **可读性优先于聪明**：一行能看懂的循环，好过一个泛型技巧。
3. **错误必须被处理**：要么返回，要么显式 `_ =` 并注释原因。
4. **YAGNI**：不写「以后可能会用」的抽象。出现第三处重复再抽取。
5. **边界清晰**：UI 只画、app 只编排、领域包只算、系统包只碰系统。
6. **可测试性是一等公民**：需要真实网络/真实提权才能测的设计，视为设计缺陷。

---

## 2. 包与目录

### 2.1 目录职责

| 目录 | 职责 | 允许 import |
|---|---|---|
| `main.go` | 只做组装：构造 App、建窗口、装托盘、启动 | 全部 |
| `internal/app` | 用例编排、状态（Snapshot）、Publisher、生命周期 | 领域包、`internal/ui`（仅类型） |
| `internal/ui` | 视图、控件封装、主题、对话框 | `internal/app` 的状态类型（只读）、`ui`、`mygo` |
| `internal/config` | verge/profiles/runtime/dns 的模型与原子读写 | 标准库、`yaml.v3` |
| `internal/enhance` | 配置管道各阶段 | `config`、`goja`、`yaml.v3` |
| `internal/core` | 内核托管、运行状态、定时器、托盘模型、日志 | `config`、`mihomo`、`mygo` |
| `internal/mihomo` | Engine 接口、REST/WS client、embed/sidecar 实现 | `config`、`mygo` |
| `internal/net` | 系统代理、PAC、端口、守卫 | 标准库、`os/exec` |
| `internal/privilege` | helper 协议、客户端、服务端、安装器 | 标准库、`internal/errs` |
| `internal/profile` `backup` `unlock` `updater` | 各自领域 | 标准库、`internal/*` 基础包 |
| `cmd/myclash-helper` | 提权服务入口（独立二进制） | `internal/privilege/*` |

### 2.2 依赖方向（强制）

```
main → app → {config, enhance, core, mihomo, net, privilege, profile, backup, unlock, updater}
ui  → app 的 Snapshot 类型（只读）
app → ui（仅用于创建窗口时引用 ui.View，不得调用页面函数）
```

禁止：

- ❌ `internal/config` import `internal/ui` 或 `internal/app`
- ❌ `internal/ui` import `internal/mihomo`（UI 只读 Snapshot）
- ❌ `internal/net` import `internal/app`
- ❌ 任何包 import `main`

CI 用 `go list -deps` 校验：

```bash
go list -deps ./internal/config | grep -q 'internal/ui' && exit 1 || true
```

### 2.3 包命名

| 规则 | 正确 | 错误 |
|---|---|---|
| 小写、单数、简短 | `config`、`sysproxy` | `Config`、`Utils`、`Helpers` |
| 不用 `util`/`common`/`base`/`misc` | `net/ports`、`app/timefmt` | `utils`、`common` |
| 包名与目录名一致 | `internal/privilege/proto` → `package proto` | 目录 `proto` 里 `package privilege` |
| 避免与标准库重名 | `mihomoclient` | `http`、`json` |
| 不用下划线/驼峰 | `runstate` | `run_state`、`runState` |

### 2.4 文件组织

- 一个文件一个主题；文件名 `snake_case.go`：
  - 类型与核心逻辑：`manager.go`
  - 某个方法的实现：`manager_start.go`（可选）
  - 平台实现：`sysproxy_darwin.go` / `sysproxy_linux.go` / `sysproxy_windows.go` + `sysproxy_other.go`（必须提供 fallback，保证 `GOOS=js`/未知平台也能编译——mygo 自身就是这个规矩）
  - 测试：`manager_test.go`
- 文件内顺序：`package` → `import` → `const` → `var` → `type` → `func`（构造 → 方法 → 辅助）。

### 2.5 文件归属决策（新代码放哪里）

Go 没有「类文件」的概念，但**文件归属必须可预测**。新增任何声明前，先按下表定位；找不到对应行的，说明架构缺一层，先补架构文档（02）再写代码。

| 我要新增的东西 | 唯一允许的位置 | 命名 |
|---|---|---|
| 某页面的视图函数 | `internal/ui/page_<page>.go`（操作过多时拆 `page_<page>_actions.go` 等子文件保持 ≤ 500 行） | `func (s *Shell) <page>Page(...)` |
| 外壳全局分发子模块 | `internal/ui/shell_<area>.go` | `func (s *Shell) <area>(...)` |
| 页面共用的业务控件（节点行、组卡片、流量卡） | `internal/ui/widget/<name>.go` | `func <name>(c *ui.Context, vm <VM>)` |
| 对话框 / 覆盖层 | `internal/ui/dialog/<name>.go` | `func <name>Dialog(c *ui.Context, st *<Name>State)` |
| 主题、色板、尺寸 | `internal/ui/theme/<name>.go` | 只有这里允许出现 `ui.Hex(...)` |
| 图标 SVG | `internal/ui/icons/<name>.go` | `var Icon<Name> = ...` |
| 页面用的视图模型（VM） | `internal/app/snapshot_<area>.go` | `type <Area>VM struct` |
| 业务用例（切节点、装服务、观测、重启内核） | `internal/app/usecase_<area>.go`（含 `usecase_runtime.go`） | `func (a *App) <Verb><Noun>(...) error` |
| 状态推送与合并 | `internal/app/publish.go` | `func (a *App) publish<Kind>(...)` |
| 配置与界面状态模型 / 默认值 / 持久化 | `internal/config/<area>/{model,defaults,migrate,store}.go`（如 `verge`、`profiles`、`uistate`） | `type <Name> struct`、`func Default()` |
| 配置管道的一个阶段 | `internal/enhance/stage_<name>.go` | `func stage<Name>(ctx, *Input) (*yaml.Node, error)` |
| 内核 REST/WS/流式的客户端封装 | `internal/mihomo/client/<resource>.go` | `func (c *Client) <Verb><Resource>(...)` |
| 内核生命周期 / 状态机 / 结构化脱敏日志 | `internal/core/manager/*.go`、`internal/core/runstate/*.go`、`internal/core/logger/*.go` | `func (m *Manager) <Verb>(...)`、`logger.Sanitize` |
| 系统代理某平台实现 | `internal/net/sysproxy/sysproxy_<goos>.go` | 每个平台一份 + `sysproxy_other.go` |
| 提权协议一条消息 | `internal/privilege/proto/<op>.go` | `type <Op>Request struct` |
| 提权协议帧/客户端/服务端 | `internal/privilege/{proto/frame.go,client/client.go,server/*.go}` | 每个 op 一个文件；平台鉴权成对 + `_other.go` |
| 提权服务安装与状态探测 | `internal/privilege/install/{install,service,service_spec,elevate,probe}.go`（平台差异用 `runtime.GOOS` 纯函数 + `_windows/_other.go` 兜底） | `func Install/LocalInstall/Probe(...)` |
| helper 子命令入口 | `cmd/myclash-helper/main.go` | `serve` / `install` / `uninstall` / `status` |
| 服务模式内核引擎 | `internal/mihomo/sidecar/engine.go` | 实现 `app.kernelEngine` 的四方法 |
| `--core` 内核托管 | `internal/mihomo/corehost/corehost.go` | `func Run(...)`，不依赖 `app`/`ui` |
| 系统代理守卫与网络监视 | `internal/net/guard/{guard,network}.go` | `type Guard`、`type NetworkWatcher` |
| 本地 PAC HTTP 服务 | `internal/net/pac/server.go` | `type Server`，仅监听 `127.0.0.1` |
| 独立 DNS 覆写配置 | `internal/config/dns/{model,store}.go` | `type Config`、`Load`、`Save` |
| 构建辅助工具 | `tools/<tool>/main.go` + `main_test.go` | 与 `tools/preview`、`tools/checkdoc` 同构 |
| 某个外部命令的封装 | 该命令所属领域包内 `<tool>_<goos>.go` | `func run<Tool>(ctx, args...)` |
| 新语言文案 | `locales/<tag>.json`（源语言 `en`） | 扁平键，见 §12 |
| 新测试 | 与被测文件同包同目录 `_test.go` | 见 §11 |
| 内置脚本/Geo 清单/静态资源 | `resources/<kind>/` | 由 `mygo build` 打包 |

**硬性规则**

| 编号 | 规则 | 判定 |
|---|---|---|
| F-1 | **一个文件只有一个主类型**（辅助类型可同文件，但必须服务于主类型） | 评审判断；一个文件出现两个无关领域概念即违规 |
| F-2 | **禁止垃圾桶文件**：`utils.go`、`helpers.go`、`common.go`、`misc.go`、`const.go`（纯常量块除外，且必须有包注释说明归属） | 文件名黑名单检查（§15） |
| F-3 | 单文件 **≤ 500 行**；超出按职责拆分 | `wc -l` 检查 |
| F-4 | 目录深度 **≤ 4 层**（`internal/a/b/c` 为上限） | 路径检查 |
| F-5 | 新增**顶层目录**或 `internal/` 下的新子包，必须：① 更新 `docs/02` 包结构；② 提交 ADR；③ 在本表登记 | PR 检查 |
| F-6 | 平台实现必须成对存在：`_darwin.go` / `_linux.go` / `_windows.go` + `_other.go` 兜底，保证任意 `GOOS` 可编译 | CI 交叉编译 |
| F-7 | 测试文件与实现同目录同包（外部测试包 `_test` 仅用于黑盒验证公共 API） | 目录检查 |
| F-8 | 文件不得「顺手」放别处：UI 文案不进 `config`，配置逻辑不进 `ui`，系统命令不进 `app` | 依赖方向检查（§2.2）+ 评审 |

### 2.6 类型、接口与导出面

「定义清晰、不随意放置」不只是文件层面，还要求**声明的归属与可见性合理**。

| 编号 | 规则 | 说明 |
|---|---|---|
| T-1 | **接口定义在消费方** | 谁使用谁定义（Go 惯例）。`app` 需要「能启动内核的东西」就在 `app` 定义小接口，而不是把 `mihomo` 的大接口搬过来 |
| T-2 | **接口保持最小** | 1–3 个方法是常态；超过 5 个方法先怀疑抽象错了 |
| T-3 | **默认不导出** | 导出即对使用者做出承诺；只为跨包使用而导出，不为「以后可能用」 |
| T-4 | **一个包一个主类型** | 其余是辅助类型；包名应能概括主类型职责 |
| T-5 | **禁止裸基础类型表达语义** | 不用 `bool`/`string`/`int` 当参数表达模式、单位、状态；用具名类型（`Mode`、`Kind`、`Port`） |
| T-6 | **禁止 `interface{}`/`any` 出现在领域层 API** | 序列化边界除外（JSON/YAML），且必须紧跟校验 |
| T-7 | **结构体字段显式标注并发语义** | 用哪个锁保护、是否不可变，写在字段注释里 |
| T-8 | **不共享可变全局** | 包级 `var` 只允许常量化数据（模板、清单），且必须不可变 |
| T-9 | **循环依赖即设计错误** | 出现就拆包，不允许用「注册回调」绕过 |

```go
// Good：接口在消费方、最小、语义明确
package app

// Engine 是内核的最小能力集合，Manager 只需要这些。
type Engine interface {
	Start(ctx context.Context, cfg []byte) error
	Stop(ctx context.Context) error
	Mode() core.Mode
}

// Bad：把实现方的大接口整体搬运，且放在实现包里
package mihomo

type Engine interface { // ❌ 20 个方法，app 只用到 3 个
	Start(context.Context, []byte) error
	Stop(context.Context) error
	Mode() core.Mode
	Client() *client.Client
	Version(context.Context) (string, error)
	// ... 还有 15 个
}
```

### 2.7 工程化硬性要求（可自动检查）

| 编号 | 要求 | 检查方式 |
|---|---|---|
| E-1 | 每个包都有**包注释**（`doc.go` 或主文件顶部），说明职责、边界、不变量 | `checkdoc`（§13.6） |
| E-2 | 每个 `internal/` 子包至少有一个测试文件 | CI 脚本 |
| E-3 | `main.go` 只做组装，不含业务逻辑 | 评审 + 行数上限（建议 ≤ 120 行） |
| E-4 | 不提交构建产物、临时文件、`build/`、日志 | `.gitignore` + CI |
| E-5 | 不提交密钥、证书私钥、真实订阅/节点 | 提交前扫描（§11 安全规则） |
| E-6 | 生成物（`locales/*.go` 等）由工具生成且已提交，CI 校验 `git diff --exit-code` | CI |
| E-7 | 依赖方向无环、无反向 import | `go list -deps` |
| E-8 | 每个平台实现文件成对存在 | 交叉编译 |

---

## 3. Go 语言规范

### 3.1 格式

- 一律 `gofmt`（CI 用 `gofmt -l .` 检查，有输出即失败）。
- 行宽软上限 **100 字符**；超出优先换行或提前赋值，而不是压缩命名。
- 不使用 tab 以外的手工对齐。

### 3.2 import 分组

三组，组间空行：

```go
import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"go.yaml.in/yaml/v3"

	"github.com/myclash/myclash/internal/config"
	"github.com/myclash/myclash/internal/errs"
)
```

禁止别名滥用；仅在冲突或包名过长时使用，且别名要有意义（`mihomo` 不写成 `m`）。

### 3.3 命名

| 对象 | 规则 | 示例 |
|---|---|---|
| 变量 | 短而有意义，作用域越小越短 | `c`、`cfg`、`item`、`profile` |
| 布尔 | 以 `is/has/enable/can` 开头或直接用形容词 | `isReady`、`enableTun`、`unsupported` |
| 常量 | 不用 `ALL_CAPS`（除非导出且语义上确为常量） | `defaultTimeout`、`MaxRetries` |
| 错误变量 | `ErrXxx` | `ErrNotInstalled`、`ErrPortInUse` |
| 接口 | 单方法用 `-er`；多方法用能力名 | `Runner`、`Engine`、`ProxyManager` |
| 接收者 | 与类型首字母一致，1–2 字符，全文件统一 | `(m *Manager)` 不混用 `(mg *Manager)` |
| 测试 | `TestXxx_Scenario_Expectation` | 见 §11.2 |
| 首字母缩写 | 全大写或全小写，不混写 | `URL`、`ID`、`HTTPClient`；`urlPath` |

### 3.4 结构与构造

```go
// Manager 托管内核进程或进程内引擎。
type Manager struct {
	// 依赖：构造时注入，运行期不变
	cfg    *config.Store
	newEng func() (mihomo.Engine, error)

	// 状态：显式声明保护，注释说明用哪个锁
	mu   sync.RWMutex // 保护 state 与 eng
	state core.State
	eng   mihomo.Engine
}

// New 创建 Manager。deps 不可为 nil。
func New(cfg *config.Store, opts ...Option) *Manager { ... }
```

规则：

- 零值不必可用，但**必须**有明确行为（panic 带说明，或返回错误），不能用零值悄悄半工作。
- 构造函数命名 `New`（包内唯一主类型）或 `NewXxx`；不返回接口，返回具体类型。
- 可选参数用 **Option 模式**，不堆 `bool`（`New(a, true, false, 1)` 不可读）。
- 字段顺序：依赖 → 状态 → 内部缓存。

```go
type Option func(*Manager)

func WithSidecar(path string) Option { return func(m *Manager) { m.sidecar = path } }
```

### 3.5 函数

- 长度 ≤ **50 行**（`golangci-lint` 的 `funlen` 门禁）；超出就拆，拆不动说明职责不清。
- 参数 ≤ **5 个**；超出用参数结构体。
- 返回 `(T, error)` 时，`T` 不返回半成品；错误时返回零值。
- 不用 `bool` 参数控制分支（`Render(c, true)` 不可读）→ 用具名选项或两个函数。
- 早返回，减少嵌套：

```go
// Good
func (m *Manager) Start(ctx context.Context) error {
	if m.eng != nil {
		return nil
	}
	cfg, err := m.cfg.Runtime()
	if err != nil {
		return fmt.Errorf("读取运行配置: %w", err)
	}
	...
}

// Bad：三层嵌套 + 只有结尾一个 return
func (m *Manager) Start(ctx context.Context) error {
	if m.eng == nil {
		cfg, err := m.cfg.Runtime()
		if err == nil {
			...
		} else {
			return err
		}
	}
	return nil
}
```

### 3.6 常量与枚举

```go
// Mode 是内核的运行方式。
type Mode string

const (
	ModeService    Mode = "service"
	ModeSidecar    Mode = "sidecar"
	ModeNotRunning Mode = "notRunning"
)

// String 让日志与 UI 可读。
func (m Mode) String() string { return string(m) }
```

- 内部常量集中放在所属包的 `const` 块，不散落魔法数字。
- 用户可见字符串**不在常量里写死**，走 i18n（§12）。

---

## 4. 错误处理

### 4.1 基本原则

1. **包装并保留原因**：`fmt.Errorf("启动内核: %w", err)`，禁止 `fmt.Errorf("启动内核: %v", err)`。
2. **只在边界记录日志**：底层返回错误，上层决定是记录、提示还是重试。禁止每层都 `log.Error` 一遍。
3. **错误信息不含敏感数据**：URL 去掉 query、密码/secret 打码。
4. **错误信息用中文描述动作**（面向用户与排障），字段名/技术细节可英文。

### 4.2 错误分类（供 UI 映射文案）

所有「预期内的失败」带一个 `Kind`，在 UI 边界统一翻译：

```go
package errs

type Kind string

const (
	KindUnknown       Kind = "unknown"
	KindNoPrivilege   Kind = "noPrivilege"
	KindPortInUse     Kind = "portInUse"
	KindCoreNotReady  Kind = "coreNotReady"
	KindServiceAbsent Kind = "serviceAbsent"
	KindInvalidConfig Kind = "invalidConfig"
	KindNetwork       Kind = "network"
	KindTimeout       Kind = "timeout"
	KindUnsupported   Kind = "unsupported"
)

// Error 是携带分类的错误，UI 据此选择文案与操作建议。
type Error struct {
	Kind Kind
	Op   string // 失败的动作，如 "启动内核"
	Err  error
}

func (e *Error) Error() string { return e.Op + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func Wrap(kind Kind, op string, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: kind, Op: op, Err: err}
}

func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindUnknown
}
```

UI 侧只有一处映射（`internal/ui/errors.go`）：

```go
func errorText(err error) string {
	switch errs.KindOf(err) {
	case errs.KindNoPrivilege:
		return locales.ErrorNoPrivilege()
	case errs.KindPortInUse:
		return locales.ErrorPortInUse()
	...
	}
}
```

### 4.3 禁止

| 禁止 | 替代 |
|---|---|
| `panic` 处理可预期错误 | 返回 `error` |
| 忽略错误 `doSomething()` | `if err := ...; err != nil { return ... }` 或 `_ =` + 注释 |
| 用 `errors.New` 拼动态内容 | `fmt.Errorf` + `%w` |
| 在 `defer` 里吞掉 Close 错误（对写操作） | 显式处理或 `errors.Join` |
| 自定义错误用字符串比较 | `errors.Is` + 哨兵 |

```go
// 写文件：defer Close 的错误必须参与返回
func writeFile(path string, data []byte) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = f.Write(data)
	return err
}
```

### 4.4 重试与超时

- 重试只用于**幂等**操作，且有上限与退避：`1s → 2s → 4s`，最多 3 次。
- 每个外部调用必须有超时（`context.WithTimeout`）；禁止无超时的网络/进程/管道等待。
- 超时错误必须可区分（`errors.Is(err, context.DeadlineExceeded)` 或 `KindTimeout`）。

---

## 5. 并发

### 5.1 goroutine 生命周期

**每个 goroutine 都必须有明确的退出条件**，通常由 `context.Context` 驱动：

```go
// Good：可取消、可等待退出
func (a *App) watchTraffic(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if sample, err := a.mihomo.Traffic(ctx); err == nil {
				a.publishTraffic(sample)
			}
		}
	}
}
```

```go
// Bad：无法停止，退出后仍在跑，测试互相污染
go func() {
	for range time.Tick(time.Second) {
		a.publishTraffic(a.readTraffic())
	}
}()
```

规则：

- 启动 goroutine 的代码负责它退出；用 `sync.WaitGroup` 或 `errgroup.Group` 等待。
- 应用退出路径必须 cancel 全部 context，并等待它们结束（架构 §5.11）。
- 长生命周期结构体的 `Close()` 必须幂等。

### 5.2 锁

- 锁保护明确的数据，注释写清「保护什么」。
- 不在持锁期间做 I/O、调用回调、发事件——先取快照，释放锁，再处理。
- 只用 `sync.Mutex` / `sync.RWMutex`；不用 `sync.Map`（除非确有高并发读写热点，并附基准）。
- 不在结构体里嵌入 `sync.Mutex`（会泄漏 `Lock/Unlock` 到 API）。

```go
func (m *Manager) State() core.State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state // 值类型，返回副本
}
```

### 5.3 channel

- **谁创建谁关闭**；发送方关闭，接收方不关闭。
- 不在 channel 上传递可变结构体指针（跨 goroutine 共享可变状态）。
- 有缓冲的 channel 必须说明缓冲大小的理由。
- 禁止用 channel 做「全局事件总线」——事件统一走 `Publisher`（§8.3）。

### 5.4 单飞与去重

复用操作（配置重载、订阅更新）必须去重，避免并发重复执行：

```go
var g singleflight.Group // 或自研的 inflight map

func (m *Manager) Reload(ctx context.Context) error {
	_, err, _ := m.inflight.Do("reload", func() (any, error) {
		return nil, m.reloadLocked(ctx)
	})
	return err
}
```

---

## 6. 日志

- 用 `log/slog`，结构化字段，不开全局可变的默认 logger（由 `app` 注入）。
- 级别约定：

| 级别 | 用途 | 例子 |
|---|---|---|
| `Debug` | 排障细节，默认不输出 | 配置文件路径、命令参数 |
| `Info` | 生命周期与用户动作 | 内核启动、切换节点、服务安装成功 |
| `Warn` | 可恢复的异常 | 端口被占用已回退、订阅更新失败 |
| `Error` | 功能不可用 | 内核启动失败、服务不可用 |

- 字段命名用 `snake_case` 或统一小驼峰，**全仓库一致**（建议 `snake_case`：`profile_uid`、`port`、`mode`）。
- **禁止**记录：订阅 URL 的 query、WebDAV 密码、控制器 secret、完整配置文件内容。
- 日志消息用中文（排障者阅读），但不要拼接变量（用字段）：
  ```go
  // Good
  slog.Info("内核已启动", "mode", mode, "version", ver)
  // Bad
  slog.Info("内核已启动 " + mode + " " + ver)
  ```
- 高频日志（每连接/每请求）必须 `Debug` 或采样。

---

## 7. 配置与持久化

### 7.1 读取

- 用户配置文件用 `yaml.Node` 解析，**保留注释与键序**（需求 DM-01）。
- 未知键必须原样保留并写回（向前兼容）。
- 缺失字段用集中定义的默认值（`config/verge/defaults.go`），不在各处散落 `if x == nil { x = 300 }`。

### 7.2 写入（唯一入口）

所有落盘必须经 `config/store`：

```go
// WriteYAML 原子写：临时文件 → fsync → rename → 保留 .bak。
func (s *Store) WriteYAML(path string, node *yaml.Node) error {
	tmp := path + ".tmp"
	// ... 写入、fsync、Close 检查
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("替换 %s: %w", path, err)
	}
	return nil
}
```

禁止：

- ❌ 业务代码里直接 `os.WriteFile` 写配置
- ❌ 先截断再写入（崩溃即数据丢失）
- ❌ 写入前不备份（违反 DM-05）

### 7.3 数据格式变更

- 结构变更必须提供**迁移函数**（`MigrateV1ToV2`），并在启动时按版本号执行。
- 迁移必须幂等、可重入；失败时保留原文件并进入只读降级模式。
- 破坏性变更（旧版本无法读新配置）属 MAJOR，需要 ADR。

### 7.4 生成物

`locales/*.json` 生成的 Go 代码、`resources/` 下的清单等生成物：

- 由 `go tool mygo generate` 生成，**不手工编辑**。
- CI 校验 `git diff --exit-code`，忘记提交生成物即失败。

---

## 8. 原生 UI 编码规范（重点）

> 这是本项目与普通 Go 项目差异最大的部分。违反本节通常表现为「卡顿」「状态错乱」「主题错乱」「无法翻译」。

### 8.1 视图是状态的纯函数

```go
// Good：只读状态、只调用控件、无副作用
func (a *App) viewProxies(c *ui.Context) {
	s := a.snap.Proxies

	ui.Row(c).Gap(8).Children(func() {
		for _, f := range s.Filters {
			ui.Button(c, f.Label).OnClick(func() { a.setProxyFilter(f.ID) })
		}
	})

	if len(s.Groups) == 0 {
		a.emptyState(c, locales.ProxiesEmptyNoSubscription(), a.openProfilesPage)
		return
	}

	for _, g := range s.Groups {
		a.proxyGroupCard(c, g)
	}
}
```

```go
// Bad：视图里做 I/O、排序、格式化
func (a *App) viewProxies(c *ui.Context) {
	groups, _ := a.client.Proxies(context.Background()) // ❌ 每帧一次 HTTP
	sort.Slice(groups, func(i, j int) bool {            // ❌ 每帧排序
		return groups[i].Name < groups[j].Name
	})
	ui.Text(c, fmt.Sprintf("%d 个组", len(groups)))     // ❌ 每帧格式化 + 硬编码文案
}
```

**硬规则**

| 禁止在视图里 | 应该在哪里 |
|---|---|
| 网络/文件/进程/数据库 | Publisher 或后台 goroutine |
| 排序、过滤、分组、聚合 | Publisher 预计算，结果进 Snapshot |
| 时间/速率/大小的格式化 | Publisher（存格式化后的字符串 + 原始值） |
| 加锁 | 不需要（视图在主线程且只读快照） |
| 创建大量临时对象 | 复用 ViewModel 切片 |
| 启动 goroutine | 用 `c.After` / 由 app 层管理 |

**列表状态的所有权**：`ui.ListState` 必须是 `Shell` 或页面结构体的字段（如
`profileList`、`logsList`、`rulesList`、`connsList`），**不要放进 `ui.Local`**。
`mygo dev` 的热重载会把 `Local` 序列化成 JSON，而 `ListState.heights.blocks`
是框架私有的指针切片、留不下来，`ids` 却会恢复；恢复后的首帧在
`listHeights.height` 越界崩溃。`Local` 只放可整体重建的标量（查询词、排序键）。

### 8.2 状态更新

- 视图外改状态：必须 `Window.Update(func(){...})` 或 `mygo.RunOnMain(func(){...})` + `Invalidate`。
- 仅在值确实变化时 `Invalidate`（避免无意义重绘）。
- 高频来源（流量 1Hz、日志、连接）必须合并（架构 §5.1.3），合并窗口 16–100ms。

```go
// 后台更新 + 只在变化时重绘
func (a *App) publishRunState(s core.State) {
	mygo.RunOnMain(func() {
		if a.snap.Run == s {
			return
		}
		a.snap.Run = s
		a.win.Invalidate()
	})
}
```

### 8.3 快照设计

- `Snapshot` 只含**已就绪的展示数据**（字符串、已排序切片、派生布尔）。
- 子结构按页面拆分（`ProxiesVM`、`ConnsVM`…），避免一个巨型结构体导致全局重算。
- 大切片（连接 2000 条）用**复用底层数组**的方式更新，避免每帧重新分配。

### 8.4 列表与 Key

- 大列表一律用 `ui.List` / `ui.Table` / `ui.Outline`（只构建可见行）。
- 循环里的元素**必须给稳定 Key**（节点名、连接 ID、规则序号），不能给索引；否则拖动/选择状态会错位。
- 行高固定（或明确可变行高的代价），否则滚动会跳。

### 8.5 主题

```go
// Good：颜色与尺寸全部来自主题
t := c.Theme()
ui.Text(c, name).TextColor(t.Text)
ui.Text(c, subtitle).TextColor(t.TextMuted).FontSize(t.FontSize * 0.85)
```

```go
// Bad：硬编码
ui.Text(c, name).TextColor(ui.Hex("#333333")).FontSize(13)
```

- 应用级主题在 `internal/ui/theme` 统一构造；页面与控件不得自行 `SetTheme`。
- 语义色只用主题的语义字段：`Accent`/`Danger`/`Warning`/`Success`/`TextMuted`，不直接取色板。
- 深色模式不写两套色值，靠主题切换。

### 8.6 国际化

```go
// Good
ui.Text(c, locales.ProxiesNodeCount(s.Total))

// Bad
ui.Text(c, strconv.Itoa(s.Total)+" nodes")
```

- 任何用户可见字符串（含按钮、占位符、提示、空态、错误、托盘菜单、系统通知）必须走 i18n。
- 不拼接句子：把整句交给翻译（`"{count} 个节点"` 而不是 `count + "个节点"`）。
- 复数用 ICU `plural`，不要用 `if n == 1`。
- 语言切换后无需重建窗口；视图下一帧自动用新语言（`c.Locale()`）。

### 8.7 无障碍

- 图标按钮必须传可读标签（`Label`），否则屏幕阅读器读不出来。
- 图表必须提供文本替代（摘要或数据表）。
- 对话框打开后焦点落在首个可交互元素，`Esc` 关闭。
- 状态不只靠颜色表达（延时好坏同时给文字/图标）。

### 8.8 布局与 RTL

- 用逻辑边：`Start`/`End`，不用 `Left`/`Right`；间距用 `Gap`/`Padding` 对称值。
- 文字方向敏感的图标（箭头、返回）需要镜像。
- 长文本：列表行用 `SingleLine()` + 省略；标题用 `MaxLines(2)`。
- 固定宽度区域（托盘速度、端口号）用等宽数字或定宽字符，避免抖动。

### 8.9 对话框与覆盖层

- 模态对话框统一用 `ui.Dialog` / `ui.AlertDialog`，不自绘遮罩。
- 同一时刻只允许一个模态；销毁型确认（删除配置、恢复备份）必须二次确认。
- 对话框内的表单校验在提交时统一执行，错误显示在字段下方。
- 关闭对话框前若有未保存修改，必须拦截并提示。

### 8.10 表单与校验

- 校验函数返回 `error`（`errs.Kind` 分类），UI 只负责展示。
- 端口、URL、路径、正则等输入必须有即时校验与明确错误文案。
- 数字输入用 `NumberInput`/`DecimalInput`（自带范围与步进），不用文本框。

### 8.11 三态齐备

每个数据区域必须实现：**加载中**、**空**、**错误**。

```go
switch {
case s.Loading:
	a.skeleton(c)
case s.Err != nil:
	a.errorState(c, errorText(s.Err), a.retry)
case len(s.Items) == 0:
	a.emptyState(c, locales.ConnsEmpty(), a.openProfilesPage)
default:
	a.list(c, s.Items)
}
```

---

## 9. 内核交互规范

- 只通过 `mihomo.Engine` 接口与 `mihomo/client`（REST/WS）访问内核，禁止在 UI/app 里直接调 `executor.*`。
- `executor.ApplyConfig` 会阻塞并在内部做大量初始化：**必须在后台 goroutine 执行**，且全局串行化（同一时刻只允许一次 Apply）。
- 每次内核调用带 context 与超时（REST 5s、Apply 30s、测速按用户设置）。
- 内核返回的错误一律包装为 `errs.Kind`（配置非法 → `KindInvalidConfig`，连不上 → `KindCoreNotReady`）。
- 不假设内核版本字段的语义（已知 `Meta=true` 但版本字符串可能与模块版本不一致：架构 §10 R2），版本比较只用模块版本。

```go
// 全局串行化内核重载
func (m *Manager) Apply(ctx context.Context, cfg []byte) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := m.engine.Start(ctx, cfg); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "应用内核配置", err)
	}
	return nil
}
```

---

## 10. 系统集成规范

### 10.1 执行外部命令

```go
// Good：参数数组，无 shell
cmd := exec.CommandContext(ctx, "networksetup", "-setwebproxy", service, host, port)
out, err := cmd.CombinedOutput()
if err != nil {
	return errs.Wrap(errs.KindUnknown, "设置系统代理", fmt.Errorf("%w: %s", err, bytes.TrimSpace(out)))
}
```

```go
// Bad：字符串拼接 + shell，订阅内容里的分号会变成命令
exec.Command("sh", "-c", "networksetup -setwebproxy "+service+" "+host+" "+port) // ❌
```

规则：

- 只用 `exec.CommandContext` + 参数数组；绝不 `sh -c` 拼接外部输入。
- 记录命令时打码敏感参数（密码、secret）。
- 命令输出只取需要的部分，避免把整段系统输出打进日志。
- 高频调用的系统命令（如 gsettings）要合并/去抖。

### 10.2 提权与协议

- 协议**必须有**：版本号、请求 ID、超时、错误码。
- 长度前缀分帧，单帧上限 1MB，超限直接断开。
- 服务端校验对端身份（Unix socket 用 peer UID；Windows 命名管道用 ACL）。
- 操作白名单，不接受「执行任意命令」「写任意路径」。
- 协议变更必须升版本号，服务端支持 N-1 版本，并写明兼容窗口。

### 10.3 文件与路径

- 所有用户提供的路径：`filepath.Clean` → 校验前缀在允许目录内 → 才使用。
- 写文件用 `0600`（配置/凭证）、`0644`（普通）；目录 `0700`。
- 临时文件用 `os.CreateTemp`，用完删除；跨卷不做 rename。
- Windows 路径大小写不敏感，比较时统一 `strings.EqualFold` + `filepath.Clean`。

---

## 11. 测试代码规范

### 11.1 结构

```go
func TestSysproxy_BuildEnableArgs_WithBypass(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		bypass []string
		want   []string
	}{
		{"单个域名", []string{"*.local"}, []string{"-setproxybypassdomains", "Wi-Fi", "*.local"}},
		{"空列表", nil, []string{"-setproxybypassdomains", "Wi-Fi", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := buildEnableArgs("Wi-Fi", "127.0.0.1", 7897, tt.bypass)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("args = %v, want %v", got, tt.want)
			}
		})
	}
}
```

### 11.2 命名与断言

- `Test<Unit>_<Method>_<Scenario>_<Expectation>`。
- 失败消息必须含**实际值**与**期望值**：`t.Fatalf("got %v, want %v", got, want)`。
- 用 `t.Fatalf` 表示「无法继续」，`t.Errorf` 表示「可继续收集」。
- 不用断言库（保持零依赖），用 `slices.Equal`、`cmp.Diff`（如引入 `go-cmp`）或手写比较。

### 11.3 视图测试

```go
func TestProxies_ClickNode_SelectsIt(t *testing.T) {
	app := newTestApp(t) // 注入 fake engine，无网络
	tt := ui.NewTester(app.View, 1180, 760)

	if err := tt.Click("香港 01"); err != nil {
		t.Fatal(err)
	}
	if got := app.snap.Proxies.Groups[0].Now; got != "香港 01" {
		t.Fatalf("selected = %q, want %q", got, "香港 01")
	}
}
```

规则：

- **`ui.NewTester` 不得并行**：框架内部有共享的字形图集状态，多个 tester 并行渲染会触发数据竞争（实测于 v0.8.3）。UI 包的测试一律不加 `t.Parallel()`。
- 视图测试**不启动真实内核**；用 `fake` 引擎 + 预置 Snapshot。
- 用文本/`Label` 定位元素，不用坐标（布局变动即失效）。
- 快照测试（PNG）只用于主题/布局回归，不做逐像素断言（字体渲染有平台差异）；用「差异比例阈值」。

### 11.4 测试数据

- 小样本内联；大样本放 `testdata/`。
- 真实订阅/节点一律脱敏：域名用 `example.com`，节点名用 `Node-A`。
- 时间相关用注入的 `now func() time.Time`，不读系统时钟。

---

## 12. i18n 资源规范

### 12.1 键命名

- 扁平键，小驼峰，**区域前缀**（与 mygo 目录要求一致，`docs/i18n.md:25-90`）：

```
proxiesNodeCount
proxiesEmptyNoSubscription
settingsSystemTunTitle
dialogTunFieldStack
errorNoPrivilege
trayModeRule
```

- 前缀用模块名（`proxies`、`settings`、`dialog`、`error`、`tray`、`backup`），不按页面层级（避免 `settings.sections.system.title` 这种嵌套）。
- 命名结构：`<模块><对象><用途>`；标题用 `Title`，说明用 `Desc`，按钮用 `Action<动作>`。

### 12.2 占位符

```json
"proxiesNodeCount": "{count, plural, =0 {无节点} other {# 个节点}}",
"backupRestoreConfirm": "将用 {name} 覆盖当前配置，确定继续？"
```

- 占位符名用 `snake_case` 或语义名（`count`、`name`、`port`），不复用单字母。
- 不把 HTML/富文本塞进文案；需要强调时拆成多段由 UI 组合。

### 12.3 翻译流程

- 源语言 `en`（唯一完整目录），其余 13 种允许缺键（回退 en）。
- 新增键必须同时提交 en；其他语言由翻译流程补齐，缺失不阻塞 CI。
- 删除键前先全局搜索引用；`go tool mygo generate` 后编译失败即为漏改。
- 禁止在代码里保留"临时文案"提交（如 `"TODO 文案"`）。

---

## 13. 注释规范（强制）

> **结论先说**：本项目要求 **包、类型（含 struct/接口）、接口方法、函数与方法、导出字段、导出常量、错误变量** 全部有注释。
> 不是「建议」，是 CI 门禁（§13.6）。Go 没有 class，本文中的「类」一律指 `type` 声明的结构体/接口/具名类型。

### 13.1 必须写注释的声明（矩阵）

| 声明 | 是否必填 | 最低要求 |
|---|---|---|
| 包（每个 `internal/*` 包） | ✅ 必填 | 1 段，说明职责、边界、不变量、与谁交互 |
| `type` 结构体 | ✅ 必填 | 一行「是什么」+ 不变量（何时可用、零值语义） |
| `type` 接口 | ✅ 必填 | 一行「抽象了什么」+ 实现契约（实现者必须满足什么） |
| 接口中的方法 | ✅ 必填 | 每个方法一行，说明语义而非签名复述 |
| 具名类型（`type Mode string`） | ✅ 必填 | 取值含义或与外部格式的对应关系 |
| 函数 / 方法（含未导出） | ✅ 必填 | 「做什么 + 何时用」；有副作用、阻塞、并发安全要求时必须写明 |
| 导出字段 | ✅ 必填 | 单位、取值范围、默认值、是否可为零 |
| 未导出字段 | ⚠️ 视情况 | 非自明（缓存、锁、派生状态）必须写 |
| 导出常量 / 常量块 | ✅ 必填 | 常量块写块注释；每个常量若含义不自明需单独注释 |
| 错误变量（`ErrXxx`） | ✅ 必填 | 触发条件与调用方应如何处理 |
| `//go:embed`、`//go:generate`、构建标签 | ✅ 必填 | 说明用途与来源 |
| 复杂算法 / 非直觉实现 | ✅ 必填 | 解释「为什么」，而非「做了什么」 |
| 测试函数 | ⚠️ 视情况 | 场景不直观时写一行「验证什么」 |

豁免：`_test.go` 中的局部函数、`main()`、`String()`/`Error()` 这类显而易见的方法仍需一行注释（保持一致性），但允许极简（如 `// String 实现 fmt.Stringer。`）。

### 13.2 注释必须包含的信息

写注释前先问：**读代码的人需要额外知道什么？** 至少覆盖与声明相关的一项：

| 声明 | 必含信息 |
|---|---|
| 包 | 职责一句话；不做什么（边界）；依赖方向；关键不变量 |
| 结构体 | 它代表什么；何时有效；并发安全（是否可多 goroutine 使用）；字段间关系 |
| 接口 | 抽象意图；实现者义务；调用方可以假设什么 |
| 函数 | 做什么；失败时返回什么错误（`Kind`）；是否阻塞/耗时；是否幂等；是否并发安全；副作用（写文件、改系统、发通知） |
| 字段 | 单位（毫秒/字节/秒）、范围、默认值、是否可为 nil/零 |
| 常量 | 语义、单位、与外部格式的映射 |

```go
// Manager 托管内核：启动、停止、重启与健康探测。
// 可被任意 goroutine 使用；所有方法在内部串行化内核变更。
type Manager struct {
	// eng 为 nil 表示内核未运行；访问时必须持有 mu。
	eng mihomo.Engine

	mu sync.RWMutex // 保护 eng 与 state
}

// Start 以 cfg 启动内核，已运行时直接返回 nil（幂等）。
// 阻塞至内核就绪或超时；失败时保持原有状态不变，并返回
// errs.KindInvalidConfig（配置非法）或 errs.KindTimeout（未就绪）。
func (m *Manager) Start(ctx context.Context, cfg []byte) error {
```

### 13.3 格式约定

| 规则 | 说明 |
|---|---|
| godoc 句首是符号名 | `// Start 启动…` 而不是 `// 启动内核…` |
| 正文中文，术语保留英文 | `// 通过 REST 接口读取 /proxies。` |
| 首行是一句完整的话，句号结尾 | 便于 `go doc` 抽取摘要 |
| 后续段落空行分隔 | 不要挤成一段 |
| 不超过必要的长度 | 一个函数注释 1–5 行；复杂算法可更长 |
| 不用装饰性分隔线/星号框 | 不写 `// **********` |
| 不写「TODO 待补充」当注释 | 未完成就不合并，或写具体 TODO（§13.5） |
| 弃用用 `// Deprecated: 用 Xxx 代替，将在 v2 移除。` | `go doc` 会识别 |
| 构建标签与函数必须相邻且有空行 | `//go:build` 后空行再 `package` |

### 13.4 注释与代码同步（视为缺陷）

1. **改了行为就必须改注释**；注释与代码不一致按 **bug** 处理，不是「小事」。
2. 删除代码时同步删除其注释；不允许留「孤儿注释」。
3. 参数/返回值变动，注释中的语义描述必须同步。
4. 评审清单包含「注释是否仍然正确」一项（开发规则 §6.2）。

### 13.5 反例

```go
// ❌ 复述代码，没有任何信息
// 设置 name。
func (m *Manager) SetName(name string) { m.name = name }

// ❌ 没有注释（未导出也要写）
func (m *Manager) applyLocked(cfg []byte) error { ... }

// ❌ 注释与实现不符（实现会阻塞，注释说非阻塞）
// Reload 立即返回。
func (m *Manager) Reload() { m.applyLocked(...); <-m.done }

// ❌ 用注释代替设计（把复杂逻辑解释成一段流水账）
// 先判断 a，再判断 b，然后循环 c，如果 d 就 e ...
```

```go
// ✅ 说明契约，而不是复述签名
// SetName 更新管理器显示名。name 为空时回退到应用名。
// 不触发内核重载；名称仅用于 UI 与日志。
func (m *Manager) SetName(name string) { ... }
```

### 13.6 自动检查（CI 门禁）

**两层检查**

1. `golangci-lint`：
   - `revive` 的 `exported`、`package-comments` 规则（覆盖导出声明与包注释）
   - `godot`（注释以句号结尾）
2. 仓库自带 `tools/checkdoc`（M0 建立）：用 `go/ast` 检查**所有**声明，包括未导出函数与接口方法。

`tools/checkdoc/main.go`（可直接落地）：

```go
// Command checkdoc 检查 Go 源文件的声明是否都有注释。
//
// 规则：包、类型、接口方法、函数与方法、包级常量/变量都要求有文档注释；
// 跳过生成的代码与测试文件。退出码 1 表示存在问题。
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	root := flag.String("root", ".", "模块根目录")
	minLines := flag.Int("min", 1, "注释最少行数")
	flag.Parse()

	fset := token.NewFileSet()
	problems := map[string][]string{}
	hasDoc := map[string]bool{}

	_ = filepath.WalkDir(*root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "build", "dist", "testdata", "resources", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if perr != nil {
			dir := filepath.Dir(path)
			problems[dir] = append(problems[dir], perr.Error())
			return nil
		}
		if generated(f) {
			return nil
		}
		dir := filepath.Dir(path)
		if f.Doc != nil && len(f.Doc.List) >= *minLines {
			hasDoc[dir] = true
		}
		check(fset, path, f, *minLines, problems)
		return nil
	})

	for dir := range problems {
		if !hasDoc[dir] {
			problems[dir] = append(problems[dir], "缺少包注释")
		}
	}
	if len(problems) == 0 {
		return
	}

	dirs := make([]string, 0, len(problems))
	for dir := range problems {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	total := 0
	for _, dir := range dirs {
		sort.Strings(problems[dir])
		for _, p := range problems[dir] {
			fmt.Println(p)
			total++
		}
	}
	fmt.Fprintf(os.Stderr, "checkdoc: %d 处缺少或过短的注释\n", total)
	os.Exit(1)
}

func check(fset *token.FileSet, path string, f *ast.File, minLines int, problems map[string][]string) {
	dir := filepath.Dir(path)
	report := func(pos token.Pos, kind, name string, doc *ast.CommentGroup) {
		if doc == nil || len(doc.List) < minLines {
			problems[dir] = append(problems[dir],
				fmt.Sprintf("%s: %s %s 缺少注释", fset.Position(pos), kind, name))
		}
	}

	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = "方法 " + name
			}
			report(d.Pos(), "函数", name, d.Doc)

		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					report(sp.Pos(), "类型", sp.Name.Name, firstNonNil(sp.Doc, d.Doc))
					if iface, ok := sp.Type.(*ast.InterfaceType); ok {
						for _, m := range iface.Methods.List {
							if len(m.Names) == 0 {
								continue // 内嵌接口
							}
							report(m.Pos(), "接口方法", m.Names[0].Name, m.Doc)
						}
					}
					if st, ok := sp.Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							if len(field.Names) == 0 || !ast.IsExported(field.Names[0].Name) {
								continue // 未导出字段不强制
							}
							if field.Doc != nil || field.Comment != nil {
								continue
							}
							problems[dir] = append(problems[dir],
								fmt.Sprintf("%s: 导出字段 %s 缺少注释", fset.Position(field.Pos()), field.Names[0].Name))
						}
					}
				case *ast.ValueSpec:
					for i, name := range sp.Names {
						if !ast.IsExported(name.Name) {
							continue // 包级未导出常量不强制
						}
						var doc *ast.CommentGroup
						if sp.Doc != nil {
							doc = sp.Doc
						} else if i == 0 {
							doc = d.Doc
						}
						report(name.Pos(), "常量/变量", name.Name, doc)
					}
				}
			}
		}
	}
}

func firstNonNil(a, b *ast.CommentGroup) *ast.CommentGroup {
	if a != nil {
		return a
	}
	return b
}

func generated(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if strings.Contains(c.Text, "Code generated") && strings.Contains(c.Text, "DO NOT EDIT") {
				return true
			}
		}
	}
	return false
}
```

CI 接入（开发规则 §7.1）：

```bash
go run ./tools/checkdoc -root ./internal
go run ./tools/checkdoc -root ./cmd
go run ./tools/checkdoc -root .          # 含 main.go
```

> M0 阶段的过渡办法：先只跑 `golangci-lint`（`revive.exported`），在 `tools/checkdoc` 落地后立即把未导出声明的检查加为必需门禁。**不允许长期停留在过渡状态。**

## 14. 好/坏对照

### 14.1 状态更新

```go
// Good：主线程改状态，值变化才重绘
func (a *App) setMode(m core.Mode) {
	a.win.Update(func() {
		if a.snap.Proxies.Mode == m {
			return
		}
		a.snap.Proxies.Mode = m
	})
	go func() { _ = a.core.SetMode(context.Background(), m) }()
}
```

```go
// Bad：goroutine 直接改 UI 状态，且每次都重绘
go func() {
	a.snap.Proxies.Mode = m
	a.win.Invalidate()
}()
```

### 14.2 错误处理

```go
// Good：分类 + 上下文 + 不吞
if err := m.proxy.Enable(cfg); err != nil {
	return errs.Wrap(errs.KindNoPrivilege, "启用系统代理", err)
}
```

```go
// Bad：吞掉、丢失分类、无上下文
m.proxy.Enable(cfg)
```

### 14.3 配置写入

```go
// Good：经 store，原子 + 备份
if err := s.cfg.WriteVerge(v); err != nil {
	return errs.Wrap(errs.KindUnknown, "保存设置", err)
}
```

```go
// Bad：直接覆盖，崩溃即损坏
os.WriteFile(vergePath, data, 0o644)
```

### 14.4 UI 数据准备

```go
// Good：Publisher 里算好，视图只画
func (a *App) recomputeConnVM() {
	rows := make([]ConnRow, 0, len(a.conns))
	for _, c := range a.conns {
		rows = append(rows, ConnRow{
			ID:     c.ID,
			Host:   c.Host,
			Rule:   c.Rule,
			Down:   humanRate(c.Down), // 格式化一次
			Since:  humanElapsed(c.Start, a.now()),
		})
	}
	sortRows(rows, a.snap.Conns.SortBy)
	a.snap.Conns.Rows = rows
}
```

```go
// Bad：视图里遍历 2000 条并格式化
func (a *App) conns(c *ui.Context) {
	for _, x := range a.rawConns { // ❌ 每帧
		ui.Text(c, humanRate(x.Down)) // ❌ 每帧格式化 ×2000
	}
}
```

---

## 15. 静态检查配置

`golangci-lint` 起始配置（`.golangci.yml`，以 CI 实际版本为准）：

```yaml
version: "2"
run:
  timeout: 5m
  tests: true

linters:
  enable:
    - errcheck
    - govet
    - ineffassign
    - staticcheck
    - unused
    - bodyclose
    - contextcheck
    - copyloopvar
    - dupl
    - errorlint
    - funlen
    - gocritic
    - gocyclo
    - gosec
    - lll
    - misspell
    - nilerr
    - nolintlint
    - prealloc
    - revive
    - unconvert
    - unparam
    - usestdlibvars

  settings:
    funlen:
      lines: 50
      statements: 40
    gocyclo:
      min-complexity: 12
    lll:
      line-length: 100
    dupl:
      threshold: 150
    revive:
      rules:
        - name: exported
        - name: package-comments
        - name: indent-error-flow
        - name: early-return

  exclusions:
    rules:
      - path: _test\.go
        linters: [funlen, dupl, gocyclo, lll, gosec]
```

**规则**

- 不使用 `//nolint` 掩盖问题；必须 `//nolint:xxx // 原因`，且原因具体。
- 新增 linter 需在 PR 中说明，并处理存量问题（或加精确排除）。

补充的**自定义扫描**（CI 脚本）：

```bash
# 1. UI 包内不允许硬编码中文（测试除外）
! grep -rn '"[^"]*[一-龥][^"]*"' internal/ui --include='*.go' | grep -v '_test.go'

# 2. 颜色字面量只允许出现在 theme 包
! grep -rn 'ui\.Hex("\|ui\.RGB(' internal/ui --include='*.go' | grep -v 'internal/ui/theme/'

# 3. 禁止直接写配置文件（必须经 store）
! grep -rn 'os\.WriteFile\|ioutil\.WriteFile' internal --include='*.go' \
   | grep -v 'internal/config/store/'

# 4. 禁止 sh -c
! grep -rn '"sh", "-c"\|"bash", "-c"\|"cmd", "/C"' internal --include='*.go'
```

---

## 16. 提交前自检

- [ ] `gofmt -l .` 无输出
- [ ] `go vet ./...` 与 `go vet -tags mygo_noinspector ./...` 通过
- [ ] `golangci-lint run ./...` 通过（或仅剩已批准的 `nolint`）
- [ ] `go test ./...` 与 `go test -race ./internal/...` 通过
- [ ] 视图改动补了 `ui.Tester` 用例
- [ ] 无硬编码文案/颜色/魔法数字
- [ ] 新 goroutine 都有退出路径，新文件/socket 都有关闭
- [ ] 错误带 `Kind`，UI 有对应文案
- [ ] 日志无敏感信息
- [ ] 包、类型、接口、接口方法、函数（含未导出）、导出字段、导出常量都有注释
- [ ] 注释描述的是契约与原因，不是代码复述；改行为时已同步注释
- [ ] 新文件/新类型放在 §2.5 规定的位置，无垃圾桶文件，单文件 ≤ 500 行
- [ ] 提交信息含完整正文（问题/方案/影响面/验证）与 `Refs`
- [ ] 文档与 CHANGELOG 已同步

---

*第 3 步产出。流程与门禁见 `docs/03-development-rules.md`；需求与架构见 `docs/01`、`docs/02`。*
