// Package app 持有应用状态与用例。
//
// 界面只读取 Snapshot；所有状态变更经 publish 合并后由主线程提交并重绘。
// 本包不依赖 internal/ui，窗口由 main 创建后通过 Attach 注入。
package app

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/net/ports"
)

// App 是应用状态与用例的唯一入口，可被任意 goroutine 调用。
type App struct {
	mu   sync.RWMutex
	snap Snapshot
	win  *mygo.Window
	// writeMu 串行化索引、正文、覆写与运行配置的写入。
	writeMu sync.Mutex
	// kernelMu 串行化内核启停与重放流程，避免并发激活竞态。
	kernelMu sync.Mutex
	// noticeSeq 在 mu 保护下生成单调递增的通知 ID。
	noticeSeq uint64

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

	kernel         kernelEngine
	kernelClient   kernelClient
	mixedPort      int
	lastKernelCfg  []byte
	lastKernelItem profiles.Item
	// pickPort 探测可用端口；测试可替换成确定实现。
	pickPort func(preferred int) (int, error)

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
	// testProgress 是「全部测速」的进度（只在主线程读写）。
	testProgress TestProgress
	// testAllActive 表示「全部测速」已启动但尚未收尾；它比 testProgress.Testing
	// 早一帧生效，用来挡住同一帧里的重复触发。
	testAllActive bool
	// testingOrder 是测速开始前各组的显示顺序；排序为延时时用它冻结顺序，
	// 避免结果陆续返回导致卡片跳动。只在主线程读写。
	testingOrder map[string][]string
	// testingRows 记录旧扁平列表里哪些节点正在测速（只在主线程读写）。
	testingRows map[string]bool

	// onSnapshot 在每次提交后调用，用于同步托盘。
	onSnapshot func(Snapshot)
	// shutdownOnce 保证退出清理只做一次。
	shutdownOnce sync.Once
	// sysproxyCancel 停止系统代理的周期校验。
	sysproxyCancel context.CancelFunc
	// trafficCancel 停止流量采样；由 mu 保护。
	trafficCancel context.CancelFunc

	queueMu   sync.Mutex
	queue     []func(*Snapshot)
	scheduled bool
	// schedule 决定何时 flush；测试替换它以避免依赖墙钟时间。
	schedule func(a *App)
	// onPublish 在变更入队后调用，供测试等待「已入队」而不用 sleep。
	onPublish func()

	commits atomic.Int64
}

// New 创建应用，状态为默认值。窗口由 Attach 注入。
func New() *App {
	a := &App{
		snap:        DefaultSnapshot(),
		proxyHost:   DefaultProxyHost,
		proxyPort:   DefaultProxyPort,
		now:         time.Now,
		busy:        map[string]string{},
		updating:    map[string]*updateCall{},
		testingRows: map[string]bool{},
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
	if len(snap.Proxies.Groups) > 0 {
		// 深拷贝成员切片：allGroups 会被测速结果与偏好命令持续改写，
		// 不能与快照（以及预览传入的数据）共享底层数组。
		a.allGroups = make([]GroupView, len(snap.Proxies.Groups))
		for i, g := range snap.Proxies.Groups {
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
	a.snap.Verge.AutoCloseConnection = vCfg.ShouldAutoCloseConnection()
	a.mu.Unlock()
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
