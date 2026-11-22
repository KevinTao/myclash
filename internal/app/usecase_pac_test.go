package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/net/pac"
)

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
