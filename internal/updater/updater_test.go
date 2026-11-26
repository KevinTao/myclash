package updater

import "testing"

func TestParseNotes_ClassifiesWarningInfoAndNormal(t *testing.T) {
	t.Parallel()
	md := `## v0.7.0
> [!WARNING]
> 请先备份旧配置再升级。

> [!NOTE]
> 支持 WebDAV 增量同步。

- BREAKING: 移除旧版字段
- 修复托盘图标缩放问题
`
	lines := ParseNotes(md)
	if len(lines) != 5 {
		t.Fatalf("len = %d, want 5: %+v", len(lines), lines)
	}
	if lines[0].Severity != SeverityNormal || lines[0].Text != "v0.7.0" {
		t.Fatalf("line 0 = %+v", lines[0])
	}
	if lines[1].Severity != SeverityWarning || lines[1].Text != "请先备份旧配置再升级。" {
		t.Fatalf("line 1 = %+v", lines[1])
	}
	if lines[2].Severity != SeverityInfo || lines[2].Text != "支持 WebDAV 增量同步。" {
		t.Fatalf("line 2 = %+v", lines[2])
	}
	if lines[3].Severity != SeverityWarning {
		t.Fatalf("line 3 should be warning: %+v", lines[3])
	}
	if lines[4].Severity != SeverityNormal {
		t.Fatalf("line 4 should be normal: %+v", lines[4])
	}
}
