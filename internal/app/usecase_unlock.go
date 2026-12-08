package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/unlock"
)

// SetUnlockHTTPClient 注入自定义 HTTP 客户端供解锁检测单元测试使用。
func (a *App) SetUnlockHTTPClient(cli *http.Client) {
	a.m6.unlockMu.Lock()
	a.m6.unlockClient = cli
	a.m6.unlockMu.Unlock()
}

// StartUnlockAll 启动全部内置与自定义站点的并发连通检测，并流式推送结果（UL-01、UL-02）。
func (a *App) StartUnlockAll() {
	a.CancelUnlock()
	ctx, cancel := context.WithCancel(context.Background())
	a.m6.unlockMu.Lock()
	a.m6.unlockCancel = cancel
	cli := a.m6.unlockClient
	a.m6.unlockMu.Unlock()

	snap := a.Snapshot()
	customs := slices.Clone(snap.Unlock.CustomSites)
	initItems := unlock.ItemsWithCustom(customs)
	for i := range initItems {
		initItems[i].Status = unlock.StatusChecking
	}
	a.publish(func(s *Snapshot) {
		s.Unlock.Items = initItems
		s.Unlock.Running = true
		s.Unlock.Done = 0
		s.Unlock.Total = len(initItems)
	})

	chk := a.newUnlockChecker(cli, customs)
	go func() {
		defer cancel()
		chk.CheckAll(ctx, func(res unlock.ItemResult) {
			a.publishUnlockItem(res, true)
		})
		a.publish(func(s *Snapshot) {
			s.Unlock.Running = false
			s.Unlock.LastCheckedAt = a.now().Unix()
		})
	}()
}

// StartUnlockItem 仅对指定 ID 的单个站点执行连通检测，保留其余项已有结果（UL-02）。
func (a *App) StartUnlockItem(id string) {
	ctx, cancel := context.WithCancel(context.Background())
	a.m6.unlockMu.Lock()
	cli := a.m6.unlockClient
	a.m6.unlockMu.Unlock()

	customs := slices.Clone(a.Snapshot().Unlock.CustomSites)
	a.publish(func(s *Snapshot) {
		items := append([]unlock.ItemResult(nil), s.Unlock.Items...)
		for i := range items {
			if items[i].ID == id {
				items[i].Status = unlock.StatusChecking
				items[i].Detail = ""
				break
			}
		}
		s.Unlock.Items = items
	})

	chk := a.newUnlockChecker(cli, customs)
	go func() {
		defer cancel()
		res := chk.CheckOne(ctx, id)
		a.publishUnlockItem(res, false)
	}()
}

// AddCustomUnlockSite 添加用户自定义检测站点并持久化到 ui_state.json。
func (a *App) AddCustomUnlockSite(name, rawURL string) (unlock.CustomSite, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return unlock.CustomSite{}, errors.New("站点名称不能为空")
	}
	normalizedURL, err := normalizeCustomSiteURL(rawURL)
	if err != nil {
		return unlock.CustomSite{}, err
	}

	site := unlock.CustomSite{
		ID:   fmt.Sprintf("custom-%d", a.now().UnixNano()),
		Name: name,
		URL:  normalizedURL,
	}

	st, err := a.updateUnlockUIState(func(u *uistate.UnlockState) {
		for existsCustomSiteID(u.CustomSites, site.ID) {
			site.ID += "x"
		}
		u.CustomSites = append(u.CustomSites, uistate.CustomSite{
			ID:   site.ID,
			Name: site.Name,
			URL:  site.URL,
		})
	})
	if err != nil {
		return unlock.CustomSite{}, err
	}
	a.applyUnlockUIState(st)
	return site, nil
}

// RemoveCustomUnlockSite 删除用户自定义站点，并同步移除其首页固定状态。
func (a *App) RemoveCustomUnlockSite(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	st, err := a.updateUnlockUIState(func(u *uistate.UnlockState) {
		u.CustomSites = slices.DeleteFunc(u.CustomSites, func(s uistate.CustomSite) bool {
			return s.ID == id
		})
		u.PinnedIDs = slices.DeleteFunc(u.PinnedIDs, func(pid string) bool {
			return pid == id
		})
	})
	if err != nil {
		return err
	}
	a.applyUnlockUIState(st)
	return nil
}

// ToggleUnlockPin 切换指定站点在首页「站点连通性」中的固定状态。
func (a *App) ToggleUnlockPin(id string) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, errors.New("站点 ID 不能为空")
	}
	var pinned bool
	st, err := a.updateUnlockUIState(func(u *uistate.UnlockState) {
		idx := slices.Index(u.PinnedIDs, id)
		if idx >= 0 {
			u.PinnedIDs = slices.Delete(u.PinnedIDs, idx, idx+1)
			pinned = false
			return
		}
		u.PinnedIDs = append(u.PinnedIDs, id)
		pinned = true
	})
	if err != nil {
		return false, err
	}
	a.applyUnlockUIState(st)
	if pinned && !testing.Testing() {
		a.probePinnedNetDiagSite(id)
	}
	return pinned, nil
}

// CancelUnlock 中止当前在途的站点检测并复位运行态。
func (a *App) CancelUnlock() {
	a.m6.unlockMu.Lock()
	cancel := a.m6.unlockCancel
	a.m6.unlockCancel = nil
	a.m6.unlockMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.publish(func(s *Snapshot) {
		s.Unlock.Running = false
	})
}

// CopyUnlockReport 将当前站点检测结果格式化为可读纯文本并复制到剪贴板（UL-03）。
func (a *App) CopyUnlockReport() (string, error) {
	snap := a.Snapshot()
	report := unlock.FormatReport(snap.Unlock.Items, snap.Run.Mode, a.now())
	if err := a.copyText(report, "复制检测报告"); err != nil {
		return "", err
	}
	return report, nil
}

// newUnlockChecker 按当前生效混合端口构造检测器，确保探测走本机代理。
func (a *App) newUnlockChecker(cli *http.Client, customs []unlock.CustomSite) *unlock.Checker {
	host, port := a.effectiveProxyEndpoint(a.loadCurrentVerge())
	return unlock.NewChecker(unlock.Options{
		ProxyURL:    fmt.Sprintf("http://%s:%d", host, port),
		Client:      cli,
		CustomSites: customs,
	})
}

// publishUnlockItem 在快照中更新单项结果；countDone 为 true 时推进已完成计数。
func (a *App) publishUnlockItem(res unlock.ItemResult, countDone bool) {
	a.publish(func(s *Snapshot) {
		items := append([]unlock.ItemResult(nil), s.Unlock.Items...)
		for i := range items {
			if items[i].ID == res.ID {
				items[i] = res
				break
			}
		}
		s.Unlock.Items = items
		if countDone {
			s.Unlock.Done++
		}
	})
}

// updateUnlockUIState 串行读改写 ui_state.json 的 unlock 段；无数据目录时基于当前快照更新。
func (a *App) updateUnlockUIState(mutate func(*uistate.UnlockState)) (uistate.UnlockState, error) {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	dir := a.DataDir()
	var full uistate.State
	if dir != "" {
		loaded, err := uistate.Load(uistate.Path(dir))
		if err != nil {
			loaded = uistate.Default()
		}
		full = loaded
	} else {
		full = uistate.Default()
		snap := a.Snapshot().Unlock
		full.Unlock.CustomSites = toUIStateCustomSites(snap.CustomSites)
		full.Unlock.PinnedIDs = slices.Clone(snap.PinnedIDs)
	}
	if mutate != nil {
		mutate(&full.Unlock)
	}
	full.Unlock = full.Unlock.Normalize()
	if dir != "" {
		if err := uistate.Save(uistate.Path(dir), full); err != nil {
			return uistate.UnlockState{}, err
		}
	}
	return full.Unlock, nil
}

// applyUnlockUIState 将持久化的自定义站点与首页固定列表同步到 Unlock 与 NetDiag 快照。
func (a *App) applyUnlockUIState(st uistate.UnlockState) {
	customs := fromUIStateCustomSites(st.CustomSites)
	pins := slices.Clone(st.PinnedIDs)

	a.publish(func(s *Snapshot) {
		existing := make(map[string]unlock.ItemResult, len(s.Unlock.Items))
		for _, it := range s.Unlock.Items {
			existing[it.ID] = it
		}
		nextItems := unlock.ItemsWithCustom(customs)
		done := 0
		for i := range nextItems {
			if prev, ok := existing[nextItems[i].ID]; ok {
				prev.Name = nextItems[i].Name
				prev.URL = nextItems[i].URL
				prev.Custom = nextItems[i].Custom
				nextItems[i] = prev
			}
			if nextItems[i].Status != unlock.StatusIdle && nextItems[i].Status != unlock.StatusChecking {
				done++
			}
		}
		s.Unlock.Items = nextItems
		s.Unlock.CustomSites = customs
		s.Unlock.PinnedIDs = pins
		s.Unlock.Total = len(nextItems)
		s.Unlock.Done = done
		s.NetDiag.Sites = buildNetDiagSites(s.NetDiag.Sites, pins, customs)
	})
}

// normalizeCustomSiteURL 清洗并校验自定义站点 URL；缺少协议头时自动补全 https://。
func normalizeCustomSiteURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请输入探测地址")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("请输入有效的 http(s) 地址")
	}
	return u.String(), nil
}

// existsCustomSiteID 检查自定义站点列表中是否已存在指定 ID。
func existsCustomSiteID(sites []uistate.CustomSite, id string) bool {
	for _, s := range sites {
		if s.ID == id {
			return true
		}
	}
	return false
}

// toUIStateCustomSites 将解锁检测层的自定义站点列表转换为界面状态持久化模型。
func toUIStateCustomSites(in []unlock.CustomSite) []uistate.CustomSite {
	if len(in) == 0 {
		return nil
	}
	out := make([]uistate.CustomSite, len(in))
	for i, s := range in {
		out[i] = uistate.CustomSite{ID: s.ID, Name: s.Name, URL: s.URL}
	}
	return out
}

// fromUIStateCustomSites 将持久化模型中的自定义站点列表还原为解锁检测层结构。
func fromUIStateCustomSites(in []uistate.CustomSite) []unlock.CustomSite {
	if len(in) == 0 {
		return nil
	}
	out := make([]unlock.CustomSite, len(in))
	for i, s := range in {
		out[i] = unlock.CustomSite{ID: s.ID, Name: s.Name, URL: s.URL}
	}
	return out
}
