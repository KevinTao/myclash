package app

import (
	"context"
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
}

// errNoDataDir 表示应用数据目录尚未初始化。
var errNoDataDir = errorString("数据目录尚未初始化")

// errorString 是最小的 error 实现，避免为一句常量引入额外依赖。
type errorString string

// Error 实现 error 接口。
func (e errorString) Error() string { return string(e) }
