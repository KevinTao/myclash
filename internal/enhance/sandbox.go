package enhance

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"

	"github.com/dop251/goja"
)

// RunSandbox 是隐藏子命令 `myclash --script-sandbox` 的入口。
//
// 它只做纯函数式执行：读 JSON、跑 goja、写 JSON，没有文件/网络/进程 API。
func RunSandbox(in io.Reader, out io.Writer) error {
	debug.SetMemoryLimit(112 << 20)
	runtime.GOMAXPROCS(1)

	var req sandboxRequest
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("读取脚本请求: %w", err)
	}

	resp := sandboxResponse{}
	cfg, err := executeScript(req)
	if err != nil {
		resp.Error = err.Error()
	} else {
		resp.Config = cfg
	}
	return json.NewEncoder(out).Encode(resp)
}

// executeScript 在 goja 中执行 main(config, profileName)。
func executeScript(req sandboxRequest) (cfg any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("脚本执行崩溃: %v", r)
		}
	}()

	vm := goja.New()
	vm.SetMaxCallStackSize(1024)

	if _, err := vm.RunString(req.Script); err != nil {
		return nil, fmt.Errorf("脚本语法或执行错误: %w", err)
	}
	call, ok := goja.AssertFunction(vm.Get("main"))
	if !ok {
		return nil, fmt.Errorf("脚本必须定义 main(config, profileName)")
	}

	arg := vm.ToValue(req.Config)
	res, err := call(goja.Undefined(), arg, vm.ToValue(req.ProfileName))
	if err != nil {
		return nil, fmt.Errorf("main 执行失败: %w", err)
	}
	if goja.IsUndefined(res) || goja.IsNull(res) {
		return nil, fmt.Errorf("main 必须返回配置对象")
	}
	return res.Export(), nil
}
