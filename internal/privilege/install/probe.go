package install

import (
	"context"
	"os"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/client"
	"github.com/myclash/myclash/internal/privilege/server"
)

// Status 是一次服务探测的结果。
type Status struct {
	// Installed 表示安装记录、helper 或注册项存在。
	Installed bool
	// Running 表示 socket 握手成功。
	Running bool
	// Version 是握手返回的服务版本；未知为空。
	Version string
	// ProtoVersion 是服务报告的协议版本。
	ProtoVersion uint16
	// RecordVersion 是安装记录里的版本；未知为空。
	RecordVersion string
	// ErrorKind 是探测失败分类；空表示没有错误。
	ErrorKind string
	// Error 是已脱敏的可读原因。
	Error string
	// CheckedAt 是探测时间。
	CheckedAt time.Time
}

// Probe 探测服务状态：先握手，再用记录/二进制/注册项判断是否已安装。
func Probe(ctx context.Context, paths Paths) (Status, error) {
	status := Status{CheckedAt: time.Now()}
	paths = paths.withDefaults()

	version, protoVersion, err := pingService(ctx, paths.Socket)
	if err == nil {
		status.Installed = true
		status.Running = true
		status.Version = version
		status.ProtoVersion = protoVersion
	} else {
		// 只暴露分类：原始错误含 socket 路径与内部操作名，不适合直接展示；
		// 界面按分类给本地化文案（见 app.serviceProbeMessage）。
		status.ErrorKind = string(errs.KindOf(err))
	}

	if record, recErr := server.LoadRecord(paths.Record); recErr == nil {
		status.RecordVersion = record.Version
		status.Installed = true
	}
	if fileExists(paths.Helper) {
		status.Installed = true
	}
	if paths.Unit != "" && fileExists(paths.Unit) {
		status.Installed = true
	}
	return status, nil
}

// pingService 用 2 秒超时做一次握手。
func pingService(ctx context.Context, socketPath string) (string, uint16, error) {
	cli := client.NewWithOptions(client.Options{
		SocketPath:       socketPath,
		HandshakeTimeout: 2 * time.Second,
		RequestTimeout:   2 * time.Second,
	})
	defer func() { _ = cli.Close() }()

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ping, err := cli.Ping(ctx)
	if err != nil {
		return "", 0, err
	}
	return ping.Version, ping.Proto, nil
}

// waitService 轮询直到服务应答或超时。
func waitService(ctx context.Context, socketPath string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if _, _, err := pingService(ctx, socketPath); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return errs.Wrap(errs.KindServiceAbsent, "等待服务启动",
				os.ErrDeadlineExceeded)
		}
		select {
		case <-ctx.Done():
			return errs.Wrap(errs.KindTimeout, "等待服务启动", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// stopCoreForUninstall 请求服务停止内核；服务不在时直接成功。
func stopCoreForUninstall(ctx context.Context, socketPath string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cli := client.NewWithOptions(client.Options{
		SocketPath:     socketPath,
		RequestTimeout: 2 * time.Second,
	})
	defer func() { _ = cli.Close() }()

	_, err := cli.StopCore(ctx)
	if err == nil || errs.KindOf(err) == errs.KindServiceAbsent {
		return nil
	}
	return errs.Wrap(errs.KindConflict, "先停止内核", err)
}

// withDefaults 补齐路径里缺失的字段。
func (p Paths) withDefaults() Paths {
	def := DefaultPaths()
	out := p
	if out.Record == "" {
		out.Record = def.Record
	}
	if out.Helper == "" {
		out.Helper = def.Helper
	}
	if out.Socket == "" {
		out.Socket = def.Socket
	}
	if out.Unit == "" {
		out.Unit = def.Unit
	}
	if out.State == "" {
		out.State = def.State
	}
	if out.LogPath == "" {
		out.LogPath = def.LogPath
	}
	if out.ServiceID == "" {
		out.ServiceID = def.ServiceID
	}
	return out
}
