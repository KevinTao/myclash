// Package app 持有应用状态与用例。
//
// 界面只读取 Snapshot；所有状态变更经 publish 合并后由主线程提交并重绘。
// 本包不依赖 internal/ui，窗口由 main 创建后通过 Attach 注入。
package app

import (
	"context"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/net/guard"
	"github.com/myclash/myclash/internal/net/pac"
	"github.com/myclash/myclash/internal/net/ports"
	"github.com/myclash/myclash/internal/privilege/install"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// privilegeService 是应用需要的提权服务调用面。
type privilegeService interface {
	// Ping 做健康检查。
	Ping(ctx context.Context) (proto.PingResponse, error)
	// Status 返回服务与内核状态。
	Status(ctx context.Context) (proto.StatusResponse, error)
	// StartCore 启动服务模式内核。
	StartCore(ctx context.Context, req proto.StartCoreRequest) (proto.StartCoreResponse, error)
	// StopCore 停止服务模式内核。
	StopCore(ctx context.Context) (proto.StopCoreResponse, error)
	// ReplaceCore 让内核重新加载配置。
	ReplaceCore(ctx context.Context, configPath string) (proto.ReplaceCoreResponse, error)
	// SetProxy 以管理员权限写入系统代理。
	SetProxy(ctx context.Context, req proto.SetProxyRequest) (proto.SetProxyResponse, error)
	// ClearProxy 以管理员权限关闭系统代理。
	ClearProxy(ctx context.Context) (proto.ClearProxyResponse, error)
	// Close 关闭与服务端的连接。
	Close() error
}

// serviceInstaller 是应用需要的服务安装器调用面。
//
// 生产实现是 internal/privilege/install.Installer；测试注入假实现，不触碰真实系统。
type serviceInstaller interface {
	// Install 安装并启动服务；force 为 true 时修复或重装。
	Install(ctx context.Context, force bool) error
	// Uninstall 停止内核与服务并移除注册项。
	Uninstall(ctx context.Context) error
}

// serviceProber 是应用需要的服务状态探测能力。
type serviceProber interface {
	// Probe 合并安装记录、二进制与 socket 握手，返回服务状态。
	Probe(ctx context.Context) (install.Status, error)
}

// App 是应用状态与用例的唯一入口，可被任意 goroutine 调用。
type App struct {
	mu   sync.RWMutex
	snap Snapshot
	win  *mygo.Window
	// writeMu 串行化索引、正文、覆写与运行配置的写入。
	writeMu sync.Mutex
	// stateMu 串行化 ui_state.json 的读改写（失败项、模式、列偏好互不覆盖）。
	stateMu sync.Mutex
	// kernelMu 串行化内核启停与重放流程，避免并发激活竞态。
	kernelMu sync.Mutex
	// noticeSeq 在 mu 保护下生成单调递增的通知 ID。
	noticeSeq uint64
	// modeSeq 递增标记每次异步切换分流模式的请求序号，丢弃乱序返回。
	modeSeq atomic.Uint64
	// modeMu 串行化对内核的模式写入。
	modeMu sync.Mutex
	// proxySelectionTail 是最近一次节点选择的完成信号，由 mu 保护。
	proxySelectionTail chan struct{}
	// proxySelectionSeq 在 mu 下标识每次请求，包括连续选择同一节点。
	proxySelectionSeq uint64

	dir      string
	importer importRunner

	// now 返回当前时间；调度器与展示测试可注入假时钟。
	now func() time.Time
	// busy 记录各配置正在进行的操作，供列表展示与重复请求合并。
	busy map[string]string
	// updMu 保护 updating。
	updMu sync.Mutex
	// updating 是同一 uid 的在途更新，重复请求合并为一次。
	updating map[string]*updateCall
	// schedMu 保护 sched。
	schedMu sync.Mutex
	// sched 是自动更新调度器；未启动时为 nil。
	sched *scheduler
	// discardMu 保护 discardSeen。
	discardMu sync.Mutex
	// discardSeen 记录「配置|字段」最近一次提醒的 Unix 秒，避免重复打扰。
	discardSeen map[string]int64
	// expireMu 保护 expireSeen。
	expireMu sync.Mutex
	// expireSeen 记录「配置|到期时间」最近一次即将到期提醒的 Unix 秒。
	expireSeen map[string]int64

	// openExternal 在系统浏览器打开链接；测试可替换。
	openExternal func(string) error
	// openPath 在系统文件管理器中打开目录或文件；无窗口测试可替换。
	openPath func(string) error
	// writeClipboard 写入系统剪贴板；无窗口测试可替换。
	writeClipboard func(string) error

	proxy     sysproxyManager
	proxyHost string
	proxyPort int
	// proxyDesired 记录用户是否期望保持系统代理开启，供代理守卫判定是否介入。
	proxyDesired atomic.Bool
	// sysproxyMu 串行化系统代理写入，避免并发开启/关闭乱序落地。
	sysproxyMu sync.Mutex
	// sysproxySeq 单调递增标记每次系统代理写入，供周期刷新丢弃过期读取。
	sysproxySeq atomic.Uint64
	// autostart 封装开机登录项能力；生产由 main 注入 mygo.App，测试可注入替身。
	autostart autostartManager
	// pacServer 是仅监听 127.0.0.1 的内置 PAC HTTP 服务。
	pacServer *pac.Server
	// windowBlurred 记录主窗口是否处于失焦状态（供失焦暂停流量渲染使用，ST-23）。
	windowBlurred atomic.Bool
	// dashboardVisible 记录主窗口当前是否处于聚焦且正在展示首页仪表盘。
	dashboardVisible atomic.Bool
	// hotkeys 是全局热键注册器（生产为 mygo.GlobalShortcut，测试为替身）。
	hotkeys hotkeyRegistrar
	// toggleWindow 是全局热键触发的窗口显示/隐藏回调。
	toggleWindow func()
	// runScript 执行启动脚本；默认使用 os/exec，测试可替换。
	runScript func(string) error
	// relaunch 重启整个桌面应用（生产为 mygo.App.Relaunch，测试可替换）。
	relaunch func()
	// lwMu 保护轻量模式计时器与回调钩子。
	lwMu sync.Mutex
	// lwTimer 是自动进入轻量模式的延时定时器。
	lwTimer *time.Timer
	// lwActive 记录当前是否处于轻量模式（窗口已销毁、内核存活）。
	lwActive atomic.Bool
	// lwHooks 保存轻量模式的窗口销毁与重建工厂回调。
	lwHooks LightweightHooks
	// lwDelay 把分钟数换算成延时时长；默认 time.Minute，测试可注入毫秒级实现。
	lwDelay func(minutes int) time.Duration
	// m6 归组备份、解锁检测与应用更新运行态。
	m6 m6State

	kernel         kernelEngine
	kernelClient   kernelClient
	mixedPort      int
	lastKernelCfg  []byte
	lastKernelItem profiles.Item
	// proxyRuntime 标识已应用的配置，确保节点切换写入正确的订阅。
	proxyRuntime proxyRuntimeState
	// pickPort 探测可用端口；测试可替换成确定实现。
	pickPort func(preferred int) (int, error)

	// serviceClient 是提权服务客户端；未注入时服务相关能力不可用。
	serviceClient privilegeService
	// installer 是服务安装器；未注入时不提供安装动作。
	installer serviceInstaller
	// serviceProber 是服务状态探测器；未注入时不做探测。
	serviceProber serviceProber
	// serviceOps 是服务动作的单飞令牌（容量 1）。
	serviceOps chan struct{}
	// serviceEngine 与 serviceREST 是服务模式的内核与 REST 客户端。
	serviceEngine kernelEngine
	serviceREST   kernelClient
	// embeddedEngine 与 embeddedClient 是进程内内核的原始引用。
	embeddedEngine kernelEngine
	embeddedClient kernelClient
	// modePreference 是运行模式偏好（embedded/service）。
	modePreference string
	// modeActual 是实际生效模式（embedded/service/starting）。
	modeActual string
	// modeDegraded 表示已从服务模式降级到进程内。
	modeDegraded bool
	// modeReason 是降级原因分类。
	modeReason string
	// degradeFails 是健康检查连续失败次数。
	degradeFails int
	// modeOps 是模式切换的单飞令牌（容量 1）。
	modeOps chan struct{}
	// tunVerifier 核实内核是否真的接管了流量；测试可注入。
	tunVerifier TunVerifier
	// tunOps 是 TUN 切换的单飞令牌（容量 1）。
	tunOps chan struct{}
	// tunRollback 表示正在回滚 TUN 操作；降级流程此时不覆盖界面状态。
	tunRollback bool
	// tunIfaceBaseline 是开启 TUN 前的网卡名集合，用于识别新出现的 TUN 网卡。
	tunIfaceBaseline map[string]bool
	// tunVerifyBudget 是等待 TUN 就绪的总时长，测试可缩短。
	tunVerifyBudget time.Duration
	// proxyGuard 是系统代理守卫；未启动时为 nil。
	proxyGuard *guard.Guard
	// netWatcher 是网络/唤醒事件防抖器；未启动时为 nil。
	netWatcher *guard.Watcher
	// netUnsub 取消系统网络/唤醒订阅。
	netUnsub []func()
	// networkOnline 记录当前网络是否在线（原子可读）。
	networkOnline atomic.Bool
	// networkKnown 表示在线状态是否已被系统事件确认；未确认时按在线处理。
	networkKnown atomic.Bool
	// expectedVersion 是应用版本，用于与服务版本比对。
	expectedVersion string
	// sysNotify 发送系统通知；测试可替换为记录器。
	sysNotify func(title, body string)
	// ifaceLister 列出系统网卡名，供 TUN 接管核实使用。
	ifaceLister func() ([]string, error)
	// failures 是待处理失败项的权威列表（mu 保护）。
	failures []PendingFailure
	// notifyMu 保护 notified。
	notifyMu sync.Mutex
	// notified 记录事件键最近一次通知的 Unix 秒，用于 10 分钟去重。
	notified map[string]int64

	uistatePath string
	appLogger   *logger.Logger
	logDir      string
	appLogUnsub func()

	obsMu       sync.Mutex
	connsActive bool
	connsCancel context.CancelFunc
	conns       *connsRuntime
	rules       *rulesRuntime
	logs        *logsRuntime
	logsCancel  context.CancelFunc

	// allGroups 是未过滤的策略组，作为行投影的唯一来源（只在主线程读写）。
	allGroups []GroupView
	// proxyFavorites 按内核节点名记录收藏，与组成员列表独立，由 mu 保护。
	proxyFavorites map[string]bool
	// testProgress 是「全部测速」的进度（只在主线程读写）。
	testProgress TestProgress
	// testAllActive 表示「全部测速」已启动但尚未收尾；它比 testProgress.Testing
	// 早一帧生效，用来挡住同一帧里的重复触发。
	testAllActive bool
	// testingOrder 是测速开始前各组的显示顺序；排序为延时时用它冻结顺序，
	// 避免结果陆续返回导致卡片跳动。只在主线程读写。
	testingOrder map[string][]string

	// onSnapshot 在每次提交后调用，用于同步托盘。
	onSnapshot func(Snapshot)
	// shutdownOnce 保证退出清理只做一次。
	shutdownOnce sync.Once
	// sysproxyCancel 停止系统代理的周期校验。
	sysproxyCancel context.CancelFunc
	// trafficCancel 停止流量采样；由 mu 保护。
	trafficCancel context.CancelFunc
	// sysInfoCancel 停止首页资源采样；由 mu 保护。
	sysInfoCancel context.CancelFunc
	// 内存回收计时器及其触发原因由 mu 保护。退出时禁用回收回调。
	idleMemoryTimer   *time.Timer
	idleMemoryForPage bool
	reclaimIdleMemory func(forPage bool)

	queueMu        sync.Mutex
	queue          []func(*Snapshot)
	scheduled      bool
	needInvalidate bool
	// schedule 决定何时 flush；测试替换它以避免依赖墙钟时间。
	schedule func(a *App)
	// onPublish 在变更入队后调用，供测试等待「已入队」而不用 sleep。
	onPublish func()

	commits atomic.Int64
}

// New 创建应用，状态为默认值。窗口由 Attach 注入。
func New() *App {
	a := &App{
		snap:            DefaultSnapshot(),
		proxyHost:       DefaultProxyHost,
		proxyPort:       DefaultProxyPort,
		now:             time.Now,
		busy:            map[string]string{},
		notified:        map[string]int64{},
		serviceOps:      make(chan struct{}, 1),
		modeOps:         make(chan struct{}, 1),
		tunOps:          make(chan struct{}, 1),
		tunVerifyBudget: 8 * time.Second,
		modePreference:  ModeEmbedded,
		modeActual:      ModeEmbedded,
		updating:        map[string]*updateCall{},
		openExternal: func(raw string) error {
			return mygo.Shell.OpenExternal(raw)
		},
		openPath: func(path string) error {
			return mygo.Shell.OpenPath(path)
		},
		writeClipboard: func(text string) error {
			mygo.Clipboard.WriteText(text)
			return nil
		},
		sysNotify: func(title, body string) {
			mygo.RunOnMain(func() {
				_ = mygo.NewNotification(mygo.NotificationOptions{
					Title: title, Body: body,
				}).Show()
			})
		},
		ifaceLister:       listInterfaceNames,
		reclaimIdleMemory: reclaimIdleMemory,
	}
	a.pickPort = func(preferred int) (int, error) {
		return ports.Pick(DefaultProxyHost, preferred, 20)
	}
	a.schedule = func(a *App) { time.AfterFunc(16*time.Millisecond, a.flush) }
	return a
}

// NewWithState 用给定状态创建应用，供测试与预览使用。
//
// 快照里已有的策略组同时作为「未过滤组」的来源，这样测试与预览触发的
// 视图命令（切组、过滤、测速）能像真实内核回填后一样重建代理页。
func NewWithState(snap Snapshot) *App {
	a := New()
	a.snap = snap
	groups := snap.Proxies.AllGroups
	if groups == nil {
		groups = snap.Proxies.Groups
		a.snap.Proxies.AllGroups = groups
	}
	if len(groups) > 0 {
		// 深拷贝成员切片：allGroups 会被测速结果与偏好命令持续改写，
		// 不能与快照（以及预览传入的数据）共享底层数组。
		a.allGroups = make([]GroupView, len(groups))
		for i, g := range groups {
			g.Nodes = append([]NodeView(nil), g.Nodes...)
			a.allGroups[i] = g
		}
	}
	// 预览与无窗口测试可能带着进行中的测速进度进来，保持一致。
	a.testProgress = snap.Proxies.Testing
	return a
}

// Snapshot 返回当前状态。调用方只读，不得修改其中的切片。
func (a *App) Snapshot() Snapshot {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snap
}

// Attach 绑定窗口，供 publish 重绘与对话框挂载使用。
func (a *App) Attach(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
}

// importRunner 是导入能力的最小接口，生产实现是 *Importer。
type importRunner interface {
	// ImportURL 导入订阅地址并使其生效。
	ImportURL(ctx context.Context, rawURL string) (profiles.Item, error)
	// ImportURLWith 导入订阅；addOnly 为 true 时只加入列表。
	ImportURLWith(ctx context.Context, rawURL string, addOnly bool) (profiles.Item, error)
	// ImportURLNew 强制新建一份订阅。
	ImportURLNew(ctx context.Context, rawURL string) (profiles.Item, error)
	// ImportURLNewWith 强制新建一份订阅；addOnly 为 true 时只加入列表。
	ImportURLNewWith(ctx context.Context, rawURL string, addOnly bool) (profiles.Item, error)
	// ImportFile 导入本地配置文件并使其生效。
	ImportFile(ctx context.Context, path string) (profiles.Item, error)
}

// SetDataDir 设置应用数据目录，并加载界面列偏好、开关及导入器。
func (a *App) SetDataDir(dir string) {
	im := NewImporter(dir)
	im.writeMu = &a.writeMu
	uiPath := uistate.Path(dir)
	uiSt, _ := uistate.Load(uiPath)
	vCfg, _ := verge.Load(verge.Path(dir))

	cols := make([]ConnColumnVM, len(uiSt.Connections.Columns))
	for i, c := range uiSt.Connections.Columns {
		cols[i] = ConnColumnVM{ID: c.ID, Visible: c.Visible}
	}

	a.mu.Lock()
	a.dir = dir
	a.importer = im
	a.uistatePath = uiPath
	if a.logDir == "" {
		a.logDir = filepath.Join(dir, "logs")
	}
	a.snap.Conns.Columns = cols
	a.snap.Conns.Sort = uiSt.Connections.Sort
	a.snap.Proxies.Prefs = proxiesPrefsFromState(uiSt.Proxies)
	a.proxyFavorites = make(map[string]bool, len(uiSt.Proxies.Favorites))
	for _, name := range uiSt.Proxies.Favorites {
		a.proxyFavorites[name] = true
	}
	a.snap.Verge.AutoCloseConnection = vCfg.ShouldAutoCloseConnection()
	a.modePreference = systemModePreference(uiSt.System.Mode)
	a.modeActual = ModeEmbedded
	a.snap.System.Mode.Preference = a.modePreference
	a.snap.System.Mode.Actual = ModeEmbedded
	a.snap.System.Guard.Stopped = uiSt.System.GuardStopped
	a.snap.System.Tun.Enabled = vCfg.EnableTunMode
	a.snap.System.Tun.Settings = tunSettingsView(vCfg.Tun)
	a.snap.System.Guard.Enabled = vCfg.ProxyGuardEnabled()
	a.snap.System.Guard.IntervalSeconds = vCfg.GuardIntervalSeconds()
	a.mu.Unlock()

	if len(uiSt.System.Failures) > 0 {
		a.LoadFailures(uiSt.System.Failures)
	}
}

// systemModePreference 把持久化的模式归一为局部偏好值。
func systemModePreference(mode string) string {
	if mode == ModeService {
		return ModeService
	}
	return ModeEmbedded
}

// SetOpenPathFunc 替换打开目录的实现，供无窗口测试注入。
func (a *App) SetOpenPathFunc(fn func(string) error) {
	a.mu.Lock()
	a.openPath = fn
	a.mu.Unlock()
}

// SetClipboardFunc 替换写入剪贴板的实现，供无窗口测试注入。
func (a *App) SetClipboardFunc(fn func(string) error) {
	a.mu.Lock()
	a.writeClipboard = fn
	a.mu.Unlock()
}

// SetAppLogger 注入应用日志器及其所在目录，并订阅环形缓冲更新通知。
func (a *App) SetAppLogger(lg *logger.Logger, logDir string) {
	a.mu.Lock()
	prevUnsub := a.appLogUnsub
	a.appLogUnsub = nil
	a.appLogger = lg
	if logDir != "" {
		a.logDir = logDir
	}
	a.mu.Unlock()

	if prevUnsub != nil {
		prevUnsub()
	}
	if lg != nil {
		a.startAppLogSubscription(lg)
	}
}

// DataDir 返回应用数据目录；未设置时为空。
func (a *App) DataDir() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.dir
}

// Commits 返回已提交的帧数，供测试断言合并行为。
func (a *App) Commits() int64 { return a.commits.Load() }

// SetServiceClient 注入提权服务客户端；传 nil 表示服务能力不可用。
func (a *App) SetServiceClient(cli privilegeService) {
	a.mu.Lock()
	a.serviceClient = cli
	a.mu.Unlock()
}

// SetInstaller 注入服务安装器；传 nil 表示不提供安装动作。
func (a *App) SetInstaller(inst serviceInstaller) {
	a.mu.Lock()
	a.installer = inst
	a.mu.Unlock()
}

// SetExpectedVersion 设置应用版本，用于与服务版本比对并同步到设置快照。
func (a *App) SetExpectedVersion(version string) {
	a.mu.Lock()
	a.expectedVersion = version
	a.mu.Unlock()
	if version != "" {
		a.publish(func(s *Snapshot) {
			s.Settings.AppVersion = version
		})
	}
}

// SetNotifyFunc 替换系统通知实现，供测试记录通知而不真正弹出。
func (a *App) SetNotifyFunc(fn func(title, body string)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if fn == nil {
		a.sysNotify = func(string, string) {}
		return
	}
	a.sysNotify = fn
}

// SetIfaceLister 替换网卡枚举实现，供测试注入确定结果。
func (a *App) SetIfaceLister(fn func() ([]string, error)) {
	a.mu.Lock()
	a.ifaceLister = fn
	a.mu.Unlock()
}

// listInterfaceNames 返回本机全部网卡名（忽略索引与地址）。
func listInterfaceNames() ([]string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(ifaces))
	for _, iface := range ifaces {
		names = append(names, iface.Name)
	}
	return names, nil
}

// SetServiceProber 注入服务状态探测器；传 nil 表示不探测。
func (a *App) SetServiceProber(prober serviceProber) {
	a.mu.Lock()
	a.serviceProber = prober
	a.mu.Unlock()
}

// ExpectedVersion 返回当前应用版本（服务版本比对的基准）。
func (a *App) ExpectedVersion() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.expectedVersion
}
