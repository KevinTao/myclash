package app

import (
	"context"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/errs"
)

// 迁移/修复向导的触发条件（data-model §7）。
const (
	// MigrationTriggerVersionMismatch 表示服务版本与应用不一致。
	MigrationTriggerVersionMismatch = "versionMismatch"
	// MigrationTriggerTunWithoutService 表示 TUN 偏好为开但服务不可用。
	MigrationTriggerTunWithoutService = "tunWithoutService"
	// MigrationTriggerProtoMismatch 表示协议版本不一致。
	MigrationTriggerProtoMismatch = "protoMismatch"
)

// CheckMigration 检测迁移条件并在需要时打开向导。
//
// 启动时调用一次；指纹记录过决定后不再重复提示，条件变化（指纹变化）后
// 允许再次提示（FR-028、FR-029）。
func (a *App) CheckMigration() {
	trigger, version := a.detectMigration()
	if trigger == "" {
		return
	}
	fingerprint := trigger + ":" + versionOrNone(version)
	if a.systemStateSnapshot().MigrationAck == fingerprint {
		return
	}
	current := a.Snapshot().System.Migration
	if current.Open && current.Fingerprint == fingerprint {
		return
	}
	a.publish(func(s *Snapshot) {
		s.System.Migration = MigrationView{
			Open: true, Trigger: trigger, Fingerprint: fingerprint, ServiceVersion: version,
		}
	})
}

// detectMigration 返回触发条件与服务版本；没有触发条件时返回空。
func (a *App) detectMigration() (string, string) {
	snap := a.Snapshot()
	svc := snap.System.Service
	if svc.Running && !svc.VersionMatch {
		return MigrationTriggerVersionMismatch, svc.Version
	}
	if svc.ErrorKind == string(errs.KindConflict) {
		return MigrationTriggerProtoMismatch, svc.Version
	}
	if snap.System.Tun.Enabled && !svc.Usable() {
		return MigrationTriggerTunWithoutService, "none"
	}
	return "", ""
}

// versionOrNone 把未知版本统一成 none，保证指纹稳定。
func versionOrNone(version string) string {
	if version == "" {
		return "none"
	}
	return version
}

// ChooseMigrationServiceMode 安装/修复服务并切换到服务模式（异步）。
func (a *App) ChooseMigrationServiceMode() {
	a.publish(func(s *Snapshot) {
		s.System.Migration.Busy = true
		s.System.Migration.Error = ""
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), serviceActionTimeout)
		defer cancel()
		installed := a.Snapshot().System.Service.Installed
		var err error
		if installed {
			err = a.installService(ctx, true)
		} else {
			err = a.installService(ctx, false)
		}
		if err != nil {
			a.publish(func(s *Snapshot) {
				s.System.Migration.Busy = false
				s.System.Migration.Error = serviceErrorMessage(string(errs.KindOf(err)), err)
			})
			return
		}
		a.setModePreference(ModeService)
		a.ackMigration()
		// 先刷新服务状态，再关闭向导：测试与用户都能在关闭时看到最新状态，
		// 也避免关闭后仍有后台写盘与目录清理竞争。
		a.RefreshServiceStatus(context.Background())
		a.publish(func(s *Snapshot) { s.System.Migration = MigrationView{} })
	}()
}

// ChooseMigrationEmbeddedMode 继续普通模式：关闭 TUN 并记录决定（异步）。
func (a *App) ChooseMigrationEmbeddedMode() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), modeSwitchTimeout)
		defer cancel()
		if err := a.chooseMigrationEmbedded(ctx); err != nil {
			a.publish(func(s *Snapshot) {
				s.System.Migration.Busy = false
				s.System.Migration.Error = err.Error()
			})
		}
	}()
}

// chooseMigrationEmbedded 同步执行「继续普通模式」。
func (a *App) chooseMigrationEmbedded(ctx context.Context) error {
	a.publish(func(s *Snapshot) {
		s.System.Migration.Busy = true
		s.System.Migration.Error = ""
	})
	if a.Snapshot().System.Tun.Active {
		if err := a.disableTunBlocking(ctx); err != nil {
			return err
		}
	}
	a.forceTunOff()
	a.setModePreference(ModeEmbedded)
	a.ackMigration()
	a.publish(func(s *Snapshot) { s.System.Migration = MigrationView{} })
	return nil
}

// DismissMigration 关闭向导；dontShow 为 true 时记录指纹（「不再提示」）。
func (a *App) DismissMigration(dontShow bool) {
	if dontShow {
		a.ackMigration()
	}
	a.publish(func(s *Snapshot) { s.System.Migration = MigrationView{} })
}

// ackMigration 把当前向导的指纹写入 ui_state.json。
func (a *App) ackMigration() {
	fingerprint := a.Snapshot().System.Migration.Fingerprint
	if fingerprint == "" {
		return
	}
	a.updateSystemState(func(st *uistate.SystemState) {
		st.MigrationAck = fingerprint
	})
}

// MigrationAck 返回已记录的决定指纹（测试与诊断用）。
func (a *App) MigrationAck() string { return a.systemStateSnapshot().MigrationAck }

// ResetMigrationAck 清除已记录的决定（条件再次变化或测试用）。
func (a *App) ResetMigrationAck() {
	a.updateSystemState(func(st *uistate.SystemState) {
		st.MigrationAck = ""
	})
}
