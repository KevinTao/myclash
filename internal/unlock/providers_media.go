package unlock

import (
	"context"
	"net/http"
	"strings"
)

// mediaProviders 返回 8 项流媒体服务的解锁探测器（UL-01）。
func mediaProviders() []provider {
	return []provider{
		{id: "netflix", name: "Netflix", probeURL: "https://www.netflix.com", category: CategoryMedia, check: checkNetflix},
		{id: "disney", name: "Disney+", probeURL: "https://www.disneyplus.com/", category: CategoryMedia, check: checkDisney},
		{id: "youtube", name: "YouTube", probeURL: "https://www.youtube.com/generate_204", category: CategoryMedia, check: checkYouTube},
		{id: "primevideo", name: "Prime Video", probeURL: "https://www.primevideo.com/", category: CategoryMedia, check: checkPrimeVideo},
		{id: "bahamut", name: "Bahamut", probeURL: "https://ani.gamer.com.tw/", category: CategoryMedia, check: checkBahamut},
		{id: "bilibili", name: "Bilibili", probeURL: "https://www.bilibili.com/", category: CategoryMedia, check: checkBilibili},
		{id: "spotify", name: "Spotify", probeURL: "https://www.spotify.com/", category: CategoryMedia, check: checkSpotify},
		{id: "tiktok", name: "TikTok", probeURL: "https://www.tiktok.com/", category: CategoryMedia, check: checkTikTok},
	}
}

// checkNetflix 探测 Netflix 非自制剧与自制剧页面，区分完整解锁/仅自制剧/未解锁。
func checkNetflix(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, hdr, _, err := probeGET(ctx, cli, "https://www.netflix.com/title/81280792")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden {
		return StatusRestricted, "", "HTTP 403"
	}
	region := extractRegionHeader(hdr)
	if code == http.StatusOK {
		return StatusUnlocked, region, ""
	}
	if code == http.StatusNotFound {
		code2, hdr2, _, err2 := probeGET(ctx, cli, "https://www.netflix.com/title/80018499")
		if err2 != nil {
			return StatusFailed, "", err2.Error()
		}
		if code2 == http.StatusOK {
			return StatusOriginals, extractRegionHeader(hdr2), "Originals Only"
		}
		return StatusRestricted, "", ""
	}
	return StatusFailed, "", http.StatusText(code)
}

// checkDisney 探测 Disney+ 地区可达性。
func checkDisney(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, hdr, body, err := probeGET(ctx, cli, "https://www.disneyplus.com/")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden || strings.Contains(body, "not available in your region") {
		return StatusRestricted, "", ""
	}
	if code >= 200 && code < 400 {
		region := extractRegionHeader(hdr)
		if region == "" {
			region = extractQuoted(body, `"countryCode":"`)
		}
		return StatusUnlocked, region, ""
	}
	return StatusFailed, "", http.StatusText(code)
}

// checkYouTube 探测 YouTube Premium 可用状态与地区代码。
func checkYouTube(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, _, body, err := probeGET(ctx, cli, "https://www.youtube.com/premium")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code != http.StatusOK {
		return StatusFailed, "", http.StatusText(code)
	}
	if strings.Contains(body, "YouTube Premium is not available in your country") {
		return StatusRestricted, "", ""
	}
	region := extractQuoted(body, `"GL":"`)
	if region == "" {
		region = extractQuoted(body, `"countryCode":"`)
	}
	return StatusUnlocked, region, ""
}

// checkPrimeVideo 探测 Amazon Prime Video 地区与解锁状态。
func checkPrimeVideo(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, _, body, err := probeGET(ctx, cli, "https://www.primevideo.com/")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden || strings.Contains(body, "isRegionBlocked") {
		return StatusRestricted, "", ""
	}
	if code >= 200 && code < 400 {
		region := extractQuoted(body, `"currentTerritory":"`)
		return StatusUnlocked, region, ""
	}
	return StatusFailed, "", http.StatusText(code)
}

// checkBahamut 探测巴哈姆特动画疯台湾地区解锁状态。
func checkBahamut(ctx context.Context, cli *http.Client) (Status, string, string) {
	const target = "https://ani.gamer.com.tw/ajax/token.php?adID=89422&sn=14667"
	code, _, body, err := probeGET(ctx, cli, target)
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code != http.StatusOK {
		return StatusFailed, "", http.StatusText(code)
	}
	if strings.Contains(body, `"animeSn"`) || strings.Contains(body, `"ok"`) {
		return StatusUnlocked, "TW", ""
	}
	return StatusRestricted, "", ""
}

// checkBilibili 探测 Bilibili 港澳台番剧接口解锁状态。
func checkBilibili(ctx context.Context, cli *http.Client) (Status, string, string) {
	const target = "https://api.bilibili.com/pgc/player/web/playurl?" +
		"avid=18281381&cid=29892777&qn=0&type=&otype=json"
	code, _, body, err := probeGET(ctx, cli, target)
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code != http.StatusOK {
		return StatusFailed, "", http.StatusText(code)
	}
	if strings.Contains(body, `"code":0`) {
		return StatusUnlocked, "HK/MO/TW", ""
	}
	if strings.Contains(body, `-10403`) {
		return StatusRestricted, "", ""
	}
	return StatusRestricted, "", ""
}

// checkSpotify 探测 Spotify 注册页地区可达性。
func checkSpotify(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, hdr, body, err := probeGET(ctx, cli, "https://www.spotify.com/")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden || strings.Contains(body, "not available in your country") {
		return StatusRestricted, "", ""
	}
	if code >= 200 && code < 400 {
		region := extractRegionHeader(hdr)
		if region == "" {
			region = extractQuoted(body, `"country":"`)
		}
		return StatusUnlocked, region, ""
	}
	return StatusFailed, "", http.StatusText(code)
}

// checkTikTok 探测 TikTok Trace 接口地区解锁状态。
func checkTikTok(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, _, body, err := probeGET(ctx, cli, "https://www.tiktok.com/cdn-cgi/trace")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden {
		return StatusRestricted, "", ""
	}
	loc := extractTraceLoc(body)
	if loc == "" || loc == "CN" || loc == "HK" {
		return StatusRestricted, loc, ""
	}
	return StatusUnlocked, loc, ""
}

// extractRegionHeader 从常见 CDN/定位响应头中提取两位地区码。
func extractRegionHeader(hdr http.Header) string {
	for _, k := range []string{"X-Originating-URL", "CF-IPCountry", "X-Country-Code"} {
		if v := strings.TrimSpace(hdr.Get(k)); len(v) == 2 {
			return v
		}
	}
	return ""
}

// extractTraceLoc 从 Cloudflare cdn-cgi/trace 文本中解析 loc=XX 字段。
func extractTraceLoc(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "loc=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "loc="))
		}
	}
	return ""
}
