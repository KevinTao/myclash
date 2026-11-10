// Package app 持有应用状态与用例。
//
// 界面只读取 Snapshot；所有状态变更经 publish 合并后由主线程提交并重绘。
// 本包不依赖 internal/ui，窗口由 main 创建后通过 Attach 注入。
package app

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// App 是应用状态与用例的唯一入口，可被任意 goroutine 调用。
type App struct {
	mu   sync.RWMutex
	snap Snapshot
	win  *mygo.Window

	queueMu   sync.Mutex
	queue     []func(*Snapshot)
	scheduled bool
	// schedule 决定何时 flush；测试替换它以避免依赖墙钟时间。
	schedule func(a *App)

	commits atomic.Int64
}

// New 创建应用，状态为默认值。窗口由 Attach 注入。
func New() *App {
	a := &App{snap: DefaultSnapshot()}
	a.schedule = func(a *App) { time.AfterFunc(16*time.Millisecond, a.flush) }
	return a
}

// NewWithState 用给定状态创建应用，供测试与预览使用。
func NewWithState(snap Snapshot) *App {
	a := New()
	a.snap = snap
	return a
}

// Snapshot 返回当前状态。调用方只读，不得修改其中的切片。
func (a *App) Snapshot() Snapshot {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snap
}

// Attach 绑定窗口，供 publish 重绘与对话框挂载使用。
func (a *App) Attach(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
}

// Commits 返回已提交的帧数，供测试断言合并行为。
func (a *App) Commits() int64 { return a.commits.Load() }
