package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/mihomo/client"
)

const (
	defaultLogsBatchInterval = 200 * time.Millisecond
	defaultLogsBackoffInit   = 200 * time.Millisecond
	defaultLogsBackoffMax    = 5 * time.Second
	logsSearchDebounce       = 80 * time.Millisecond
	logsRingCapacity         = 5000
)

// logStreamSource 抽象内核实时日志流能力；生产客户端实现它，旧测试桩无需改动。
type logStreamSource interface {
	// StreamLogs 建立内核日志长连接并逐条回调推送日志。
	StreamLogs(ctx context.Context, level string, onLine func(client.LogLine)) error
}

// logsRuntime 持有内核日志错误保全环形缓冲、批量推送节流器及展示过滤状态，受 obsMu 保护。
type logsRuntime struct {
	coreRing        *logger.Ring
	source          string
	level           string
	query           string
	paused          bool
	descending      bool
	streamConnected bool
	reconnecting    bool
	streamErr       string
	dirty           bool
	batchInterval   time.Duration
	backoffInit     time.Duration
	backoffMax      time.Duration
	batchTimer      *time.Timer
	searchTimer     *time.Timer
}

// logEntrySource 是从内核 Ring 或应用 Logger 取得的统一快照输入。
type logEntrySource struct {
	entries       []logger.Entry
	droppedNonErr int
	droppedErr    int
}

// SetLogsBatchIntervalForTest 调整日志批量刷新间隔，仅用于单元测试提速。
func (a *App) SetLogsBatchIntervalForTest(d time.Duration) {
	if d <= 0 {
		return
	}
	seed := a.Snapshot().Logs
	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	rt.batchInterval = d
	a.obsMu.Unlock()
}

// SetLogsBackoffForTest 调整内核日志流断线重连退避参数，仅用于单元测试。
func (a *App) SetLogsBackoffForTest(initial, max time.Duration) {
	seed := a.Snapshot().Logs
	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	if initial > 0 {
		rt.backoffInit = initial
	}
	if max > 0 {
		rt.backoffMax = max
	}
	a.obsMu.Unlock()
}

// AppendAppLogForTest 向应用日志器写入一条测试日志，供高频压力测试使用。
func (a *App) AppendAppLogForTest(ts, level, msg string) {
	lg := a.currentAppLogger()
	if lg == nil {
		return
	}
	var lv slog.Level
	switch normalizeLogLevel(level) {
	case LogLevelDebug:
		lv = slog.LevelDebug
	case LogLevelWarning:
		lv = slog.LevelWarn
	case LogLevelError:
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	attrs := []slog.Attr{}
	if ts != "" {
		attrs = append(attrs, slog.String("ts", ts))
	}
	slog.New(lg.Handler()).LogAttrs(context.Background(), lv, msg, attrs...)
}

// ReconnectCoreLogs 手动中断当前内核日志流并立即按新会话重连。
func (a *App) ReconnectCoreLogs() {
	a.mu.RLock()
	cli := a.kernelClient
	ready := a.snap.Run.Phase == PhaseReady
	a.mu.RUnlock()
	if !ready || cli == nil {
		return
	}
	a.startKernelLogStream(cli)
}

// SetLogsSource 切换当前展示的日志来源（内核日志或应用日志）。
func (a *App) SetLogsSource(src string) {
	if src != LogSourceApp {
		src = LogSourceKernel
	}
	a.updateLogsAndPublish(func(rt *logsRuntime) {
		rt.source = src
		rt.dirty = false
	})
}

// SetLogsLevel 设置当前展示的最低日志级别过滤条件并立即重算视图。
func (a *App) SetLogsLevel(level string) {
	norm := normalizeFilterLevel(level)
	a.updateLogsAndPublish(func(rt *logsRuntime) {
		rt.level = norm
	})
}

// SetLogsSearch 以 80ms 防抖设置日志全文检索关键词并重算可见列表。
func (a *App) SetLogsSearch(query string) {
	seed := a.Snapshot().Logs
	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	if rt.searchTimer != nil {
		rt.searchTimer.Stop()
	}
	rt.searchTimer = time.AfterFunc(logsSearchDebounce, func() {
		a.updateLogsAndPublish(func(curr *logsRuntime) {
			curr.query = query
		})
	})
	a.obsMu.Unlock()
}

// SetLogsPaused 切换日志视图的暂停/继续状态；取消暂停时立即同步最新缓冲。
func (a *App) SetLogsPaused(paused bool) {
	a.obsMu.Lock()
	if a.logs != nil {
		a.logs.paused = paused
	}
	a.obsMu.Unlock()

	if !paused {
		a.updateLogsAndPublish(func(rt *logsRuntime) {
			rt.paused = false
			rt.dirty = false
		})
		return
	}
	a.publishLogsFlagsOnly(true)
}

// SetLogsDescending 切换日志展示顺序（正序最旧在上或倒序最新在上）。
func (a *App) SetLogsDescending(desc bool) {
	a.updateLogsAndPublish(func(rt *logsRuntime) {
		rt.descending = desc
	})
}

// ClearLogs 清空当前活跃来源的内存日志缓冲，同时严格保留当前的暂停状态。
func (a *App) ClearLogs() {
	seed := a.Snapshot().Logs
	lg := a.currentAppLogger()

	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	src := rt.source
	if src == LogSourceKernel && rt.coreRing != nil {
		rt.coreRing.Clear()
	}
	a.obsMu.Unlock()

	if src == LogSourceApp && lg != nil {
		lg.Clear()
	}
	a.updateLogsAndPublish(func(curr *logsRuntime) {
		curr.dirty = false
	})
}

// startKernelLogStream 停止旧流并在新协程启动内核实时日志流订阅。
func (a *App) startKernelLogStream(cli kernelClient) {
	a.stopKernelLogStream()
	if cli == nil {
		return
	}
	src, ok := cli.(logStreamSource)
	if !ok {
		return
	}
	seed := a.Snapshot().Logs
	ctx, cancel := context.WithCancel(context.Background())

	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	rt.streamConnected = false
	rt.reconnecting = false
	rt.streamErr = ""
	a.logsCancel = cancel
	a.obsMu.Unlock()

	go a.runKernelLogLoop(ctx, src)
}

// runKernelLogLoop 持续消费内核日志并在意外断线后按指数退避自动重连。
func (a *App) runKernelLogLoop(ctx context.Context, src logStreamSource) {
	backoff := a.logsBackoffInit()
	for {
		if ctx.Err() != nil {
			return
		}
		received := false
		err := src.StreamLogs(ctx, LogLevelDebug, func(ln client.LogLine) {
			received = true
			a.ingestKernelLogLine(ln)
		})
		if ctx.Err() != nil {
			return
		}
		errMsg := "连接已断开"
		if err != nil {
			errMsg = logger.Sanitize(err.Error())
		}
		a.markKernelStreamReconnecting(errMsg)
		if received {
			backoff = a.logsBackoffInit()
		}
		if !sleepContext(ctx, backoff) {
			return
		}
		backoff = nextLogsBackoff(backoff, a.logsBackoffMax())
	}
}

// ingestKernelLogLine 在写入环形缓冲前统一对消息脱敏，并触发 200ms 节流推送。
func (a *App) ingestKernelLogLine(ln client.LogLine) {
	entry := logger.Entry{
		Time:    ln.Time,
		Level:   normalizeLogLevel(ln.Level),
		Source:  LogSourceKernel,
		Message: logger.Sanitize(ln.Message),
	}
	seed := a.Snapshot().Logs
	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	rt.coreRing.Push(entry)
	rt.streamConnected = true
	rt.reconnecting = false
	rt.streamErr = ""
	if rt.source == LogSourceKernel && !rt.paused {
		rt.dirty = true
		a.scheduleLogBatchLocked(rt)
	}
	a.obsMu.Unlock()
}

// markKernelStreamReconnecting 记录内核日志流异常断开并立即刷新断线横幅状态。
func (a *App) markKernelStreamReconnecting(errMsg string) {
	a.updateLogsAndPublish(func(rt *logsRuntime) {
		rt.streamConnected = false
		rt.reconnecting = true
		rt.streamErr = errMsg
	})
}

// startAppLogSubscription 订阅应用 Logger 的增量事件，在来源为应用且未暂停时按批刷新视图。
func (a *App) startAppLogSubscription(lg *logger.Logger) {
	ch, unsub := lg.Subscribe()
	a.mu.Lock()
	if a.appLogger != lg {
		a.mu.Unlock()
		if unsub != nil {
			unsub()
		}
		return
	}
	a.appLogUnsub = unsub
	a.mu.Unlock()

	go a.watchAppLogChannel(ch)
}

// watchAppLogChannel 监听应用日志变更通知并调度批量快照刷新。
func (a *App) watchAppLogChannel(ch <-chan struct{}) {
	for range ch {
		a.obsMu.Lock()
		rt := a.logs
		if rt != nil && rt.source == LogSourceApp && !rt.paused {
			rt.dirty = true
			a.scheduleLogBatchLocked(rt)
		}
		a.obsMu.Unlock()
	}
}

// closeAppLogger 取消应用日志订阅并刷盘关闭文件句柄。
func (a *App) closeAppLogger() {
	a.mu.Lock()
	lg := a.appLogger
	unsub := a.appLogUnsub
	a.appLogger = nil
	a.appLogUnsub = nil
	a.mu.Unlock()

	if unsub != nil {
		unsub()
	}
	if lg != nil {
		_ = lg.Flush()
		_ = lg.Close()
	}
}

// updateLogsAndPublish 执行状态变更并立即生成最新日志视图快照发布。
func (a *App) updateLogsAndPublish(mutate func(*logsRuntime)) {
	seed := a.Snapshot().Logs
	appSrc := a.snapshotAppSource()

	a.obsMu.Lock()
	rt := a.ensureLogsLocked(seed)
	if mutate != nil {
		mutate(rt)
	}
	vm := buildLogsVM(rt, appSrc)
	a.obsMu.Unlock()

	a.publish(func(s *Snapshot) {
		s.Logs = vm
	})
}

// publishLogsFlagsOnly 仅更新快照中的暂停标志位，保留已渲染的历史日志列表。
func (a *App) publishLogsFlagsOnly(paused bool) {
	a.publish(func(s *Snapshot) {
		s.Logs.Paused = paused
	})
}

// scheduleLogBatchLocked 在持有 obsMu 的前提下按节流间隔合并多次日志到达事件。
func (a *App) scheduleLogBatchLocked(rt *logsRuntime) {
	if rt.batchTimer != nil {
		return
	}
	interval := rt.batchInterval
	if interval <= 0 {
		interval = defaultLogsBatchInterval
	}
	rt.batchTimer = time.AfterFunc(interval, a.flushLogsBatch)
}

// flushLogsBatch 由批处理定时器触发，采集最新来源数据并提交一次界面快照。
func (a *App) flushLogsBatch() {
	appSrc := a.snapshotAppSource()

	a.obsMu.Lock()
	rt := a.logs
	if rt == nil {
		a.obsMu.Unlock()
		return
	}
	rt.batchTimer = nil
	if !rt.dirty || rt.paused {
		a.obsMu.Unlock()
		return
	}
	rt.dirty = false
	vm := buildLogsVM(rt, appSrc)
	a.obsMu.Unlock()

	a.publish(func(s *Snapshot) {
		s.Logs = vm
	})
}

// snapshotAppSource 读取应用 Logger 当前缓冲快照及淘汰计数。
func (a *App) snapshotAppSource() logEntrySource {
	lg := a.currentAppLogger()
	if lg == nil {
		return logEntrySource{}
	}
	entries, droppedNonErr, droppedErr := lg.SnapshotEntries()
	return logEntrySource{
		entries:       entries,
		droppedNonErr: droppedNonErr,
		droppedErr:    droppedErr,
	}
}

// currentAppLogger 线程安全地读取当前注入的应用日志器引用。
func (a *App) currentAppLogger() *logger.Logger {
	a.mu.RLock()
	lg := a.appLogger
	a.mu.RUnlock()
	return lg
}

// ensureLogsLocked 确保观测运行时结构已就绪，须在持有 obsMu 时调用。
func (a *App) ensureLogsLocked(seed LogsVM) *logsRuntime {
	if a.logs != nil {
		return a.logs
	}
	src := seed.Source
	if src != LogSourceApp {
		src = LogSourceKernel
	}
	rt := &logsRuntime{
		coreRing:        logger.NewRing(logsRingCapacity, nil, 0),
		source:          src,
		level:           normalizeFilterLevel(seed.Level),
		query:           seed.Query,
		paused:          seed.Paused,
		descending:      seed.Descending,
		streamConnected: seed.StreamConnected,
		reconnecting:    seed.Reconnecting,
		streamErr:       seed.StreamError,
		batchInterval:   defaultLogsBatchInterval,
		backoffInit:     defaultLogsBackoffInit,
		backoffMax:      defaultLogsBackoffMax,
	}
	a.logs = rt
	return rt
}

// logsBackoffInit 返回当前配置的重连初始退避时长。
func (a *App) logsBackoffInit() time.Duration {
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	if a.logs != nil && a.logs.backoffInit > 0 {
		return a.logs.backoffInit
	}
	return defaultLogsBackoffInit
}

// logsBackoffMax 返回当前配置的重连最大退避时长。
func (a *App) logsBackoffMax() time.Duration {
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	if a.logs != nil && a.logs.backoffMax > 0 {
		return a.logs.backoffMax
	}
	return defaultLogsBackoffMax
}
