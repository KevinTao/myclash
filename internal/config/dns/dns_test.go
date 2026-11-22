package dns_test

import (
	"os"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/dns"
)

func TestLoad_MissingFileReturnsDefaults(t *testing.T) {
	t.Parallel()

	got, err := dns.Load(dns.Path(t.TempDir()))
	if err != nil {
		t.Fatalf("Load 不存在文件报错: %v", err)
	}
	if got.Enable || got.EnhancedMode != dns.ModeFakeIP || len(got.Nameserver) == 0 {
		t.Fatalf("默认值异常：%+v", got)
	}
}

func TestNormalize_FallsBackInvalidFields(t *testing.T) {
	t.Parallel()

	in := dns.Config{
		Enable:       true,
		Listen:       "bad-listen",
		EnhancedMode: "unknown",
		FakeIPRange:  "not-a-cidr",
		Nameserver:   []string{" 223.5.5.5 ", "", "  "},
		FallbackFilter: dns.FallbackFilter{
			GeoIP:  true,
			IPCIDR: []string{"240.0.0.0/4", "bad-cidr"},
		},
	}
	got := in.Normalize()
	if got.Listen != dns.DefaultListen || got.EnhancedMode != dns.ModeFakeIP ||
		got.FakeIPRange != dns.DefaultFakeIPRange {
		t.Fatalf("非法字段未回落：%+v", got)
	}
	if len(got.Nameserver) != 1 || got.Nameserver[0] != "223.5.5.5" {
		t.Fatalf("Nameserver 未清洗：%v", got.Nameserver)
	}
	if len(got.FallbackFilter.IPCIDR) != 1 || got.FallbackFilter.IPCIDR[0] != "240.0.0.0/4" ||
		got.FallbackFilter.GeoIPCode != "CN" {
		t.Fatalf("FallbackFilter 未归一化：%+v", got.FallbackFilter)
	}
}

func TestSaveAndLoad_PreservesUnknownKeys(t *testing.T) {
	t.Parallel()

	path := dns.Path(t.TempDir())
	if err := os.WriteFile(path, []byte("custom_extra_key: keep-me\n"), 0o600); err != nil {
		t.Fatalf("写预置文件: %v", err)
	}
	cfg := dns.Default()
	cfg.Enable = true
	cfg.EnhancedMode = dns.ModeRedirHost
	cfg.PreferH3 = true
	cfg.RespectRules = true
	cfg.Hosts = map[string]string{"example.local": "127.0.0.1"}

	if err := dns.Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := dns.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.Enable || got.EnhancedMode != dns.ModeRedirHost || !got.PreferH3 ||
		!got.RespectRules || got.Hosts["example.local"] != "127.0.0.1" {
		t.Fatalf("往返读取不一致：%+v", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取原文: %v", err)
	}
	if !strings.Contains(string(raw), "custom_extra_key: keep-me") {
		t.Fatalf("未知键丢失：\n%s", raw)
	}
}
