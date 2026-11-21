package install

// rollback 记录已完成的安装步骤，失败时按逆序撤销。
type rollback struct {
	steps []func()
}

// add 追加一个撤销步骤。
func (r *rollback) add(fn func()) {
	if fn == nil {
		return
	}
	r.steps = append(r.steps, fn)
}

// run 逆序执行全部撤销步骤。
func (r *rollback) run() {
	for i := len(r.steps) - 1; i >= 0; i-- {
		r.steps[i]()
	}
	r.steps = nil
}

// clear 丢弃撤销步骤（安装成功）。
func (r *rollback) clear() {
	r.steps = nil
}
