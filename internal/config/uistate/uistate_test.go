package uistate_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"testing"

	"github.com/myclash/myclash/internal/config/uistate"
)

func TestDefault_Has13ColumnsAnd7Visible(t *testing.T) {
	t.Parallel()

	def := uistate.Default()
	if len(def.Connections.Columns) != 13 {
		t.Fatalf("默认列数 = %d, want 13", len(def.Connections.Columns))
	}
	if uistate.VisibleCount(def.Connections.Columns) != 7 {
		t.Fatalf("默认可见列数 = %d, want 7", uistate.VisibleCount(def.Connections.Columns))
	}
	wantVisible := []string{
		uistate.ColHost, uistate.ColProcess, uistate.ColRule, uistate.ColChains,
		uistate.ColDlSpeed, uistate.ColUlSpeed, uistate.ColTime,
	}
	for i, wantID := range wantVisible {
		col := def.Connections.Columns[i]
		if col.ID != wantID || !col.Visible {
			t.Fatalf("第 %d 列 = %+v, want {%s true}", i, col, wantID)
		}
	}
	if def.Connections.Sort != uistate.SortDefault {
		t.Fatalf("默认排序 = %q, want %q", def.Connections.Sort, uistate.SortDefault)
	}
}

func TestNormalize_FiltersDuplicatesAppendsMissingAndPreventsAllHidden(t *testing.T) {
	t.Parallel()

	in := uistate.State{
		Connections: uistate.ConnectionsState{
			Columns: []uistate.ColumnPref{
				{ID: "unknown_col", Visible: true},
				{ID: uistate.ColTime, Visible: false},
				{ID: uistate.ColTime, Visible: true},
				{ID: uistate.ColHost, Visible: false},
			},
			Sort: "invalid_sort",
		},
	}

	got := in.Normalize()
	if len(got.Connections.Columns) != 13 {
		t.Fatalf("归一化后列数 = %d, want 13", len(got.Connections.Columns))
	}
	if got.Connections.Columns[0].ID != uistate.ColTime {
		t.Fatalf("首列 ID = %q, want %q（应保留先出现的合法顺序）", got.Connections.Columns[0].ID, uistate.ColTime)
	}
	if got.Connections.Columns[1].ID != uistate.ColHost {
		t.Fatalf("次列 ID = %q, want %q", got.Connections.Columns[1].ID, uistate.ColHost)
	}
	if got.Connections.Sort != uistate.SortDefault {
		t.Fatalf("无效排序未回退 = %q", got.Connections.Sort)
	}

	// 验证全部 Visible == false 时强制第一列为 true。
	allHidden := uistate.Default()
	for i := range allHidden.Connections.Columns {
		allHidden.Connections.Columns[i].Visible = false
	}
	forced := allHidden.Normalize()
	if !forced.Connections.Columns[0].Visible || uistate.VisibleCount(forced.Connections.Columns) != 1 {
		t.Fatalf("全隐藏未恢复第一列可见：%v", forced.Connections.Columns)
	}
}

func TestLoad_CorruptJSON_WarnsFallsBackAndLeavesBadFileUntouched(t *testing.T) {
	t.Parallel()

	path := uistate.Path(t.TempDir())
	corrupt := []byte("{broken json!!!")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatalf("写入损坏文件: %v", err)
	}

	var logBuf bytes.Buffer
	oldLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, nil)))
	defer slog.SetDefault(oldLogger)

	got, err := uistate.Load(path)
	if err == nil {
		t.Fatal("损坏 JSON 时 Load 应返回非 nil 错误供调用方感知")
	}
	if len(got.Connections.Columns) != 13 || uistate.VisibleCount(got.Connections.Columns) != 7 {
		t.Fatalf("损坏回退结果异常：%+v", got)
	}
	if logBuf.Len() == 0 {
		t.Fatal("损坏 JSON 时应记录警告日志")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(after, corrupt) {
		t.Fatalf("Load 损坏文件时不该立即覆盖原文件：got %q", after)
	}
}

func TestSave_ThenLoad_PreservesUnknownAndWritesAtomic0600WithBackup(t *testing.T) {
	t.Parallel()

	path := uistate.Path(t.TempDir())
	initial := []byte(`{"sidebar_width":240,"future_panel":{"expanded":true},"connections":{"sort":"ulSpeed","columns":[{"id":"process","visible":true}]}}`)
	if err := os.WriteFile(path, initial, 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}

	st, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Connections.Sort != uistate.SortUlSpeed {
		t.Fatalf("Sort = %q, want ulSpeed", st.Connections.Sort)
	}
	st.Connections.Columns = uistate.MoveColumn(st.Connections.Columns, 0, 1)
	st.Connections.Sort = uistate.SortDlSpeed
	if err := uistate.Save(path, st); err != nil {
		t.Fatalf("Save: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("文件权限 = %o, want 0600", info.Mode().Perm())
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("缺少 .bak 备份文件: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("解析输出 JSON: %v", err)
	}
	if string(obj["sidebar_width"]) != "240" {
		t.Fatalf("未知键 sidebar_width 未保留：%s", raw)
	}
	if len(obj["future_panel"]) == 0 {
		t.Fatalf("未知键 future_panel 未保留：%s", raw)
	}

	reloaded, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if reloaded.Connections.Sort != uistate.SortDlSpeed {
		t.Fatalf("重载 Sort = %q, want dlSpeed", reloaded.Connections.Sort)
	}
	if reloaded.Connections.Columns[1].ID != uistate.ColProcess {
		t.Fatalf("重载列顺序未保存：%v", reloaded.Connections.Columns[:3])
	}
}
