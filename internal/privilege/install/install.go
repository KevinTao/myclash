// Package install 安装、修复与卸载提权服务。
//
// 应用侧只负责「以管理员身份运行 helper 的 install/uninstall」并探测结果；
// 以 root/SYSTEM 运行的 helper 自己完成复制二进制、写安装记录、注册系统
// 服务与启动校验。所有外部命令都经 Runner 注入，测试不触碰真实系统。
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/proto"
	"github.com/myclash/myclash/internal/privilege/server"
)

// Version 是安装记录与协议里的 helper 版本占位；由构建时注入覆盖。
var Version = "0.1.0"

// HelperSubcommands 是 helper 的子命令名。
const (
	// SubInstall 安装服务（需管理员权限）。
	SubInstall = "install"
	// SubUninstall 卸载服务（需管理员权限）。
	SubUninstall = "uninstall"
	// SubServe 以服务身份运行。
	SubServe = "serve"
	// SubStatus 输出安装与运行状态。
	SubStatus = "status"
)

// Options 是一次安装或卸载的参数。
type Options struct {
	// AppPath 是应用二进制路径，服务模式用它启动内核。
	AppPath string
	// DataDir 是应用数据目录，写进安装记录作为路径白名单。
	DataDir string
	// HelperSource 是随应用分发的 helper 二进制路径。
	HelperSource string
	// Version 是要安装的 helper 版本。
	Version string
	// Paths 覆盖平台默认路径；零值由 DefaultPaths 补齐。
	Paths Paths
	// Runner 执行系统命令；nil 表示 ExecRunner。
	Runner Runner
	// CopyFile 复制文件；nil 表示 CopyFileAtomic。
	CopyFile func(src, dst string, perm os.FileMode) error
	// UID、GID、SID 是安装用户身份；零值表示当前进程身份。
	UID uint32
	// GID 是安装用户主组。
	GID uint32
	// SID 是安装用户的安全标识（Windows）。
	SID string
	// Now 返回当前时间；测试可注入。
	Now func() time.Time
	// ReadyTimeout 是等待服务可用的上限，默认 5 秒。
	ReadyTimeout time.Duration
	// WaitService 等待服务应答；nil 表示用真实 socket 握手。
	WaitService func(ctx context.Context, socketPath string, timeout time.Duration) error
	// StopCore 在卸载前停止内核；nil 表示用真实 socket 调用。
	StopCore func(ctx context.Context, socketPath string) error
}

// Installer 绑定一组参数，向应用层提供安装、卸载与探测能力。
type Installer struct {
	opts Options
}

// NewInstaller 创建安装器并补齐默认值。
func NewInstaller(opts Options) *Installer {
	return &Installer{opts: opts.withDefaults()}
}

// Install 以管理员权限安装并启动服务；force 为 true 时修复或重装。
func (i *Installer) Install(ctx context.Context, force bool) error {
	return Install(ctx, i.opts, force)
}

// Uninstall 以管理员权限停止并移除服务。
func (i *Installer) Uninstall(ctx context.Context) error {
	return Uninstall(ctx, i.opts)
}

// Probe 探测服务状态，合并安装记录、二进制与 socket 握手结果。
func (i *Installer) Probe(ctx context.Context) (Status, error) {
	return Probe(ctx, i.opts.Paths)
}

// withDefaults 补齐零值依赖、路径与身份。
func (o Options) withDefaults() Options {
	o.Paths = o.pathsOrDefaults()
	o = o.withDeps()
	return o.withMeta()
}

// pathsOrDefaults 在未显式给出安装路径时使用平台默认值。
func (o Options) pathsOrDefaults() Paths {
	if o.Paths.Record == "" && o.Paths.Helper == "" {
		return DefaultPaths()
	}
	return o.Paths
}

// withDeps 补齐可注入依赖。
func (o Options) withDeps() Options {
	if o.Runner == nil {
		o.Runner = ExecRunner
	}
	if o.CopyFile == nil {
		o.CopyFile = CopyFileAtomic
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.WaitService == nil {
		o.WaitService = waitService
	}
	if o.StopCore == nil {
		o.StopCore = stopCoreForUninstall
	}
	return o
}

// withMeta 补齐超时、版本与安装用户身份。
func (o Options) withMeta() Options {
	if o.ReadyTimeout <= 0 {
		o.ReadyTimeout = 5 * time.Second
	}
	if o.Version == "" {
		o.Version = Version
	}
	if o.UID == 0 && o.GID == 0 && o.SID == "" {
		o.UID, o.GID, o.SID = currentIdentity()
	}
	return o
}

// Install 以管理员权限运行 helper 的 install 子命令。
func Install(ctx context.Context, opts Options, force bool) error {
	opts = opts.withDefaults()
	if err := opts.requireHelperSource(); err != nil {
		return err
	}
	// 提权后的 helper 以 root 读取来源文件；若来源位于 ~/Documents 等受
	// TCC 保护的目录，root 同样会被拒绝（operation not permitted）。先把
	// 来源复制到临时目录，再让提权进程从这里取。
	helper, cleanup, err := stageHelperSource(opts.HelperSource)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "准备服务程序", err)
	}
	defer cleanup()
	opts.HelperSource = helper
	args := HelperInstallArgs(opts, force)
	if err := runElevated(ctx, opts, helper, args); err != nil {
		return classifyElevate("安装提权服务", err)
	}
	return nil
}

// stageHelperSource 把 helper 复制到临时目录并返回路径与清理函数。
//
// 目的：绕过 macOS TCC 对 ~/Documents、~/Desktop、~/Downloads 等目录的读取
// 限制——提权后的 root 进程也读不到这些路径，但读得到 /tmp。
func stageHelperSource(source string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "myclash-helper-src")
	if err != nil {
		return "", func() {}, err
	}
	dst := filepath.Join(dir, filepath.Base(source))
	if err := CopyFileAtomic(source, dst, 0o755); err != nil {
		_ = os.RemoveAll(dir)
		return "", func() {}, err
	}
	return dst, func() { _ = os.RemoveAll(dir) }, nil
}

// requireHelperSource 在提权前确认随应用分发的 helper 存在。
//
// 开发环境常见原因：还没运行 go run ./tools/buildhelper；直接进提权只会得到
// 一段难懂的复制失败，这里提前给出可操作提示。
func (o Options) requireHelperSource() error {
	if o.HelperSource == "" {
		return errs.Wrap(errs.KindInvalidConfig, "安装服务",
			errors.New("缺少服务程序来源"))
	}
	if _, err := os.Stat(o.HelperSource); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "安装服务",
			fmt.Errorf("找不到服务程序 %s；请先运行 go run ./tools/buildhelper", o.HelperSource))
	}
	return nil
}

// Uninstall 以管理员权限运行 helper 的 uninstall 子命令。
func Uninstall(ctx context.Context, opts Options) error {
	opts = opts.withDefaults()
	helper := helperForUninstall(opts)
	if helper == opts.HelperSource && helper != opts.Paths.Helper {
		// 已安装副本不存在、退回分发副本时同样先脱离受保护目录。
		staged, cleanup, err := stageHelperSource(helper)
		if err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "准备服务程序", err)
		}
		defer cleanup()
		helper = staged
	}
	if err := runElevated(ctx, opts, helper, HelperUninstallArgs(opts)); err != nil {
		return classifyElevate("卸载提权服务", err)
	}
	return nil
}

// LocalInstall 在已提权的进程里完成复制、记录、注册与启动。
//
// 任一步失败都会回滚已完成的步骤，保证不留下半安装状态（FR-003）。
func LocalInstall(ctx context.Context, opts Options) error {
	opts = opts.withDefaults()
	if err := opts.validate(); err != nil {
		return err
	}
	rb := &rollback{}
	if err := opts.CopyFile(opts.HelperSource, opts.Paths.Helper, 0o755); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "复制服务程序", copyFailureHint(err))
	}
	rb.add(func() { _ = os.Remove(opts.Paths.Helper) })

	record := server.InstallRecord{
		Version:     opts.Version,
		Proto:       proto.Version,
		AppPath:     opts.AppPath,
		DataDir:     opts.DataDir,
		UID:         opts.UID,
		GID:         opts.GID,
		SID:         opts.SID,
		InstalledAt: opts.Now().Format(time.RFC3339),
	}
	if err := server.SaveRecord(opts.Paths.Record, record); err != nil {
		rb.run()
		return errs.Wrap(errs.KindInvalidConfig, "写入安装记录", err)
	}
	rb.add(func() { _ = os.Remove(opts.Paths.Record) })

	spec := opts.serviceSpec()
	if err := registerService(ctx, opts.Runner, spec); err != nil {
		rb.run()
		return errs.Wrap(errs.KindUnsupported, "注册系统服务", err)
	}
	rb.add(func() {
		_ = unregisterService(context.Background(), opts.Runner, spec)
	})

	if err := opts.WaitService(ctx, opts.Paths.Socket, opts.ReadyTimeout); err != nil {
		rb.run()
		return errs.Wrap(errs.KindServiceAbsent, "等待服务启动", err)
	}
	rb.clear()
	return nil
}

// LocalUninstall 在已提权的进程里停止内核、注销服务并删除文件。
//
// 顺序按契约：停内核 → 停服务 → 删注册项 → 删文件。停止失败时保留注册项
// 并返回错误，避免留下孤儿内核（FR-005、Edge Cases）。
func LocalUninstall(ctx context.Context, opts Options) error {
	opts = opts.withDefaults()
	if err := opts.StopCore(ctx, opts.Paths.Socket); err != nil {
		return err
	}
	spec := opts.serviceSpec()
	if err := unregisterService(ctx, opts.Runner, spec); err != nil {
		return errs.Wrap(errs.KindUnsupported, "停止系统服务", err)
	}
	removeFile(opts.Paths.Record)
	removeFile(opts.Paths.Socket)
	removeFile(opts.Paths.State)
	removeFile(opts.Paths.Helper)
	return nil
}

// copyFailureHint 在权限错误后追加受保护目录的提示。
func copyFailureHint(err error) error {
	if !errors.Is(err, os.ErrPermission) && !os.IsPermission(err) {
		return err
	}
	return fmt.Errorf("%w；若来源位于 ~/Documents、~/Desktop 等受保护目录，"+
		"请把应用放到 /Applications 后重试", err)
}

// HelperInstallArgs 返回 helper install 子命令的参数。
func HelperInstallArgs(opts Options, force bool) []string {
	args := []string{
		SubInstall,
		"--app", opts.AppPath,
		"--data", opts.DataDir,
		"--source", opts.HelperSource,
		"--version", opts.Version,
		"--helper", opts.Paths.Helper,
		"--record", opts.Paths.Record,
		"--socket", opts.Paths.Socket,
		"--unit", opts.Paths.Unit,
		"--log", opts.Paths.LogPath,
	}
	// 安装记录里的 UID/GID 必须是「发起安装的用户」：提权后的 helper 以 root
	// 运行，自己取到的身份是 0，会导致之后应用（普通用户）被鉴权拒绝。
	args = append(args, "--uid", strconv.FormatUint(uint64(opts.UID), 10))
	args = append(args, "--gid", strconv.FormatUint(uint64(opts.GID), 10))
	if opts.SID != "" {
		args = append(args, "--sid", opts.SID)
	}
	if force {
		args = append(args, "--force")
	}
	return args
}

// HelperUninstallArgs 返回 helper uninstall 子命令的参数。
func HelperUninstallArgs(opts Options) []string {
	return []string{
		SubUninstall,
		"--helper", opts.Paths.Helper,
		"--record", opts.Paths.Record,
		"--socket", opts.Paths.Socket,
		"--unit", opts.Paths.Unit,
		"--state", opts.Paths.State,
	}
}

// validate 校验本地安装必需的字段。
func (o Options) validate() error {
	if o.AppPath == "" || o.DataDir == "" {
		return errs.Wrap(errs.KindInvalidConfig, "安装服务", errors.New("缺少应用路径或数据目录"))
	}
	if o.HelperSource == "" {
		return errs.Wrap(errs.KindInvalidConfig, "安装服务", errors.New("缺少服务程序来源"))
	}
	if o.Paths.Helper == "" || o.Paths.Record == "" {
		return errs.Wrap(errs.KindUnsupported, "安装服务", errors.New("当前平台不支持安装服务"))
	}
	return nil
}

// serviceSpec 生成本次注册需要的服务描述。
func (o Options) serviceSpec() ServiceSpec {
	return ServiceSpec{
		ID:         o.Paths.ServiceID,
		HelperPath: o.Paths.Helper,
		UnitPath:   o.Paths.Unit,
		LogPath:    o.Paths.LogPath,
		RecordPath: o.Paths.Record,
		SocketPath: o.Paths.Socket,
		StatePath:  o.Paths.State,
		DataDir:    o.DataDir,
	}
}

// helperForInstall 选择用于安装的 helper：优先分发目录里的副本。
func helperForInstall(opts Options) string {
	if opts.HelperSource != "" {
		return opts.HelperSource
	}
	return opts.Paths.Helper
}

// helperForUninstall 选择用于卸载的 helper：优先已安装的副本。
func helperForUninstall(opts Options) string {
	if fileExists(opts.Paths.Helper) {
		return opts.Paths.Helper
	}
	return opts.HelperSource
}

// classifyElevate 把提权失败映射成可解释的错误分类。
func classifyElevate(op string, err error) error {
	if kind := errs.KindOf(err); kind != errs.KindUnknown {
		return errs.Wrap(kind, op, err)
	}
	return errs.Wrap(errs.KindNoPrivilege, op, err)
}

// removeFile 删除文件；不存在不算错误。
func removeFile(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		logWarn("删除安装文件失败", err)
	}
}

// fileExists 报告路径是否存在且不是目录。
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// CopyFileAtomic 把 src 复制到 dst：先写同目录临时文件再 rename。
func CopyFileAtomic(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // 来源是随应用分发的资源
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { //nolint:gosec // 系统安装目录需可遍历
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}
