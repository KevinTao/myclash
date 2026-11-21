package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
)

// migrationOverlay 同步并渲染迁移/修复向导。
//
// 关闭动作（Esc、稍后处理、两个选择）只关闭对话框；外壳在观察到关闭后把
// 「不再提示」的决定交给应用，避免 Esc 误写指纹。
func (s *Shell) migrationOverlay(c *mygoui.Context, snap app.Snapshot) {
	s.syncMigration(snap)
	openBefore := s.migration.Open
	dialog.ServiceMigrationDialog(c, &s.migration, dialog.ServiceMigrationActions{
		UseService:  func() { s.app.ChooseMigrationServiceMode() },
		UseEmbedded: func() { s.app.ChooseMigrationEmbeddedMode() },
	})
	if openBefore && !s.migration.Open {
		// Esc 关闭不写指纹；只有「稍后处理」才让「不再提示」生效。
		dontShow := s.migration.Dismissed && s.migration.DontShow
		s.app.DismissMigration(dontShow)
	}
}

// syncMigration 把快照里的向导状态同步到界面草稿。
func (s *Shell) syncMigration(snap app.Snapshot) {
	m := snap.System.Migration
	if !m.Open {
		if s.migration.Open {
			s.migration.Open = false
		}
		s.migrationFingerprint = ""
		return
	}
	if s.migrationFingerprint == m.Fingerprint {
		// 同一指纹下只同步进度与失败原因，不重置「不再提示」草稿。
		s.migration.Busy = m.Busy
		s.migration.Error = m.Error
		return
	}
	s.migration = dialog.ServiceMigration{
		Open:           true,
		Trigger:        m.Trigger,
		ServiceVersion: m.ServiceVersion,
	}
	s.migrationFingerprint = m.Fingerprint
}
