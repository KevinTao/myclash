package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/backup"
	"github.com/myclash/myclash/locales"
)

func TestSettingsBackupGroup_CreateRestoreConfirmAndWebDAVDialog(t *testing.T) {
	dir := t.TempDir()
	a := app.New()
	a.SetDataDir(dir)

	s := New(a)
	s.Navigate("/settings")
	s.settings.group = settingsGroupBackup

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	// 点击立即备份应生成本地 ZIP。
	if err := tt.Click(locales.BackupCreateNow()); err != nil {
		t.Fatalf("点击立即备份: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	list, err := backup.ListLocal(dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("local backups = %+v (err=%v), want 1", list, err)
	}

	// 点击恢复应弹出二次确认弹窗而非直接覆盖。
	if err := tt.Click(locales.BackupRestore()); err != nil {
		t.Fatalf("点击恢复: %v", err)
	}
	tt.Frame()
	if !s.m6Dlgs.restoreConfirm.Open {
		t.Fatal("期望恢复前打开二次确认弹窗")
	}
	s.m6Dlgs.restoreConfirm.Open = false
	tt.Frame()

	// 打开 WebDAV 配置弹窗。
	if err := tt.Click(locales.BackupWebDAVConfig()); err != nil {
		t.Fatalf("点击配置 WebDAV: %v", err)
	}
	tt.Frame()
	if !s.m6Dlgs.webdav.Open {
		t.Fatal("期望 WebDAV 配置弹窗打开")
	}
}
