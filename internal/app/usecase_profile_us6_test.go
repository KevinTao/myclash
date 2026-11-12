package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// us6PNG 返回一张有效的 PNG，用作图标缓存内容。
func us6PNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatalf("编码 PNG: %v", err)
	}
	return buf.Bytes()
}

// countNotices 统计标题或正文包含 want 的通知。
func countNotices(a *App, want string) int {
	n := 0
	for _, notice := range a.Snapshot().Notices {
		if bytes.Contains([]byte(notice.Title+notice.Body), []byte(want)) {
			n++
		}
	}
	return n
}

func TestSaveProfileOption_CachesIconAndClearsOnRemoval(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	now := time.Unix(1_800_000_000, 0)
	a.now = func() time.Time { return now }
	seedItem(t, dir, profiles.Item{
		UID: "r1", Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
	}, "proxies: []\n")

	iconData := us6PNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(iconData)
	}))
	defer srv.Close()

	edit, err := a.LoadProfileEdit("r1")
	if err != nil {
		t.Fatalf("LoadProfileEdit: %v", err)
	}
	edit.Icon = srv.URL + "/icon.png"
	if err := a.SaveProfileOption("r1", edit); err != nil {
		t.Fatalf("SaveProfileOption: %v", err)
	}
	a.flush()

	if _, err := os.Stat(profiles.IconPath(dir, "r1", ".png")); err != nil {
		t.Fatalf("图标未缓存: %v", err)
	}
	item, at := loadTestIndex(t, dir).Find("r1")
	if at < 0 || item.Icon != edit.Icon {
		t.Fatalf("索引图标 = %q, want %q", item.Icon, edit.Icon)
	}
	row := findRow(t, a.Snapshot().Profiles.Rows, "r1")
	if !bytes.Equal(row.Icon, iconData) {
		t.Fatalf("快照图标 = %d bytes, want %d", len(row.Icon), len(iconData))
	}

	// 重启后仍能从缓存目录读取同一图标。
	restarted := New()
	restarted.schedule = func(*App) {}
	restarted.SetDataDir(dir)
	restarted.SetKernel(nil, nil, 0)
	restarted.RefreshProfiles()
	restarted.flush()
	if row := findRow(t, restarted.Snapshot().Profiles.Rows, "r1"); !bytes.Equal(row.Icon, iconData) {
		t.Fatalf("重启后图标 = %d bytes", len(row.Icon))
	}

	if err := a.SaveProfileOption("r1", ProfileEdit{
		Name: item.Name, URL: item.URL, Icon: "", Option: item.Option,
	}); err != nil {
		t.Fatalf("清空图标: %v", err)
	}
	a.flush()
	if _, err := os.Stat(profiles.IconPath(dir, "r1", ".png")); !os.IsNotExist(err) {
		t.Fatalf("清空图标后缓存仍存在: %v", err)
	}
	if row := findRow(t, a.Snapshot().Profiles.Rows, "r1"); row.Icon != nil {
		t.Fatalf("清空后快照仍有图标: %d bytes", len(row.Icon))
	}
}

func TestSaveProfileOption_IconFailureKeepsOldCacheAndIndex(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	now := time.Unix(1_800_000_000, 0)
	a.now = func() time.Time { return now }
	seedItem(t, dir, profiles.Item{
		UID: "r1", Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
	}, "proxies: []\n")

	oldData := us6PNG(t)
	oldSrc := filepath.Join(t.TempDir(), "old.png")
	if err := os.WriteFile(oldSrc, oldData, 0o600); err != nil {
		t.Fatal(err)
	}
	edit, err := a.LoadProfileEdit("r1")
	if err != nil {
		t.Fatal(err)
	}
	edit.Icon = oldSrc
	if err := a.SaveProfileOption("r1", edit); err != nil {
		t.Fatalf("保存旧图标: %v", err)
	}
	a.flush()

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer badSrv.Close()
	edit.Icon = badSrv.URL
	err = a.SaveProfileOption("r1", edit)
	if err == nil {
		t.Fatal("下载失败应返回错误")
	}
	if got := errs.KindOf(err); got != errs.KindNetwork {
		t.Fatalf("错误类别 = %q, want %q", got, errs.KindNetwork)
	}

	item, at := loadTestIndex(t, dir).Find("r1")
	if at < 0 || item.Icon != oldSrc {
		t.Fatalf("失败后索引图标 = %q, want %q", item.Icon, oldSrc)
	}
	cached, err := os.ReadFile(profiles.IconPath(dir, "r1", ".png"))
	if err != nil {
		t.Fatalf("旧缓存被删除: %v", err)
	}
	if !bytes.Equal(cached, oldData) {
		t.Fatal("旧缓存内容被改写")
	}

	a.RefreshProfiles()
	a.flush()
	if row := findRow(t, a.Snapshot().Profiles.Rows, "r1"); !bytes.Equal(row.Icon, oldData) {
		t.Fatal("失败后快照未保留旧图标")
	}
}

func TestUsageOf_UsesUploadPlusDownloadAndPlaceholders(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)

	missing := usageOf(profiles.Item{}, now)
	if missing.Used != usagePlaceholder || missing.Total != usagePlaceholder ||
		missing.Expire != usagePlaceholder {
		t.Fatalf("缺失字段应显示占位：%+v", missing)
	}
	if missing.Has || missing.ExpiringSoon {
		t.Fatalf("缺失字段不应标记为有数据：%+v", missing)
	}

	expire := now.Add(48 * time.Hour)
	item := profiles.Item{Extra: map[string]string{
		"upload": "1", "download": "2", "total": "100",
		"expire": strconv.FormatInt(expire.Unix(), 10),
	}}
	got := usageOf(item, now)
	if got.Used != "3 B" || got.Total != "100 B" {
		t.Fatalf("用量 = %+v", got)
	}
	if got.Expire != expire.Format("2006-01-02") {
		t.Fatalf("到期 = %q, want %q", got.Expire, expire.Format("2006-01-02"))
	}
	if !got.Has || !got.ExpiringSoon || got.DaysLeft != 2 {
		t.Fatalf("到期提示 = %+v", got)
	}
}

func TestRefreshProfiles_ExpiringSoonNotifiesOnce(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	now := time.Unix(1_800_000_000, 0)
	a.now = func() time.Time { return now }
	seedItem(t, dir, profiles.Item{
		UID: "r1", Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
		Extra: map[string]string{
			"expire": strconv.FormatInt(now.Add(48*time.Hour).Unix(), 10),
		},
	}, "proxies: []\n")

	a.RefreshProfiles()
	a.flush()
	if got := countNotices(a, "到期"); got != 1 {
		t.Fatalf("首次刷新通知数 = %d, want 1（%+v）", got, a.Snapshot().Notices)
	}

	a.RefreshProfiles()
	a.flush()
	if got := countNotices(a, "到期"); got != 1 {
		t.Fatalf("重复刷新不应再次通知，got %d（%+v）", got, a.Snapshot().Notices)
	}
}

func TestOpenProfileHome_OpensHTTPOnly(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedItem(t, dir, profiles.Item{
		UID: "r1", Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
		Home: "https://example.com/home",
	}, "proxies: []\n")

	vm := a.loadProfiles()
	if len(vm.Rows) != 1 || vm.Rows[0].Home != "https://example.com/home" {
		t.Fatalf("列表行缺少主页：%+v", vm.Rows)
	}

	var opened string
	a.openExternal = func(raw string) error {
		opened = raw
		return nil
	}
	if err := a.OpenProfileHome("r1"); err != nil {
		t.Fatalf("OpenProfileHome: %v", err)
	}
	if opened != "https://example.com/home" {
		t.Fatalf("打开地址 = %q", opened)
	}

	seedItem(t, dir, profiles.Item{
		UID: "r2", Name: "No home", Type: profiles.SourceRemote,
		URL: "https://example.com/sub2", Status: profiles.StatusActive,
	}, "proxies: []\n")
	if row := findRow(t, a.loadProfiles().Rows, "r2"); row.Home != "" {
		t.Fatalf("无主页配置的 Home = %q", row.Home)
	}
	if err := a.OpenProfileHome("r2"); err == nil {
		t.Fatal("没有主页时应返回错误")
	}
	if opened != "https://example.com/home" {
		t.Fatalf("没有主页时不应调用系统浏览器，opened = %q", opened)
	}

	a.openExternal = func(raw string) error {
		t.Fatalf("非法主页不应调用系统浏览器：%s", raw)
		return nil
	}
	idx := loadTestIndex(t, dir)
	item, at := idx.Find("r2")
	if at < 0 {
		t.Fatal("缺少 r2")
	}
	item.Home = "file:///etc/passwd"
	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenProfileHome("r2"); err == nil {
		t.Fatal("非 http(s) 主页应被拒绝")
	}
}

func TestOpenProfileHome_ReportsOpenerFailure(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedItem(t, dir, profiles.Item{
		UID: "r1", Name: "Remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub", Status: profiles.StatusActive,
		Home: "https://example.com/home",
	}, "proxies: []\n")
	a.openExternal = func(string) error { return context.Canceled }
	if err := a.OpenProfileHome("r1"); err == nil {
		t.Fatal("打开失败应返回错误")
	}
}
