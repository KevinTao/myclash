package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

const (
	earthPageCameraDuration = 440 * time.Millisecond
	earthTakeoverDuration   = 850 * time.Millisecond
)

// earthTween holds a window-scoped animation so hiding can discard its pending frames.
type earthTween struct {
	ready    bool
	start    time.Time
	from, to float32
}

// advance samples the current pose before redirecting and reports whether another frame is needed.
func (a *earthTween) advance(now time.Time, target float32, duration time.Duration, ease mygoui.Easing, instant bool) (float32, bool) {
	if !a.ready || instant {
		*a = earthTween{ready: true, from: target, to: target}
		return target, false
	}
	value := a.to
	if !a.start.IsZero() {
		p := clamp01(float32(now.Sub(a.start).Seconds() / duration.Seconds()))
		value = lerp32(a.from, a.to, ease(p))
		if p == 1 {
			a.start = time.Time{}
		}
	}
	if target != a.to {
		a.from, a.to, a.start = value, target, now
	}
	return value, !a.start.IsZero()
}

// earthPageEase 保留既有首页与模块镜头之间的平滑缓动。
func earthPageEase(t float32) float32 {
	return t * t * (3 - 2*t)
}

// frameModuleEarth 将地球退到模块内容后方。以球体顶点为基准，
// 让待机球体和连接态地平线都随镜头下沉，不让缩放牵动地平线的高度。
func frameModuleEarth(pose earthPose, r mygoui.Rect, progress float32) earthPose {
	retreat := pose.radius * (0.06 * progress)
	pose.centerX += r.W * (0.08 * progress)
	pose.centerY += r.H*(0.055*progress) - retreat
	pose.radius -= retreat
	return pose
}
