package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/backup"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
)

const (
	defaultBackupDebounce = 30 * time.Second
	backupScheduleTick    = 15 * time.Minute
)

// WebDAVSettingsInput 封装 WebDAV 配置弹窗提交的表单值（ST-33）。
type WebDAVSettingsInput struct {
	// URL 是 WebDAV 备份目录地址。
	URL string
	// Username 是认证用户名。
	Username string
	// Password 是新输入的明文密码；留空表示沿用本地已保存的加密密码。
	Password string
}

// RefreshLocalBackups 扫描本地备份目录并发布到 Snapshot.Backup.Local（ST-35）。
func (a *App) RefreshLocalBackups() error {
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	list, err := backup.ListLocal(dir)
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return err
	}
	a.publish(func(s *Snapshot) {
		s.Backup.Local = list
		s.Backup.Error = ""
	})
	return nil
}

// CreateLocalBackup 立即创建一份手动本地 ZIP 备份并刷新列表（ST-32）。
func (a *App) CreateLocalBackup() (backup.Entry, error) {
	return a.createLocalBackup(false)
}

// createLocalBackup 创建手动或自动本地备份并同步快照。
func (a *App) createLocalBackup(auto bool) (backup.Entry, error) {
	dir := a.DataDir()
	if dir == "" {
		return backup.Entry{}, errs.Wrap(errs.KindInvalidConfig, "创建本地备份", errors.New("数据目录未初始化"))
	}
	a.publishBackupStatus("creating", "", "")
	a.writeMu.Lock()
	entry, err := backup.Create(dir, backup.CreateOptions{
		AppVersion: fallbackString(a.Snapshot().Settings.AppVersion, "dev"),
		Auto:       auto,
		Now:        a.now,
	})
	a.writeMu.Unlock()
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return backup.Entry{}, errs.Wrap(errs.KindUnknown, "创建本地备份", err)
	}
	list, _ := backup.ListLocal(dir)
	a.publish(func(s *Snapshot) {
		s.Backup.Local = list
		s.Backup.Busy = ""
		s.Backup.Error = ""
		if !auto {
			s.Backup.Notice = "已创建本地备份：" + entry.Name
		}
	})
	return entry, nil
}

// RestoreLocalBackup 校验并恢复指定本地备份，随后刷新设置与配置并重载内核（ST-32）。
func (a *App) RestoreLocalBackup(name string) error {
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindInvalidConfig, "恢复本地备份", errors.New("数据目录未初始化"))
	}
	return a.restoreFromZip(filepath.Join(backup.BackupsDir(dir), filepath.Base(name)))
}

// restoreFromZip 统一执行校验、恢复、刷新状态与重载内核。
func (a *App) restoreFromZip(zipPath string) error {
	dir := a.DataDir()
	a.publishBackupStatus("restoring", "", "")
	a.kernelMu.Lock()
	a.writeMu.Lock()
	_, err := backup.Restore(dir, zipPath)
	a.writeMu.Unlock()
	a.kernelMu.Unlock()
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindInvalidConfig, "恢复备份", err)
	}
	_ = a.RefreshSettings()
	a.RefreshProfiles()
	a.reloadKernelIfRunning()
	list, _ := backup.ListLocal(dir)
	a.publish(func(s *Snapshot) {
		s.Backup.Local = list
		s.Backup.Busy = ""
		s.Backup.Error = ""
		s.Backup.Notice = "备份已恢复并重新应用配置"
	})
	return nil
}

// DeleteLocalBackup 删除指定本地备份并刷新列表（ST-32）。
func (a *App) DeleteLocalBackup(name string) error {
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	if err := backup.DeleteLocal(dir, name); err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindUnknown, "删除本地备份", err)
	}
	return a.RefreshLocalBackups()
}

// ExportLocalBackup 将指定本地备份导出到外部路径（ST-32）。
func (a *App) ExportLocalBackup(name, destPath string) error {
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindInvalidConfig, "导出本地备份", errors.New("数据目录未初始化"))
	}
	if err := backup.ExportLocal(dir, name, destPath); err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindUnknown, "导出本地备份", err)
	}
	a.publishBackupStatus("", "", "已导出备份到 "+filepath.Base(destPath))
	return nil
}

// ImportLocalBackup 校验外部 ZIP 并导入到本地备份历史列表（ST-32）。
func (a *App) ImportLocalBackup(srcPath string) (backup.Entry, error) {
	dir := a.DataDir()
	if dir == "" {
		return backup.Entry{}, errs.Wrap(errs.KindInvalidConfig, "导入备份", errors.New("数据目录未初始化"))
	}
	entry, err := backup.ImportLocal(dir, srcPath)
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return backup.Entry{}, errs.Wrap(errs.KindInvalidConfig, "导入备份", err)
	}
	_ = a.RefreshLocalBackups()
	a.publishBackupStatus("", "", "已导入备份："+entry.Name)
	return entry, nil
}

// SaveAutoBackupSettings 保存定时与变更自动备份偏好（ST-34）。
func (a *App) SaveAutoBackupSettings(schedule bool, intervalHours int, onChange bool) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableAutoBackupSchedule = schedule
		cfg.AutoBackupIntervalHours = intervalHours
		cfg.EnableAutoBackupOnChange = onChange
		return nil
	})
}

// TriggerAutoBackupOnChange 在配置或订阅变更后按防抖间隔触发一次自动备份（ST-34）。
func (a *App) TriggerAutoBackupOnChange() {
	if !a.loadCurrentVerge().EnableAutoBackupOnChange || a.DataDir() == "" {
		return
	}
	a.m6.backupMu.Lock()
	delay := a.m6.backupDelay
	if delay <= 0 {
		delay = defaultBackupDebounce
	}
	if a.m6.backupDebounce != nil {
		a.m6.backupDebounce.Stop()
	}
	a.m6.backupDebounce = time.AfterFunc(delay, func() {
		if _, err := a.createLocalBackup(true); err != nil {
			logWarn("变更自动备份失败", err)
		}
	})
	a.m6.backupMu.Unlock()
}

// StartBackupScheduler 启动定时自动备份检查协程（BG-06 / ST-34）。
func (a *App) StartBackupScheduler() {
	a.StopBackupScheduler()
	stop := make(chan struct{})
	a.m6.backupMu.Lock()
	a.m6.backupStop = stop
	a.m6.backupMu.Unlock()

	go func() {
		ticker := time.NewTicker(backupScheduleTick)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				a.checkScheduledBackup()
			}
		}
	}()
}

// StopBackupScheduler 停止定时自动备份协程与待触发的变更防抖定时器。
func (a *App) StopBackupScheduler() {
	a.m6.backupMu.Lock()
	if a.m6.backupStop != nil {
		close(a.m6.backupStop)
		a.m6.backupStop = nil
	}
	if a.m6.backupDebounce != nil {
		a.m6.backupDebounce.Stop()
		a.m6.backupDebounce = nil
	}
	a.m6.backupMu.Unlock()
}

// checkScheduledBackup 核对距离最近自动备份是否已超过配置间隔，到期则自动备份。
func (a *App) checkScheduledBackup() {
	cfg := a.loadCurrentVerge()
	dir := a.DataDir()
	if !cfg.EnableAutoBackupSchedule || dir == "" {
		return
	}
	interval := time.Duration(cfg.AutoBackupIntervalHours) * time.Hour
	if interval <= 0 {
		interval = time.Duration(verge.DefaultAutoBackupHours) * time.Hour
	}
	list, err := backup.ListLocal(dir)
	if err != nil {
		return
	}
	now := a.now()
	for _, e := range list {
		if e.Auto && now.Sub(e.CreatedAt) < interval {
			return
		}
	}
	if _, err := a.createLocalBackup(true); err != nil {
		logWarn("定时自动备份失败", err)
	}
}

// SetWebDAVHTTPClient 注入自定义 HTTP 客户端供 WebDAV 单元测试使用。
func (a *App) SetWebDAVHTTPClient(cli *http.Client) {
	a.m6.backupMu.Lock()
	a.m6.webdavHTTP = cli
	a.m6.backupMu.Unlock()
}

// SaveWebDAVSettings 加密密码并持久化 WebDAV 服务器配置（ST-33）。
func (a *App) SaveWebDAVSettings(in WebDAVSettingsInput) error {
	dir := a.DataDir()
	rawURL := strings.TrimSpace(in.URL)
	if rawURL != "" {
		if _, err := backup.NewWebDAVClient(backup.WebDAVConfig{URL: rawURL}, nil); err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "保存 WebDAV 配置", err)
		}
	}
	var encPass string
	if in.Password != "" && dir != "" {
		var err error
		encPass, err = backup.EncryptSecret(dir, in.Password)
		if err != nil {
			return errs.Wrap(errs.KindUnknown, "加密 WebDAV 密码", err)
		}
	}
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.WebDAVURL = rawURL
		cfg.WebDAVUsername = strings.TrimSpace(in.Username)
		if encPass != "" {
			cfg.WebDAVPassword = encPass
		} else if rawURL == "" {
			cfg.WebDAVPassword = ""
		}
		return nil
	})
}

// TestWebDAV 使用给定配置测试 WebDAV 连通性；密码留空时回退本地已存密文（ST-33）。
func (a *App) TestWebDAV(ctx context.Context, in WebDAVSettingsInput) error {
	pass := in.Password
	if pass == "" {
		var err error
		pass, err = backup.DecryptSecret(a.DataDir(), a.loadCurrentVerge().WebDAVPassword)
		if err != nil {
			return errs.Wrap(errs.KindUnknown, "读取 WebDAV 密码", err)
		}
	}
	cli, err := backup.NewWebDAVClient(backup.WebDAVConfig{
		URL: in.URL, Username: in.Username, Password: pass,
	}, a.webdavHTTPClient())
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "测试 WebDAV 连接", err)
	}
	if err := cli.Test(ctx); err != nil {
		return errs.Wrap(errs.KindNetwork, "测试 WebDAV 连接", err)
	}
	return nil
}

// RefreshWebDAVBackups 拉取远端 WebDAV 备份列表并更新快照（ST-33）。
func (a *App) RefreshWebDAVBackups(ctx context.Context) error {
	cli, err := a.newSavedWebDAVClient()
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return err
	}
	a.publishBackupStatus("listing", "", "")
	list, err := cli.List(ctx)
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindNetwork, "拉取 WebDAV 备份列表", err)
	}
	a.publish(func(s *Snapshot) {
		s.Backup.Remote = list
		s.Backup.Busy = ""
		s.Backup.Error = ""
	})
	return nil
}

// BackupToWebDAV 创建一份本地备份并上传至 WebDAV，同时刷新远端列表（ST-33）。
func (a *App) BackupToWebDAV(ctx context.Context) error {
	cli, err := a.newSavedWebDAVClient()
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return err
	}
	entry, err := a.createLocalBackup(false)
	if err != nil {
		return err
	}
	a.publishBackupStatus("uploading", "", "")
	localPath := filepath.Join(backup.BackupsDir(a.DataDir()), entry.Name)
	if err := cli.Upload(ctx, entry.Name, localPath); err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindNetwork, "上传 WebDAV 备份", err)
	}
	_ = a.RefreshWebDAVBackups(ctx)
	a.publishBackupStatus("", "", "已上传至 WebDAV："+entry.Name)
	return nil
}

// RestoreWebDAVBackup 下载指定远端备份到临时文件、校验并恢复本地配置（ST-33）。
func (a *App) RestoreWebDAVBackup(ctx context.Context, name string) error {
	cli, err := a.newSavedWebDAVClient()
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return err
	}
	a.publishBackupStatus("downloading", "", "")
	tmpDir, err := os.MkdirTemp("", "myclash-webdav-restore-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	tmpZip := filepath.Join(tmpDir, filepath.Base(name))
	if err := cli.Download(ctx, name, tmpZip); err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindNetwork, "下载 WebDAV 备份", err)
	}
	return a.restoreFromZip(tmpZip)
}

// DeleteWebDAVBackup 删除指定远端 WebDAV 备份并刷新列表（ST-33）。
func (a *App) DeleteWebDAVBackup(ctx context.Context, name string) error {
	cli, err := a.newSavedWebDAVClient()
	if err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return err
	}
	if err := cli.Delete(ctx, name); err != nil {
		a.publishBackupStatus("", err.Error(), "")
		return errs.Wrap(errs.KindNetwork, "删除 WebDAV 备份", err)
	}
	return a.RefreshWebDAVBackups(ctx)
}

// newSavedWebDAVClient 从 verge.yaml 解密凭据并构造 WebDAV 客户端。
func (a *App) newSavedWebDAVClient() (*backup.WebDAVClient, error) {
	cfg := a.loadCurrentVerge()
	if strings.TrimSpace(cfg.WebDAVURL) == "" {
		return nil, errs.Wrap(errs.KindInvalidConfig, "WebDAV", errors.New("尚未配置 WebDAV 服务器地址"))
	}
	pass, err := backup.DecryptSecret(a.DataDir(), cfg.WebDAVPassword)
	if err != nil {
		return nil, errs.Wrap(errs.KindUnknown, "解密 WebDAV 密码", err)
	}
	cli, err := backup.NewWebDAVClient(backup.WebDAVConfig{
		URL: cfg.WebDAVURL, Username: cfg.WebDAVUsername, Password: pass,
	}, a.webdavHTTPClient())
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "WebDAV", err)
	}
	return cli, nil
}

// webdavHTTPClient 返回注入的测试 HTTP 客户端（生产为 nil 使用默认超时客户端）。
func (a *App) webdavHTTPClient() *http.Client {
	a.m6.backupMu.Lock()
	defer a.m6.backupMu.Unlock()
	return a.m6.webdavHTTP
}

// publishBackupStatus 更新备份视图的在途状态、错误与提示文案。
func (a *App) publishBackupStatus(busy, errMsg, notice string) {
	a.publish(func(s *Snapshot) {
		s.Backup.Busy = busy
		s.Backup.Error = errMsg
		s.Backup.Notice = notice
	})
}
