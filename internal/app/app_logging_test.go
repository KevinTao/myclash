package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/core/logger"
)

func TestAppLogging_LifecycleEventsVisibleInAppVMAndSanitizedOnDisk(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")
	lg, err := logger.New(logger.Options{Dir: logDir})
	if err != nil {
		t.Fatalf("初始化日志器失败: %v", err)
	}
	prevDefault := slog.Default()
	slog.SetDefault(slog.New(lg.Handler()))
	t.Cleanup(func() {
		slog.SetDefault(prevDefault)
		_ = lg.Close()
	})

	a := New()
	a.SetNotifyFunc((&notificationRecorder{}).record)
	a.SetDataDir(dir)
	a.SetAppLogger(lg, logDir)
	a.SetLogsBatchIntervalForTest(15 * time.Millisecond)
	a.SetLogsSource(LogSourceApp)
	a.SetLogsLevel(LogLevelAll)

	slog.Info("应用初始化完成", "dir", dir)

	// 1) 内核启动失败（携带敏感凭据）与成功就绪日志。
	cli := &fakeKernelClient{proxies: sampleProxies()}
	failEng := &fakeEngine{err: errors.New("connect https://user:kernpass99@api.example.com?token=kerntok88 Authorization: Bearer sk-kern-999")}
	a.SetKernel(failEng, cli, 7897)
	a.StartKernel([]byte("port: 7890\n"))
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Run.Phase == PhaseFailed })

	okEng := &fakeEngine{}
	a.SetKernel(okEng, cli, 7897)
	a.StartKernel([]byte("mixed-port: 7897\n"))
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Run.Phase == PhaseReady })

	// 2) 配置创建、激活与正文编辑保存日志。
	a.CreateLocalProfile("cfg-one")
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil || len(idx.Items) == 0 {
		t.Fatalf("创建本地配置失败: idx=%+v err=%v", idx, err)
	}
	uid := idx.Items[0].UID
	if err := a.SaveProfileBody(uid, "mixed-port: 7897\nmode: rule\n"); err != nil {
		t.Fatalf("SaveProfileBody 失败: %v", err)
	}
	a.ActivateProfile(uid)

	// 3) 订阅拉取与更新失败脱敏日志。
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	im := NewImporter(dir)
	_, _ = im.ImportURL(canceled, "https://subuser:subpass77@sub.example.com/sub?token=subtok77&auth=subauth77")

	// 写入一个带凭据 URL 的远程项以触发 UpdateProfile 失败日志并验证脱敏。
	remoteUID := "remote-log-test"
	if err := profiles.WriteBody(dir, remoteUID, []byte("port: 7890\n")); err != nil {
		t.Fatalf("写远程配置正文失败: %v", err)
	}
	idx, _ = profiles.LoadIndex(profiles.IndexPath(dir))
	idx.Upsert(profiles.Item{
		UID:    remoteUID,
		Type:   profiles.SourceRemote,
		Name:   "SubNode",
		File:   remoteUID + ".yaml",
		URL:    "http://u:updpass66@127.0.0.1:1/feed?token=updtok66",
		Status: profiles.StatusActive,
	})
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatalf("保存测试索引失败: %v", err)
	}
	_ = a.UpdateProfile(remoteUID)

	// 4) 系统代理失败与成功日志。
	proxy := &fakeProxy{done: make(chan struct{}, 4), actErr: errors.New("proxy err Bearer sk-proxy-555")}
	a.SetSysproxy(proxy, DefaultProxyHost, DefaultProxyPort)
	a.ApplySysproxy(true)
	<-proxy.done
	proxy.actErr = nil
	a.ApplySysproxy(true)
	<-proxy.done

	// 5) 确认以上事件全部进入 Snapshot().Logs（Source=app）并验证落盘文件脱敏。
	wantEvents := []string{
		"应用初始化完成",
		"内核启动失败",
		"内核启动就绪",
		"保存配置正文",
		"切换生效配置",
		"拉取远程订阅失败",
		"更新订阅失败",
		"应用系统代理失败",
		"系统代理已更新",
	}
	waitSnapshot(t, a, func(s Snapshot) bool {
		if s.Logs.Source != LogSourceApp {
			return false
		}
		joined := joinEntryMessages(s.Logs.Entries)
		for _, want := range wantEvents {
			if !strings.Contains(joined, want) {
				return false
			}
		}
		return true
	})

	snapJoined := joinEntryMessages(a.Snapshot().Logs.Entries)
	// 先停机刷盘后再检查 myclash.log。
	_ = a.Shutdown()
	diskBytes, err := os.ReadFile(filepath.Join(logDir, "myclash.log"))
	if err != nil {
		t.Fatalf("读取磁盘日志文件失败: %v", err)
	}
	diskJoined := string(diskBytes)

	for _, ev := range wantEvents {
		if !strings.Contains(diskJoined, ev) {
			t.Fatalf("磁盘日志缺失关键事件 %q：\n%s", ev, diskJoined)
		}
	}
	if !strings.Contains(diskJoined, "应用正在关闭并清理运行环境") {
		t.Fatalf("磁盘日志缺失关闭事件：\n%s", diskJoined)
	}

	secrets := []string{
		"kernpass99", "kerntok88", "sk-kern-999",
		"subpass77", "subtok77", "subauth77",
		"updpass66", "updtok66", "sk-proxy-555",
	}
	for _, sec := range secrets {
		if strings.Contains(snapJoined, sec) {
			t.Fatalf("Snapshot().Logs.Entries 泄露敏感字段 %q：\n%s", sec, snapJoined)
		}
		if strings.Contains(diskJoined, sec) {
			t.Fatalf("myclash.log 泄露敏感字段 %q：\n%s", sec, diskJoined)
		}
	}
}

func joinEntryMessages(entries []LogEntryVM) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Message)
		b.WriteByte('\n')
	}
	return b.String()
}
