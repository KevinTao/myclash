package unlock

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestChecker_AllTwelveStreamingAndTimeoutIsolation(t *testing.T) {
	t.Parallel()

	tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		host := r.URL.Host
		switch {
		case strings.Contains(host, "netflix.com"):
			if strings.Contains(r.URL.Path, "81280792") {
				return resp(http.StatusNotFound, "", nil), nil
			}
			return resp(http.StatusOK, "", http.Header{"CF-IPCountry": []string{"US"}}), nil
		case strings.Contains(host, "disneyplus.com"):
			return resp(http.StatusOK, `{"countryCode":"JP"}`, nil), nil
		case strings.Contains(host, "youtube.com"):
			return resp(http.StatusOK, `{"GL":"SG"}`, nil), nil
		case strings.Contains(host, "primevideo.com"):
			return resp(http.StatusOK, `{"currentTerritory":"US"}`, nil), nil
		case strings.Contains(host, "gamer.com.tw"):
			return resp(http.StatusOK, `{"animeSn":1}`, nil), nil
		case strings.Contains(host, "bilibili.com"):
			return resp(http.StatusOK, `{"code":-10403}`, nil), nil
		case strings.Contains(host, "spotify.com"):
			// 模拟单项慢响应超过单项超时，验证不阻塞其余 11 项。
			<-r.Context().Done()
			return nil, r.Context().Err()
		case strings.Contains(host, "tiktok.com"):
			return resp(http.StatusOK, "loc=JP\n", nil), nil
		case strings.Contains(host, "chatgpt.com"):
			return resp(http.StatusOK, "loc=US\n", nil), nil
		case strings.Contains(host, "claude.ai"):
			return resp(http.StatusOK, "loc=CN\n", nil), nil
		case strings.Contains(host, "gemini.google.com"):
			return resp(http.StatusOK, "ok", http.Header{"CF-IPCountry": []string{"US"}}), nil
		default:
			return nil, errors.New("unexpected host: " + host)
		}
	})

	chk := NewChecker(Options{
		Client:       &http.Client{Transport: tr},
		ItemTimeout:  80 * time.Millisecond,
		TotalTimeout: 5 * time.Second,
		Concurrency:  4,
	})

	var streamed atomic.Int32
	results := chk.CheckAll(context.Background(), func(_ ItemResult) {
		streamed.Add(1)
	})
	if len(results) != 12 || streamed.Load() != 12 {
		t.Fatalf("len=%d streamed=%d, want 12/12", len(results), streamed.Load())
	}

	byID := make(map[string]ItemResult, len(results))
	for _, r := range results {
		byID[r.ID] = r
	}
	if byID["netflix"].Status != StatusOriginals || byID["netflix"].Region != "US" {
		t.Fatalf("netflix = %+v", byID["netflix"])
	}
	if byID["disney"].Status != StatusUnlocked || byID["disney"].Region != "JP" {
		t.Fatalf("disney = %+v", byID["disney"])
	}
	if byID["bilibili"].Status != StatusRestricted {
		t.Fatalf("bilibili = %+v", byID["bilibili"])
	}
	if byID["spotify"].Status != StatusFailed {
		t.Fatalf("spotify should fail on timeout: %+v", byID["spotify"])
	}
	if byID["chatgpt"].Status != StatusUnlocked || byID["claude"].Status != StatusRestricted {
		t.Fatalf("ai results = chatgpt:%+v claude:%+v", byID["chatgpt"], byID["claude"])
	}

	// 单项重测与报告格式化。
	one := chk.CheckOne(context.Background(), "chatgpt")
	if one.Status != StatusUnlocked || one.Region != "US" {
		t.Fatalf("CheckOne(chatgpt) = %+v", one)
	}
	report := FormatReport(results, "rule", time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC))
	if !strings.Contains(report, "Netflix") || !strings.Contains(report, "ChatGPT") {
		t.Fatalf("unexpected report: %q", report)
	}
}

func resp(code int, body string, hdr http.Header) *http.Response {
	h := http.Header{}
	for k, vals := range hdr {
		for _, v := range vals {
			h.Add(k, v)
		}
	}
	return &http.Response{
		StatusCode: code,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
