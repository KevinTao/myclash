package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

const (
	defaultConnsInterval = 500 * time.Millisecond
	connSearchDebounce   = 80 * time.Millisecond
)

// connSource 抽象内核连接明细与关闭能力；生产客户端实现它，旧测试桩无需改动。
type connSource interface {
	// ConnectionsDetail 拉取内核当前活动连接全量明细及统计摘要。
	ConnectionsDetail(ctx context.Context) (client.ConnectionSnapshot, error)
	// CloseConnection 请求内核断开指定 ID 的单条连接。
	CloseConnection(ctx context.Context, id string) error
	// CloseAllConnections 请求内核断开当前全部活动连接。
	CloseAllConnections(ctx context.Context) error
}

// connsRuntime 持有连接观测页缓存、差分基线与搜索防抖计时器，受 obsMu 保护。
type connsRuntime struct {
	interval          time.Duration
	request           *connectionsRequest
	pageReleased      bool
	generation        uint64
	initialized       bool
	prevGlobalTime    time.Time
	prevGlobalDown    int64
	prevGlobalUp      int64
	prevConns         map[string]connSample
	active            []ConnectionItem
	closed            []ConnectionItem
	seededActiveTotal int
	seededClosedTotal int
	stats             ConnectionStats
	view              string
	sortMode          string
	query             string
	columns           []ConnColumnVM
	lastErr           string
	searchTimer       *time.Timer
	pendingQuery      string
}

// connectionsRequest owns cancellation of an in-flight connection sample.
type connectionsRequest struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// FlushForTest 立即排空待合并快照，仅用于黑盒 UI 单元测试确定性等待。
func (a *App) FlushForTest() { a.flush() }

// SetConnectionsIntervalForTest 调整连接轮询间隔，仅用于单元测试提速。
func (a *App) SetConnectionsIntervalForTest(d time.Duration) {
	if d <= 0 {
		return
	}
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	rt.interval = d
	a.obsMu.Unlock()
}

// isConnectionsActive 报告连接观测页当前是否处于激活显示状态。
func (a *App) isConnectionsActive() bool {
	a.obsMu.Lock()
	active := a.connsActive
	a.obsMu.Unlock()
	return active
}

// SetConnectionsActive 控制连接页激活态：进入时在内核就绪态开启 500ms 轮询，离开时立即停表。
func (a *App) SetConnectionsActive(active bool) {
	a.obsMu.Lock()
	prev := a.connsActive
	a.connsActive = active
	cancel := a.connsCancel
	if !active {
		a.stopConnectionsSamplerLocked()
	} else if rt := a.conns; rt != nil && rt.pageReleased {
		rt.pageReleased = false
		a.publishConnsLocked(rt)
	}
	a.obsMu.Unlock()

	if !active || prev && cancel != nil {
		return
	}
	a.mu.RLock()
	cli := a.kernelClient
	ready := a.snap.Run.Phase == PhaseReady
	a.mu.RUnlock()
	if ready && cli != nil {
		a.startConnectionsIfActive(cli)
	}
}

// ReleaseConnectionsPage 丢弃离场页的活动连接明细与差分基线，保留偏好和有上限的关闭历史。
func (a *App) ReleaseConnectionsPage() {
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	a.connsActive = false
	a.stopConnectionsSamplerLocked()
	rt := a.ensureConnsLocked(seed)
	if rt.pageReleased {
		return
	}
	if rt.request != nil {
		rt.request.cancel()
		rt.request = nil
	}
	if rt.searchTimer != nil {
		rt.searchTimer.Stop()
		rt.searchTimer = nil
		rt.query, rt.pendingQuery = rt.pendingQuery, ""
	}
	rt.generation++
	rt.pageReleased = true
	rt.active, rt.prevConns = nil, nil
	rt.initialized = false
	rt.prevGlobalTime = time.Time{}
	rt.prevGlobalDown, rt.prevGlobalUp, rt.seededActiveTotal = 0, 0, 0
	a.publishConnsLocked(rt)
}

// startConnectionsIfActive 在连接页激活时启动或重启 500ms 单飞轮询协程。
func (a *App) startConnectionsIfActive(cli kernelClient) {
	src, ok := cli.(connSource)
	if !ok {
		return
	}
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	if !a.connsActive {
		a.obsMu.Unlock()
		return
	}
	rt := a.ensureConnsLocked(seed)
	interval := rt.interval
	oldCancel := a.connsCancel
	ctx, cancel := context.WithCancel(context.Background())
	a.connsCancel = cancel
	a.obsMu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}
	go a.runConnectionsSampler(ctx, src, interval)
}

// runConnectionsSampler 立即首拍采样，随后按固定周期单飞轮询连接快照。
func (a *App) runConnectionsSampler(ctx context.Context, src connSource, interval time.Duration) {
	fetch := func() {
		if req := a.beginConnectionsFetch(ctx); req != nil {
			a.fetchAndApplyConnections(req, src)
		}
	}
	fetch()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fetch()
		}
	}
}

// RefreshConnections 立即向内核请求一次最新连接明细并刷新快照。
func (a *App) RefreshConnections() {
	src, ok := a.currentConnSource()
	if !ok {
		return
	}
	if req := a.beginConnectionsFetch(context.Background()); req != nil {
		go a.fetchAndApplyConnections(req, src)
	}
}

// beginConnectionsFetch 在发起请求前登记身份，离场时可取消请求并丢弃迟到的结果。
func (a *App) beginConnectionsFetch(ctx context.Context) *connectionsRequest {
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	rt := a.ensureConnsLocked(seed)
	if rt.pageReleased || ctx.Err() != nil || rt.request != nil && rt.request.ctx.Err() == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	req := &connectionsRequest{ctx: ctx, cancel: cancel}
	rt.request = req
	return req
}

// fetchAndApplyConnections 执行单飞连接拉取：失败时保留已有连接清单并写入错误提示。
func (a *App) fetchAndApplyConnections(req *connectionsRequest, src connSource) {
	defer req.cancel()
	reqCtx, cancel := context.WithTimeout(req.ctx, 2*time.Second)
	defer cancel()
	raw, err := src.ConnectionsDetail(reqCtx)

	a.mu.RLock()
	groups := append([]GroupView(nil), a.allGroups...)
	a.mu.RUnlock()
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	rt := a.conns
	if rt.request != req {
		return
	}
	rt.request = nil
	if req.ctx.Err() != nil {
		return
	}
	if err != nil {
		rt.lastErr = err.Error()
		a.publishConnsLocked(rt)
		return
	}
	a.applyConnectionsSampleLocked(rt, raw, groups, a.now())
}

// applyConnectionsSampleLocked 计算差分、归档消失连接并更新基线与视图。
func (a *App) applyConnectionsSampleLocked(rt *connsRuntime, raw client.ConnectionSnapshot, groups []GroupView, now time.Time) {
	hasPrev := rt.initialized
	dt := 0.0
	if hasPrev {
		dt = now.Sub(rt.prevGlobalTime).Seconds()
	}
	rt.stats = computeConnectionStats(
		raw, rt.prevGlobalDown, rt.prevGlobalUp, rt.prevGlobalTime, now, hasPrev,
	)
	nextActive, nextPrev := buildActiveConnections(
		raw.Connections, rt.prevConns, dt, hasPrev, now, groups,
	)
	if hasPrev {
		rt.closed = archiveMissingConnections(rt.active, nextActive, rt.closed, now)
	}
	rt.active = nextActive
	rt.prevConns = nextPrev
	rt.prevGlobalDown = raw.DownloadTotal
	rt.prevGlobalUp = raw.UploadTotal
	rt.prevGlobalTime = now
	rt.initialized = true
	rt.seededActiveTotal = 0
	rt.seededClosedTotal = 0
	rt.lastErr = ""
	a.publishConnsLocked(rt)
}

// SetConnectionsView 切换连接列表显示活动或已关闭归档，不影响全局 4 卡统计。
func (a *App) SetConnectionsView(view string) {
	if view != ConnViewActive && view != ConnViewClosed {
		return
	}
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	rt.view = view
	a.publishConnsLocked(rt)
	a.obsMu.Unlock()
}

// SetConnectionsSort 切换连接排序模式，校验合法性并原子持久化到 ui_state.json。
func (a *App) SetConnectionsSort(sortKey string) {
	if !uistate.ValidSort(sortKey) {
		return
	}
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	rt.sortMode = sortKey
	cols := cloneColPrefs(rt.columns)
	a.publishConnsLocked(rt)
	a.obsMu.Unlock()

	a.saveConnsUIState(cols, sortKey)
}

// SetConnectionsSearch 以 80ms 防抖设置搜索关键词并更新过滤后可见行。
func (a *App) SetConnectionsSearch(query string) {
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	if rt.searchTimer != nil {
		rt.searchTimer.Stop()
	}
	rt.pendingQuery = query
	var timer *time.Timer
	timer = time.AfterFunc(connSearchDebounce, func() {
		a.obsMu.Lock()
		if rt.searchTimer == timer {
			rt.searchTimer = nil
			rt.query, rt.pendingQuery = rt.pendingQuery, ""
			a.publishConnsLocked(rt)
		}
		a.obsMu.Unlock()
	})
	rt.searchTimer = timer
	a.obsMu.Unlock()
}

// CloseConnection 乐观把目标连接移入已关闭归档，随后异步请求内核断开，失败则回滚。
func (a *App) CloseConnection(id string) {
	if id == "" {
		return
	}
	seed := a.Snapshot().Conns
	now := a.now()
	var (
		found   ConnectionItem
		removed bool
	)
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	generation := rt.generation
	rt.active, found, removed = removeConnByID(rt.active, id)
	if removed {
		closedItem := markItemClosed(found, now)
		rt.closed = prependClosedItems([]ConnectionItem{closedItem}, rt.closed)
		rt.stats.ActiveCount = len(rt.active)
		rt.lastErr = ""
		a.publishConnsLocked(rt)
	}
	a.obsMu.Unlock()

	src, ok := a.currentConnSource()
	if !ok {
		return
	}
	go func() {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := src.CloseConnection(reqCtx, id); err != nil {
			a.rollbackCloseOne(found, removed, now, generation, err)
		}
	}()
}

// CloseAllConnections 无视搜索词乐观将全部活动连接归档，再请求内核全断，失败则整批回滚。
func (a *App) CloseAllConnections() {
	seed := a.Snapshot().Conns
	now := a.now()
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	generation := rt.generation
	snapshotActive := append([]ConnectionItem(nil), rt.active...)
	if len(snapshotActive) > 0 {
		archived := make([]ConnectionItem, len(snapshotActive))
		for i, item := range snapshotActive {
			archived[i] = markItemClosed(item, now)
		}
		rt.closed = prependClosedItems(archived, rt.closed)
		rt.active = nil
		rt.stats.ActiveCount = 0
		rt.lastErr = ""
		a.publishConnsLocked(rt)
	}
	a.obsMu.Unlock()

	src, ok := a.currentConnSource()
	if !ok {
		return
	}
	go func() {
		reqCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := src.CloseAllConnections(reqCtx); err != nil {
			a.rollbackCloseAll(snapshotActive, now, generation, err)
		}
	}()
}

// ClearClosedConnections 清空已关闭归档历史并即时刷新连接列表。
func (a *App) ClearClosedConnections() {
	seed := a.Snapshot().Conns
	a.obsMu.Lock()
	rt := a.ensureConnsLocked(seed)
	rt.closed = nil
	rt.seededClosedTotal = 0
	a.publishConnsLocked(rt)
	a.obsMu.Unlock()
}

// rollbackCloseOne 在单条断开请求失败后把乐观归档的条目放回活动列表并写错误提示。
func (a *App) rollbackCloseOne(orig ConnectionItem, hadItem bool, closedAt time.Time, generation uint64, err error) {
	a.obsMu.Lock()
	if a.conns != nil {
		rt := a.conns
		if hadItem {
			rt.closed = removeArchivedByIDAndTime(rt.closed, orig.ID, closedAt)
			if rt.generation == generation && !hasConnID(rt.active, orig.ID) {
				rt.active = append(rt.active, orig)
			}
			rt.stats.ActiveCount = len(rt.active)
		}
		rt.lastErr = err.Error()
		a.publishConnsLocked(rt)
	}
	a.obsMu.Unlock()
}

// rollbackCloseAll 在全部断开请求失败后恢复原活动连接集合并报告错误。
func (a *App) rollbackCloseAll(orig []ConnectionItem, closedAt time.Time, generation uint64, err error) {
	a.obsMu.Lock()
	if a.conns != nil {
		rt := a.conns
		for _, item := range orig {
			rt.closed = removeArchivedByIDAndTime(rt.closed, item.ID, closedAt)
			if rt.generation == generation && !hasConnID(rt.active, item.ID) {
				rt.active = append(rt.active, item)
			}
		}
		rt.stats.ActiveCount = len(rt.active)
		rt.lastErr = err.Error()
		a.publishConnsLocked(rt)
	}
	a.obsMu.Unlock()
}

// currentConnSource 在内核就绪时返回当前可用的连接数据源。
func (a *App) currentConnSource() (connSource, bool) {
	a.mu.RLock()
	cli := a.kernelClient
	ready := a.snap.Run.Phase == PhaseReady
	a.mu.RUnlock()
	if !ready || cli == nil {
		return nil, false
	}
	src, ok := cli.(connSource)
	return src, ok
}

// ensureConnsLocked 惰性初始化连接观测运行时缓存并同步快照预置状态。
func (a *App) ensureConnsLocked(seed ConnectionsVM) *connsRuntime {
	if a.conns != nil {
		return a.conns
	}
	view := seed.View
	if view == "" {
		view = ConnViewActive
	}
	sortMode := seed.Sort
	if !uistate.ValidSort(sortMode) {
		sortMode = ConnSortDefault
	}
	cols := seed.Columns
	if len(cols) == 0 {
		cols = defaultConnectionsVM().Columns
	}
	rt := &connsRuntime{
		interval:          defaultConnsInterval,
		prevConns:         make(map[string]connSample),
		stats:             seed.Stats,
		view:              view,
		sortMode:          sortMode,
		query:             seed.Query,
		columns:           append([]ConnColumnVM(nil), cols...),
		lastErr:           seed.Error,
		seededActiveTotal: seed.ActiveTotal,
		seededClosedTotal: seed.ClosedTotal,
	}
	if len(seed.Rows) > 0 {
		if view == ConnViewClosed {
			rt.closed = append([]ConnectionItem(nil), seed.Rows...)
		} else {
			rt.active = append([]ConnectionItem(nil), seed.Rows...)
		}
	}
	a.conns = rt
	return rt
}

// publishConnsLocked 过滤排序后生成最新 ConnectionsVM 并提交至应用快照。
func (a *App) publishConnsLocked(rt *connsRuntime) {
	closedView := rt.view == ConnViewClosed
	src := rt.active
	if closedView {
		src = rt.closed
	}
	var rows []ConnectionItem
	if !rt.pageReleased {
		rows = filterAndSortConnections(src, rt.query, rt.sortMode, closedView)
	}
	activeTotal := len(rt.active)
	if !rt.initialized && rt.seededActiveTotal > activeTotal {
		activeTotal = rt.seededActiveTotal
	}
	closedTotal := len(rt.closed)
	if !rt.initialized && rt.seededClosedTotal > closedTotal {
		closedTotal = rt.seededClosedTotal
	}
	vm := ConnectionsVM{
		View:        rt.view,
		Query:       rt.query,
		Sort:        rt.sortMode,
		Columns:     append([]ConnColumnVM(nil), rt.columns...),
		Stats:       rt.stats,
		Rows:        rows,
		ActiveTotal: activeTotal,
		ClosedTotal: closedTotal,
		Error:       rt.lastErr,
	}
	a.publish(func(s *Snapshot) { s.Conns = vm })
}

// saveConnsUIState 把连接列偏好与排序配置原子写入 ui_state.json，保留未知键。
func (a *App) saveConnsUIState(cols []uistate.ColumnPref, sortKey string) {
	a.mu.RLock()
	path := a.uistatePath
	a.mu.RUnlock()
	if path == "" {
		return
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	st, _ := uistate.Load(path)
	st.Connections = uistate.ConnectionsState{Columns: cols, Sort: sortKey}
	if err := uistate.Save(path, st); err != nil {
		slog.Warn("保存界面偏好失败", "path", path, "err", err)
	}
}

// cloneColPrefs 把视图层列模型转换为持久化所需的 uistate 列配置切片。
func cloneColPrefs(in []ConnColumnVM) []uistate.ColumnPref {
	out := make([]uistate.ColumnPref, len(in))
	for i, c := range in {
		out[i] = uistate.ColumnPref{ID: c.ID, Visible: c.Visible}
	}
	return out
}
