package uistate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
)

func TestDefaultSystem_IsEmbedded(t *testing.T) {
	t.Parallel()

	got := uistate.Default().System
	if got.Mode != uistate.SystemModeEmbedded {
		t.Fatalf("默认模式 = %q, want %q", got.Mode, uistate.SystemModeEmbedded)
	}
	if got.MigrationAck != "" || got.ServiceVersionSeen != "" || got.GuardStopped {
		t.Fatalf("默认系统段应全为空：%+v", got)
	}
	if len(got.Failures) != 0 {
		t.Fatalf("默认失败项应为空：%+v", got.Failures)
	}
}

func TestSystemNormalize_IllegalModeAndFailures(t *testing.T) {
	t.Parallel()

	in := uistate.SystemState{
		Mode: "quantum",
		Failures: []uistate.FailureRecord{
			{ID: "", Kind: uistate.FailureKindCore},
			{ID: "core:start", Kind: ""},
			{ID: "tun:enable", Kind: uistate.FailureKindTun},
			{ID: "tun:enable", Kind: uistate.FailureKindTun},
		},
	}
	got := in.Normalize()
	if got.Mode != uistate.SystemModeEmbedded {
		t.Fatalf("非法模式 = %q, want embedded", got.Mode)
	}
	if len(got.Failures) != 1 || got.Failures[0].ID != "tun:enable" {
		t.Fatalf("失败项未按 ID 去重/过滤：%+v", got.Failures)
	}
}

func TestSystemNormalize_CapsAtMaxFailures(t *testing.T) {
	t.Parallel()

	in := make([]uistate.FailureRecord, 0, uistate.MaxFailureRecords+5)
	for i := 0; i < uistate.MaxFailureRecords+5; i++ {
		in = append(in, uistate.FailureRecord{
			ID:   string(rune('a'+i%26)) + string(rune('0'+i%10)) + string(rune('A'+i/26)),
			Kind: uistate.FailureKindCore,
		})
	}
	got := uistate.SystemState{Failures: in}.Normalize()
	if len(got.Failures) != uistate.MaxFailureRecords {
		t.Fatalf("失败项 = %d 条, want %d", len(got.Failures), uistate.MaxFailureRecords)
	}
	last := got.Failures[len(got.Failures)-1]
	if last.ID != in[len(in)-1].ID {
		t.Fatalf("应保留最新的条目，最后一条 = %q", last.ID)
	}
}

func TestSystemJSON_KeepsUnknownKeysAndRoundTrips(t *testing.T) {
	t.Parallel()

	raw := `{"mode":"service","migrationAck":"versionMismatch:0.1.0","guardStopped":true,
		"failures":[{"id":"tun:enable","kind":"tun","message":"无法接管","at":"2026-11-17T01:02:03Z","action":"retryTun"}],
		"futureKey":{"nested":1}}`
	var st uistate.SystemState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if st.Mode != uistate.SystemModeService || !st.GuardStopped {
		t.Fatalf("已知字段解析错误：%+v", st)
	}
	if len(st.Failures) != 1 || st.Failures[0].Action != uistate.FailureActionRetryTun {
		t.Fatalf("失败项解析错误：%+v", st.Failures)
	}
	if _, ok := st.Unknown["futureKey"]; !ok {
		t.Fatalf("未知键未保留：%+v", st.Unknown)
	}

	out, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(out), "futureKey") {
		t.Fatalf("序列化丢失未知键：%s", out)
	}

	var back uistate.SystemState
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatalf("回读: %v", err)
	}
	if back.Mode != st.Mode || back.MigrationAck != st.MigrationAck ||
		back.ServiceVersionSeen != st.ServiceVersionSeen || back.GuardStopped != st.GuardStopped {
		t.Fatalf("往返不一致：%+v vs %+v", back, st)
	}
	if len(back.Failures) != 1 || !back.Failures[0].At.Equal(st.Failures[0].At) {
		t.Fatalf("失败项往返不一致：%+v", back.Failures)
	}
}

func TestSystemJSON_BadFieldValuesDoNotDropOtherFields(t *testing.T) {
	t.Parallel()

	raw := `{"mode":123,"guardStopped":"yes","failures":"not-a-list","guardStopped2":true}`
	var st uistate.SystemState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("坏值不应让整体解析失败: %v", err)
	}
	if st.Mode != "" {
		t.Fatalf("坏 mode 应保持缺省，得到 %q", st.Mode)
	}
	if _, ok := st.Unknown["guardStopped2"]; !ok {
		t.Fatalf("未知键未保留：%+v", st.Unknown)
	}
}

func TestSaveSystem_RoundTripsThroughFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ui_state.json")
	at := time.Date(2026, 11, 17, 1, 2, 3, 0, time.UTC)
	st := uistate.Default()
	st.System = uistate.SystemState{
		Mode:               uistate.SystemModeService,
		MigrationAck:       "tunWithoutService:none",
		ServiceVersionSeen: "0.1.0",
		Failures: []uistate.FailureRecord{{
			ID: "service:install", Kind: uistate.FailureKindService,
			Message: "授权被取消", At: at, Action: uistate.FailureActionRetryService,
		}},
	}
	if err := uistate.Save(path, st); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if !strings.Contains(string(raw), `"system"`) || !strings.Contains(string(raw), "tunWithoutService:none") {
		t.Fatalf("system 段未写入：\n%s", raw)
	}

	got, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.System.Mode != uistate.SystemModeService || got.System.MigrationAck != "tunWithoutService:none" {
		t.Fatalf("读回 %+v", got.System)
	}
	if len(got.System.Failures) != 1 || got.System.Failures[0].ID != "service:install" {
		t.Fatalf("失败项读回错误：%+v", got.System.Failures)
	}
}

func TestLoadSystem_SystemNotInUnknown(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ui_state.json")
	data := `{"system":{"mode":"service"},"connections":{},"proxies":{},"kept":"1"}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("写入: %v", err)
	}
	got, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.System.Mode != uistate.SystemModeService {
		t.Fatalf("system 段未解析：%+v", got.System)
	}
	if _, ok := got.Unknown["system"]; ok {
		t.Fatal("system 段不应留在顶层未知键里")
	}
	if _, ok := got.Unknown["kept"]; !ok {
		t.Fatalf("其它未知键被丢弃：%+v", got.Unknown)
	}
}
