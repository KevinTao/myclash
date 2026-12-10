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

const (
	// trafficInterval 是流量折线与仪表盘速率的采样周期。
	trafficInterval = time.Second
	// volumePublishInterval 控制底部 60 分钟流量柱状图与总量的刷新间隔。
	volumePublishInterval = 5 * time.Second
)

// minuteBuckets 把每秒的增量累加成分钟桶，保留最近 TrafficMinutes 个。
type minuteBuckets struct {
	down, up float64
	downHist [TrafficMinutes]float64
	upHist   [TrafficMinutes]float64
	count    int
	// key 是当前分钟的时间戳（分钟）；0 表示还没有开始计时。
	key int64
}

// add 把一秒的增量记进当前分钟，跨分钟时先把上一分钟落桶。
func (b *minuteBuckets) add(now time.Time, down, up float64) {
	key := now.Unix() / 60
	if b.key != 0 && key != b.key {
		b.count = appendSamples(&b.downHist, &b.upHist, b.down, b.up, b.count)
		b.down, b.up = 0, 0
	}
	b.key = key
	b.down += down
	b.up += up
}

// snapshot 返回用于图表展示的分钟桶切片，包含当前尚未结束的这一分钟，
// 避免启动首分钟内流量统计图一直显示为空。
func (b *minuteBuckets) snapshot() (down, up [TrafficMinutes]float64, count int) {
	down, up, count = b.downHist, b.upHist, b.count
	if b.key != 0 && (b.down > 0 || b.up > 0 || count > 0) {
		count = appendSamples(&down, &up, b.down, b.up, count)
	}
	return down, up, count
}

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
//
// 每秒采样喂给最近 60 秒的折线图；同一分钟内的采样累加成一个分钟桶，
// 分钟切换时落桶，供「最近 60 分钟」的柱状图使用。
func (a *App) sampleTraffic(ctx context.Context, src trafficSource) {
	var (
		prevDown, prevUp int64
		have             bool
		downHist, upHist [TrafficSamples]float64
		count            int
		lastPublishedSpd [2]float64
		lastVolumeMinKey int64
		lastVolumeAt     time.Time

		minutes minuteBuckets
	)

	sample := func() {
		got, err := src.Connections(ctx)
		if err != nil || ctx.Err() != nil {
			return
		}
		now := time.Now()
		if !have {
			prevDown, prevUp, have = got.DownloadTotal, got.UploadTotal, true
			minutes.key = now.Unix() / 60
			lastVolumeMinKey = minutes.key
			lastPublishedSpd = [2]float64{0, 0}
			a.publishTraffic(got, 0, 0, downHist, upHist, count,
				minutes.downHist, minutes.upHist, minutes.count, true, true)
			return
		}

		down := float64(got.DownloadTotal - prevDown)
		up := float64(got.UploadTotal - prevUp)
		prevDown, prevUp = got.DownloadTotal, got.UploadTotal
		down, up = max(down, 0), max(up, 0)

		count = appendSamples(&downHist, &upHist, down, up, count)
		minutes.add(now, down, up)

		if a.IsTrafficRenderPaused() {
			return
		}
		refreshVolume := minutes.key != lastVolumeMinKey || now.Sub(lastVolumeAt) >= volumePublishInterval
		if refreshVolume {
			lastVolumeMinKey = minutes.key
			lastVolumeAt = now
		}
		speedChanged := down != lastPublishedSpd[0] || up != lastPublishedSpd[1]
		lastPublishedSpd = [2]float64{down, up}
		minDown, minUp, minCount := minutes.snapshot()
		a.publishTraffic(got, down, up, downHist, upHist, count,
			minDown, minUp, minCount, refreshVolume, speedChanged || refreshVolume)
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

// appendSamples 把同一秒的下行与上行写进两列历史的同一位置；超过窗口时
// 各丢弃最旧的一条。两列必须由一次调用推进 count，否则上下行会错位。
func appendSamples(
	down, up *[TrafficSamples]float64, dv, uv float64, count int,
) int {
	if count >= TrafficSamples {
		copy(down[:], down[1:])
		copy(up[:], up[1:])
		down[TrafficSamples-1] = dv
		up[TrafficSamples-1] = uv
		return TrafficSamples
	}
	down[count], up[count] = dv, uv
	return count + 1
}

// publishTraffic 计算展示文本并提交一次流量快照。
// refreshVolume 为 false 时保留上一次发布的 60 分钟柱状图与总量字段，避免底部大图表每秒触发重绘；
// visualChanged 为 false 时静默提交，避免速率持续为 0 时做无效重绘。
func (a *App) publishTraffic(
	c client.Connections, down, up float64,
	downHist, upHist [TrafficSamples]float64, count int,
	downMinutes, upMinutes [TrafficMinutes]float64, minuteCount int,
	refreshVolume, visualChanged bool,
) {
	peakDown, peakUp, avgDown, avgUp := trafficPeaks(downHist, upHist, count)
	var (
		minuteYMax    float64
		minuteYLabels [5]string
		minutePeak    string
	)
	if refreshVolume {
		minuteYMax, minuteYLabels = minuteScale(downMinutes, upMinutes, minuteCount)
		minutePeak = minutePeakText(downMinutes, upMinutes, minuteCount)
	}

	publishFn := a.publishSilent
	if visualChanged && a.dashboardVisible.Load() && !a.IsTrafficRenderPaused() {
		publishFn = a.publish
	}
	publishFn(func(s *Snapshot) {
		t := &s.Traffic
		t.Ready = true
		t.Down, t.Up = down, up
		t.DownValue, t.DownUnit = rateParts(down)
		t.UpValue, t.UpUnit = rateParts(up)
		t.DownHistory, t.UpHistory = downHist, upHist
		t.Count = count
		t.PeakDownText, t.PeakUpText = peakDown, peakUp
		t.AvgDownText, t.AvgUpText = avgDown, avgUp
		t.YMax, t.YLabels = trafficScale(downHist, upHist, count)
		if refreshVolume {
			t.Active = c.Active
			t.TotalDown, t.TotalUp = c.DownloadTotal, c.UploadTotal
			t.TotalDownText, t.TotalUpText = formatBytes(c.DownloadTotal), formatBytes(c.UploadTotal)
			t.TotalDownValue, t.TotalDownUnit = byteParts(c.DownloadTotal)
			t.TotalUpValue, t.TotalUpUnit = byteParts(c.UploadTotal)
			t.MinuteDown, t.MinuteUp = downMinutes, upMinutes
			t.MinuteCount = minuteCount
			t.MinutePeakText = minutePeak
			t.MinuteYMax, t.MinuteYLabels = minuteYMax, minuteYLabels
		}
		if !a.isConnectionsActive() {
			s.Conns.Stats = ConnectionStats{
				ActiveCount:       c.Active,
				DownloadSpeed:     int64(down),
				UploadSpeed:       int64(up),
				DownloadSpeedText: rateText(down),
				UploadSpeedText:   rateText(up),
				DownloadTotal:     c.DownloadTotal,
				UploadTotal:       c.UploadTotal,
				DownloadTotalText: formatBytes(c.DownloadTotal),
				UploadTotalText:   formatBytes(c.UploadTotal),
				Memory:            c.Memory,
				MemoryText:        formatBytes(clampUint64ToInt64(c.Memory)),
			}
		}
	})
}

// trafficPeaks 返回最近窗口的峰值与均值文本；窗口为空时返回破折号。
func trafficPeaks(
	down, up [TrafficSamples]float64, count int,
) (peakDown, peakUp, avgDown, avgUp string) {
	n := min(count, TrafficSamples)
	if n == 0 {
		return "—", "—", "—", "—"
	}
	var peakD, peakU, sumD, sumU float64
	for i := 0; i < n; i++ {
		peakD = max(peakD, down[i])
		peakU = max(peakU, up[i])
		sumD += down[i]
		sumU += up[i]
	}
	return rateText(peakD), rateText(peakU),
		rateText(sumD / float64(n)), rateText(sumU / float64(n))
}

// minutePeakText 返回单分钟下载与上传合计的峰值文本。
func minutePeakText(
	down, up [TrafficMinutes]float64, count int,
) string {
	n := min(count, TrafficMinutes)
	peak := 0.0
	for i := 0; i < n; i++ {
		peak = max(peak, down[i]+up[i])
	}
	if n == 0 {
		return "—"
	}
	return volumeText(peak)
}

// volumeText 把一桶流量写成柱状图卡片使用的短文本：分钟量级不保留小数。
func volumeText(n float64) string {
	switch {
	case n < 1024*1024:
		return formatBytes(int64(n))
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.0f MB", n/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", n/(1024*1024*1024))
	}
}

// minuteScale 返回分钟柱状图的纵轴上限与 5 个刻度文本。
func minuteScale(
	down, up [TrafficMinutes]float64, count int,
) (float64, [5]string) {
	n := min(count, TrafficMinutes)
	peak := 0.0
	for i := 0; i < n; i++ {
		peak = max(peak, down[i]+up[i])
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

// rateText 把字节/秒写成带单位的完整文本，如 "8.61 MB/s"。
func rateText(v float64) string {
	value, unit := rateParts(v)
	return value + " " + unit
}

// formatBytes 把累计字节数写成易读文本。
func formatBytes(n int64) string {
	value, unit := byteParts(n)
	return value + " " + unit
}

// byteParts 把字节数拆成数值与单位，数值保留合适的小数位。
func byteParts(n int64) (string, string) {
	if n <= 0 {
		return "0", "B"
	}
	v := float64(n)
	switch {
	case v < 1024:
		return fmt.Sprintf("%.0f", v), "B"
	case v < 1024*1024:
		return fmt.Sprintf("%.1f", v/1024), "KB"
	case v < 1024*1024*1024:
		return fmt.Sprintf("%.1f", v/(1024*1024)), "MB"
	default:
		return fmt.Sprintf("%.2f", v/(1024*1024*1024)), "GB"
	}
}
