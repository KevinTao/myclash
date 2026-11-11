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

func TestAppendSample_KeepsLatestWindow(t *testing.T) {
	t.Parallel()
	var hist [TrafficSamples]float64
	count := 0
	for i := 1; i <= TrafficSamples+2; i++ {
		count = appendSample(&hist, float64(i), count)
	}
	if count != TrafficSamples {
		t.Fatalf("count = %d, want %d", count, TrafficSamples)
	}
	if hist[TrafficSamples-1] != float64(TrafficSamples+2) {
		t.Fatalf("最后一个采样 = %v", hist[TrafficSamples-1])
	}
	if hist[0] != 3 {
		t.Fatalf("最旧采样 = %v, want 3", hist[0])
	}
}

func TestPublishTraffic_FillsDisplayText(t *testing.T) {
	t.Parallel()
	a := New()
	a.schedule = func(*App) {}
	var down, up [TrafficSamples]float64
	down[0] = 8 * 1024 * 1024
	up[0] = 1024 * 1024
	a.publishTraffic(client.Connections{DownloadTotal: 12 * 1024 * 1024, UploadTotal: 2 * 1024 * 1024, Active: 7}, 8*1024*1024, 1024*1024, down, up, 1)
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
