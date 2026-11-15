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
	a.ImportURLWith(raw, false)
}

// ImportURLNew 强制新建一份订阅，即使 URL 已存在。
func (a *App) ImportURLNew(raw string) {
	a.importWith(raw, false, true)
}

// ImportURLNewWith 强制新建一份订阅；addOnly 为 true 时只加入列表，不切换当前项。
func (a *App) ImportURLNewWith(raw string, addOnly bool) {
	a.importWith(raw, addOnly, true)
}

// ImportURLWith 导入订阅；addOnly 为 true 时只加入列表，不切换当前项。
func (a *App) ImportURLWith(raw string, addOnly bool) {
	a.importWith(raw, addOnly, false)
}

// importWith 是导入的公共实现；forceNew 跳过重复检测。
func (a *App) importWith(raw string, addOnly, forceNew bool) {
	a.mu.RLock()
	im := a.importer
	a.mu.RUnlock()

	if im == nil {
		a.finishImport(profiles.Item{}, errs.Wrap(errs.KindUnknown, "导入订阅", errNoDataDir), addOnly)
		return
	}

	a.publish(func(s *Snapshot) {
		s.Home.Import = ImportState{Busy: true}
	})

	go func() {
		var item profiles.Item
		var err error
		if forceNew {
			item, err = im.ImportURLNewWith(context.Background(), raw, addOnly)
		} else {
			item, err = im.ImportURLWith(context.Background(), raw, addOnly)
		}
		a.finishImport(item, err, addOnly)
	}()
}

// ImportFile 在后台导入本地配置文件。
func (a *App) ImportFile(path string) {
	a.mu.RLock()
	im := a.importer
	a.mu.RUnlock()

	if im == nil {
		a.finishImport(profiles.Item{}, errs.Wrap(errs.KindUnknown, "导入本地配置", errNoDataDir), false)
		return
	}

	a.publish(func(s *Snapshot) {
		s.Home.Import = ImportState{Busy: true}
	})

	go func() {
		item, err := im.ImportFile(context.Background(), path)
		a.finishImport(item, err, false)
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

	// 上次若是被强杀/崩溃，先把残留的系统代理还原，再恢复内核。
	a.adoptLeftoverSysproxy()
	a.startSysproxyWatch()

	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		return
	}
	item, ok := idx.CurrentItem()
	if !ok {
		return
	}

	vm := a.loadProfiles()
	a.publish(func(s *Snapshot) {
		s.Home.Profile = ProfileView{
			HasProfile: true,
			Name:       item.Name,
			UpdatedAt:  time.Unix(item.Updated, 0).Format("2006-01-02 15:04"),
			Usable:     item.Status == profiles.StatusActive,
		}
		s.Profiles = vm
	})
	a.startKernelFor(item)
}

// finishImport 把导入结果写入快照：成功时更新配置卡，失败时只记录错误。
func (a *App) finishImport(item profiles.Item, err error, addOnly bool) {
	if err != nil {
		kind := errs.KindOf(err)
		detail := err.Error()
		a.publish(func(s *Snapshot) {
			s.Home.Import = ImportState{Kind: string(kind), Detail: detail}
		})
		return
	}

	vm := a.loadProfiles()
	a.publish(func(s *Snapshot) {
		if !addOnly {
			s.Home.Profile = ProfileView{
				HasProfile: true,
				Name:       item.Name,
				UpdatedAt:  time.Unix(item.Updated, 0).Format("2006-01-02 15:04"),
				Usable:     item.Status == profiles.StatusActive,
			}
		}
		s.Home.Import = ImportState{Done: true}
		s.Profiles = vm
	})

	if addOnly {
		return
	}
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
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return
	}

	// 端口由 StartKernel 统一决定（可能因占用而回退），这里只传原始正文。
	a.startKernelForItem(item, body)
}

// errNoDataDir 表示应用数据目录尚未初始化。
var errNoDataDir = errorString("数据目录尚未初始化")

// errorString 是最小的 error 实现，避免为一句常量引入额外依赖。
type errorString string

// Error 实现 error 接口。
func (e errorString) Error() string { return string(e) }
