package app

// RuntimeConfig 返回当前已应用的运行配置文本；尚未生成时返回 nil。
func (a *App) RuntimeConfig() []byte {
	snap := a.Snapshot()
	if !snap.Runtime.Available {
		return nil
	}
	return []byte(snap.Runtime.Text)
}
