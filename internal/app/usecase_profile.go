package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// ImportURL 在后台导入订阅地址，过程与结果都写进 Snapshot。
//
// 它立即返回；界面通过 Snapshot.Home.Import 观察进行中与失败状态。
func (a *App) ImportURL(raw string) {
	a.mu.RLock()
	im := a.importer
	a.mu.RUnlock()

	if im == nil {
		a.finishImport(profiles.Item{}, errs.Wrap(errs.KindUnknown, "导入订阅", errNoDataDir))
		return
	}

	a.publish(func(s *Snapshot) {
		s.Home.Import = ImportState{Busy: true}
	})

	go func() {
		item, err := im.ImportURL(context.Background(), raw)
		a.finishImport(item, err)
	}()
}

// ImportFile 在后台导入本地配置文件。
func (a *App) ImportFile(path string) {
	a.mu.RLock()
	im := a.importer
	a.mu.RUnlock()

	if im == nil {
		a.finishImport(profiles.Item{}, errs.Wrap(errs.KindUnknown, "导入本地配置", errNoDataDir))
		return
	}

	a.publish(func(s *Snapshot) {
		s.Home.Import = ImportState{Busy: true}
	})

	go func() {
		item, err := im.ImportFile(context.Background(), path)
		a.finishImport(item, err)
	}()
}

// Restore 在应用启动时恢复当前配置并启动内核。
//
// 没有配置时什么也不做，界面停在导入引导。
func (a *App) Restore() {
	dir := a.DataDir()
	if dir == "" {
		return
	}

	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		return
	}
	item, ok := idx.CurrentItem()
	if !ok {
		return
	}

	a.publish(func(s *Snapshot) {
		s.Home.Profile = ProfileView{
			HasProfile: true,
			Name:       item.Name,
			UpdatedAt:  time.Unix(item.Updated, 0).Format("2006-01-02 15:04"),
			Usable:     item.Status == profiles.StatusActive,
		}
	})
	a.startKernelFor(item)
}

// finishImport 把导入结果写入快照：成功时更新配置卡，失败时只记录错误。
func (a *App) finishImport(item profiles.Item, err error) {
	if err != nil {
		kind := errs.KindOf(err)
		detail := err.Error()
		a.publish(func(s *Snapshot) {
			s.Home.Import = ImportState{Kind: string(kind), Detail: detail}
		})
		return
	}

	a.publish(func(s *Snapshot) {
		s.Home.Profile = ProfileView{
			HasProfile: true,
			Name:       item.Name,
			UpdatedAt:  time.Unix(item.Updated, 0).Format("2006-01-02 15:04"),
			Usable:     item.Status == profiles.StatusActive,
		}
		s.Home.Import = ImportState{Done: true}
	})

	a.startKernelFor(item)
}

// startKernelFor 读出刚导入的正文，补上运行配置后启动内核。
//
// 内核未注入时静默跳过，界面会停在「内核尚未运行」的空态。
func (a *App) startKernelFor(item profiles.Item) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	body, err := profiles.ReadBody(dir, item.UID)
	if err != nil {
		return
	}

	a.mu.RLock()
	mixedPort := a.mixedPort
	a.mu.RUnlock()
	if mixedPort == 0 {
		mixedPort = DefaultMixedPort
	}

	cfg, err := PrepareRuntimeConfig(body, mixedPort)
	if err != nil {
		a.publish(func(s *Snapshot) {
			s.Run.Phase = PhaseFailed
			s.Run.Failure = string(errs.KindOf(err))
		})
		return
	}
	a.StartKernel(cfg)
}

// errNoDataDir 表示应用数据目录尚未初始化。
var errNoDataDir = errorString("数据目录尚未初始化")

// errorString 是最小的 error 实现，避免为一句常量引入额外依赖。
type errorString string

// Error 实现 error 接口。
func (e errorString) Error() string { return string(e) }
