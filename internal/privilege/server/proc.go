package server

// ProcQuery 查询与终止系统进程；测试可注入假实现。
type ProcQuery interface {
	// Alive 报告进程是否存在。
	Alive(pid int) bool
	// CommandLine 返回进程命令行（含可执行路径）。
	CommandLine(pid int) (string, error)
	// Terminate 请求进程温和退出。
	Terminate(pid int) error
	// Kill 强杀整个进程组。
	Kill(pid int) error
}

// systemProc 是 ProcQuery 的生产实现。
type systemProc struct{}

// Alive 报告进程是否存在。
func (systemProc) Alive(pid int) bool { return processAlive(pid) }

// CommandLine 返回进程命令行。
func (systemProc) CommandLine(pid int) (string, error) { return processCommandLine(pid) }

// Terminate 请求进程退出。
func (systemProc) Terminate(pid int) error { return terminateProcess(pid) }

// Kill 强杀进程组。
func (systemProc) Kill(pid int) error { return killGroup(pid) }
