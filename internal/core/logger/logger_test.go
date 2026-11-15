package logger_test

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/core/logger"
)

func TestSanitize_CoversAll4SensitivePatterns(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		leak string
	}{
		{
			name: "URLQueryParams",
			in:   "fetch https://sub.example.com/get?token=abc123SECRET&key=k999&secret=s888&password=p777&auth=a666&sig=sig555&flag=1",
			leak: "abc123SECRET",
		},
		{
			name: "URLUserInfo",
			in:   "dial socks5://alice:superpass99@proxy.example.com:1080 failed",
			leak: "superpass99",
		},
		{
			name: "SubscriptionPathToken",
			in:   "GET https://airport.example.com/sub/mySecretPathToken998877/clash",
			leak: "mySecretPathToken998877",
		},
		{
			name: "HighEntropyPathSegment",
			in:   "GET https://cdn.example.com/api/9f8e7d6c5b4a39281726354453627180/profile.yaml",
			leak: "9f8e7d6c5b4a39281726354453627180",
		},
		{
			name: "AuthorizationHeader",
			in:   "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
			leak: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
		},
		{
			name: "JSONKeys",
			in:   `{"password":"myJsonPass","secret":"myJsonSecret","token":"myJsonTok","uuid":"myJsonUUID","private-key":"myPrivKey"}`,
			leak: "myJsonSecret",
		},
		{
			name: "YAMLKeys",
			in:   "password: myYamlPass\nsecret: 'myYamlSec'\nprivate-key: myYamlPriv\n",
			leak: "myYamlSec",
		},
	}

	for _, tc := range cases {
		got := logger.Sanitize(tc.in)
		if strings.Contains(got, tc.leak) {
			t.Errorf("[%s] 脱敏失败，仍包含 %q：%s", tc.name, tc.leak, got)
		}
		if !strings.Contains(got, "***") {
			t.Errorf("[%s] 脱敏后未包含 ***：%s", tc.name, got)
		}
	}

	safe := "connect example.com:443 via DIRECT (rules-loaded: 1200)"
	if got := logger.Sanitize(safe); got != safe {
		t.Fatalf("正常路径文本被误修改：got %q, want %q", got, safe)
	}
}

func TestLogger_SanitizesFileAndBufferWithPermissionsAndRotation(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "logs")
	lg, err := logger.New(logger.Options{
		Dir:      dir,
		MaxBytes: 512,
		MaxLines: 5000,
	})
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	defer func() { _ = lg.Close() }()

	sl := slog.New(lg.Handler())
	subCh, unsub := lg.Subscribe()
	defer unsub()

	for i := range 25 {
		sl.Info("更新订阅",
			"idx", i,
			"url", "https://alice:pw999@example.com/sub/SecretPath123456?token=tok12345",
		)
	}
	if err := lg.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	select {
	case <-subCh:
	default:
		t.Fatal("写入日志后 Subscribe 通道未收到变更通知")
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("Stat dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("日志目录权限 = %o, want 0700", dirInfo.Mode().Perm())
	}

	curPath := filepath.Join(dir, "myclash.log")
	rotPath := filepath.Join(dir, "myclash.log.1")
	curInfo, err := os.Stat(curPath)
	if err != nil {
		t.Fatalf("Stat myclash.log: %v", err)
	}
	if curInfo.Mode().Perm() != 0o600 {
		t.Fatalf("日志文件权限 = %o, want 0600", curInfo.Mode().Perm())
	}
	if _, err := os.Stat(rotPath); err != nil {
		t.Fatalf("超过 MaxBytes 未生成轮转文件 myclash.log.1: %v", err)
	}

	rawCur, _ := os.ReadFile(curPath)
	rawRot, _ := os.ReadFile(rotPath)
	allDisk := string(rawCur) + string(rawRot)
	for _, secret := range []string{"pw999", "SecretPath123456", "tok12345"} {
		if strings.Contains(allDisk, secret) {
			t.Fatalf("磁盘日志文件泄露敏感字段 %q", secret)
		}
	}

	entries, _, _ := lg.SnapshotEntries()
	if len(entries) != 25 {
		t.Fatalf("内存条目数 = %d, want 25", len(entries))
	}
	for _, e := range entries {
		if strings.Contains(e.Message, "tok12345") || strings.Contains(e.Message, "pw999") {
			t.Fatalf("内存缓冲条目未脱敏：%q", e.Message)
		}
	}
}

func TestLogger_ErrorPreservationAndPreloadTail(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "logs")
	lg, err := logger.New(logger.Options{
		Dir:      dir,
		MaxBytes: 5 << 20,
		MaxLines: 10,
	})
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	sl := slog.New(lg.Handler())

	// 写入 2 条 error 与 15 条 info，验证 error 零丢失且淘汰最旧非 error。
	sl.Error("first-err")
	for i := range 12 {
		sl.Info(fmt.Sprintf("info-%d", i))
	}
	sl.Error("second-err")
	for i := 12; i < 15; i++ {
		sl.Info(fmt.Sprintf("info-%d", i))
	}

	entries, droppedNonErr, droppedErr := lg.SnapshotEntries()
	if len(entries) != 10 {
		t.Fatalf("环形缓冲容量 = %d, want 10", len(entries))
	}
	if droppedNonErr != 7 || droppedErr != 0 {
		t.Fatalf("淘汰统计 got (nonErr=%d, err=%d), want (7, 0)", droppedNonErr, droppedErr)
	}
	errCount := 0
	for _, e := range entries {
		if e.Level == logger.LevelError {
			errCount++
		}
	}
	if errCount != 2 {
		t.Fatalf("保留 error 数量 = %d, want 2", errCount)
	}

	// 再灌入 12 条 error 模拟全错极端风暴，验证 DroppedErr 精准累加。
	for i := range 12 {
		sl.Error(fmt.Sprintf("storm-err-%d", i))
	}
	entries, _, droppedErr = lg.SnapshotEntries()
	if len(entries) != 10 || droppedErr != 4 {
		t.Fatalf("全错风暴后 len=%d droppedErr=%d, want (10, 4)", len(entries), droppedErr)
	}
	if err := lg.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// 模拟重启并验证启动读取 myclash.log 尾部（限制 <= MaxLines=10）。
	reopened, err := logger.New(logger.Options{
		Dir:      dir,
		MaxBytes: 5 << 20,
		MaxLines: 10,
	})
	if err != nil {
		t.Fatalf("重启 logger.New: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	tail, _, _ := reopened.SnapshotEntries()
	if len(tail) != 10 {
		t.Fatalf("重启尾载条目数 = %d, want 10", len(tail))
	}
	if !strings.Contains(tail[len(tail)-1].Message, "storm-err-11") {
		t.Fatalf("重启尾载最后一条不对：%q", tail[len(tail)-1].Message)
	}
}

func TestLogger_SlogAttrsGroupsLevelsAndClear(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "logs")
	lg, err := logger.New(logger.Options{Dir: dir, MaxBytes: 1 << 20, MaxLines: 20})
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	defer func() { _ = lg.Close() }()

	sl := slog.New(lg.Handler()).
		WithGroup("").
		WithGroup("net").
		WithGroup("http").
		With(slog.String("host", "edge node"), slog.Bool("tls", true))

	sl.Debug("dbg-msg", slog.Int("code", 200), slog.Uint64("bytes", 512))
	sl.Warn("warn-msg", slog.Group("sub", slog.String("k", "v")))

	entries, _, _ := lg.SnapshotEntries()
	if len(entries) != 2 {
		t.Fatalf("日志条目数 = %d, want 2", len(entries))
	}
	if entries[0].Level != logger.LevelDebug ||
		!strings.Contains(entries[0].Message, `net.http.host="edge node"`) ||
		!strings.Contains(entries[0].Message, "net.http.code=200") ||
		!strings.Contains(entries[0].Message, "net.http.bytes=512") {
		t.Fatalf("Debug 与 Group/Attr 格式化异常：%+v", entries[0])
	}
	if entries[1].Level != logger.LevelWarning ||
		!strings.Contains(entries[1].Message, "net.http.sub.k=v") {
		t.Fatalf("Warn 与嵌套 Group 格式化异常：%+v", entries[1])
	}

	subCh, unsub := lg.Subscribe()
	defer unsub()
	lg.Clear()
	select {
	case <-subCh:
	default:
		t.Fatal("Clear 后 Subscribe 未收到变更通知")
	}
	after, dNon, dErr := lg.SnapshotEntries()
	if len(after) != 0 || dNon != 0 || dErr != 0 {
		t.Fatalf("Clear 后缓冲未清零：len=%d dNon=%d dErr=%d", len(after), dNon, dErr)
	}
}

func TestLogger_PreloadTailNormalizesLevels(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	seed := strings.Join([]string{
		"2026-01-01T00:00:00Z [debug] d-msg",
		"2026-01-01T00:00:01Z [warn] w-msg",
		"2026-01-01T00:00:02Z [error] e-msg token=leak999",
		"unstructured raw line",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "myclash.log"), []byte(seed), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	lg, err := logger.New(logger.Options{Dir: dir, MaxBytes: 1 << 20, MaxLines: 10})
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	defer func() { _ = lg.Close() }()

	entries, _, _ := lg.SnapshotEntries()
	if len(entries) != 4 {
		t.Fatalf("尾载条目数 = %d, want 4", len(entries))
	}
	if entries[0].Level != logger.LevelDebug ||
		entries[1].Level != logger.LevelWarning ||
		entries[2].Level != logger.LevelError ||
		entries[3].Level != logger.LevelInfo {
		t.Fatalf("级别归一失败：%+v", entries)
	}
	if strings.Contains(entries[2].Message, "leak999") {
		t.Fatalf("历史尾载未触发二次脱敏：%q", entries[2].Message)
	}
}
