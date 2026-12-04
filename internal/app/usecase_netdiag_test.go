package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStartNetDiag_PopulatesIPAndSiteConnectivity(t *testing.T) {
	a := NewWithState(DefaultSnapshot())
	a.SetNetDiagHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Host, "ip-api.com") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body: io.NopCloser(strings.NewReader(
						`{"status":"success","country":"中国","regionName":"香港","city":"香港","query":"203.0.113.42"}`,
					)),
				}, nil
			}
			if strings.Contains(r.URL.Host, "netflix.com") {
				return nil, errors.New("timeout")
			}
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}),
	})

	a.StartNetDiag()

	deadline := time.Now().Add(3 * time.Second)
	for {
		snap := a.Snapshot()
		if !snap.NetDiag.Running && snap.NetDiag.CheckedAt != "" {
			if snap.NetDiag.PublicIP != "203.0.113.42" {
				t.Fatalf("PublicIP = %q, want 203.0.113.42", snap.NetDiag.PublicIP)
			}
			if snap.NetDiag.Location != "中国香港" {
				t.Fatalf("Location = %q, want 中国香港", snap.NetDiag.Location)
			}
			if len(snap.NetDiag.Sites) != 4 {
				t.Fatalf("Sites count = %d, want 4", len(snap.NetDiag.Sites))
			}
			for _, site := range snap.NetDiag.Sites {
				if site.Name == "Netflix" {
					if site.Status != NetDiagTimeout {
						t.Fatalf("Netflix status = %q, want timeout", site.Status)
					}
					continue
				}
				if site.Status != NetDiagReachable || site.DelayMs <= 0 {
					t.Fatalf("%s = %+v, want reachable with positive delay", site.Name, site)
				}
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("StartNetDiag did not finish: %+v", snap.NetDiag)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestNewNetDiagClient_RespectsTakeoverState(t *testing.T) {
	snap := DefaultSnapshot()
	snap.Run.Phase = PhaseReady
	snap.Sysproxy.Enabled = false
	a := NewWithState(snap)
	if _, usingProxy := a.newNetDiagClient(); usingProxy {
		t.Fatal("系统代理关闭时不应走代理端口探测")
	}

	snapOn := snap
	snapOn.Sysproxy.Enabled = true
	aOn := NewWithState(snapOn)
	if _, usingProxy := aOn.newNetDiagClient(); !usingProxy {
		t.Fatal("系统代理开启且内核就绪时应走代理端口探测")
	}
}

func TestProbeSite_RejectsErrorStatusCodes(t *testing.T) {
	cli := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadGateway,
				Body:       io.NopCloser(strings.NewReader("bad gateway")),
			}, nil
		}),
	}
	res := probeSite(context.Background(), cli, NetDiagSite{Name: "Google", URL: "https://www.google.com/generate_204"})
	if res.Status != NetDiagTimeout {
		t.Fatalf("502 状态码不应判为可达，实际 %q", res.Status)
	}
}

func TestEnsureLocalGeo_SurvivesCancelNetDiag(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	a := NewWithState(DefaultSnapshot())
	a.SetNetDiagHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			close(started)
			<-release
			return &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(
					`{"status":"success","country":"中国","regionName":"上海","city":"上海","query":"198.51.100.1","lat":31.23,"lon":121.47}`,
				)),
			}, nil
		}),
	})

	a.EnsureLocalGeo()
	<-started
	// 切换系统代理或 TUN 触发 CancelNetDiag 不应中断已在进行中的本机直连定位。
	a.CancelNetDiag()
	close(release)

	deadline := time.Now().Add(3 * time.Second)
	for {
		snap := a.Snapshot()
		if snap.NetDiag.HasLocalGeo {
			if snap.NetDiag.LocalLat != 31.23 || snap.NetDiag.LocalLon != 121.47 {
				t.Fatalf("本机经纬度 = (%v, %v), want (31.23, 121.47)", snap.NetDiag.LocalLat, snap.NetDiag.LocalLon)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("EnsureLocalGeo 未在超时前写入本机坐标: %+v", snap.NetDiag)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
