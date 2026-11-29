package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/profile"
)

const (
	// usagePlaceholder 是订阅未提供用量/到期信息时的展示占位。
	usagePlaceholder = "—"
	// expireWarnWindow 是「即将到期」的提醒窗口。
	expireWarnWindow = 72 * time.Hour
	// expireNoticeWindow 是同一到期时间重复提醒的最短间隔。
	expireNoticeWindow = 24 * time.Hour
)

// ProfileRow 是配置页的一行展示数据。
type ProfileRow struct {
	// UID 是稳定标识，同时用于列表 Key。
	UID string
	// Name 与 Desc 是展示名与描述。
	Name, Desc string
	// Type 是 remote 或 local。
	Type string
	// URL 是订阅地址或本地来源路径。
	URL string
	// Status 是 active/failed 等状态。
	Status string
	// UpdatedAt 是最近成功更新的展示时间；空表示从未成功。
	UpdatedAt string
	// NextUpdate 是下次自动更新的展示时间；空表示不参与。
	NextUpdate string
	// LastError 是最近失败原因；空表示没有错误。
	LastError string
	// Icon 是图标的原始字节；nil 表示没有图标。
	Icon []byte
	// IconHash 是图标内容的 sha256，供界面按 uid+hash 复用解码结果。
	IconHash string
	// Home 是订阅主页；空表示没有。
	Home string
	// Usage 是订阅用量与到期信息。
	Usage ProfileUsage
	// IsCurrent 表示是否为当前生效项。
	IsCurrent bool
	// Editable 表示远程配置已解锁编辑。
	Editable bool
	// AutoUpdatePaused 表示因解锁编辑而暂停自动更新。
	AutoUpdatePaused bool
	// Updating 表示该配置正在更新。
	Updating bool
}

// ProfileUsage 是订阅用量与到期的展示文本。
type ProfileUsage struct {
	// Used 与 Total 是已用/总量；缺失时为占位符。
	Used, Total string
	// Remaining 是剩余流量文本；缺失时为空。
	Remaining string
	// Expire 是到期时间；缺失时为占位符。
	Expire string
	// Fraction 是已用流量占总额度的比例（0..1）；无总额度时为 0。
	Fraction float64
	// HasQuota 表示是否同时具备已用与总额度，可用于绘制进度条。
	HasQuota bool
	// Has 表示至少有一项可用。
	Has bool
	// Expired 表示订阅已超过到期时间。
	Expired bool
	// ExpiringSoon 表示将在 3 天内到期。
	ExpiringSoon bool
	// DaysLeft 是距到期的天数（向上取整）。
	DaysLeft int
	// ResetDays 是距下次流量重置的天数；0 表示未知。
	ResetDays int
}

// ProfilesVM 是配置页的展示数据。
type ProfilesVM struct {
	// Rows 是按索引顺序排列的配置。
	Rows []ProfileRow
	// Current 是当前生效的 uid。
	Current string
	// Busy 记录各 uid 正在进行的操作（update/activate/delete）。
	Busy map[string]string
	// EmptyKind 是空态分类：none/failed/core。
	EmptyKind string
}

// Notice 是一条非阻塞通知。
type Notice struct {
	// ID 是去重键。
	ID string
	// Kind 取 success/error/warning。
	Kind string
	// Title 与 Body 是文案。
	Title, Body string
	// Action 是可执行动作：retry/open-profiles/open-runtime。
	Action string
	// CreatedAt 是创建时间（Unix 秒）。
	CreatedAt int64
}

// EditorVM 是 YAML 编辑器的展示数据；文本缓冲由 Shell 持有。
type EditorVM struct {
	// Open 表示编辑器是否打开。
	Open bool
	// UID 与 Title 是正在编辑的配置。
	UID, Title string
	// Text 是打开时的正文；只在首次打开时复制进 Shell 的缓冲。
	Text string
	// ReadOnly 表示当前是否只读。
	ReadOnly bool
	// Editable 表示远程配置已解锁。
	Editable bool
	// Dirty 表示有未保存修改。
	Dirty bool
	// Diagnostics 是保存失败时的诊断。
	Diagnostics []Diagnostic
	// Busy 表示保存或格式化正在进行。
	Busy bool
	// Error 是最近一次保存失败的可读原因。
	Error string
}

// Diagnostic 是一条配置诊断。
type Diagnostic struct {
	// Line 与 Column 从 1 开始；0 表示未知。
	Line, Column int
	// Message 是可读原因。
	Message string
}

// OverridesVM 是覆写对话框的数据。
type OverridesVM struct {
	// Scope 取 global 或 profile。
	Scope string
	// UID 是配置级覆写的目标；全局为空。
	UID string
	// Merge 与 Script 是内容。
	Merge, Script string
	// MergeEnabled 与 ScriptEnabled 是启用状态。
	MergeEnabled, ScriptEnabled bool
}

// RuntimeVM 是运行时配置的展示数据。
type RuntimeVM struct {
	// Available 表示已经生成过运行配置。
	Available bool
	// Text 是最终 YAML。
	Text string
	// Hash 是 sha256 摘要。
	Hash string
	// GeneratedAt 是生成时间（Unix 秒）。
	GeneratedAt int64
	// Discarded 是被回填覆盖的字段路径。
	Discarded []string
}

// loadProfiles 从索引构造配置页数据；失败返回空列表而不是崩溃。
func (a *App) loadProfiles() ProfilesVM {
	vm, _ := a.loadProfilesAndCard()
	return vm
}

// loadProfilesAndCard 同时构造配置页列表与首页当前配置卡片。
func (a *App) loadProfilesAndCard() (ProfilesVM, ProfileView) {
	dir := a.DataDir()
	if dir == "" {
		return ProfilesVM{EmptyKind: "none"}, ProfileView{}
	}
	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		return ProfilesVM{EmptyKind: "failed"}, ProfileView{}
	}
	busy := a.busyOps()
	vm := ProfilesVM{Current: idx.Current, Busy: busy}
	now := a.nowTime()
	for _, it := range idx.Items {
		row := profileRow(it, idx.Current == it.UID, now)
		row.Icon, row.IconHash = profileIcon(dir, it.UID)
		row.Updating = busy[it.UID] == "update"
		vm.Rows = append(vm.Rows, row)
		if it.Type == profiles.SourceRemote {
			a.notifyExpiring(it, now)
		}
	}
	if len(vm.Rows) == 0 {
		vm.EmptyKind = "none"
	}
	return vm, profileCardOf(dir, idx, now)
}

// profileCardOf 根据索引的 CurrentItem 构造首页当前配置卡片。
func profileCardOf(dir string, idx profiles.Index, now time.Time) ProfileView {
	cur, ok := idx.CurrentItem()
	if !ok {
		return ProfileView{}
	}
	return profileViewOf(dir, cur, now)
}

// profileViewOf 把单个配置项转成首页当前配置卡片，附带流量与到期信息。
func profileViewOf(dir string, cur profiles.Item, now time.Time) ProfileView {
	updatedAt := ""
	if cur.Updated > 0 {
		updatedAt = time.Unix(cur.Updated, 0).Format("2006-01-02 15:04")
	}
	usage := mergeUsageFallback(dir, cur, usageOf(cur, now), now)
	return ProfileView{
		HasProfile: true,
		Name:       cur.Name,
		UpdatedAt:  updatedAt,
		Usable:     cur.Status == profiles.StatusActive,
		Reason:     cur.LastError,
		Usage:      usage,
	}
}

// profileRow 把配置项转成展示行。
func profileRow(it profiles.Item, current bool, now time.Time) ProfileRow {
	row := ProfileRow{
		UID:       it.UID,
		Name:      it.Name,
		Desc:      it.Desc,
		Type:      string(it.Type),
		URL:       it.URL,
		Status:    string(it.Status),
		LastError: it.LastError,
		Home:      it.Home,
		IsCurrent: current,
		Editable:  it.Editable,
		Icon:      nil,
		Usage:     usageOf(it, now),
	}
	if it.Updated > 0 {
		row.UpdatedAt = time.Unix(it.Updated, 0).Format("2006-01-02 15:04")
	}
	row.AutoUpdatePaused, row.NextUpdate = updateSchedule(it, now)
	return row
}

// updateSchedule 返回自动更新是否暂停与下次更新文案。
func updateSchedule(it profiles.Item, now time.Time) (paused bool, text string) {
	if it.Type != profiles.SourceRemote || !it.Option.AutoUpdateEnabled() {
		return false, ""
	}
	if it.Editable {
		return true, "更新已暂停"
	}
	if it.Updated <= 0 {
		return false, "尚未更新"
	}
	next := time.Unix(it.Updated, 0).Add(time.Duration(it.Option.UpdateInterval) * time.Minute)
	if next.Before(now) {
		return false, "即将更新"
	}
	return false, next.Format("2006-01-02 15:04")
}

// usageOf 把 extra 里的 userinfo 转成展示文本；缺失字段显示占位符。
func usageOf(it profiles.Item, now time.Time) ProfileUsage {
	u := ProfileUsage{
		Used:   usagePlaceholder,
		Total:  usagePlaceholder,
		Expire: usagePlaceholder,
	}
	if it.Extra == nil {
		return u
	}
	up, hasUp := it.Extra["upload"]
	down, hasDown := it.Extra["download"]
	var usedBytes int64
	if hasUp && hasDown {
		usedBytes = max(parseInt(up)+parseInt(down), 0)
		u.Used = humanBytes(usedBytes)
		u.Has = true
	}
	if total, ok := it.Extra["total"]; ok && total != "0" {
		if totalBytes := parseInt(total); totalBytes > 0 {
			u.Total = humanBytes(totalBytes)
			u.Has = true
			if hasUp && hasDown {
				u.Remaining = humanBytes(max(totalBytes-usedBytes, 0))
				u.Fraction = max(0, min(1, float64(usedBytes)/float64(totalBytes)))
				u.HasQuota = true
			}
		}
	}
	if exp, ok := it.Extra["expire"]; ok {
		if ts := parseInt(exp); ts > 0 {
			applyExpireTime(&u, time.Unix(ts, 0), now)
		}
	}
	return u
}

// applyExpireTime 把到期时间写入 ProfileUsage，并计算是否过期或即将到期。
func applyExpireTime(u *ProfileUsage, expireAt, now time.Time) {
	u.Expire = expireAt.Format("2006-01-02")
	u.Has = true
	remaining := expireAt.Sub(now)
	if remaining <= 0 {
		u.Expired = true
		return
	}
	if remaining <= expireWarnWindow {
		u.ExpiringSoon = true
		u.DaysLeft = int((remaining + 24*time.Hour - 1) / (24 * time.Hour))
	}
}

// notifyExpiring 在订阅到期前 3 天提示一次，同一到期时间一天内不重复。
func (a *App) notifyExpiring(it profiles.Item, now time.Time) {
	exp := parseInt(it.Extra["expire"])
	if exp <= 0 {
		return
	}
	expireAt := time.Unix(exp, 0)
	remaining := expireAt.Sub(now)
	if remaining <= 0 || remaining > expireWarnWindow {
		return
	}
	key := it.UID + "|" + strconv.FormatInt(exp, 10)
	a.expireMu.Lock()
	if a.expireSeen == nil {
		a.expireSeen = map[string]int64{}
	}
	if at, ok := a.expireSeen[key]; ok && now.Sub(time.Unix(at, 0)) < expireNoticeWindow {
		a.expireMu.Unlock()
		return
	}
	a.expireSeen[key] = now.Unix()
	a.expireMu.Unlock()

	days := int((remaining + 24*time.Hour - 1) / (24 * time.Hour))
	a.notify("warning", "订阅即将到期",
		fmt.Sprintf("%s 将在 %d 天后到期（%s）。", it.Name, days, expireAt.Format("2006-01-02")),
		"open-profiles")
}

// profileIcon 读取图标缓存并返回内容摘要；失败时返回 nil，由列表回退到
// 内置图标。
func profileIcon(dir, uid string) ([]byte, string) {
	data, _, err := profile.LoadIcon(dir, uid)
	if err != nil || len(data) == 0 {
		return nil, ""
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:])
}

// parseInt 把十进制字符串转成 int64；非法值返回 0。
func parseInt(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// humanBytes 把字节数格式化为带单位的短文本。
func humanBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
