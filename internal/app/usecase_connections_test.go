package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// fakeConnsClient 模拟内核连接明细与关闭端点，可控制返回快照与错误。
type fakeConnsClient struct {
	fakeKernelClient
	mu           sync.Mutex
	snap         client.ConnectionSnapshot
	detailErr    error
	closeErr     error
	closeAllErr  error
	closedIDs    []string
	closeAllHits int
	detailCalls  int
}

func (f *fakeConnsClient) Connections(context.Context) (client.Connections, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.detailErr != nil {
		return client.Connections{}, f.detailErr
	}
	return client.Connections{
		DownloadTotal: f.snap.DownloadTotal,
		UploadTotal:   f.snap.UploadTotal,
		Active:        len(f.snap.Connections),
		Memory:        f.snap.Memory,
	}, nil
}

func (f *fakeConnsClient) ConnectionsDetail(context.Context) (client.ConnectionSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detailCalls++
	if f.detailErr != nil {
		return client.ConnectionSnapshot{}, f.detailErr
	}
	cp := f.snap
	cp.Connections = append([]client.ConnectionRaw(nil), f.snap.Connections...)
	return cp, nil
}

func (f *fakeConnsClient) CloseConnection(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closedIDs = append(f.closedIDs, id)
	return f.closeErr
}

func (f *fakeConnsClient) CloseAllConnections(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeAllHits++
	return f.closeAllErr
}

func (f *fakeConnsClient) setSnap(s client.ConnectionSnapshot, err error) {
	f.mu.Lock()
	f.snap = s
	f.detailErr = err
	f.mu.Unlock()
}

func TestConnections_DefaultColumns7Visible(t *testing.T) {
	t.Parallel()
	snap := DefaultSnapshot()
	if len(snap.Conns.Columns) != 13 {
		t.Fatalf("默认列数 = %d, want 13", len(snap.Conns.Columns))
	}
	vis := 0
	for _, c := range snap.Conns.Columns {
		if c.Visible {
			vis++
		}
	}
	if vis != 7 {
		t.Fatalf("默认可见列数 = %d, want 7", vis)
	}
	if snap.Conns.Columns[0].ID != uistate.ColHost {
		t.Fatalf("首列 = %q, want %q", snap.Conns.Columns[0].ID, uistate.ColHost)
	}
}

func TestConnections_DiffRatesClampZeroGlobalStatsAndArchive500(t *testing.T) {
	t.Parallel()

	clk := &testClock{t: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}
	a := New()
	a.now = clk.Now
	cli := &fakeConnsClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
		snap: client.ConnectionSnapshot{
			DownloadTotal: 1000,
			UploadTotal:   500,
			Memory:        1024 * 1024,
			Connections: []client.ConnectionRaw{
				{
					ID:          "c-old",
					Download:    200,
					Upload:      100,
					Start:       clk.Now().Add(-10 * time.Second),
					Chains:      []string{"HK 01", "PROXY"},
					Rule:        "DOMAIN-SUFFIX",
					RulePayload: "alpha.com",
					Metadata: client.ConnectionMetadata{
						Host: "alpha.com", Network: "tcp", Type: "HTTP",
						DestinationIP: "1.1.1.1", DestinationPort: "443", Process: "curl",
					},
				},
				{
					ID:          "c-new",
					Download:    300,
					Upload:      50,
					Start:       clk.Now().Add(-2 * time.Second),
					Chains:      []string{"DIRECT"},
					Rule:        "Match",
					RulePayload: "",
					Metadata: client.ConnectionMetadata{
						Host: "beta.com", Network: "udp", Type: "SOCKS5",
						DestinationIP: "8.8.8.8", DestinationPort: "53", Process: "chrome",
					},
				},
			},
		},
	}
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()

	// 激活连接页并等待首拍完成：首拍速率必为 0，且 c-new 排在 c-old 前（Start 降序）。
	a.SetConnectionsIntervalForTest(time.Hour)
	a.SetConnectionsActive(true)
	defer a.SetConnectionsActive(false)

	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Conns.Rows) == 2 })
	snap1 := a.Snapshot()
	if snap1.Conns.Rows[0].ID != "c-new" || snap1.Conns.Rows[1].ID != "c-old" {
		t.Fatalf("默认排序未按 Start 降序：%s, %s", snap1.Conns.Rows[0].ID, snap1.Conns.Rows[1].ID)
	}
	if snap1.Conns.Rows[0].DownloadSpeed != 0 || snap1.Conns.Stats.DownloadSpeed != 0 {
		t.Fatalf("首拍速率应为 0：item=%d global=%d", snap1.Conns.Rows[0].DownloadSpeed, snap1.Conns.Stats.DownloadSpeed)
	}

	// 验证同 Start 时按 ID 字典序决定顺序，完全无视内核切片逆序返回。
	sameT := clk.Now().Add(-5 * time.Second)
	clk.Advance(time.Second)
	cli.setSnap(client.ConnectionSnapshot{
		DownloadTotal: 900, // 故意回落测试归零不负
		UploadTotal:   2500,
		Memory:        2048 * 1024,
		Connections: []client.ConnectionRaw{
			{ID: "c-z", Start: sameT, Download: 100, Upload: 100, Metadata: client.ConnectionMetadata{Host: "z.com"}},
			{ID: "c-a", Start: sameT, Download: 100, Upload: 100, Metadata: client.ConnectionMetadata{Host: "a.com"}},
		},
	}, nil)
	triggerConnectionsRefresh(t, a)

	waitSnapshot(t, a, func(s Snapshot) bool {
		return len(s.Conns.Rows) == 2 && s.Conns.Rows[0].ID == "c-a"
	})
	snap2 := a.Snapshot()
	if snap2.Conns.Rows[1].ID != "c-z" {
		t.Fatalf("同 Start 排序未按 ID 升序：%v", []string{snap2.Conns.Rows[0].ID, snap2.Conns.Rows[1].ID})
	}
	if snap2.Conns.Stats.DownloadSpeed < 0 || snap2.Conns.Stats.UploadSpeed <= 0 {
		t.Fatalf("计数回落应钳制为非负且上传差分应 > 0：%d / %d",
			snap2.Conns.Stats.DownloadSpeed, snap2.Conns.Stats.UploadSpeed)
	}
	// 上一轮 c-old 和 c-new 消失，应自动归档到 closed（2 条）。
	if snap2.Conns.ClosedTotal != 2 {
		t.Fatalf("消失连接未自动归档：ClosedTotal = %d, want 2", snap2.Conns.ClosedTotal)
	}

	// 即使搜索不存在关键词或切到已关闭视图，全球 4 统计卡必须保持总计不变。
	a.SetConnectionsSearch("no-such-keyword")
	time.Sleep(110 * time.Millisecond)
	a.SetConnectionsView(ConnViewClosed)
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Conns.View == ConnViewClosed && s.Conns.Query == "no-such-keyword"
	})
	snapFiltered := a.Snapshot()
	if snapFiltered.Conns.Stats.ActiveCount != 2 {
		t.Fatalf("搜索与切视图不应改变 Stats.ActiveCount：%d, want 2", snapFiltered.Conns.Stats.ActiveCount)
	}
	if len(snapFiltered.Conns.Rows) != 0 {
		t.Fatalf("过滤后可见行应为 0：%d", len(snapFiltered.Conns.Rows))
	}

	// 测试 500 条已关闭上限与 ClearClosedConnections。
	a.SetConnectionsSearch("")
	time.Sleep(110 * time.Millisecond)
	big := make([]client.ConnectionRaw, 0, 510)
	for i := range 510 {
		big = append(big, client.ConnectionRaw{
			ID:       fmt.Sprintf("arc-%03d", i),
			Start:    clk.Now().Add(-time.Duration(i) * time.Second),
			Download: int64(i * 100),
		})
	}
	a.SetConnectionsActive(false)
	a.SetConnectionsIntervalForTest(15 * time.Millisecond)
	a.SetConnectionsActive(true)
	clk.Advance(time.Second)
	cli.setSnap(client.ConnectionSnapshot{Connections: big}, nil)
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.ActiveTotal == 510 })
	// 清空内核活动使全部 510 条归档，总量应封顶 500 条。
	clk.Advance(time.Second)
	cli.setSnap(client.ConnectionSnapshot{Connections: nil}, nil)
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.ClosedTotal == 500 })

	a.ClearClosedConnections()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.ClosedTotal == 0 })
}

func TestConnections_SortModesOptimisticCloseRollbackAndErrorRetain(t *testing.T) {
	t.Parallel()

	clk := &testClock{t: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}
	a := New()
	a.now = clk.Now
	cli := &fakeConnsClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
		snap: client.ConnectionSnapshot{
			DownloadTotal: 1000,
			Connections: []client.ConnectionRaw{
				{ID: "slow", Start: clk.Now(), Download: 100, Upload: 50, Metadata: client.ConnectionMetadata{Host: "slow.example.com"}},
				{ID: "fast", Start: clk.Now().Add(-5 * time.Second), Download: 100, Upload: 50, Metadata: client.ConnectionMetadata{Host: "fast.example.com"}},
			},
		},
	}
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()
	a.SetConnectionsIntervalForTest(time.Hour)
	a.SetConnectionsActive(true)
	defer a.SetConnectionsActive(false)

	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.ActiveTotal == 2 })

	// 推进时钟与字节使 fast 下载更快、累计也更大。
	clk.Advance(time.Second)
	cli.setSnap(client.ConnectionSnapshot{
		DownloadTotal: 5000,
		Connections: []client.ConnectionRaw{
			{ID: "slow", Start: clk.Now().Add(-time.Second), Download: 200, Upload: 60, Metadata: client.ConnectionMetadata{Host: "slow.example.com"}},
			{ID: "fast", Start: clk.Now().Add(-6 * time.Second), Download: 4100, Upload: 60, Metadata: client.ConnectionMetadata{Host: "fast.example.com"}},
		},
	}, nil)
	triggerConnectionsRefresh(t, a)
	a.SetConnectionsSort(ConnSortDlSpeed)
	waitSnapshot(t, a, func(s Snapshot) bool {
		return len(s.Conns.Rows) == 2 && s.Conns.Sort == ConnSortDlSpeed && s.Conns.Rows[0].ID == "fast"
	})

	// 停止采样以便精确测单条关闭乐观与回滚，避免后台再次拉回。
	a.SetConnectionsActive(false)
	cli.mu.Lock()
	cli.closeErr = errors.New("delete failed")
	cli.mu.Unlock()

	a.CloseConnection("fast")
	// 失败回滚应最终恢复 fast 并写出 Conns.Error。
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.Error != "" && s.Conns.ActiveTotal == 2 })

	// CloseAllConnections 不受搜索词限制，应清空全部活动并归档。
	cli.mu.Lock()
	cli.closeErr = nil
	cli.closeAllErr = nil
	cli.mu.Unlock()
	a.SetConnectionsSearch("only-slow")
	time.Sleep(110 * time.Millisecond)
	a.CloseAllConnections()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.ActiveTotal == 0 && s.Conns.ClosedTotal == 2 })

	// 就绪态拉取失败时保留旧已关闭/活动列表，写 Error。
	a.SetConnectionsSearch("")
	time.Sleep(110 * time.Millisecond)
	cli.setSnap(client.ConnectionSnapshot{}, errors.New("rpc timeout"))
	a.RefreshConnections()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Conns.Error != "" })
	if a.Snapshot().Conns.ClosedTotal != 2 {
		t.Fatalf("拉取失败后原有数据被清空：ClosedTotal = %d, want 2", a.Snapshot().Conns.ClosedTotal)
	}
}

func TestConnections_ReleasePageDropsDetailsAndRejectsStaleSample(t *testing.T) {
	a := newTestApp()
	a.SetConnectionsActive(true)
	cli := &fakeConnsClient{snap: client.ConnectionSnapshot{
		Connections: []client.ConnectionRaw{
			{ID: "archived", Metadata: client.ConnectionMetadata{Host: "keep.example"}},
			{ID: "active", Download: 100, Metadata: client.ConnectionMetadata{Host: "drop.example"}},
		},
	}}
	a.fetchAndApplyConnections(a.beginConnectionsFetch(context.Background()), cli)
	cli.snap.Connections = cli.snap.Connections[1:]
	a.fetchAndApplyConnections(a.beginConnectionsFetch(context.Background()), cli)
	a.SetConnectionsView(ConnViewClosed)
	a.flush()
	if vm := a.Snapshot().Conns; vm.ActiveTotal != 1 || vm.ClosedTotal != 1 || len(vm.Rows) != 1 {
		t.Fatalf("应已生成活动和归档数据：%+v", vm)
	}
	stale := a.beginConnectionsFetch(context.Background())
	a.SetConnectionsSearch("keep")
	a.ReleaseConnectionsPage()
	a.flush()

	if stale.ctx.Err() == nil || a.isConnectionsActive() || a.conns.active != nil ||
		a.conns.prevConns != nil || a.conns.initialized || a.conns.searchTimer != nil {
		t.Fatal("离场后仍有连接明细、差分基线或待运行任务")
	}
	if vm := a.Snapshot().Conns; vm.Rows != nil || vm.ActiveTotal != 0 ||
		vm.ClosedTotal != 1 || vm.View != ConnViewClosed || vm.Query != "keep" {
		t.Fatalf("应释放展示快照并保留归档与偏好：%+v", vm)
	}

	a.SetConnectionsActive(true)
	defer a.SetConnectionsActive(false)
	current := a.beginConnectionsFetch(context.Background())
	// 模拟旧请求无视取消，在新一轮采样已登记之后返回。
	a.fetchAndApplyConnections(stale, cli)
	if a.conns.request != current || len(a.conns.active) != 0 {
		t.Fatal("旧请求不应填回数据或清除新请求的登记")
	}
	cli.snap.Connections[0].Download = 1000
	a.fetchAndApplyConnections(current, cli)
	a.flush()
	vm := a.Snapshot().Conns
	if vm.ActiveTotal != 1 || len(vm.Rows) != 1 || vm.Rows[0].ID != "archived" ||
		a.conns.active[0].DownloadSpeed != 0 {
		t.Fatalf("返回后应恢复归档并重新建立差分基线：%+v", vm)
	}
}

func triggerConnectionsRefresh(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		a.obsMu.Lock()
		busy := a.conns != nil && a.conns.request != nil
		a.obsMu.Unlock()
		if !busy {
			a.RefreshConnections()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("等待上一轮连接采样空闲超时")
		}
		time.Sleep(time.Millisecond)
	}
}
