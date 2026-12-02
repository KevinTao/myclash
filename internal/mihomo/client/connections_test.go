package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/myclash/myclash/internal/errs"
)

func TestConnections_ParsesTotalsAndCount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" {
			t.Fatalf("路径 = %q, want /connections", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"downloadTotal": 12345,
			"uploadTotal": 678,
			"connections": [
				{"metadata":{"host":"example.com","other":["]",{"inner":true}]}},
				{"chains":["节点A","节点B"]},
				{}
			],
			"memory": 4096
		}`))
	}))
	defer srv.Close()

	got, err := NewHTTP(srv.URL, "").Connections(context.Background())
	if err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if got.DownloadTotal != 12345 || got.UploadTotal != 678 {
		t.Fatalf("累计流量 = %d/%d, want 12345/678", got.DownloadTotal, got.UploadTotal)
	}
	if got.Active != 3 {
		t.Fatalf("活动连接 = %d, want 3", got.Active)
	}
	if got.Memory != 4096 {
		t.Fatalf("内存 = %d, want 4096", got.Memory)
	}
}

func TestConnectionsDetail_ParsesMetadataAndHandlesCloseEndpoints(t *testing.T) {
	var (
		closedID  string
		closedAll bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/connections":
			_, _ = w.Write([]byte(`{
				"downloadTotal": 9000,
				"uploadTotal": 3000,
				"memory": 8192,
				"connections": [{
					"id": "conn-1",
					"metadata": {
						"network": "tcp",
						"type": "HTTP",
						"sourceIP": "127.0.0.1",
						"destinationIP": "93.184.216.34",
						"sourcePort": "54321",
						"destinationPort": "443",
						"host": "example.com",
						"dnsMode": "fake-ip",
						"process": "curl",
						"processPath": "/usr/bin/curl"
					},
					"upload": 1200,
					"download": 4800,
					"start": "2026-01-02T03:04:05Z",
					"chains": ["DIRECT"],
					"rule": "DOMAIN-SUFFIX",
					"rulePayload": "example.com"
				}]
			}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/connections/conn-1":
			closedID = "conn-1"
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/connections/fail-id":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/connections":
			closedAll = true
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("未预期请求 %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	c := NewHTTP(srv.URL, "")
	snap, err := c.ConnectionsDetail(context.Background())
	if err != nil {
		t.Fatalf("ConnectionsDetail: %v", err)
	}
	if snap.DownloadTotal != 9000 || snap.UploadTotal != 3000 || snap.Memory != 8192 {
		t.Fatalf("汇总异常：%+v", snap)
	}
	if len(snap.Connections) != 1 {
		t.Fatalf("连接数 = %d, want 1", len(snap.Connections))
	}
	conn := snap.Connections[0]
	if conn.ID != "conn-1" || conn.Metadata.Host != "example.com" || conn.Metadata.DestinationPort != "443" || conn.Metadata.Process != "curl" {
		t.Fatalf("连接明细或元数据解析异常：%+v", conn)
	}
	if conn.Rule != "DOMAIN-SUFFIX" || conn.RulePayload != "example.com" || len(conn.Chains) != 1 || conn.Chains[0] != "DIRECT" {
		t.Fatalf("规则/链路字段异常：%+v", conn)
	}

	if err := c.CloseConnection(context.Background(), "conn-1"); err != nil {
		t.Fatalf("CloseConnection: %v", err)
	}
	if closedID != "conn-1" {
		t.Fatalf("closedID = %q, want conn-1", closedID)
	}

	err = c.CloseConnection(context.Background(), "fail-id")
	if errs.KindOf(err) != errs.KindCoreNotReady {
		t.Fatalf("非 2xx 错误分类 = %v, want KindCoreNotReady", errs.KindOf(err))
	}

	if err := c.CloseAllConnections(context.Background()); err != nil {
		t.Fatalf("CloseAllConnections: %v", err)
	}
	if !closedAll {
		t.Fatal("CloseAllConnections 未发起 DELETE /connections")
	}
}
