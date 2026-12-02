package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/pac"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

func TestPAC_GuardAndHelperUseEffectiveSettings(t *testing.T) {
	proxy := &guardProxy{}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)
	input := SysproxyDetailInput{EnablePAC: true, PACContent: "function FindProxyForURL(){return 'DIRECT'}"}
	if err := a.SaveSysproxyDetail(input); err != nil {
		t.Fatal(err)
	}
	// 启动顺序与桌面入口一致，设置快照可能尚未发布。
	if err := a.StartPACServer(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.StopPACServer(context.Background()) })
	srv := a.PACHandler()
	if !srv.Enabled() {
		t.Fatal("启动时应加载已保存的 PAC 设置")
	}
	a.flush()
	a.StartProxyGuard(context.Background())
	t.Cleanup(func() { a.StopProxyGuard("") })
	a.proxyDesired.Store(true)
	proxy.status = sysproxy.Status{Enabled: true, PACURL: srv.URL()}
	if err := a.CheckProxyGuardOnce(context.Background()); err != nil || proxy.enableCount() != 0 {
		t.Fatalf("PAC 地址已匹配时不应重写，err=%v", err)
	}
	proxy.status = sysproxy.Status{}
	if err := a.CheckProxyGuardOnce(context.Background()); err != nil || proxy.enableCount() != 1 || proxy.enables[0].PACURL != srv.URL() {
		t.Fatalf("守卫应恢复当前 PAC 地址，err=%v", err)
	}
	a.proxyDesired.Store(false)
	proxy.enableErr = errs.Wrap(errs.KindNoPrivilege, "设置代理", errors.New("denied"))
	helper := &fakePrivilege{}
	a.SetServiceClient(helper)
	if err := a.applySysproxyWithFallback(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if len(helper.setProxyReqs) != 1 || helper.setProxyReqs[0].PAC != srv.URL() {
		t.Fatalf("权限重试丢失了 PAC 地址：%+v", helper.setProxyReqs)
	}
	if err := a.SaveSysproxyDetail(SysproxyDetailInput{Bypass: "*.corp.test"}); err != nil {
		t.Fatal(err)
	}
	if err := a.applySysproxyWithFallback(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	req := helper.setProxyReqs[1]
	if req.PAC != "" || !slices.Equal(req.Bypass, []string{"*.corp.test"}) {
		t.Fatalf("切回手动模式后重试应使用新绕过列表：%+v", req)
	}
}

func TestSaveSysproxyDetail_UpdatesPACAndValidatesInput(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	a.SetSysproxy(&guardProxy{}, DefaultProxyHost, 7899)
	srv := a.PACHandler()

	// 非法绕过项（含内部空白）应拦截。
	if err := a.SaveSysproxyDetail(SysproxyDetailInput{
		ProxyHost: "127.0.0.1",
		Bypass:    "bad host entry",
	}); err == nil {
		t.Fatal("含空格的绕过项应校验失败")
	}

	// 启用 PAC 但脚本为空应拦截。
	if err := a.SaveSysproxyDetail(SysproxyDetailInput{
		ProxyHost:  "127.0.0.1",
		EnablePAC:  true,
		PACContent: "   ",
	}); err == nil {
		t.Fatal("启用 PAC 且脚本为空应校验失败")
	}

	// 合法保存后 PAC 处理器立即生效并替换当前端口。
	if err := a.SaveSysproxyDetail(SysproxyDetailInput{
		ProxyHost:  "127.0.0.1",
		Bypass:     "localhost, 10.*\n*.corp.local",
		EnablePAC:  true,
		PACContent: `function FindProxyForURL(u,h){return "PROXY 127.0.0.1:%mixed-port%";}`,
	}); err != nil {
		t.Fatalf("SaveSysproxyDetail: %v", err)
	}
	a.flush()

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "7899") {
		t.Fatalf("PAC 响应异常：code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 端口动态变化后 PAC 同步刷新。
	a.SyncPACPort(17899)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if !strings.Contains(rec.Body.String(), "17899") {
		t.Fatalf("端口变更后 PAC 未更新：%q", rec.Body.String())
	}

	// 关闭 PAC 后端点返回 503。
	if err := a.SaveSysproxyDetail(SysproxyDetailInput{
		ProxyHost: "127.0.0.1",
		EnablePAC: false,
	}); err != nil {
		t.Fatalf("关闭 PAC 失败: %v", err)
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("关闭 PAC 后状态码 = %d, want 503", rec.Code)
	}
}
