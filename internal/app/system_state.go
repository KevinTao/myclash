package app

import (
	"log/slog"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/core/logger"
)

// updateSystemState 原子更新 ui_state.json 的 system 段。
//
// 它保留文件里的其它顶层字段与段内未知键；文件损坏时以默认状态重写，
// 不让一处坏数据拖住所有系统设置。
func (a *App) updateSystemState(mutate func(*uistate.SystemState)) {
	a.mu.RLock()
	path := a.uistatePath
	a.mu.RUnlock()
	if path == "" {
		return
	}

	a.stateMu.Lock()
	defer a.stateMu.Unlock()

	st, err := uistate.Load(path)
	if err != nil {
		st = uistate.Default()
	}
	mutate(&st.System)
	if saveErr := uistate.Save(path, st); saveErr != nil {
		logWarn("写入界面系统状态失败", saveErr)
	}
}

// logWarn 记录一条脱敏告警。
func logWarn(msg string, err error) {
	if err == nil {
		return
	}
	slog.Warn(msg, "err", logger.Sanitize(err.Error()))
}
