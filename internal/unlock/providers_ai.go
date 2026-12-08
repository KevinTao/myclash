package unlock

import (
	"context"
	"net/http"
	"strings"
)

// aiProviders 返回 4 项 AI 与动漫服务的解锁探测器（UL-01）。
func aiProviders() []provider {
	return []provider{
		{id: "chatgpt", name: "ChatGPT", probeURL: "https://chatgpt.com/", category: CategoryAI, check: checkChatGPT},
		{id: "claude", name: "Claude", probeURL: "https://claude.ai/", category: CategoryAI, check: checkClaude},
		{id: "gemini", name: "Gemini", probeURL: "https://gemini.google.com/", category: CategoryAI, check: checkGemini},
		{id: "muse", name: "Muse", probeURL: "https://www.youtube.com/watch?v=MuseUnlockCheck", category: CategoryMedia, check: checkMuse},
	}
}

// checkChatGPT 通过 OpenAI cdn-cgi/trace 判定当前出口地区是否受支持。
func checkChatGPT(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, _, body, err := probeGET(ctx, cli, "https://chatgpt.com/cdn-cgi/trace")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden {
		return StatusRestricted, "", "HTTP 403"
	}
	loc := extractTraceLoc(body)
	if loc == "" {
		return StatusFailed, "", "无法识别地区"
	}
	if isUnsupportedAIRegion(loc) {
		return StatusRestricted, loc, ""
	}
	return StatusUnlocked, loc, ""
}

// checkClaude 通过 Claude cdn-cgi/trace 判定当前出口地区是否受支持。
func checkClaude(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, _, body, err := probeGET(ctx, cli, "https://claude.ai/cdn-cgi/trace")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden {
		return StatusRestricted, "", "HTTP 403"
	}
	loc := extractTraceLoc(body)
	if loc == "" {
		return StatusFailed, "", "无法识别地区"
	}
	if isUnsupportedAIRegion(loc) {
		return StatusRestricted, loc, ""
	}
	return StatusUnlocked, loc, ""
}

// checkGemini 探测 Google Gemini 网页可达性与地区标识。
func checkGemini(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, hdr, body, err := probeGET(ctx, cli, "https://gemini.google.com/")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden || strings.Contains(body, "Gemini isn't currently supported") {
		return StatusRestricted, "", ""
	}
	if code >= 200 && code < 400 {
		region := extractRegionHeader(hdr)
		return StatusUnlocked, region, ""
	}
	return StatusFailed, "", http.StatusText(code)
}

// checkMuse 探测木棉花（Muse）YouTube 频道地区解锁状态。
func checkMuse(ctx context.Context, cli *http.Client) (Status, string, string) {
	code, _, body, err := probeGET(ctx, cli, "https://www.youtube.com/watch?v=MuseUnlockCheck")
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code != http.StatusOK {
		return StatusFailed, "", http.StatusText(code)
	}
	if strings.Contains(body, "not made this video available in your country") {
		return StatusRestricted, "", ""
	}
	region := extractQuoted(body, `"GL":"`)
	return StatusUnlocked, region, ""
}

// isUnsupportedAIRegion 报告地区码是否位于常见 AI 服务限制区域。
func isUnsupportedAIRegion(loc string) bool {
	switch strings.ToUpper(strings.TrimSpace(loc)) {
	case "CN", "HK", "MO", "RU", "BY", "KP", "IR", "SY", "CU":
		return true
	}
	return false
}
