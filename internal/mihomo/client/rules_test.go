package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

func TestRules_ParsesGeoSizeAndRuleSetMinusOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rules" || r.Method != http.MethodGet {
			t.Fatalf("意外请求 %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"rules": [
				{"index":0,"type":"GEOIP","payload":"CN","proxy":"DIRECT","size":1234},
				{"index":1,"type":"RuleSet","payload":"apple","proxy":"PROXY","size":-1},
				{"index":2,"type":"Match","payload":"","proxy":"FINAL","size":-1}
			]
		}`))
	}))
	defer srv.Close()

	got, err := NewHTTP(srv.URL, "").Rules(context.Background())
	if err != nil {
		t.Fatalf("Rules: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("规则条数 = %d, want 3", len(got))
	}
	if got[0].Type != "GEOIP" || got[0].Size != 1234 {
		t.Fatalf("规则 0 = %+v, want GEOIP size=1234", got[0])
	}
	if got[1].Type != "RuleSet" || got[1].Size != -1 {
		t.Fatalf("规则 1 = %+v, want RuleSet size=-1", got[1])
	}
	if got[2].Proxy != "FINAL" || got[2].Index != 2 {
		t.Fatalf("规则 2 = %+v, want FINAL index=2", got[2])
	}
}

func TestRuleProviders_ParsesAllVehicleTypesAndUpdates(t *testing.T) {
	var updatedPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/providers/rules":
			_, _ = w.Write([]byte(`{
				"providers": {
					"reject": {
						"behavior":"domain","format":"yaml","name":"reject",
						"ruleCount":150,"type":"Rule","vehicleType":"HTTP",
						"updatedAt":"2026-01-02T03:04:05Z"
					},
					"local_list": {
						"behavior":"ipcidr","format":"mrs","name":"local_list",
						"ruleCount":42,"type":"Rule","vehicleType":"File",
						"updatedAt":"2026-01-02T03:04:05Z"
					},
					"inline_set": {
						"behavior":"classical","format":"","name":"inline_set",
						"ruleCount":3,"type":"Rule","vehicleType":"Inline",
						"updatedAt":"0001-01-01T00:00:00Z"
					},
					"compat": {
						"behavior":"domain","format":"","name":"compat",
						"ruleCount":1,"type":"Rule","vehicleType":"Compatible",
						"updatedAt":"0001-01-01T00:00:00Z"
					}
				}
			}`))
		case r.Method == http.MethodPut && r.URL.Path == "/providers/rules/reject":
			updatedPath = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/providers/rules/broken":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"message":"upstream timeout"}`))
		default:
			t.Fatalf("未预期请求：%s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	c := NewHTTP(srv.URL, "")
	providers, err := c.RuleProviders(context.Background())
	if err != nil {
		t.Fatalf("RuleProviders: %v", err)
	}
	if len(providers) != 4 {
		t.Fatalf("规则集数量 = %d, want 4", len(providers))
	}
	if p := providers["inline_set"]; p.VehicleType != "Inline" || p.Format != "" || !p.UpdatedAt.IsZero() {
		t.Fatalf("Inline 规则集解析异常：%+v (isZero=%v)", p, p.UpdatedAt.IsZero())
	}
	if p := providers["reject"]; p.VehicleType != "HTTP" || p.RuleCount != 150 || p.UpdatedAt.Year() != 2026 {
		t.Fatalf("HTTP 规则集解析异常：%+v", p)
	}
	if time.Time.IsZero(providers["local_list"].UpdatedAt) {
		t.Fatal("File 规则集 UpdatedAt 不应为零值")
	}

	if err := c.UpdateRuleProvider(context.Background(), "reject"); err != nil {
		t.Fatalf("UpdateRuleProvider reject: %v", err)
	}
	if updatedPath != "/providers/rules/reject" {
		t.Fatalf("更新路径 = %q, want /providers/rules/reject", updatedPath)
	}

	err = c.UpdateRuleProvider(context.Background(), "broken")
	if errs.KindOf(err) != errs.KindCoreNotReady {
		t.Fatalf("错误分类 = %v, want KindCoreNotReady", errs.KindOf(err))
	}
}
