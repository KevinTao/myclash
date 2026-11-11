package app

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/myclash/myclash/internal/mihomo/client"
)

// trafficSource 是流量采样的最小能力；生产客户端实现它，
// 测试替身可以不实现。
type trafficSource interface {
	// Connections 返回内核的累计流量与活动连接数。
	Connections(ctx context.Context) (client.Connections, error)
}

// trafficInterval 是流量采样周期。
const trafficInterval = time.Second

// startTraffic 启动内核流量的每秒采样。
func (a *App) startTraffic(cli kernelClient) {
	src, ok := cli.(trafficSource)
	if !ok {
		return
	}
	a.stopTraffic()

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.trafficCancel = cancel
	a.mu.Unlock()
	go a.sampleTraffic(ctx, src)
}

// stopTraffic 停止流量采样；可重复调用。
func (a *App) stopTraffic() {
	a.mu.Lock()
	cancel := a.trafficCancel
	a.trafficCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// sampleTraffic 每秒读取一次累计流量，换算成速率并写进快照。
func (a *App) sampleTraffic(ctx context.Context, src trafficSource) {
	var (
		prevDown, prevUp int64
		have             bool
		downHist, upHist [TrafficSamples]float64
		count            int
	)

	sample := func() {
		got, err := src.Connections(ctx)
		if err != nil || ctx.Err() != nil {
			return
		}
		if !have {
			prevDown, prevUp, have = got.DownloadTotal, got.UploadTotal, true
			a.publishTraffic(got, 0, 0, downHist, upHist, count)
			return
		}

		down := float64(got.DownloadTotal - prevDown)
		up := float64(got.UploadTotal - prevUp)
		prevDown, prevUp = got.DownloadTotal, got.UploadTotal
		down, up = max(down, 0), max(up, 0)

		count = appendSample(&downHist, down, count)
		count = appendSample(&upHist, up, count)
		a.publishTraffic(got, down, up, downHist, upHist, count)
	}

	sample()
	ticker := time.NewTicker(trafficInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sample()
		}
	}
}

// appendSample 把 v 追加为最新采样，超过窗口时丢弃最旧的一条。
func appendSample(hist *[TrafficSamples]float64, v float64, count int) int {
	if count >= TrafficSamples {
		copy(hist[:], hist[1:])
		hist[TrafficSamples-1] = v
		return TrafficSamples
	}
	hist[count] = v
	return count + 1
}

// publishTraffic 计算展示文本并提交一次流量快照。
func (a *App) publishTraffic(
	c client.Connections, down, up float64,
	downHist, upHist [TrafficSamples]float64, count int,
) {
	a.publish(func(s *Snapshot) {
		t := &s.Traffic
		t.Ready = true
		t.Down, t.Up = down, up
		t.DownValue, t.DownUnit = rateParts(down)
		t.UpValue, t.UpUnit = rateParts(up)
		t.DownHistory, t.UpHistory = downHist, upHist
		t.Count = count
		t.Active = c.Active
		t.TotalDown, t.TotalUp = c.DownloadTotal, c.UploadTotal
		t.TotalDownText, t.TotalUpText = formatBytes(c.DownloadTotal), formatBytes(c.UploadTotal)
		t.YMax, t.YLabels = trafficScale(downHist, upHist, count)
	})
}

// trafficScale 返回纵轴上限与 5 个刻度文本。
func trafficScale(down, up [TrafficSamples]float64, count int) (float64, [5]string) {
	peak := 0.0
	for i := 0; i < min(count, TrafficSamples); i++ {
		peak = max(peak, down[i], up[i])
	}
	if peak <= 0 {
		return 1, [5]string{"0", "0", "0", "0", "0"}
	}
	yMax := niceTrafficMax(peak * 1.15)
	var labels [5]string
	for i := range labels {
		labels[i] = formatAxisRate(yMax * float64(len(labels)-1-i) / float64(len(labels)-1))
	}
	return yMax, labels
}

// niceTrafficMax 把上限向上取到易读的 1/1.5/2/2.5/3/4/5/6/8×10ⁿ。
func niceTrafficMax(v float64) float64 {
	if v <= 0 {
		return 1
	}
	exp := math.Floor(math.Log10(v))
	base := math.Pow(10, exp)
	n := v / base
	var m float64
	switch {
	case n <= 1:
		m = 1
	case n <= 1.5:
		m = 1.5
	case n <= 2:
		m = 2
	case n <= 2.5:
		m = 2.5
	case n <= 3:
		m = 3
	case n <= 4:
		m = 4
	case n <= 5:
		m = 5
	case n <= 6:
		m = 6
	case n <= 8:
		m = 8
	default:
		m = 10
	}
	return m * base
}

// rateParts 把字节/秒拆成数值与单位，数值保留合适的小数位。
func rateParts(v float64) (string, string) {
	if v < 1 {
		return "0", "B/s"
	}
	switch {
	case v < 1024:
		return fmt.Sprintf("%.0f", v), "B/s"
	case v < 1024*1024:
		return fmt.Sprintf("%.1f", v/1024), "KB/s"
	case v < 1024*1024*1024:
		return fmt.Sprintf("%.2f", v/(1024*1024)), "MB/s"
	default:
		return fmt.Sprintf("%.2f", v/(1024*1024*1024)), "GB/s"
	}
}

// formatAxisRate 把字节/秒写成图表刻度使用的短文本。
func formatAxisRate(v float64) string {
	switch {
	case v <= 0:
		return "0"
	case v < 1024:
		return fmt.Sprintf("%.0f", v)
	case v < 1024*1024:
		return fmt.Sprintf("%.0fK", v/1024)
	case v < 1024*1024*1024:
		return fmt.Sprintf("%.1fM", v/(1024*1024))
	default:
		return fmt.Sprintf("%.1fG", v/(1024*1024*1024))
	}
}

// formatBytes 把累计字节数写成易读文本。
func formatBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	v := float64(n)
	switch {
	case v < 1024:
		return fmt.Sprintf("%.0f B", v)
	case v < 1024*1024:
		return fmt.Sprintf("%.1f KB", v/1024)
	case v < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", v/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", v/(1024*1024*1024))
	}
}
