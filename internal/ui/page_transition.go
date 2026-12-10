package ui

import (
	"math"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

const (
	pageExitDuration = 210 * time.Millisecond
	pageEntrySpread  = 0.5
	pageRiseDistance = 44
	pageRiseDuration = 245 * time.Millisecond
	pageFadeDuration = 140 * time.Millisecond
)

// pagePose 描述页面在切页过渡中的透明度、纵向抬升与左右展开比例。
type pagePose struct {
	opacity float32
	rise    float32
	spread  float32
}

var visiblePage = pagePose{opacity: 1}

// pageLayer 记录单个页面在切页过渡中的路径、起始时刻与起始姿态。
type pageLayer struct {
	path  string
	start time.Time
	from  pagePose
}

// halfwayOutAt 反推离场位移达到一半的时刻。离场位移使用平方缓动。
func (layer pageLayer) halfwayOutAt() time.Time {
	if layer.from.spread >= pageEntrySpread {
		return layer.start
	}
	spread := float64(layer.from.spread)
	progress := (pageEntrySpread - spread) / (1 - spread)
	return layer.start.Add(time.Duration(math.Ceil(math.Sqrt(progress) * float64(pageExitDuration))))
}

// pose 按给定持续时间与缓动曲线插值计算当前时刻的页面姿态。
func (layer pageLayer) pose(now time.Time, duration time.Duration, target pagePose, ease mygoui.Easing) pagePose {
	progress := ease(clamp01(float32(now.Sub(layer.start)) / float32(duration)))
	return pagePose{
		opacity: lerp32(layer.from.opacity, target.opacity, progress),
		rise:    lerp32(layer.from.rise, target.rise, progress),
		spread:  lerp32(layer.from.spread, target.spread, progress),
	}
}

// pageTransition 维护当前入场页与正在离场的页面层状态。
type pageTransition struct {
	incoming pageLayer
	outgoing pageLayer
}

// poses 返回当前时刻入场页与离场页的过渡姿态，并遵循减少动态效果偏好。
func (t *pageTransition) poses(now time.Time, reduceMotion bool) (incoming, outgoing pagePose) {
	enterDuration, exitDuration := pageRiseDuration, pageExitDuration
	if reduceMotion {
		enterDuration, exitDuration = pageFadeDuration, pageFadeDuration
	}
	incoming = t.incoming.pose(now, enterDuration, visiblePage, mygoui.EaseOut)
	outgoing = t.outgoing.pose(now, exitDuration, pagePose{rise: t.outgoing.from.rise, spread: 1},
		func(progress float32) float32 { return progress * progress })
	if reduceMotion {
		incoming.rise, incoming.spread = 0, 0
		outgoing.rise, outgoing.spread = 0, 0
	} else if startOpacity := t.outgoing.from.opacity; startOpacity > 0 {
		// 保留部分提早淡出的效果，让左右移动在离场后半段仍清楚可见。
		outgoing.opacity *= 0.6 + 0.4*(outgoing.opacity/startOpacity)
	}
	return incoming, outgoing
}

// advancePageTransition 最多保留一个离场页。快速切页时沿用仍占主导的画面，
// 返回正在离场的页面则沿用该页当前的位置和透明度。
func (s *Shell) advancePageTransition(path string, now time.Time, reduceMotion bool) {
	t := &s.pageTransition
	if t.incoming.path == "" {
		t.incoming = pageLayer{path: path, from: visiblePage}
		return
	}
	incoming, outgoing := t.poses(now, reduceMotion)
	if t.outgoing.path != "" && outgoing.opacity == 0 {
		s.releasePageData(t.outgoing.path)
		t.outgoing = pageLayer{}
	}
	if t.incoming.path == path {
		return
	}
	if t.incoming.path == "/" {
		s.homeNodePopoverOpen = false
	}

	start, from := now, pagePose{rise: pageRiseDistance}
	returning := t.outgoing.path == path
	if returning {
		from = outgoing
		t.outgoing = pageLayer{}
	}
	if incoming.opacity > 0 && (t.outgoing.path == "" || incoming.opacity >= outgoing.opacity) {
		s.releasePageData(t.outgoing.path)
		t.outgoing = pageLayer{path: t.incoming.path, start: now, from: incoming}
	} else {
		s.releasePageData(t.incoming.path)
	}
	if !returning && !reduceMotion && t.outgoing.path != "" {
		// 连切时跟随实际保留的离场页，复用它的入场时机。
		if halfway := t.outgoing.halfwayOutAt(); halfway.After(start) {
			start = halfway
		}
	}
	t.incoming = pageLayer{path: path, start: start, from: from}
}

// pageMotion 只在构建页面外层容器时使用。列表行仍按自己的布局和滚动状态绘制。
type pageMotion struct {
	spread  float32
	leaving bool
}

// side 返回双栏/侧栏页面在离场时的横向推开位移（DIP）。
func (m pageMotion) side(c *mygoui.Context) float32 {
	width, _ := c.Size()
	return float32(math.Round(float64(min(150, width*0.13) * m.spread)))
}

// list 返回单列列表页在离场时的横向位移（DIP）。
func (m pageMotion) list(c *mygoui.Context) float32 {
	return float32(math.Round(float64(m.side(c) * 0.5)))
}

// content 每帧重建离场页，避免整页副本重放捕获上一帧 Element 的绘制回调。
func (s *Shell) content(c *mygoui.Context, snap app.Snapshot, p theme.Palette, path string) {
	now := c.Now()
	reduceMotion := s.reduceMotion(c, snap)
	t := &s.pageTransition
	incoming, outgoing := t.poses(now, reduceMotion)
	if t.outgoing.path != "" || incoming != visiblePage {
		c.AnimationFrame()
	}
	mygoui.Column(c).Key("main-page-content").Grow(1).Clip().Children(func() {
		if t.outgoing.path != "" {
			s.renderPageLayer(c, snap, p, t.outgoing.path, outgoing, true)
		}
		s.renderPageLayer(c, snap, p, path, incoming, false)
	})
}

// renderPageLayer 绘制单个页面过渡层，离场层忽略输入并隐藏于辅助功能树。
func (s *Shell) renderPageLayer(c *mygoui.Context, snap app.Snapshot, p theme.Palette, path string, pose pagePose, leaving bool) {
	// 整数位移让渲染器在整数缩放屏幕上复用文字和图片的快速绘制路径。
	rise := float32(math.Round(float64(pose.rise)))
	layer := mygoui.Column(c).Key(path).Absolute().Fill().Translate(0, rise).Opacity(pose.opacity)
	layer.IgnoreInput(leaving).AccessHidden(leaving)
	layer.Children(func() {
		s.pageMotion = pageMotion{spread: pose.spread, leaving: leaving}
		defer func() { s.pageMotion = pageMotion{} }()
		if path == "/" {
			s.homePage(c, snap, p, s.pageMotion.side(c))
			return
		}
		s.page(c, snap, p, path)
	})
}
