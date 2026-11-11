// Package ports 负责端口的可用性探测与回退。
//
// 用户机器上往往已经装着别的代理客户端，默认端口可能被占用；直接绑定会失败
// 而内核只写日志，表现为「节点能选但流量不通」。这里在启动前先探测。
package ports

import (
	"fmt"
	"net"
	"strconv"

	"github.com/myclash/myclash/internal/errs"
)

// Available 报告 host:port 是否可以绑定。
func Available(host string, port int) bool {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// Pick 从 preferred 开始向后寻找第一个可用端口，最多尝试 tries 个。
//
// 越界时回到 1024 以上继续找，避免落到特权端口；找不到返回 portInUse 错误。
func Pick(host string, preferred, tries int) (int, error) {
	if tries <= 0 {
		tries = 20
	}
	port := preferred
	for i := 0; i < tries; i++ {
		if port > 65535 {
			port = preferred
		}
		if port < 1024 {
			port = 1024
		}
		if Available(host, port) {
			return port, nil
		}
		port++
	}
	return 0, errs.Wrap(errs.KindPortInUse, "选择代理端口",
		fmt.Errorf("%d 起连续 %d 个端口都被占用", preferred, tries))
}
