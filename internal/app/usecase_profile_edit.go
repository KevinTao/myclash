package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/profile"
)

// ProfileEdit 是订阅字段表单提交的全部可编辑字段。
type ProfileEdit struct {
	// Name 与 Desc 是展示名和描述。
	Name, Desc string
	// URL 是订阅地址或本地来源记录。
	URL string
	// Icon 是图标地址或缓存名，可为空。
	Icon string
	// Local 表示该配置是本地配置，不具备远程订阅字段。
	Local bool
	// Option 是获取与更新偏好。
	Option profiles.Option
}

// LoadProfileEdit 读取一份配置的可编辑字段，供表单回填。
func (a *App) LoadProfileEdit(uid string) (ProfileEdit, error) {
	item, err := a.profileItem(uid)
	if err != nil {
		return ProfileEdit{}, err
	}
	return ProfileEdit{
		Name: item.Name, Desc: item.Desc, URL: item.URL, Icon: item.Icon,
		Local:  item.Type != profiles.SourceRemote,
		Option: item.Option,
	}, nil
}

// SaveProfileOption 校验并持久化订阅字段；影响获取的字段变更会立即拉取。
func (a *App) SaveProfileOption(uid string, edit ProfileEdit) error {
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindUnknown, "保存订阅字段", errors.New("数据目录未初始化"))
	}

	a.writeMu.Lock()
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, at := idx.Find(uid)
	if at < 0 {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindInvalidConfig, "保存订阅字段",
			errors.New("找不到要保存的配置"))
	}

	old := item
	item, err = applyProfileEdit(old, edit)
	if err != nil {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindInvalidConfig, "保存订阅字段", err)
	}
	if old.Icon != item.Icon {
		// 图标先落缓存再写索引；下载/校验失败时索引与旧缓存都不动。
		if err := a.syncProfileIcon(dir, item); err != nil {
			a.writeMu.Unlock()
			return err
		}
	}

	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	a.writeMu.Unlock()

	a.RefreshProfiles()
	a.WakeScheduler()
	if item.Type == profiles.SourceRemote && fetchFieldsChanged(old, item) {
		a.startUpdate(uid)
	}
	return nil
}

// fetchFieldsChanged 判断这次保存是否改变了影响订阅获取的字段。
func fetchFieldsChanged(old, item profiles.Item) bool {
	return old.URL != item.URL ||
		old.Option.UserAgent != item.Option.UserAgent ||
		old.Option.Timeout != item.Option.Timeout ||
		old.Option.WithProxy != item.Option.WithProxy ||
		old.Option.SelfProxy != item.Option.SelfProxy ||
		old.Option.IgnoreCert != item.Option.IgnoreCert
}

// applyProfileEdit 把表单值合并进索引项，并清理地址变更后失效的条件请求头。
func applyProfileEdit(old profiles.Item, edit ProfileEdit) (profiles.Item, error) {
	item := old
	item.Name = strings.TrimSpace(edit.Name)
	item.Desc = strings.TrimSpace(edit.Desc)
	item.URL = strings.TrimSpace(edit.URL)
	item.Icon = strings.TrimSpace(edit.Icon)
	item.Option = edit.Option
	if err := item.Validate(); err != nil {
		return profiles.Item{}, err
	}
	if old.URL != item.URL {
		// 地址变了，旧地址的缓存校验头不能带到新地址。
		item.Extra = cloneExtraMap(item.Extra)
		delete(item.Extra, "etag")
		delete(item.Extra, "last_modified")
	}
	return item, nil
}

// syncProfileIcon 把新图标写入缓存；清空图标时删除旧缓存。
//
// 远程图标沿用订阅的代理与证书选项，本地图片直接读取。
func (a *App) syncProfileIcon(dir string, item profiles.Item) error {
	source := strings.TrimSpace(item.Icon)
	if source == "" {
		return profile.RemoveIcon(dir, item.UID)
	}
	var proxyURL *url.URL
	if isHTTPIconSource(source) {
		proxy, err := a.updateProxy(context.Background(), item)
		if err != nil {
			return err
		}
		proxyURL = proxy
	}
	_, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: item.UID, Source: source,
		Timeout:    profile.DefaultIconTimeout,
		Proxy:      proxyURL,
		IgnoreCert: item.Option.IgnoreCert,
	})
	return err
}

// isHTTPIconSource 判断图标地址是否是 http(s) URL。
func isHTTPIconSource(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// cloneExtraMap 复制 Extra，避免改写索引里的共享 map。
func cloneExtraMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// LoadProfileEditor 读取正文与只读状态，供界面初始化编辑器缓冲。
func (a *App) LoadProfileEditor(uid string) (EditorVM, error) {
	dir := a.DataDir()
	if dir == "" {
		return EditorVM{}, errs.Wrap(errs.KindUnknown, "打开编辑器", errors.New("数据目录未初始化"))
	}
	item, err := a.profileItem(uid)
	if err != nil {
		return EditorVM{}, err
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		return EditorVM{}, errs.Wrap(errs.KindInvalidConfig, "读取配置正文", err)
	}
	return EditorVM{
		Open: true, UID: item.UID, Title: item.Name, Text: string(body),
		ReadOnly: item.Type == profiles.SourceRemote && !item.Editable,
		Editable: item.Editable,
	}, nil
}

// SaveProfileBody 校验并保存配置正文，成功后让当前项立即生效。
//
// 顺序固定为「管道校验 → 内核应用 → 写正文 → 写索引」：任一步失败都不
// 落盘，避免内核收到半成品或正文与运行配置不一致。
func (a *App) SaveProfileBody(uid, text string) (retErr error) {
	defer func() {
		if retErr != nil {
			a.notify("error", "保存配置失败", logger.Sanitize(retErr.Error()), "")
		}
	}()
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindUnknown, "保存配置正文", errors.New("数据目录未初始化"))
	}
	if strings.TrimSpace(text) == "" {
		return errs.Wrap(errs.KindInvalidConfig, "保存配置正文", errors.New("配置内容不能为空"))
	}
	a.kernelMu.Lock()
	defer a.kernelMu.Unlock()
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	_, at := idx.Find(uid)
	if at < 0 {
		return errs.Wrap(errs.KindInvalidConfig, "保存配置正文", errors.New("找不到要保存的配置"))
	}
	if err := a.saveProfileBodyLocked(dir, idx, at, []byte(text)); err != nil {
		return err
	}
	return nil
}

// saveProfileBodyLocked 在调用方持有内核锁和写锁时，按同一套订阅编辑规则校验、应用并保存正文。
func (a *App) saveProfileBodyLocked(dir string, idx profiles.Index, at int, body []byte) error {
	item := idx.Items[at]
	if item.Type == profiles.SourceRemote && !item.Editable {
		return errs.Wrap(errs.KindConflict, "保存配置正文",
			errors.New("远程订阅默认只读，请先解锁编辑"))
	}

	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()
	out, err := a.prepareRuntimeConfig(ctx, body, a.preferredPort(), item)
	if err != nil {
		slog.Warn("保存配置校验失败", "uid", item.UID, "err", logger.Sanitize(err.Error()))
		return err
	}
	if err := a.applyEditedBody(ctx, item, idx.Current == item.UID, out); err != nil {
		slog.Error("应用编辑配置失败", "uid", item.UID, "err", logger.Sanitize(err.Error()))
		return err
	}
	if err := profiles.WriteItemBody(dir, item, body); err != nil {
		return errs.Wrap(errs.KindUnknown, "写入配置正文", err)
	}
	// 保存成功即恢复自动更新：解锁期间暂停，保存或重新锁定后恢复。
	item.Editable = false
	markRemoteModified(&item)
	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	a.RefreshProfiles()
	a.WakeScheduler()
	slog.Info("保存配置正文", "uid", item.UID, "name", item.Name)
	return nil
}

// markRemoteModified 为已编辑保存的远程订阅写入本地修改标记。
func markRemoteModified(item *profiles.Item) {
	if item.Type != profiles.SourceRemote {
		return
	}
	item.Extra = cloneExtraMap(item.Extra)
	if item.Extra == nil {
		item.Extra = map[string]string{}
	}
	item.Extra["local_modified"] = "1"
}

// savedBodyNotice 构造保存配置正文后的非阻塞提示正文。
func savedBodyNotice(item profiles.Item) string {
	body := item.Name + " 已通过校验并生效。"
	if item.Type == profiles.SourceRemote {
		return body + "下次订阅更新会覆盖这些修改。"
	}
	return body
}

// applyEditedBody 在当前项保存成功时下发配置；非当前项只落盘正文。
func (a *App) applyEditedBody(
	ctx context.Context, item profiles.Item, current bool, out enhance.Output,
) error {
	if !current {
		return nil
	}
	eng, cli := a.kernelDeps()
	if eng != nil {
		return a.applyRuntimeConfig(ctx, eng, cli, item, out)
	}
	// 内核尚未启动时仍落盘运行配置，供「运行时配置」查看与排障。
	if err := a.writeRuntimeConfig(out.YAML); err != nil {
		return errs.Wrap(errs.KindUnknown, "写入运行时配置", err)
	}
	a.publishRuntime(item.UID, out)
	return nil
}

// applyRuntimeConfig 把已校验的配置下发给内核并发布运行状态。
func (a *App) applyRuntimeConfig(
	ctx context.Context,
	eng kernelEngine,
	cli kernelClient,
	item profiles.Item,
	out enhance.Output,
) error {
	if err := eng.Start(ctx, out.YAML); err != nil {
		return err
	}
	if err := a.writeRuntimeConfig(out.YAML); err != nil {
		return errs.Wrap(errs.KindUnknown, "写入运行时配置", err)
	}
	a.publishAppliedRuntime(ctx, eng, cli, item, out)
	return nil
}

// publishAppliedRuntime 在配置已下发并落盘后回放当前订阅的选择，更新界面与采样。
func (a *App) publishAppliedRuntime(ctx context.Context, eng kernelEngine, cli kernelClient,
	item profiles.Item, out enhance.Output,
) {
	a.publishRuntime(item.UID, out)
	runtime := a.currentProxyRuntime()

	if cli != nil {
		if proxies, err := cli.Proxies(ctx); err != nil {
			a.failRun(errs.KindOf(err), err.Error())
		} else {
			replaySelectedMap(cli, item.Selected)
			if refreshed, ok := a.refreshAfterReplay(cli); ok {
				proxies = refreshed
			}
			follow := restoreFollowProxy(ctx, cli, runtime, item.FollowProxy, proxies)
			a.publishReady(ctx, cli, proxies, follow)
			a.notifyUnboundFollowProxy(runtime, follow)
			a.startTraffic(cli)
		}
	}
	a.syncMode(eng)
}

// ValidateProfileBody 返回正文的诊断；空表示可被管道与内核接受。
func (a *App) ValidateProfileBody(uid, text string) []Diagnostic {
	if strings.TrimSpace(text) == "" {
		return []Diagnostic{{Line: 1, Column: 1, Message: "配置内容不能为空"}}
	}
	item, err := a.profileItem(uid)
	if err != nil {
		return diagnosticsOf(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()
	if _, err := a.prepareRuntimeConfig(ctx, []byte(text), a.preferredPort(), item); err != nil {
		return diagnosticsOf(err)
	}
	return nil
}

// FormatProfileBody 用 yaml.Node 往返格式化正文，保留注释与键序。
func (a *App) FormatProfileBody(text string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return "", errs.Wrap(errs.KindInvalidConfig, "格式化配置", err)
	}
	root := &doc
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			return "", errs.Wrap(errs.KindInvalidConfig, "格式化配置", errors.New("配置为空"))
		}
		root = doc.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return "", errs.Wrap(errs.KindInvalidConfig, "格式化配置", errors.New("顶层必须是映射"))
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return "", errs.Wrap(errs.KindInvalidConfig, "格式化配置", err)
	}
	if err := enc.Close(); err != nil {
		return "", errs.Wrap(errs.KindInvalidConfig, "格式化配置", err)
	}
	return buf.String(), nil
}

// SetProfileEditable 解锁或重新锁定远程订阅；解锁期间自动更新暂停。
func (a *App) SetProfileEditable(uid string, editable bool) error {
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindUnknown, "设置编辑状态", errors.New("数据目录未初始化"))
	}

	a.kernelMu.Lock()
	defer a.kernelMu.Unlock()
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, at := idx.Find(uid)
	if at < 0 {
		return errs.Wrap(errs.KindInvalidConfig, "设置编辑状态", errors.New("找不到要修改的配置"))
	}
	if item.Type != profiles.SourceRemote {
		return errs.Wrap(errs.KindInvalidConfig, "设置编辑状态",
			errors.New("本地配置始终可编辑，不使用解锁状态"))
	}
	if item.Editable == editable {
		return nil
	}
	item.Editable = editable
	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}

	a.RefreshProfiles()
	a.WakeScheduler()
	if editable {
		a.notify("warning", "编辑已解锁", "该订阅的自动更新已暂停，保存或重新锁定后恢复。", "")
	} else {
		a.notify("success", "自动更新已恢复", "下次更新会覆盖已保存的修改。", "")
	}
	return nil
}

// diagnosticsOf 把错误映射为带行号与列号的诊断。
func diagnosticsOf(err error) []Diagnostic {
	if err == nil {
		return nil
	}
	line, column := errorPosition(err)
	return []Diagnostic{{Line: line, Column: column, Message: err.Error()}}
}

// diagnosticPattern 从错误文本里取行号与列号。
var diagnosticPattern = regexp.MustCompile(`line (\d+)(?:, column (\d+))?`)

// errorPosition 返回错误位置；未知时返回 0。
func errorPosition(err error) (line, column int) {
	var pe *enhance.Error
	if errors.As(err, &pe) && pe.Line > 0 {
		return pe.Line, 0
	}
	m := diagnosticPattern.FindStringSubmatch(err.Error())
	if len(m) == 0 {
		return 0, 0
	}
	line, _ = strconv.Atoi(m[1])
	if len(m) > 2 && m[2] != "" {
		column, _ = strconv.Atoi(m[2])
	}
	if line == 0 {
		line = 1
	}
	return line, column
}
