package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// RefreshProfiles 重新读取索引并发布配置页数据。
func (a *App) RefreshProfiles() {
	vm := a.loadProfiles()
	a.publish(func(s *Snapshot) { s.Profiles = vm })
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
	return profileRow(it, idx.Current == it.UID, a.nowTime()), true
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
	if err := im.Activate(uid); err != nil {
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
	body, err := profiles.ReadBody(dir, uid)
	if err != nil {
		a.notify("error", "读取配置正文失败", err.Error(), "retry")
		a.clearBusy(uid)
		return
	}
	if _, err := a.prepareRuntimeConfig(context.Background(), body, a.preferredPort(), item); err != nil {
		a.notify("error", "切换配置失败", err.Error(), "retry")
		a.clearBusy(uid)
		return
	}
	a.clearBusy(uid)
	a.RefreshProfiles()
	a.startKernelForItem(item, body)
}

// DeleteProfiles 删除若干配置；删当前项时自动切相邻项，列表空时停内核。
func (a *App) DeleteProfiles(uids []string) {
	if len(uids) == 0 {
		return
	}
	dir := a.DataDir()
	if dir == "" {
		return
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.notify("error", "读取配置索引失败", err.Error(), "")
		return
	}
	wasCurrent := false
	for _, uid := range uids {
		if uid == idx.Current {
			wasCurrent = true
		}
	}
	removed := idx.RemoveMany(uids)
	if len(removed) == 0 {
		return
	}
	if wasCurrent {
		idx.Current = ""
		if at := indexAfterRemoval(idx, uids); at >= 0 {
			idx.Current = idx.Items[at].UID
		}
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		a.notify("error", "保存配置索引失败", err.Error(), "")
		return
	}
	for _, it := range removed {
		removeProfileFiles(dir, it.UID)
	}
	a.RefreshProfiles()

	if idx.Current != "" {
		if item, ok := idx.CurrentItem(); ok {
			if body, err := profiles.ReadBody(dir, item.UID); err == nil {
				a.startKernelForItem(item, body)
				return
			}
		}
	}
	_ = a.Shutdown()
	a.publish(func(s *Snapshot) {
		s.Home.Profile = ProfileView{}
		s.Runtime = RuntimeVM{}
	})
}

// ReorderProfiles 把 from 处的配置移动到 to（移动后下标）。
func (a *App) ReorderProfiles(from, to int) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return
	}
	if err := idx.Move(from, to); err != nil {
		return
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		a.notify("error", "保存排序失败", err.Error(), "")
		return
	}
	a.RefreshProfiles()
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
	body := []byte("mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n")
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

// indexAfterRemoval 选择删除当前项后的相邻项：优先原下标，否则前一个。
func indexAfterRemoval(idx profiles.Index, removed []string) int {
	drop := make(map[string]bool, len(removed))
	for _, uid := range removed {
		drop[uid] = true
	}
	for i := range idx.Items {
		if !drop[idx.Items[i].UID] {
			return i
		}
	}
	return -1
}

// removeProfileFiles 删除正文、覆写与图标；不存在时忽略。
func removeProfileFiles(dir, uid string) {
	for _, path := range []string{
		profiles.BodyPath(dir, uid),
		profiles.MergePath(dir, uid),
		profiles.ScriptPath(dir, uid),
	} {
		_ = os.Remove(path)
	}
	matches, _ := filepath.Glob(filepath.Join(profiles.IconsDir(dir), uid+".*"))
	for _, path := range matches {
		_ = os.Remove(path)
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

// notify 追加一条非阻塞通知。
func (a *App) notify(kind, title, body, action string) {
	a.publish(func(s *Snapshot) {
		s.Notices = append(s.Notices, Notice{
			ID:   fmt.Sprintf("%d-%d", len(s.Notices), len(title)+len(body)),
			Kind: kind, Title: title, Body: body, Action: action,
		})
	})
}
