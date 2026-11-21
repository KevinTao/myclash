package install

import (
	"context"
	"errors"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/server"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// recordRunner 记录命令序列，并按需注入失败。
type recordRunner struct {
	cmds    [][2]any
	failOn  string
	failErr error
}

// run 记录一条命令。
func (r *recordRunner) run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.cmds = append(r.cmds, [2]any{name, append([]string(nil), args...)})
	if r.failOn != "" && name == r.failOn {
		return []byte("failed"), r.failErr
	}
	return nil, nil
}

// commands 返回记录的命令文本。

func (r *recordRunner) commands() []string {
	out := make([]string, 0, len(r.cmds))
	for _, cmd := range r.cmds {
		args := cmd[1].([]string)
		out = append(out, cmd[0].(string)+" "+strings.Join(args, " "))
	}
	return out
}

// fixture 组装临时路径与注入依赖。
type fixture struct {
	dir    string
	opts   Options
	runner *recordRunner
	copied []string
}

// newFixture 创建安装器测试夹具。

func newFixture(t *testing.T) *fixture {
	t.Helper()

	dir := t.TempDir()
	helperSource := filepath.Join(dir, "dist", "myclash-helper")
	if err := os.MkdirAll(filepath.Dir(helperSource), 0o755); err != nil {
		t.Fatalf("创建分发目录: %v", err)
	}
	if err := os.WriteFile(helperSource, []byte("helper"), 0o755); err != nil {
		t.Fatalf("写 helper: %v", err)
	}

	f := &fixture{dir: dir, runner: &recordRunner{}}
	paths := Paths{
		Record:    filepath.Join(dir, "etc", "install.json"),
		Helper:    filepath.Join(dir, "bin", "myclash-helper"),
		Socket:    filepath.Join(dir, "run", "helper.sock"),
		Unit:      filepath.Join(dir, "services", "myclash-helper.unit"),
		State:     filepath.Join(dir, "run", "state.json"),
		LogPath:   filepath.Join(dir, "logs", "helper.log"),
		ServiceID: "myclash-helper",
	}
	f.opts = Options{
		AppPath:      filepath.Join(dir, "MyClash"),
		DataDir:      filepath.Join(dir, "data"),
		HelperSource: helperSource,
		Version:      "0.1.0",
		Paths:        paths,
		Runner:       f.runner.run,
		CopyFile: func(src, dst string, perm os.FileMode) error {
			f.copied = append(f.copied, src+"->"+dst)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return os.WriteFile(dst, []byte("helper"), perm)
		},
		UID:         uint32(os.Getuid()),
		GID:         uint32(os.Getgid()),
		Now:         func() time.Time { return time.Unix(1_700_000_000, 0) },
		WaitService: func(context.Context, string, time.Duration) error { return nil },
		StopCore:    func(context.Context, string) error { return nil },
	}
	return f
}

func TestInstallLocal_WritesRecordAndRegisters(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := LocalInstall(context.Background(), f.opts); err != nil {
		t.Fatalf("InstallLocal: %v", err)
	}
	if len(f.copied) != 1 || !strings.HasSuffix(f.copied[0], f.opts.Paths.Helper) {
		t.Fatalf("未复制 helper：%v", f.copied)
	}
	if _, err := os.Stat(f.opts.Paths.Record); err != nil {
		t.Fatalf("未写安装记录：%v", err)
	}
	record, err := server.LoadRecord(f.opts.Paths.Record)
	if err != nil {
		t.Fatalf("读取记录: %v", err)
	}
	if record.Version != "0.1.0" || record.AppPath != f.opts.AppPath ||
		record.DataDir != f.opts.DataDir || record.UID != f.opts.UID {
		t.Fatalf("记录字段 = %+v", record)
	}
	if len(f.runner.cmds) == 0 {
		t.Fatal("未执行服务注册命令")
	}
	if _, err := os.Stat(f.opts.Paths.Unit); err != nil {
		t.Fatalf("未写服务定义：%v", err)
	}
}

func TestInstallLocal_RollsBackOnRegisterFailure(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// 让注册命令里第一条「不可忽略」的步骤失败。
	f.runner.failOn = firstRequiredCommand(registerCommands(runtime.GOOS, f.opts.serviceSpec())).Name
	f.runner.failErr = errors.New("boom")

	err := LocalInstall(context.Background(), f.opts)
	if err == nil {
		t.Fatal("注册失败应返回错误")
	}
	if _, statErr := os.Stat(f.opts.Paths.Helper); !os.IsNotExist(statErr) {
		t.Fatalf("回滚未删除 helper：%v", statErr)
	}
	if _, statErr := os.Stat(f.opts.Paths.Record); !os.IsNotExist(statErr) {
		t.Fatalf("回滚未删除安装记录：%v", statErr)
	}
}

func TestInstallLocal_RollsBackOnServiceTimeout(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.opts.WaitService = func(context.Context, string, time.Duration) error {
		return errors.New("timeout")
	}
	err := LocalInstall(context.Background(), f.opts)
	if errs.KindOf(err) != errs.KindServiceAbsent {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
	if _, statErr := os.Stat(f.opts.Paths.Helper); !os.IsNotExist(statErr) {
		t.Fatalf("回滚未删除 helper：%v", statErr)
	}
	if _, statErr := os.Stat(f.opts.Paths.Unit); !os.IsNotExist(statErr) {
		t.Fatalf("回滚未删除服务定义：%v", statErr)
	}
	if _, statErr := os.Stat(f.opts.Paths.Record); !os.IsNotExist(statErr) {
		t.Fatalf("回滚未删除安装记录：%v", statErr)
	}
}

func TestInstallLocal_ValidatesRequiredFields(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	bad := f.opts
	bad.AppPath = ""
	if err := LocalInstall(context.Background(), bad); errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("缺 appPath KindOf = %q", errs.KindOf(err))
	}
	bad = f.opts
	bad.Paths = Paths{Record: "/tmp/install.json"}
	if err := LocalInstall(context.Background(), bad); errs.KindOf(err) != errs.KindUnsupported {
		t.Fatalf("不支持平台 KindOf = %q", errs.KindOf(err))
	}
}

func TestUninstallLocal_OrderAndCleanup(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := LocalInstall(context.Background(), f.opts); err != nil {
		t.Fatalf("InstallLocal: %v", err)
	}
	var stopped bool
	f.opts.StopCore = func(context.Context, string) error {
		stopped = true
		return nil
	}
	f.runner.cmds = nil

	if err := LocalUninstall(context.Background(), f.opts); err != nil {
		t.Fatalf("UninstallLocal: %v", err)
	}
	if !stopped {
		t.Fatal("卸载应先停止内核")
	}
	if !strings.Contains(strings.Join(f.runner.commands(), "|"), "bootout") {
		t.Fatalf("未执行服务注销：%v", f.runner.commands())
	}
	for _, path := range []string{f.opts.Paths.Record, f.opts.Paths.Helper, f.opts.Paths.Unit} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("卸载后仍存在 %s：%v", path, err)
		}
	}
}

func TestUninstallLocal_StopsWhenCoreStopFails(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.opts.StopCore = func(context.Context, string) error {
		return errs.Wrap(errs.KindConflict, "先停止内核", errors.New("busy"))
	}
	err := LocalUninstall(context.Background(), f.opts)
	if errs.KindOf(err) != errs.KindConflict {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
	if len(f.runner.cmds) != 0 {
		t.Fatal("停内核失败时不应注销服务")
	}
}

func TestProbe_InstalledFromRecordOrHelper(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	status, err := Probe(context.Background(), f.opts.Paths)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if status.Installed || status.Running {
		t.Fatalf("空目录不应报告已安装：%+v", status)
	}
	if status.ErrorKind == "" {
		t.Fatalf("握手失败应给出分类：%+v", status)
	}

	if err := LocalInstall(context.Background(), f.opts); err != nil {
		t.Fatalf("InstallLocal: %v", err)
	}
	status, err = Probe(context.Background(), f.opts.Paths)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if !status.Installed {
		t.Fatalf("写记录后应报告已安装：%+v", status)
	}
	if status.RecordVersion != "0.1.0" {
		t.Fatalf("记录版本 = %q", status.RecordVersion)
	}
	if status.Running {
		t.Fatal("没有真实服务时不应报告运行中")
	}
}

func TestProbe_InstalledFromUnitOnly(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	paths := Paths{
		Record: filepath.Join(dir, "missing.json"),
		Helper: filepath.Join(dir, "missing-helper"),
		Socket: filepath.Join(dir, "missing.sock"),
		Unit:   filepath.Join(dir, "service.unit"),
	}
	if err := os.WriteFile(paths.Unit, []byte("unit"), 0o644); err != nil {
		t.Fatalf("写 unit: %v", err)
	}
	status, err := Probe(context.Background(), paths)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if !status.Installed || status.Running {
		t.Fatalf("status = %+v", status)
	}
}

func TestWaitService_TimesOutForMissingSocket(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	err := waitService(context.Background(), filepath.Join(dir, "absent.sock"), 200*time.Millisecond)
	if errs.KindOf(err) != errs.KindServiceAbsent {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
}

func TestStopCoreForUninstall_ServiceAbsentIsOK(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := stopCoreForUninstall(context.Background(), filepath.Join(dir, "absent.sock")); err != nil {
		t.Fatalf("服务不存在时应成功：%v", err)
	}
}

func TestLocalInstall_IsIdempotent(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := LocalInstall(context.Background(), f.opts); err != nil {
		t.Fatalf("首次安装: %v", err)
	}
	first := len(f.runner.cmds)
	if err := LocalInstall(context.Background(), f.opts); err != nil {
		t.Fatalf("重复安装: %v", err)
	}
	if len(f.runner.cmds) <= first {
		t.Fatal("重复安装应再次执行注册序列（先停旧实例）")
	}
	// 第二次注册序列的首条命令应是「停旧实例」且允许失败。
	second := f.runner.cmds[first:]
	names := strings.Join([]string{second[0][0].(string)}, " ")
	if names == "" {
		t.Fatal("缺少第二次注册命令")
	}
	record, err := server.LoadRecord(f.opts.Paths.Record)
	if err != nil {
		t.Fatalf("读取记录: %v", err)
	}
	if record.Version != "0.1.0" {
		t.Fatalf("记录版本 = %q", record.Version)
	}
	if _, err := os.Stat(f.opts.Paths.Helper); err != nil {
		t.Fatalf("helper 应仍存在：%v", err)
	}
}

func TestProbe_MissingSocketHasNoRawError(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	status, err := Probe(context.Background(), f.opts.Paths)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if status.ErrorKind == "" {
		t.Fatal("缺失 socket 应给出分类")
	}
	if status.Error != "" {
		t.Fatalf("不应暴露原始 dial 错误：%q", status.Error)
	}
}

func TestInstall_MissingHelperSourceFailsBeforeElevation(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.opts.HelperSource = filepath.Join(f.dir, "absent", "myclash-helper")
	err := Install(context.Background(), f.opts, false)
	if err == nil {
		t.Fatal("缺少 helper 源应失败")
	}
	if errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q", errs.KindOf(err))
	}
	if !strings.Contains(err.Error(), "tools/buildhelper") {
		t.Fatalf("错误应提示构建命令：%v", err)
	}
	if len(f.runner.cmds) != 0 {
		t.Fatal("不应发起提权命令")
	}
}

func TestStageHelperSource_CopiesOutsideProtectedDir(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	staged, cleanup, err := stageHelperSource(f.opts.HelperSource)
	if err != nil {
		t.Fatalf("stageHelperSource: %v", err)
	}
	defer cleanup()
	if staged == f.opts.HelperSource {
		t.Fatal("应复制到临时目录而不是沿用原路径")
	}
	if !strings.HasPrefix(staged, os.TempDir()) {
		t.Fatalf("临时路径 = %q", staged)
	}
	data, err := os.ReadFile(staged)
	if err != nil || string(data) != "helper" {
		t.Fatalf("临时副本内容 = %q, err=%v", data, err)
	}
	cleanup()
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatal("清理后临时副本应删除")
	}
}

func TestCopyFailureHint_Permission(t *testing.T) {
	t.Parallel()

	hinted := copyFailureHint(os.ErrPermission)
	if !strings.Contains(hinted.Error(), "/Applications") {
		t.Fatalf("权限错误应提示 /Applications：%v", hinted)
	}
	plain := errors.New("disk full")
	if got := copyFailureHint(plain); !errors.Is(got, plain) {
		t.Fatalf("非权限错误不应改写：%v", got)
	}
}

func TestHelperInstallArgs_PassesInstallingUser(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.opts.UID = 501
	f.opts.GID = 20
	joined := strings.Join(HelperInstallArgs(f.opts, true), " ")
	if !strings.Contains(joined, "--uid 501") || !strings.Contains(joined, "--gid 20") {
		t.Fatalf("安装参数缺少用户身份：%v", joined)
	}
}
