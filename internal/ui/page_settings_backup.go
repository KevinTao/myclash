package ui

import (
	"context"
	"fmt"
	"strconv"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
	ggcheckbox "github.com/kevintao/goglass/components/checkbox"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/backup"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// m6Dialogs 归组 M6 备份确认、WebDAV 与应用更新弹窗状态。
type m6Dialogs struct {
	webdav         dialog.WebDAV
	updater        dialog.Updater
	restoreConfirm dialog.Confirm
	pendingRestore func()
	autoSchedule   bool
	autoOnChange   bool
	autoSynced     bool
}

// settingsBackupGroup 绘制「备份与同步」分组（替换 M5 占位态，ST-32～ST-35）。
func (s *Shell) settingsBackupGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	cfg := snap.Settings.Config
	s.syncAutoBackupDraft(cfg)
	s.backupLocalCard(c, snap, cfg, p)
	s.backupWebDAVCard(c, snap, cfg, p)
}

// syncAutoBackupDraft 同步自动备份复选框状态。
func (s *Shell) syncAutoBackupDraft(cfg verge.Config) {
	if !s.m6Dlgs.autoSynced {
		s.m6Dlgs.autoSchedule = cfg.EnableAutoBackupSchedule
		s.m6Dlgs.autoOnChange = cfg.EnableAutoBackupOnChange
		s.m6Dlgs.autoSynced = true
	}
}

// backupLocalCard 绘制本地备份、自动备份配置与历史列表卡片。
func (s *Shell) backupLocalCard(
	c *mygoui.Context, snap app.Snapshot, cfg verge.Config, p theme.Palette,
) {
	widget.CardTitled(c, p, locales.BackupLocalTitle(), func() {
		mygoui.Text(c, locales.BackupBody()).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
		s.backupLocalActions(c, p)
		widget.Divider(c, p)
		s.backupAutoControls(c, cfg, p)
		if snap.Backup.Error != "" {
			mygoui.Text(c, snap.Backup.Error).FontSize(theme.TextSmall).TextColor(p.RedText)
		} else if snap.Backup.Notice != "" {
			mygoui.Text(c, snap.Backup.Notice).FontSize(theme.TextSmall).TextColor(p.GreenText)
		}
		widget.Divider(c, p)
		s.backupLocalList(c, snap.Backup.Local, p)
	})
}

// backupLocalActions 绘制立即备份、导入备份与刷新按钮。
func (s *Shell) backupLocalActions(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
		if widget.SmallButton(c, p, nil, locales.BackupCreateNow(), true).Clicked() {
			_, err := s.app.CreateLocalBackup()
			logUIFailure("创建本地备份失败", err)
		}
		if widget.SmallButton(c, p, icons.Folder, locales.BackupImport(), false).Clicked() {
			s.pickAndImportBackup()
		}
		if widget.SmallButton(c, p, icons.Refresh, locales.BackupRefresh(), false).Clicked() {
			logUIFailure("刷新本地备份失败", s.app.RefreshLocalBackups())
		}
	})
}

// backupAutoControls 绘制定时自动备份开关、周期与变更触发开关。
func (s *Shell) backupAutoControls(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	prevSched, prevChange := s.m6Dlgs.autoSchedule, s.m6Dlgs.autoOnChange
	ggcheckbox.New(c, &s.m6Dlgs.autoSchedule, ggcheckbox.Label(locales.BackupAutoSchedule()), checkboxSkin(p))
	ggcheckbox.New(c, &s.m6Dlgs.autoOnChange, ggcheckbox.Label(locales.BackupAutoOnChange()), checkboxSkin(p))
	if s.m6Dlgs.autoSchedule != prevSched || s.m6Dlgs.autoOnChange != prevChange {
		logUIFailure("保存自动备份设置失败", s.app.SaveAutoBackupSettings(
			s.m6Dlgs.autoSchedule, cfg.AutoBackupIntervalHours, s.m6Dlgs.autoOnChange,
		))
	}
	settingsChoiceRow(c, p, locales.BackupAutoInterval(),
		strconv.Itoa(cfg.AutoBackupIntervalHours),
		[]settingChoice{
			{"6", "6h"}, {"12", "12h"}, {"24", "24h"}, {"72", "72h"}, {"168", "168h"},
		},
		func(raw string) {
			hrs, _ := strconv.Atoi(raw)
			logUIFailure("保存自动备份间隔失败", s.app.SaveAutoBackupSettings(
				cfg.EnableAutoBackupSchedule, hrs, cfg.EnableAutoBackupOnChange,
			))
		},
	)
}

// backupLocalList 绘制本地备份历史列表（支持二次确认恢复、导出与删除）。
func (s *Shell) backupLocalList(c *mygoui.Context, list []backup.Entry, p theme.Palette) {
	if len(list) == 0 {
		mygoui.Text(c, locales.BackupEmptyLocal()).FontSize(theme.TextSmall).TextColor(p.TextMuted)
		return
	}
	mygoui.Column(c).Gap(6).Children(func() {
		for _, e := range list {
			entry := e
			s.backupEntryRow(c, entry, p,
				func() {
					s.askRestoreBackup(func() {
						logUIFailure("恢复本地备份失败", s.app.RestoreLocalBackup(entry.Name))
					})
				},
				func() { s.pickAndExportBackup(entry.Name) },
				func() { logUIFailure("删除本地备份失败", s.app.DeleteLocalBackup(entry.Name)) },
			)
		}
	})
}

// backupWebDAVCard 绘制 WebDAV 配置入口、上传与远端备份列表卡片。
func (s *Shell) backupWebDAVCard(
	c *mygoui.Context, snap app.Snapshot, cfg verge.Config, p theme.Palette,
) {
	widget.CardTitled(c, p, locales.BackupWebDAVTitle(), func() {
		if cfg.WebDAVURL == "" {
			mygoui.Text(c, locales.BackupWebDAVNotConfigured()).
				FontSize(theme.TextSmall).TextColor(p.TextMuted)
		} else {
			mygoui.Text(c, cfg.WebDAVURL).FontSize(theme.TextSmall).TextColor(p.TextMuted)
		}
		mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
			if widget.SmallButton(c, p, icons.Settings,
				locales.BackupWebDAVConfig(), false).Clicked() {
				s.m6Dlgs.webdav.OpenFrom(cfg)
			}
			if widget.SmallButton(c, p, nil, locales.BackupWebDAVUpload(), true).Clicked() {
				go func() {
					logUIFailure("上传 WebDAV 备份失败", s.app.BackupToWebDAV(context.Background()))
				}()
			}
			if widget.SmallButton(c, p, icons.Refresh,
				locales.BackupWebDAVRefresh(), false).Clicked() {
				go func() {
					logUIFailure("刷新 WebDAV 列表失败", s.app.RefreshWebDAVBackups(context.Background()))
				}()
			}
		})
		widget.Divider(c, p)
		s.backupRemoteList(c, snap.Backup.Remote, p)
	})
}

// backupRemoteList 绘制远端 WebDAV 备份历史列表。
func (s *Shell) backupRemoteList(c *mygoui.Context, list []backup.Entry, p theme.Palette) {
	if len(list) == 0 {
		mygoui.Text(c, locales.BackupWebDAVEmpty()).FontSize(theme.TextSmall).TextColor(p.TextMuted)
		return
	}
	mygoui.Column(c).Gap(6).Children(func() {
		for _, e := range list {
			entry := e
			s.backupEntryRow(c, entry, p,
				func() {
					s.askRestoreBackup(func() {
						go func() {
							logUIFailure("恢复 WebDAV 备份失败",
								s.app.RestoreWebDAVBackup(context.Background(), entry.Name))
						}()
					})
				},
				nil,
				func() {
					go func() {
						logUIFailure("删除 WebDAV 备份失败",
							s.app.DeleteWebDAVBackup(context.Background(), entry.Name))
					}()
				},
			)
		}
	})
}

// backupEntryRow 绘制单条备份历史项（文件名、平台/自动徽章、大小与操作按钮）。
func (s *Shell) backupEntryRow(
	c *mygoui.Context, e backup.Entry, p theme.Palette,
	onRestore, onExport, onDelete func(),
) {
	mygoui.Row(c).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Background(p.Fill).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Column(c).Grow(1).Gap(2).Children(func() {
				mygoui.Text(c, e.Name).FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
				meta := fmt.Sprintf("%s · %s · %d KB",
					e.CreatedAt.Local().Format("2006-01-02 15:04"), e.Platform, (e.Size+1023)/1024)
				mygoui.Text(c, meta).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
			})
			if e.Auto {
				widget.Pill(c, p, locales.BackupAutoBadge(), p.AccentInk, p.AccentSoft, mygoui.Transparent)
			}
			if widget.SmallButton(c, p, nil, locales.BackupRestore(), false).Clicked() &&
				onRestore != nil {
				onRestore()
			}
			if onExport != nil &&
				widget.SmallButton(c, p, nil, locales.BackupExport(), false).Clicked() {
				onExport()
			}
			if widget.SmallButton(c, p, nil, locales.BackupDelete(), false).Clicked() &&
				onDelete != nil {
				onDelete()
			}
		})
}

// askRestoreBackup 打开二次确认框，确认后再执行恢复。
func (s *Shell) askRestoreBackup(fn func()) {
	s.m6Dlgs.pendingRestore = fn
	s.m6Dlgs.restoreConfirm = dialog.Confirm{
		Open:         true,
		Title:        locales.BackupRestoreConfirmTitle(),
		Body:         locales.BackupRestoreConfirmBody(),
		ConfirmLabel: locales.BackupRestore(),
		Danger:       true,
	}
}

// pickAndImportBackup 打开系统文件选择器导入外部 ZIP 备份。
func (s *Shell) pickAndImportBackup() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   locales.BackupImport(),
			Filters: []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		_, impErr := s.app.ImportLocalBackup(paths[0])
		logUIFailure("导入备份失败", impErr)
	}()
}

// pickAndExportBackup 打开系统保存对话框导出指定本地备份。
func (s *Shell) pickAndExportBackup(name string) {
	go func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       locales.BackupExport(),
			DefaultPath: name,
		})
		if err != nil || dest == "" {
			return
		}
		logUIFailure("导出备份失败", s.app.ExportLocalBackup(name, dest))
	}()
}

// m6Overlay 渲染 WebDAV 配置弹窗、备份恢复确认框与应用更新弹窗。
func (s *Shell) m6Overlay(c *mygoui.Context, snap app.Snapshot) {
	dialog.WebDAVDialog(c, &s.m6Dlgs.webdav, dialog.WebDAVActions{
		Test: s.app.TestWebDAV,
		Save: s.app.SaveWebDAVSettings,
	})
	dialog.ConfirmDialog(c, &s.m6Dlgs.restoreConfirm, func() {
		if fn := s.m6Dlgs.pendingRestore; fn != nil {
			s.m6Dlgs.pendingRestore = nil
			fn()
		}
	})
	dialog.UpdaterDialog(c, &s.m6Dlgs.updater, snap.Updater, dialog.UpdaterActions{
		Retry:    func() { go func() { _ = s.app.CheckUpdate(context.Background()) }() },
		Download: func() { go func() { _ = s.app.DownloadAndInstallUpdate() }() },
		Cancel:   s.app.CancelUpdateDownload,
		Relaunch: func() { logUIFailure("重启应用失败", s.app.RelaunchApp()) },
		OpenReleases: func() {
			logUIFailure("打开 Releases 失败", s.app.OpenExternalURL(aboutGitHubURL+"/releases"))
		},
	})
}
