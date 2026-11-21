package install

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestHelperInstallArgs_ContainsPathsAndForce(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	args := HelperInstallArgs(f.opts, true)
	joined := strings.Join(args, " ")
	for _, want := range []string{"install", "--app", f.opts.AppPath, "--data", f.opts.DataDir,
		"--source", f.opts.HelperSource, "--version", "0.1.0", "--helper", f.opts.Paths.Helper,
		"--record", f.opts.Paths.Record, "--socket", f.opts.Paths.Socket,
		"--unit", f.opts.Paths.Unit, "--force"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("参数缺少 %q：%v", want, args)
		}
	}
	if strings.Contains(strings.Join(HelperInstallArgs(f.opts, false), " "), "--force") {
		t.Fatal("非 force 安装不应带 --force")
	}
}

func TestUnitFile_DarwinAndLinux(t *testing.T) {
	t.Parallel()

	spec := ServiceSpec{
		ID: "io.github.myclash.myclash.helper", HelperPath: "/Library/PrivilegedHelperTools/h",
		UnitPath: "/Library/LaunchDaemons/x.plist", LogPath: "/var/log/h.log",
	}
	path, content, ok := unitFile("darwin", spec)
	if !ok || path != spec.UnitPath {
		t.Fatalf("darwin unit = %q, %v", path, ok)
	}
	for _, want := range []string{"<string>io.github.myclash.myclash.helper</string>",
		"<string>/Library/PrivilegedHelperTools/h</string>", "<string>serve</string>", "RunAtLoad"} {
		if !strings.Contains(content, want) {
			t.Fatalf("plist 缺少 %q：\n%s", want, content)
		}
	}

	spec.UnitPath = "/etc/systemd/system/myclash-helper.service"
	_, content, ok = unitFile("linux", spec)
	if !ok {
		t.Fatal("linux 应有 unit 文件")
	}
	for _, want := range []string{"ExecStart=/Library/PrivilegedHelperTools/h serve",
		"Restart=always", "WantedBy=multi-user.target"} {
		if !strings.Contains(content, want) {
			t.Fatalf("unit 缺少 %q：\n%s", want, content)
		}
	}

	if _, _, ok := unitFile("windows", spec); ok {
		t.Fatal("Windows 不使用 unit 文件")
	}
}

func TestRegisterCommands_ThreePlatforms(t *testing.T) {
	t.Parallel()

	spec := ServiceSpec{
		ID: "svc", HelperPath: "/opt/h", UnitPath: "/etc/svc.unit",
	}

	darwin := registerCommands("darwin", spec)
	wantDarwin := [][]string{
		{"launchctl", "bootout", "system/svc"},
		{"launchctl", "enable", "system/svc"},
		{"launchctl", "bootstrap", "system", "/etc/svc.unit"},
	}
	assertCommands(t, "darwin", darwin, wantDarwin)
	if !darwin[0].IgnoreFailure {
		t.Fatal("bootout 旧实例失败应可忽略")
	}

	linux := registerCommands("linux", spec)
	assertCommands(t, "linux", linux, [][]string{
		{"systemctl", "daemon-reload"},
		{"systemctl", "enable", "--now", "svc.service"},
	})

	windows := registerCommands("windows", spec)
	assertCommands(t, "windows", windows, [][]string{
		{"sc.exe", "stop", "svc"},
		{"sc.exe", "delete", "svc"},
		{"sc.exe", "create", "svc", "binPath=", "/opt/h serve", "start=", "auto",
			"DisplayName=", "MyClash Helper"},
		{"sc.exe", "start", "svc"},
	})

	darwinUn := unregisterCommands("darwin", spec)
	assertCommands(t, "darwin-uninstall", darwinUn, [][]string{
		{"launchctl", "bootout", "system/svc"},
	})

	un := unregisterCommands("linux", spec)
	assertCommands(t, "linux-uninstall", un, [][]string{
		{"systemctl", "disable", "--now", "svc.service"},
		{"systemctl", "daemon-reload"},
	})
}

// assertCommands 比较命令序列的名称与参数。

func assertCommands(t *testing.T, label string, got []serviceCommand, want [][]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s 命令数 = %d, want %d：%+v", label, len(got), len(want), got)
	}
	for i := range want {
		argv := append([]string{got[i].Name}, got[i].Args...)
		if !reflect.DeepEqual(argv, want[i]) {
			t.Fatalf("%s 第 %d 条命令 = %v, want %v", label, i, argv, want[i])
		}
	}
}

func firstRequiredCommand(commands []serviceCommand) serviceCommand {
	for _, cmd := range commands {
		if !cmd.IgnoreFailure {
			return cmd
		}
	}
	return serviceCommand{}
}

func TestRunServiceCommands_IgnoresToleratedFailure(t *testing.T) {
	t.Parallel()

	runner := &recordRunner{failOn: "launchctl", failErr: errors.New("not loaded")}
	commands := []serviceCommand{
		{Name: "launchctl", Args: []string{"bootout", "system/x"}, IgnoreFailure: true},
	}
	if err := runServiceCommands(context.Background(), runner.run, commands); err != nil {
		t.Fatalf("可忽略失败不应中断：%v", err)
	}

	runner.failOn = "systemctl"
	commands = []serviceCommand{{Name: "systemctl", Args: []string{"daemon-reload"}}}
	if err := runServiceCommands(context.Background(), runner.run, commands); err == nil {
		t.Fatal("不可忽略失败应返回错误")
	}
}
