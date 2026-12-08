package app

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/backup"
	"github.com/myclash/myclash/internal/unlock"
	"github.com/myclash/myclash/internal/updater"
)

// BackupView 是设置页「备份与同步」分组读取的只读视图（ST-32～ST-35）。
type BackupView struct {
	// Local 是按时间倒序排列的本地备份列表。
	Local []backup.Entry
	// Remote 是最近一次拉取的 WebDAV 远端备份列表。
	Remote []backup.Entry
	// Busy 标识当前在途的备份或恢复动作名称；空闲时为空。
	Busy string
	// Error 保存最近一次备份、恢复或 WebDAV 操作的失败原因。
	Error string
	// Notice 保存最近一次成功反馈（如连接测试通过或上传完成）。
	Notice string
}

// UnlockView 是 `/unlock` 站点检测页面读取的只读状态（UL-01～UL-03）。
type UnlockView struct {
	// Items 是内置与自定义站点的检测结果列表。
	Items []unlock.ItemResult
	// CustomSites 保存用户添加的自定义站点定义。
	CustomSites []unlock.CustomSite
	// PinnedIDs 保存已固定到首页「站点连通性」检测的站点 ID 列表。
	PinnedIDs []string
	// Running 报告全量或单项检测是否正在进行。
	Running bool
	// Done 是本轮检测已完成的服务计数。
	Done int
	// Total 是本轮检测总项数。
	Total int
	// LastCheckedAt 是最近一次全部检测完成的 Unix 秒。
	LastCheckedAt int64
}

// IsPinned 报告指定站点 ID 是否已固定到首页站点检测。
func (u UnlockView) IsPinned(id string) bool {
	for _, pinned := range u.PinnedIDs {
		if pinned == id {
			return true
		}
	}
	return false
}

// m6State 归组 M6 备份调度、解锁检测与应用更新的运行态，保持 app.go 行数精简。
type m6State struct {
	backupMu       sync.Mutex
	backupStop     chan struct{}
	backupDebounce *time.Timer
	backupDelay    time.Duration
	webdavHTTP     *http.Client

	unlockMu     sync.Mutex
	unlockCancel context.CancelFunc
	unlockClient *http.Client

	netDiagMu       sync.Mutex
	netDiagCancel   context.CancelFunc
	netDiagClient   *http.Client
	localGeoProbing bool

	updaterMu      sync.Mutex
	updaterBackend updater.Backend
	updaterRelease *updater.Release
	updaterCancel  context.CancelFunc
}

// defaultBackupView 返回首次启动时的空备份视图。
func defaultBackupView() BackupView { return BackupView{} }

// defaultUnlockView 返回包含 12 项 idle 服务的初始站点检测视图。
func defaultUnlockView() UnlockView {
	items := unlock.DefaultItems()
	return UnlockView{
		Items:     items,
		PinnedIDs: []string{"youtube", "netflix"},
		Total:     len(items),
	}
}

// defaultUpdaterState 返回初始空闲态的应用更新视图。
func defaultUpdaterState() updater.State {
	return updater.State{Phase: updater.PhaseIdle}
}
