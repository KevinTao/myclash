package app

import (
	"context"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestRateParts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in          float64
		value, unit string
	}{
		{0, "0", "B/s"},
		{512, "512", "B/s"},
		{1536, "1.5", "KB/s"},
		{8.61 * 1024 * 1024, "8.61", "MB/s"},
		{2.5 * 1024 * 1024 * 1024, "2.50", "GB/s"},
	}
	for _, tc := range cases {
		value, unit := rateParts(tc.in)
		if value != tc.value || unit != tc.unit {
			t.Errorf("rateParts(%v) = %q %q, want %q %q",
				tc.in, value, unit, tc.value, tc.unit)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	t.Parallel()
	if got := formatBytes(0); got != "0 B" {
		t.Errorf("formatBytes(0) = %q", got)
	}
	if got := formatBytes(5 * 1024 * 1024); got != "5.0 MB" {
		t.Errorf("formatBytes(5 MiB) = %q", got)
	}
}

func TestTrafficScale_LabelsShareThePeak(t *testing.T) {
	t.Parallel()
	var down, up [TrafficSamples]float64
	down[0] = 8 * 1024 * 1024
	up[0] = 2 * 1024 * 1024
	yMax, labels := trafficScale(down, up, 1)
	if yMax < 8*1024*1024 {
		t.Fatalf("yMax = %v, want at least peak", yMax)
	}
	if labels[4] != "0" || labels[0] == "0" {
		t.Fatalf("刻度 = %q，最高刻度应为非零、最低为零", labels)
	}
}

func TestAppendSamples_KeepsLatestWindowAligned(t *testing.T) {
	t.Parallel()
	var down, up [TrafficSamples]float64
	count := 0
	for i := 1; i <= TrafficSamples+2; i++ {
		count = appendSamples(&down, &up, float64(i), float64(i)*10, count)
	}
	if count != TrafficSamples {
		t.Fatalf("count = %d, want %d", count, TrafficSamples)
	}
	if down[TrafficSamples-1] != float64(TrafficSamples+2) {
		t.Fatalf("最后一个下行采样 = %v", down[TrafficSamples-1])
	}
	if up[TrafficSamples-1] != float64(TrafficSamples+2)*10 {
		t.Fatalf("上下行错位：%v / %v", down[TrafficSamples-1], up[TrafficSamples-1])
	}
	if down[0] != 3 {
		t.Fatalf("最旧采样 = %v, want 3", down[0])
	}
}

func TestPublishTraffic_FillsDisplayText(t *testing.T) {
	t.Parallel()
	a := New()
	a.schedule = func(*App) {}
	var down, up [TrafficSamples]float64
	down[0] = 8 * 1024 * 1024
	up[0] = 1024 * 1024
	var downMinutes, upMinutes [TrafficMinutes]float64
	downMinutes[0] = 120 * 1024 * 1024
	upMinutes[0] = 30 * 1024 * 1024
	a.publishTraffic(client.Connections{DownloadTotal: 12 * 1024 * 1024, UploadTotal: 2 * 1024 * 1024, Active: 7}, 8*1024*1024, 1024*1024, down, up, 1, downMinutes, upMinutes, 1, true, true)
	a.flush()

	got := a.Snapshot().Traffic
	if !got.Ready || got.Active != 7 {
		t.Fatalf("流量快照 = %+v", got)
	}
	if got.DownValue != "8.00" || got.DownUnit != "MB/s" {
		t.Fatalf("下行文本 = %q %q", got.DownValue, got.DownUnit)
	}
	if got.TotalDownText != "12.0 MB" {
		t.Fatalf("累计下行 = %q", got.TotalDownText)
	}
	if got.TotalDownValue != "12.0" || got.TotalDownUnit != "MB" {
		t.Fatalf("累计下行分量 = %q %q", got.TotalDownValue, got.TotalDownUnit)
	}
	if got.PeakDownText != "8.00 MB/s" || got.AvgDownText != "8.00 MB/s" {
		t.Fatalf("峰值/均值 = %q / %q", got.PeakDownText, got.AvgDownText)
	}
	if got.MinutePeakText != "150 MB" {
		t.Fatalf("分钟峰值 = %q", got.MinutePeakText)
	}
	if got.MinuteCount != 1 || got.MinuteDown[0] != 120*1024*1024 {
		t.Fatalf("分钟桶 = %+v", got.MinuteDown)
	}
}

// trafficClient 同时实现内核客户端与流量采样接口。
type trafficClient struct {
	fakeKernelClient
	conns client.Connections
}

func (t *trafficClient) Connections(context.Context) (client.Connections, error) {
	return t.conns, nil
}

func TestStartTraffic_PublishesFirstSample(t *testing.T) {
	t.Parallel()
	a := New()
	a.schedule = func(*App) {}
	done := make(chan struct{}, 1)
	a.onPublish = func() { done <- struct{}{} }

	cli := &trafficClient{conns: client.Connections{
		DownloadTotal: 12 * 1024 * 1024,
		UploadTotal:   2 * 1024 * 1024,
		Active:        5,
	}}
	a.startTraffic(cli)
	defer a.stopTraffic()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("流量采样没有提交快照")
	}
	a.flush()

	got := a.Snapshot().Traffic
	if !got.Ready || got.Active != 5 || got.TotalDown != 12*1024*1024 {
		t.Fatalf("流量快照 = %+v", got)
	}
	if got.TotalDownText != "12.0 MB" {
		t.Fatalf("累计下行 = %q", got.TotalDownText)
	}
}

func TestMinuteBuckets_RollsOverOnMinuteChange(t *testing.T) {
	t.Parallel()
	var b minuteBuckets
	start := time.Unix(600, 0)
	b.key = start.Unix() / 60

	b.add(start.Add(1*time.Second), 10, 1)
	b.add(start.Add(30*time.Second), 10, 1)
	if b.count != 0 {
		t.Fatalf("同一分钟不应落桶，count = %d", b.count)
	}
	if b.down != 20 || b.up != 2 {
		t.Fatalf("当前分钟累计 = %v/%v", b.down, b.up)
	}

	b.add(start.Add(60*time.Second), 5, 2)
	if b.count != 1 {
		t.Fatalf("跨分钟应落一个桶，count = %d", b.count)
	}
	if b.downHist[0] != 20 || b.upHist[0] != 2 {
		t.Fatalf("落桶值 = %v/%v", b.downHist[0], b.upHist[0])
	}
	if b.down != 5 || b.up != 2 {
		t.Fatalf("新分钟应从零累计，得到 %v/%v", b.down, b.up)
	}
}

func TestMinuteBuckets_KeepsLatestWindow(t *testing.T) {
	t.Parallel()
	var b minuteBuckets
	start := time.Unix(600, 0)
	b.key = start.Unix() / 60
	for i := 1; i <= TrafficMinutes+2; i++ {
		b.add(start.Add(time.Duration(i)*time.Minute), float64(i), 0)
	}
	if b.count != TrafficMinutes {
		t.Fatalf("count = %d, want %d", b.count, TrafficMinutes)
	}
	if b.downHist[TrafficMinutes-1] != float64(TrafficMinutes+1) {
		t.Fatalf("最后一桶 = %v", b.downHist[TrafficMinutes-1])
	}
	// 首次跨分钟会把启动前那一分钟（0 字节）落桶，之后每分钟一个，
	// 共落 62 个桶，窗口保留最后 60 个，最旧的是第 2 个。
	if b.downHist[0] != 2 {
		t.Fatalf("最旧桶 = %v, want 2", b.downHist[0])
	}
}

func TestMinuteBuckets_SnapshotIncludesActiveMinute(t *testing.T) {
	t.Parallel()
	var b minuteBuckets
	start := time.Unix(600, 0)
	b.key = start.Unix() / 60

	if _, _, cnt := b.snapshot(); cnt != 0 {
		t.Fatalf("无流量时快照桶数 = %d, want 0", cnt)
	}

	b.add(start.Add(5*time.Second), 1024, 256)
	down, up, cnt := b.snapshot()
	if cnt != 1 || down[0] != 1024 || up[0] != 256 {
		t.Fatalf("首分钟快照 = count:%d down:%v up:%v", cnt, down[0], up[0])
	}

	b.add(start.Add(65*time.Second), 512, 128)
	down, up, cnt = b.snapshot()
	if cnt != 2 || down[0] != 1024 || down[1] != 512 || up[1] != 128 {
		t.Fatalf("跨分钟快照 = count:%d down:%v/%v up:%v", cnt, down[0], down[1], up[1])
	}
}

func TestPublishTraffic_InvalidatesMainOnlyWhenDashboardVisible(t *testing.T) {
	t.Parallel()
	a := New()
	a.schedule = func(*App) {}
	var dh, uh [TrafficSamples]float64
	var md, mu [TrafficMinutes]float64

	// 仪表盘不可见时，流量更新应静默提交（不请求主窗口重绘）。
	a.SetDashboardVisible(false)
	a.publishTraffic(client.Connections{Active: 3}, 1024, 512, dh, uh, 1, md, mu, 1, true, true)
	committed, invalidate := a.commitPending()
	if !committed || invalidate {
		t.Fatalf("仪表盘不可见时 committed=%v invalidate=%v, want true/false", committed, invalidate)
	}

	// 仪表盘可见且窗口聚焦时，流量更新应触发主窗口重绘。
	a.SetDashboardVisible(true)
	a.SetWindowFocused(true)
	md[0] = 4096
	a.publishTraffic(client.Connections{DownloadTotal: 4096, Active: 4}, 2048, 1024, dh, uh, 2, md, mu, 1, true, true)
	committed, invalidate = a.commitPending()
	if !committed || !invalidate {
		t.Fatalf("仪表盘可见且聚焦时 committed=%v invalidate=%v, want true/true", committed, invalidate)
	}

	// refreshVolume=false 时仅更新瞬时速率，保留上次底部 60 分钟流量图与总量字段，避免底部大卡片重绘。
	md[0] = 99999
	a.publishTraffic(client.Connections{DownloadTotal: 99999, Active: 9}, 3072, 1536, dh, uh, 3, md, mu, 1, false, true)
	committed, invalidate = a.commitPending()
	if !committed || !invalidate {
		t.Fatalf("仅速率变化时 committed=%v invalidate=%v, want true/true", committed, invalidate)
	}
	got := a.Snapshot().Traffic
	if got.Down != 3072 || got.TotalDown != 4096 || got.MinuteDown[0] != 4096 || got.Active != 4 {
		t.Fatalf("refreshVolume=false 应保留旧柱状图/总量字段：got=%+v", got)
	}

	// visualChanged=false（如速率持续为 0 且未到柱状图刷新周期）时应静默提交。
	a.publishTraffic(client.Connections{DownloadTotal: 99999, Active: 9}, 0, 0, dh, uh, 4, md, mu, 1, false, false)
	committed, invalidate = a.commitPending()
	if !committed || invalidate {
		t.Fatalf("无视觉变化时 committed=%v invalidate=%v, want true/false", committed, invalidate)
	}

	// 窗口失焦时，即使仪表盘标记为可见也不应触发主窗口重绘。
	a.SetWindowFocused(false)
	a.publishTraffic(client.Connections{Active: 5}, 4096, 2048, dh, uh, 5, md, mu, 1, true, true)
	committed, invalidate = a.commitPending()
	if !committed || invalidate {
		t.Fatalf("窗口失焦时 committed=%v invalidate=%v, want true/false", committed, invalidate)
	}
}
