package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

const earthPageCameraDuration = 440 * time.Millisecond

// animatePageEarthCamera 在首页与模块页构图之间过渡，所有模块共用一个目标。
func animatePageEarthCamera(root mygoui.Element, onHome bool) float32 {
	target := float32(0)
	if !onHome {
		target = 1
	}
	return root.AnimateWith("earth-page-camera", target, earthPageCameraDuration, func(t float32) float32 {
		return t * t * (3 - 2*t)
	})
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
