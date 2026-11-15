package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

// OpenProfileHome 用系统浏览器打开订阅主页；没有主页或不是 http(s) 时拒绝。
func (a *App) OpenProfileHome(uid string) error {
	item, err := a.profileItem(uid)
	if err != nil {
		return err
	}
	home := strings.TrimSpace(item.Home)
	if home == "" {
		return errs.Wrap(errs.KindInvalidConfig, "打开订阅主页",
			errors.New("这份配置没有订阅主页"))
	}
	u, err := url.Parse(home)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errs.Wrap(errs.KindInvalidConfig, "打开订阅主页",
			fmt.Errorf("主页地址不是有效的 http(s) URL：%q", home))
	}
	if a.openExternal == nil {
		return errs.Wrap(errs.KindUnsupported, "打开订阅主页",
			errors.New("当前平台不支持打开外部链接"))
	}
	if err := a.openExternal(home); err != nil {
		wrapped := errs.Wrap(errs.KindUnknown, "打开订阅主页", err)
		a.notify("error", "打开订阅主页失败", wrapped.Error(), "")
		return wrapped
	}
	return nil
}

// RefreshProfiles 重新读取索引并同步配置页列表与首页配置卡片。
func (a *App) RefreshProfiles() {
	if a.DataDir() == "" {
		return
	}
	vm, card := a.loadProfilesAndCard()
	a.publish(func(s *Snapshot) {
		s.Profiles = vm
		s.Home.Profile = card
	})
}

// FindProfileByURL 按 URL 查找已有配置，供导入时判断是否重复。
func (a *App) FindProfileByURL(raw string) (ProfileRow, bool) {
	dir := a.DataDir()
	if dir == "" {
		return ProfileRow{}, false
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return ProfileRow{}, false
	}
	it, at := idx.FindByURL(raw)
	if at < 0 {
		return ProfileRow{}, false
	}
	row := profileRow(it, idx.Current == it.UID, a.nowTime())
	row.Icon, row.IconHash = profileIcon(dir, it.UID)
	return row, true
}

// ActivateProfile 切换当前生效项并热重载内核。
func (a *App) ActivateProfile(uid string) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	a.publish(func(s *Snapshot) {
		if s.Profiles.Busy == nil {
			s.Profiles.Busy = map[string]string{}
		}
		s.Profiles.Busy[uid] = "activate"
	})

	im := NewImporter(dir)
	im.writeMu = &a.writeMu
	if err := im.Activate(uid); err != nil {
		slog.Warn("切换生效配置失败", "uid", uid, "err", logger.Sanitize(err.Error()))
		a.notify("error", "切换配置失败", err.Error(), "retry")
		a.clearBusy(uid)
		return
	}
	item, err := a.profileItem(uid)
	if err != nil {
		a.notify("error", "读取配置失败", err.Error(), "retry")
		a.clearBusy(uid)
		return
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		a.notify("error", "读取配置正文失败", err.Error(), "retry")
		a.clearBusy(uid)
		return
	}
	if _, err := a.prepareRuntimeConfig(
		context.Background(), body, a.preferredPort(), item,
	); err != nil {
		a.notify("error", "切换配置失败", err.Error(), "retry")
		a.clearBusy(uid)
		return
	}
	a.clearBusy(uid)
	a.RefreshProfiles()
	slog.Info("切换生效配置", "uid", uid, "name", item.Name)
	a.startKernelForItem(item, body)
	a.maybeAutoCloseConnections("profile:" + uid)
}

// ProfileDeleteSummary 返回选中项在索引中的数量，以及是否包含当前生效项。
//
// 视图用它决定删除确认的标题与说明；不存在的 uid 不计入数量。
func (a *App) ProfileDeleteSummary(uids []string) (count int, includesCurrent bool) {
	dir := a.DataDir()
	if dir == "" || len(uids) == 0 {
		return 0, false
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return 0, false
	}
	drop := make(map[string]bool, len(uids))
	for _, uid := range uids {
		drop[uid] = true
	}
	for _, it := range idx.Items {
		if drop[it.UID] {
			count++
		}
	}
	return count, drop[idx.Current]
}

// DeleteProfiles 删除若干配置；删当前项时自动切相邻项，列表空时停内核。
//
// 删除是事务性的：先备份将被删除的文件，任何一步失败都整体回滚，
// 索引最后写，保证它不会指向已删除的正文。
func (a *App) DeleteProfiles(uids []string) error {
	if len(uids) == 0 {
		return nil
	}
	dir := a.DataDir()
	if dir == "" {
		return errNoDataDir
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.notify("error", "读取配置索引失败", err.Error(), "")
		return err
	}
	// 复制一份原始顺序，供回退计算使用；RemoveMany 会改写底层数组。
	original := append([]profiles.Item(nil), idx.Items...)
	current := idx.Current
	dropCurrent := false
	for _, uid := range uids {
		if uid == current {
			dropCurrent = true
		}
	}
	removed := idx.RemoveMany(uids)
	if len(removed) == 0 {
		return nil
	}
	if dropCurrent {
		if at := deletionFallback(original, uids, current, len(idx.Items)); at >= 0 {
			idx.Current = idx.Items[at].UID
		} else {
			idx.Current = ""
		}
	}

	if err := a.removeProfileData(dir, removed, idx); err != nil {
		return err
	}
	a.RefreshProfiles()
	a.applyCurrentAfterDelete(dir, idx)
	return nil
}

// removeProfileData 备份并删除被删配置的文件，最后写索引；任一步失败回滚文件。
func (a *App) removeProfileData(dir string, removed []profiles.Item, idx profiles.Index) error {
	paths := make([]string, 0, len(removed)*4)
	for _, it := range removed {
		paths = append(paths, profileFilePathsForItem(dir, it)...)
	}
	backups, err := snapshotFiles(paths)
	if err != nil {
		a.notify("error", "删除配置失败", err.Error(), "")
		return err
	}
	if err := removeFiles(paths); err != nil {
		restoreFiles(backups)
		a.notify("error", "删除配置失败", err.Error(), "")
		return err
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		restoreFiles(backups)
		a.notify("error", "保存配置索引失败", err.Error(), "")
		return err
	}
	return nil
}

// applyCurrentAfterDelete 启动剩余的当前项；没有可用正文时停内核并复位界面。
func (a *App) applyCurrentAfterDelete(dir string, idx profiles.Index) {
	if idx.Current != "" {
		if item, ok := idx.CurrentItem(); ok {
			if body, err := profiles.ReadItemBody(dir, item); err == nil {
				a.startKernelForItem(item, body)
				return
			}
		}
	}
	a.stopRuntime()
	a.publish(func(s *Snapshot) {
		s.Home.Profile = ProfileView{}
		s.Runtime = RuntimeVM{}
		s.Proxies = ProxiesView{}
		a.applyGroups(s, nil)
		s.Run.Nodes = 0
		s.Run.Failure = ""
		s.Run.FailureDetail = ""
	})
}

// deletionFallback 返回删除后应接替当前项的下标：优先原下标处（即原顺序的
// 下一条），没有下一条时取上一条；没有剩余项时返回 -1。
func deletionFallback(original []profiles.Item, removed []string, current string, kept int) int {
	drop := make(map[string]bool, len(removed))
	for _, uid := range removed {
		drop[uid] = true
	}
	at := -1
	before := 0
	for i, it := range original {
		if it.UID == current {
			at = i - before
			break
		}
		if drop[it.UID] {
			before++
		}
	}
	if at < 0 {
		return -1
	}
	if at >= kept {
		at = kept - 1
	}
	return at
}

// ReorderProfiles 把 from 处的配置移动到 to（移动后下标）。
func (a *App) ReorderProfiles(from, to int) error {
	return a.reorder(func(idx *profiles.Index) error { return idx.Move(from, to) })
}

// ReorderProfilesMany 把 rows 指定的配置按原顺序整体移动到 to 之前；
// to 为移动前的下标，len(Items) 表示末尾。
func (a *App) ReorderProfilesMany(rows []int, to int) error {
	return a.reorder(func(idx *profiles.Index) error { return idx.MoveMany(rows, to) })
}

// reorder 在写锁内重排索引并持久化。
func (a *App) reorder(move func(*profiles.Index) error) error {
	dir := a.DataDir()
	if dir == "" {
		return errNoDataDir
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.notify("error", "读取配置索引失败", err.Error(), "")
		return err
	}
	if err := move(&idx); err != nil {
		return err
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		a.notify("error", "保存排序失败", err.Error(), "")
		return err
	}
	a.RefreshProfiles()
	return nil
}

// CreateLocalProfile 新建一份带最小内容的本机配置并使其生效。
func (a *App) CreateLocalProfile(name string) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "本地配置"
	}
	uid, err := newUID()
	if err != nil {
		a.notify("error", "创建配置失败", err.Error(), "")
		return
	}
	body := []byte("mixed-port: 7897\nmode: rule\nproxies: []\n" +
		"proxy-groups: []\nrules:\n  - MATCH,DIRECT\n")
	item := profiles.Item{
		UID: uid, Name: name, Type: profiles.SourceLocal, URL: name,
		File: uid + ".yaml", Status: profiles.StatusActive,
	}
	item.Normalize()

	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	if err := profiles.WriteBody(dir, uid, body); err != nil {
		a.notify("error", "写入配置失败", err.Error(), "")
		return
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.notify("error", "读取索引失败", err.Error(), "")
		return
	}
	idx.Upsert(item)
	idx.Current = uid
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		a.notify("error", "保存索引失败", err.Error(), "")
		return
	}
	a.RefreshProfiles()
	a.startKernelForItem(item, body)
}

// profileItem 按 uid 读取索引项。
func (a *App) profileItem(uid string) (profiles.Item, error) {
	dir := a.DataDir()
	if dir == "" {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "读取配置", errors.New("数据目录未初始化"))
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return profiles.Item{}, err
	}
	it, at := idx.Find(uid)
	if at < 0 {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取配置", fmt.Errorf("找不到 %s", uid))
	}
	return it, nil
}

// profileFilePathsForItem 返回配置项的正文、配置级覆写与全部图标缓存路径。
func profileFilePathsForItem(dir string, it profiles.Item) []string {
	matches, _ := filepath.Glob(profiles.IconPath(dir, it.UID, ".*"))
	paths := make([]string, 0, 4+len(matches))
	bodyPath := profiles.BodyPath(dir, it.UID)
	itemBodyPath := profiles.ItemBodyPath(dir, it)
	paths = append(paths, bodyPath)
	if itemBodyPath != bodyPath {
		paths = append(paths, itemBodyPath)
	}
	paths = append(paths,
		profiles.MergePath(dir, it.UID),
		profiles.ScriptPath(dir, it.UID),
	)
	return append(paths, matches...)
}

// fileBackup 是被删除文件的内容，用于失败回滚。
type fileBackup struct {
	path string
	data []byte
}

// snapshotFiles 读取普通文件的内容；不存在或不是普通文件时跳过。
func snapshotFiles(paths []string) ([]fileBackup, error) {
	out := make([]fileBackup, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return out, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path) //nolint:gosec // 路径由应用数据目录拼出
		if err != nil {
			return out, err
		}
		out = append(out, fileBackup{path: path, data: data})
	}
	return out, nil
}

// removeFiles 逐个删除文件，不存在视为成功；遇到其它错误立即返回。
func removeFiles(paths []string) error {
	for _, path := range paths {
		err := os.Remove(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return err
	}
	return nil
}

// restoreFiles 尽力把备份内容写回；回滚失败没有进一步补救手段。
func restoreFiles(backups []fileBackup) {
	for _, b := range backups {
		_ = store.WriteFileAtomic(b.path, b.data, 0o600)
	}
}

// clearBusy 清除某 uid 的忙碌标记。
func (a *App) clearBusy(uid string) {
	a.mu.Lock()
	delete(a.busy, uid)
	a.mu.Unlock()
	a.publish(func(s *Snapshot) {
		if s.Profiles.Busy != nil {
			delete(s.Profiles.Busy, uid)
		}
	})
}

// maxNotices 是待展示通知队列的最大容量，超出时丢弃最早的通知。
const maxNotices = 8

// DismissNotice 从通知队列里移除指定 id 的通知。
func (a *App) DismissNotice(id string) {
	if id == "" {
		return
	}
	a.publish(func(s *Snapshot) {
		kept := make([]Notice, 0, len(s.Notices))
		for _, n := range s.Notices {
			if n.ID != id {
				kept = append(kept, n)
			}
		}
		s.Notices = kept
	})
}

// notify 追加一条非阻塞通知。
func (a *App) notify(kind, title, body, action string) {
	a.publish(func(s *Snapshot) {
		a.noticeSeq++
		s.Notices = append(s.Notices, Notice{
			ID:     fmt.Sprintf("notice-%d", a.noticeSeq),
			Kind:   kind,
			Title:  title,
			Body:   body,
			Action: action,
		})
		if len(s.Notices) > maxNotices {
			s.Notices = append([]Notice(nil), s.Notices[len(s.Notices)-maxNotices:]...)
		}
	})
}
