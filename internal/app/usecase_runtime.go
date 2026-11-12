package app

import (
	"strings"
	"time"
)

// discardWindow 是同一配置同一字段重复提醒的最短间隔。
const discardWindow = 24 * time.Hour

// RuntimeConfig 返回当前已应用的运行配置文本；尚未生成时返回 nil。
func (a *App) RuntimeConfig() []byte {
	snap := a.Snapshot()
	if !snap.Runtime.Available {
		return nil
	}
	return []byte(snap.Runtime.Text)
}

// notifyDiscarded 提示被覆写覆盖的界面字段；同一配置同一路径一天只提醒一次。
func (a *App) notifyDiscarded(uid string, paths []string, now time.Time) {
	fresh := a.freshDiscarded(uid, paths, now)
	if len(fresh) == 0 {
		return
	}
	a.notify("warning", "运行配置覆盖了界面字段",
		"以下字段最终以界面设置为准："+strings.Join(fresh, "、")+
			"。打开「运行时配置」可核对最终结果。", "open-runtime")
}

// freshDiscarded 返回本次需要提醒的字段，并记录提醒时间。
func (a *App) freshDiscarded(uid string, paths []string, now time.Time) []string {
	if uid == "" || len(paths) == 0 {
		return nil
	}
	a.discardMu.Lock()
	defer a.discardMu.Unlock()
	if a.discardSeen == nil {
		a.discardSeen = map[string]int64{}
	}
	fresh := make([]string, 0, len(paths))
	for _, path := range paths {
		key := uid + "|" + path
		if at, ok := a.discardSeen[key]; ok && now.Sub(time.Unix(at, 0)) < discardWindow {
			continue
		}
		a.discardSeen[key] = now.Unix()
		fresh = append(fresh, path)
	}
	return fresh
}
