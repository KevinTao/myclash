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
	// 本用例替换进程级 slog 默认处理器；与其他会写日志的并行用例并发执行
	// 会被 -race 判为数据竞争，因此保持串行（串行用例先于并行用例结束）。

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

func TestProxiesState_DefaultsAndNormalize(t *testing.T) {
	t.Parallel()

	def := uistate.DefaultProxies()
	if def.Sort != uistate.ProxySortDefault ||
		def.Density != uistate.ProxyDensityDetailed ||
		def.Filter != uistate.ProxyFilterAll ||
		def.Scope != uistate.ProxyScopeGroup {
		t.Fatalf("代理页默认偏好 = %+v", def)
	}

	bad := uistate.ProxiesState{
		ActiveGroup: "G",
		Sort:        "bogus",
		Density:     "bogus",
		Filter:      "bogus",
		Scope:       "bogus",
	}
	got := bad.Normalize()
	if got.ActiveGroup != "G" {
		t.Fatalf("活动组被错误清空：%q", got.ActiveGroup)
	}
	if got.Sort != uistate.ProxySortDefault ||
		got.Density != uistate.ProxyDensityDetailed ||
		got.Filter != uistate.ProxyFilterAll ||
		got.Scope != uistate.ProxyScopeGroup {
		t.Fatalf("非法枚举未回退：%+v", got)
	}
}

func TestResolveActiveGroup_FallsBackToFirstKnownGroup(t *testing.T) {
	t.Parallel()

	groups := []string{"🔰 节点选择", "♻️ 自动选择"}
	cases := []struct {
		name   string
		active string
		groups []string
		want   string
	}{
		{name: "保留存在的组", active: "♻️ 自动选择", groups: groups, want: "♻️ 自动选择"},
		{name: "缺失回退首个组", active: "已删除的组", groups: groups, want: "🔰 节点选择"},
		{name: "空偏好回退首个组", active: "", groups: groups, want: "🔰 节点选择"},
		{name: "还没有组时保持空", active: "已删除的组", groups: nil, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := uistate.ResolveActiveGroup(tc.active, tc.groups); got != tc.want {
				t.Fatalf("ResolveActiveGroup(%q) = %q, want %q", tc.active, got, tc.want)
			}
		})
	}
}

func TestLoad_CorruptProxiesSegment_FallsBackToDefaultsAndLeavesFileUntouched(t *testing.T) {
	// 与上面同理：这里会写警告日志，不能与其他并行用例同时运行。

	path := uistate.Path(t.TempDir())
	corrupt := []byte(`{"connections":{"sort":"dlSpeed"},"proxies":{"sort":123}}`)
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatalf("写入损坏文件: %v", err)
	}

	got, err := uistate.Load(path)
	if err == nil {
		t.Fatal("proxies 段类型错误时 Load 应返回错误供调用方感知")
	}
	// 损坏时整体回退默认，不崩溃也不猜半个偏好。
	if got.Proxies.ActiveGroup != "" ||
		got.Proxies.Sort != uistate.ProxySortDefault ||
		got.Proxies.Density != uistate.ProxyDensityDetailed ||
		got.Proxies.Filter != uistate.ProxyFilterAll ||
		got.Proxies.Scope != uistate.ProxyScopeGroup {
		t.Fatalf("损坏 proxies 段未回退默认：%+v", got.Proxies)
	}
	after, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("读取原文件: %v", readErr)
	}
	if !bytes.Equal(after, corrupt) {
		t.Fatalf("Load 损坏文件时不该立即覆盖原文件：got %q", after)
	}
}

func TestSave_ThenLoad_ProxiesRoundTripAndPreservesSegmentUnknown(t *testing.T) {
	t.Parallel()

	path := uistate.Path(t.TempDir())
	initial := []byte(`{
		"sidebar_width": 240,
		"connections": {"sort": "ulSpeed", "columns": [{"id": "process", "visible": true}]},
		"proxies": {
			"activeGroup": "🔰 节点选择",
			"sort": "delay",
			"density": "compact",
			"filter": "untested",
			"scope": "all",
			"futureFlag": true
		}
	}`)
	if err := os.WriteFile(path, initial, 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}

	st, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := uistate.ProxiesState{
		ActiveGroup: "🔰 节点选择",
		Sort:        uistate.ProxySortDelay,
		Density:     uistate.ProxyDensityCompact,
		Filter:      uistate.ProxyFilterUntested,
		Scope:       uistate.ProxyScopeAll,
	}
	if st.Proxies.ActiveGroup != want.ActiveGroup ||
		st.Proxies.Sort != want.Sort ||
		st.Proxies.Density != want.Density ||
		st.Proxies.Filter != want.Filter ||
		st.Proxies.Scope != want.Scope {
		t.Fatalf("代理偏好 = %+v, want %+v", st.Proxies, want)
	}
	if string(st.Proxies.Unknown["futureFlag"]) != "true" {
		t.Fatalf("proxies 段未知字段未保留：%v", st.Proxies.Unknown)
	}

	st.Proxies.Sort = uistate.ProxySortRegion
	if err := uistate.Save(path, st); err != nil {
		t.Fatalf("Save: %v", err)
	}

	reloaded, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if reloaded.Proxies.Sort != uistate.ProxySortRegion {
		t.Fatalf("重载 sort = %q, want region", reloaded.Proxies.Sort)
	}
	if string(reloaded.Proxies.Unknown["futureFlag"]) != "true" {
		t.Fatalf("保存后 proxies 段未知字段丢失：%v", reloaded.Proxies.Unknown)
	}
	if reloaded.Connections.Sort != uistate.SortUlSpeed {
		t.Fatalf("连接偏好被覆盖：%q", reloaded.Connections.Sort)
	}
	if string(reloaded.Unknown["sidebar_width"]) != "240" {
		t.Fatalf("顶层未知字段丢失：%v", reloaded.Unknown)
	}
}

func TestLoad_MissingProxiesSegment_UsesDefaultsAndKeepsConnections(t *testing.T) {
	t.Parallel()

	path := uistate.Path(t.TempDir())
	initial := []byte(`{"connections":{"sort":"dlSpeed","columns":[{"id":"host","visible":true}]}}`)
	if err := os.WriteFile(path, initial, 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}

	st, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Proxies.Sort != uistate.ProxySortDefault ||
		st.Proxies.Density != uistate.ProxyDensityDetailed ||
		st.Proxies.Filter != uistate.ProxyFilterAll ||
		st.Proxies.Scope != uistate.ProxyScopeGroup {
		t.Fatalf("缺失 proxies 段未回退默认：%+v", st.Proxies)
	}
	if st.Connections.Sort != uistate.SortDlSpeed {
		t.Fatalf("连接偏好 = %q, want dlSpeed", st.Connections.Sort)
	}
}
